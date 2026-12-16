"""Test-only Git isolation. Real CI commands still own their Git environment."""
import itertools
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch


def isolate_git(case):
    # Scope this to the fixture, before its first Git command. In particular
    # don't strip the private index and objects created later by ci_candidate.
    home = tempfile.TemporaryDirectory()
    case.addCleanup(home.cleanup)
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith('GIT_')}
    env.update(HOME=home.name, XDG_CONFIG_HOME=home.name,
               GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1', GIT_ATTR_NOSYSTEM='1',
               GIT_TEMPLATE_DIR='', GIT_CEILING_DIRECTORIES=os.path.realpath(tempfile.gettempdir()))
    override = patch.dict(os.environ, env, clear=True)
    override.start()
    case.addCleanup(override.stop)


def snapshot(root):
    # Include loose objects, new directories and the original index verbatim.
    return {p.relative_to(root): (p.stat().st_mode, p.read_bytes() if p.is_file() else None)
            for p in root.rglob('*')}


class GitIsolationTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.top = Path(temp.name)
        self.outer = self.top / 'outer'
        self.outer.mkdir()
        # Independent bootstrap, including when this file itself inherits Git variables.
        self.clean = dict(PATH=os.environ['PATH'], HOME=temp.name, XDG_CONFIG_HOME=temp.name,
                          TMPDIR=temp.name, GIT_CONFIG_NOSYSTEM='1', GIT_ATTR_NOSYSTEM='1',
                          GIT_TEMPLATE_DIR='', GIT_CEILING_DIRECTORIES=temp.name)
        self.git(self.outer, 'init', '-qb', 'outer')
        tracked = self.outer / 'tracked'
        tracked.write_text('original')
        self.git(self.outer, 'add', '.')
        self.git(self.outer, '-c', 'user.name=Outer', '-c', 'user.email=test@example.invalid',
                 'commit', '-qm', 'outer')
        self.git(self.outer, 'branch', 'keep')
        self.git(self.outer, 'tag', 'prior')
        tracked.write_text('staged')
        self.git(self.outer, 'add', '.')
        tracked.write_text('unstaged')
        (self.outer / 'untracked').write_text('keep')
        self.dot = self.outer / '.git'
        self.locators = dict(GIT_DIR=str(self.dot), GIT_WORK_TREE=str(self.outer),
                             GIT_INDEX_FILE=str(self.dot / 'index'))
        self.before = snapshot(self.outer)

    def git(self, cwd, *args):
        return subprocess.check_output(['git', *args], cwd=cwd, env=self.clean, text=True).strip()

    def test_object_only_write_is_observable(self):
        self.git(self.outer, 'hash-object', '-w', 'untracked')
        after = snapshot(self.outer)
        changes = {p for p in self.before.keys() | after.keys() if self.before.get(p) != after.get(p)}
        self.assertTrue(changes)
        self.assertTrue(all(p.parts[:2] == ('.git', 'objects') for p in changes))

    def test_individual_and_combined_locators(self):
        for size in range(4):
            for keys in itertools.combinations(self.locators, size):
                env = dict(self.clean, **{key: self.locators[key] for key in keys})
                with self.subTest(keys=keys), patch.dict(os.environ, env, clear=True):
                    self.check_inner_repository()
                    self.assertEqual(dict(os.environ), env)
                    self.assertEqual(snapshot(self.outer), self.before)

    def check_inner_repository(self):
        # A fresh cleanup stack per combination, including failed assertions.
        case = unittest.TestCase()
        isolate_git(case)
        try:
            inner = Path(tempfile.mkdtemp(dir=self.top))

            def git(*args):
                return subprocess.check_output(['git', *args], cwd=inner, text=True).strip()

            git('init', '-qb', 'inner')
            (inner / 'file').write_text('inner')
            git('add', 'file')
            self.assertEqual(self.git(inner, 'symbolic-ref', 'HEAD'), 'refs/heads/inner')
            self.assertEqual(self.git(inner, 'for-each-ref'), '')
            self.assertEqual(self.git(inner, 'ls-files'), 'file')
            git('-c', 'user.name=Inner', '-c', 'user.email=i@example.invalid', 'commit', '-qm', 'inner')
            self.assertEqual(self.git(inner, 'rev-parse', 'HEAD^{commit}'), git('rev-parse', 'HEAD'))
            self.assertEqual(self.git(inner, 'ls-tree', '--name-only', 'HEAD^{tree}'), 'file')
            self.assertEqual(self.git(inner, 'show', 'HEAD:file'), 'inner')
        finally:
            case.doCleanups()

    def test_restores_environment_on_setup_and_test_failures(self):
        for stage in ('setup', 'test'):
            cleaned = []

            class FailingCase(unittest.TestCase):
                def setUp(self):
                    isolate_git(self)
                    self.addCleanup(lambda: cleaned.append(os.environ.get('GIT_DIR')))
                    if stage == 'setup':
                        raise RuntimeError(stage)

                def runTest(self):
                    self.fail(stage)

            env = dict(self.clean, **self.locators)
            with self.subTest(stage=stage), patch.dict(os.environ, env, clear=True):
                result = FailingCase().run()
                self.assertEqual((len(result.errors), len(result.failures)),
                                 (1, 0) if stage == 'setup' else (0, 1))
                self.assertEqual(cleaned, [None])
                self.assertEqual(dict(os.environ), env)
                self.assertEqual(snapshot(self.outer), self.before)

    def test_real_fixture_entry_points_with_foreign_git_environment(self):
        config = self.top / 'git'
        config.mkdir()
        (config / 'ignore').write_text('*\n')
        (config / 'attributes').write_text('* export-ignore\n')
        self.assertEqual(self.git(self.outer, 'check-ignore', 'untracked'), 'untracked')
        self.assertEqual(self.git(self.outer, 'check-attr', 'export-ignore', 'tracked'),
                         'tracked: export-ignore: set')
        cases = [
            'test_ci_coverage.CoverageTests.test_selected_success_checks_readable_checkout_before_rebuilding_missing_ref',
            'test_ci_coverage.MergeTreeTests.test_reconstructed_merge_and_new_base_use_actual_content',
            'test_ci_policy.CandidateTests.test_two_commit_depth_runner_can_recompute_merge_diff',
            'test_ci_preview.PreviewTests.test_split_index_preview_preserves_repository_indexes',
            'test_asset_evidence.AssetEvidenceTest.test_ignored_output_cannot_be_the_only_evidence_in_a_checkout',
            'test_project_skills.ProjectSkillsTest.test_repository_files_and_relative_resource',
            'test_historical_source_links.HistoricalSourceLinksTest.test_only_final_reports_and_real_code_at_the_tested_commit',
        ]
        env = dict(self.clean, **self.locators, GIT_COMMON_DIR=str(self.dot),
                   GIT_OBJECT_DIRECTORY=str(self.dot / 'objects'),
                   GIT_ALTERNATE_OBJECT_DIRECTORIES=str(self.dot / 'objects'),
                   GIT_CONFIG_COUNT='1', GIT_CONFIG_KEY_0='core.bare', GIT_CONFIG_VALUE_0='true',
                   PYTHONPATH=str(Path(__file__).resolve().parent))
        run = subprocess.run([sys.executable, '-B', '-m', 'unittest', *cases],
                             cwd=self.top, env=env, capture_output=True, text=True)
        self.assertEqual(snapshot(self.outer), self.before)
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertIn(f'Ran {len(cases)} tests', run.stderr)
        self.assertNotIn('skipped=', run.stderr)
