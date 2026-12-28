import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from ci_policy import POLICY, selection_for
from ci_preview import API_CLIENT, preview, response_texts
from ci_ready import ReadyRun, candidate, check_generated, check_ready, execute_ready
from ci_shards import FULL_BROWSER
from test_git_isolation import isolate_git


API = """paths:
  /api/v1/jobs:
    get:
      operationId: listJob
      responses:
        '200':
          description: Successful response
          content: {$ref: '#/components/schemas/JobList'}
    post:
      operationId: createJob
      responses:
        '200':
          description: Successful write
"""
CLIENT = """export interface operations {
    listJob: {
        parameters: {};
        responses: {
            /** @description Successful response */
            200: {
            };
        };
    };
}
"""
INDEX = """-- +goose Up
CREATE INDEX job_read_active_date ON staffing.job_read (active, start_date);
-- +goose Down
DROP INDEX staffing.job_read_active_date;
"""


class PreviewTests(unittest.TestCase):
    def setUp(self):
        isolate_git(self)
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.git('init', '-q')
        for name, value in [('user.name', 'test'), ('user.email', 'test@example.invalid')]:
            self.git('config', name, value)
        self.write(POLICY, json.dumps(dict(domains={
            d: dict(frontend=[], browser_files=[d+'.spec.ts'], backend_prefixes=[], backend_consumers=[d])
            for d in ('staffing', 'country')}, shared_browser_files=[], business_tools={},
            integration_prefixes={'staffing': ['Staffing'], 'country': ['Country']})))
        self.write('.gitignore', '.local/\n')
        self.write('api/openapi.yaml', API)
        self.write(API_CLIENT, CLIENT)
        self.sql = 'db/migrations/00002_index.sql'
        self.write('db/migrations/00001_base.sql', '-- baseline')
        self.write('tests/e2e/staffing.spec.ts', '')
        self.write('tests/e2e/country.spec.ts', '')
        self.git('add', '.')
        self.git('commit', '-qm', 'baseline')
        self.base = self.git('rev-parse', 'HEAD')

    def git(self, *args):
        return subprocess.check_output(['git', *args], text=True, cwd=self.root).strip()

    def write(self, path, value):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(value)

    def report(self, head=None):
        return preview(self.base, head, self.root)

    def test_shadow_reads_only_admitted_response_and_preserves_other_full_triggers(self):
        changed = API.replace('Successful response', 'Current jobs')
        self.write('api/openapi.yaml', changed)
        self.assertEqual(self.report()['shadow']['scope'], 'full')
        self.write(API_CLIENT, CLIENT.replace('Successful response', 'Current jobs'))
        p = self.report()
        self.assertEqual(p['current']['scope'], 'full')
        self.assertEqual((p['shadow']['integration_shards'], p['shadow']['browser_files']), (5, ['staffing.spec.ts']))
        for other in [changed.replace('JobList', 'AccessPolicy'), changed.replace('createJob', 'replaceJob'),
                      changed.replace('Successful write', 'Updated'), API.replace('Successful response', '*alias'),
                      changed + 'security: []\n']:
            self.assertNotEqual(response_texts(other)[0], response_texts(API)[0])
        self.write(API_CLIENT, CLIENT.replace('Successful response', 'Other change'))
        self.assertEqual(self.report()['shadow']['scope'], 'full')

    def test_current_all_roots_selected_matches_worktree_and_commit(self):
        self.write('internal/bootstrap/payroll_input_units_integration_test.go', 'package bootstrap')
        current = self.report()['current']
        self.assertEqual((current['scope'], current['integration_filter'], current['integration_shards'],
                          current['browser_shards']), ('selected', '^Test', 27, 0))
        self.git('add', '.')
        self.git('commit', '-qm', 'integration helper')
        self.assertEqual(self.report('HEAD')['current'], current)

    def test_migration_requires_matching_down_and_only_limits_browser_layer(self):
        self.write(self.sql, INDEX)
        plan = self.report()['shadow']
        self.assertEqual((plan['scope'], plan['integration_filter'], plan['integration_shards'],
                          plan['browser_files']), ('selected', '^Test', 9, ['staffing.spec.ts']))
        for bad in [INDEX.replace('staffing.job_read (', 'access.grants ('),
                    INDEX.replace('CREATE INDEX', 'CREATE UNIQUE INDEX'), INDEX + 'DELETE FROM staffing.job;',
                    INDEX.replace('active, start_date', 'lower(name)'), INDEX.replace('DROP INDEX staffing.', 'DROP INDEX access.')]:
            self.write(self.sql, bad)
            self.assertEqual(self.report()['shadow']['scope'], 'full')
        self.write('db/migrations/00001_base.sql', INDEX)
        (self.root / self.sql).unlink()
        self.assertEqual(self.report()['shadow']['scope'], 'full')

    def test_working_copy_and_committed_replay_use_their_own_inventory(self):
        self.write(self.sql, INDEX)
        self.git('add', self.sql)
        self.git('commit', '-qm', 'index')
        self.write('tests/e2e/unmapped.spec.ts', '')
        self.assertEqual(self.report()['shadow']['scope'], 'full')
        replay = self.report('HEAD')
        self.assertFalse(replay['working_tree'])
        self.assertEqual(replay['changed_files'], 1)
        self.assertEqual(replay['shadow']['browser_files'], ['staffing.spec.ts'])
        self.write('notes.md', '')
        self.git('add', 'notes.md')
        (self.root / 'link').symlink_to('notes.md')
        self.assertEqual(self.report()['current']['reason'], 'empty diff or file mode requires full coverage')

    def test_plan_archive_checks_the_original_and_destination_git_modes(self):
        source = 'docs/plans/328-payroll-batch4.md'
        archive = 'docs/archive/plans/328-payroll-batch4.md'
        self.write(source, 'Plan')
        self.git('add', source)
        self.git('commit', '-qm', 'plan')
        self.base = self.git('rev-parse', 'HEAD')
        original, moved = self.root / source, self.root / archive
        moved.parent.mkdir(parents=True)
        original.rename(moved)
        self.assertEqual(self.report()['current']['scope'], 'docs')
        moved.chmod(0o755)
        self.assertEqual(self.report()['current']['scope'], 'full')
        moved.chmod(0o644)
        self.git('add', '-A')
        self.git('commit', '-qm', 'archive')
        head = self.git('rev-parse', 'HEAD')
        self.assertEqual(selection_for(self.base, head, self.root)['scope'], 'docs')
        self.base = head
        moved.write_text('Updated plan')
        self.assertEqual(self.report()['current']['scope'], 'docs')
        moved.unlink()
        moved.symlink_to('../../../api/openapi.yaml')
        self.assertEqual(self.report()['current']['scope'], 'full')
        moved.unlink()
        self.git('update-index', '--add', '--cacheinfo', f'160000,{head},{archive}')
        self.assertEqual(selection_for(head, self.git('write-tree'), self.root)['scope'], 'full')
        for path in (original, moved):
            with self.subTest(path=path.name, directory=path.parent):
                path.write_text('Plan')
                path.chmod(0o755)
                self.git('add', '-A')
                self.git('commit', '-qm', 'executable plan')
                self.base = self.git('rev-parse', 'HEAD')
                path.chmod(0o644)
                self.assertEqual(self.report()['current']['scope'], 'full')
                path.unlink()
                self.assertEqual(self.report()['current']['scope'], 'full')
                if path == original:
                    moved.write_text('Plan')
                    self.assertEqual(self.report()['current']['scope'], 'full')
                    moved.unlink()

    def test_skill_entry_modes_in_worktree_and_committed_diffs(self):
        name = '.agents/skills/chnhcm-p-example/SKILL.md'
        self.write(name, '---\nname: chnhcm-p-example\ndescription: Example\n---\n')
        entry = self.root / name
        for mode, scope in ((0o644, 'docs'), (0o755, 'full')):
            with self.subTest(mode=mode):
                entry.chmod(mode)
                self.assertEqual(self.report()['current']['scope'], scope)
                self.git('add', name)
                self.git('commit', '-qm', 'skill entry')
                self.assertEqual(self.report('HEAD')['current']['scope'], scope)
        original_base = self.base
        self.base = self.git('rev-parse', 'HEAD')
        entry.unlink()
        self.assertEqual(self.report()['current']['scope'], 'full')
        self.base = original_base
        entry.symlink_to('../../../api/openapi.yaml')
        self.assertEqual(self.report()['current']['scope'], 'full')
        self.git('add', name)
        self.git('commit', '-qm', 'link')
        self.assertEqual(self.report('HEAD')['current']['scope'], 'full')

    def test_ignored_build_output_and_export_attributes_do_not_change_selection(self):
        self.write('.gitignore', '.local/\ndist/\n')
        self.write('.gitattributes', 'tests/e2e/country.spec.ts export-ignore\n')
        self.git('add', '-A')
        self.git('commit', '-qm', 'checkout inputs')
        self.base = self.git('rev-parse', 'HEAD')
        self.write('apps/web/dist/report.mjs', '/* verification/data/验收.1/report.json */')
        self.write('docs/verification/data/验收.1/report.json', '{}')
        working = self.report()['current']
        self.git('add', '-A')
        self.git('commit', '-qm', 'evidence')
        head = self.git('rev-parse', 'HEAD')
        formal = selection_for(self.base, head, self.root)
        self.assertEqual(working['scope'], 'docs')
        self.assertEqual(working, formal)
        self.assertEqual(self.report('HEAD')['current'], formal)

        self.write('tests/fixtures/consumer.cjs', "require('../../docs/verification/data/验收.1/report.json')")
        self.git('add', '-A')
        self.git('commit', '-qm', 'fixture consumer')
        self.base = self.git('rev-parse', 'HEAD')
        self.write('docs/verification/data/验收.1/report.json', '{"updated":true}')
        self.assertEqual(self.report()['current']['scope'], 'full')
        self.git('add', '-A')
        self.git('commit', '-qm', 'consumed input')
        self.assertEqual(self.report('HEAD')['current']['scope'], 'full')

    def test_executable_evidence_and_removal_use_both_git_modes(self):
        path = 'docs/verification/data/fixture/report.txt'
        self.write(path, 'ordinary evidence')
        (self.root / path).chmod(0o755)
        self.assertEqual(self.report()['current']['scope'], 'full')
        self.git('add', '-A')
        self.git('commit', '-qm', 'executable evidence')
        head = self.git('rev-parse', 'HEAD')
        self.assertEqual(selection_for(self.base, head, self.root)['scope'], 'full')
        self.base = head
        (self.root / path).unlink()
        self.assertEqual(self.report()['current']['scope'], 'full')

    def test_mapped_test_link_and_unrelated_skill_match_formal_scope(self):
        spec = self.root / 'tests/e2e/country.spec.ts'
        spec.unlink()
        spec.symlink_to('staffing.spec.ts')
        for scope in ('full', 'docs'):
            if scope == 'docs':
                self.write('.agents/skills/chnhcm-p-example/SKILL.md', 'Example')
            local = self.report()['current']
            self.git('add', '-A')
            self.git('commit', '-qm', scope)
            head = self.git('rev-parse', 'HEAD')
            formal = selection_for(self.base, head, self.root)
            self.assertEqual(formal['scope'], scope)
            self.assertEqual(local, formal)
            self.assertEqual(self.report('HEAD')['current'], formal)
            self.base = head

    def test_skill_scope_matches_candidate_tree_when_git_ignores_worktree_modes(self):
        name = '.agents/skills/chnhcm-p-example/SKILL.md'
        self.git('config', 'core.fileMode', 'false')
        for mode, indexed, scope in ((0o644, '+x', 'full'), (0o755, '-x', 'docs')):
            with self.subTest(mode=oct(mode), indexed=indexed):
                self.write(name, 'staged')
                (self.root / name).chmod(mode)
                self.git('add', '--chmod=' + indexed, name)
                staged = self.git('ls-files', '--stage', name)
                self.write(name, 'working ' + indexed)
                local = self.report()['current']
                with patch('ci_ready.check_ready') as check:
                    folder = execute_ready(self.base, self.root)
                ready = json.loads((folder / 'result.json').read_text())
                self.assertEqual(staged, self.git('ls-files', '--stage', name))
                self.assertEqual((self.root / name).stat().st_mode & 0o777, mode)
                tree = ready['candidate']['tree']
                for oid in (tree, self.git('hash-object', name)):
                    lookup = subprocess.run(['git', 'cat-file', '-e', oid], cwd=self.root, stderr=subprocess.DEVNULL)
                    self.assertNotEqual(lookup.returncode, 0)
                self.git('add', '-A')
                self.git('commit', '-qm', 'candidate ' + indexed)
                self.assertEqual(tree, self.git('rev-parse', 'HEAD^{tree}'))
                replay = self.report('HEAD')['current']
                formal = selection_for(self.base, self.git('rev-parse', 'HEAD'), self.root)
                self.assertEqual(formal['scope'], scope)
                self.assertEqual(replay, formal)
                self.assertEqual(local, formal)
                self.assertEqual(ready['scope'], scope)
                self.assertEqual(check.call_args.args[0], formal)

    def test_copy_detects_new_and_different_generated_files_without_mutating_candidate(self):
        self.write('Makefile', 'generate:\n\tcp input output\n\tcp input new-output\n')
        self.write('input', 'expected')
        self.write('output', 'developer edit')
        before = self.git('status', '--porcelain')
        with self.assertRaisesRegex(SystemExit, '(?s)new-output.*output'):
            check_generated(self.root)
        self.assertEqual((self.root / 'output').read_text(), 'developer edit')
        self.assertEqual(before, self.git('status', '--porcelain'))

    def test_full_ready_rejects_stale_browser_membership_before_upgrades(self):
        for preflight in (False, True):
            with self.subTest(preflight=preflight), patch('ci_ready.check_generated'), \
                    patch('ci_ready.plan_parts', side_effect=ValueError('membership')) as parts, \
                    patch('ci_ready.run_check') as run:
                with self.assertRaisesRegex(ValueError, 'membership'):
                    check_ready(dict(scope='full', browser_files=[]), ReadyRun(self.root),
                                self.root, preflight_only=preflight)
                parts.assert_called_once_with([], FULL_BROWSER, split=True)
                run.assert_not_called()

    def test_full_inventory_summary_preserves_preflight_result_and_first_failure(self):
        self.write('internal/bootstrap/added.go', 'package bootstrap\n')
        inventory = {('chromium', 'file', 'id'): 'file'}
        self.assertEqual(self.report()['current']['scope'], 'full')

        def pass_browser(command, **kwargs):
            if 'smoke' in command:
                folder = Path(command[command.index('--output') + 1]).parent
                (folder / 'browser.jsonl').write_text('{"id":"id","project":"chromium","status":"passed"}\n')

        for preflight in (False, True):
            with self.subTest(preflight=preflight), patch('ci_ready.check_generated'), \
                    patch('ci_ready.plan_parts', return_value=(inventory, [1, 2], {})), \
                    patch('ci_ready.discover', return_value=inventory), \
                    patch('ci_ready.run_check', side_effect=pass_browser) as run:
                folder = execute_ready(self.base, self.root, preflight_only=preflight)
                report = json.loads((folder / 'result.json').read_text())
                self.assertEqual(report['status'], 'passed')
                (step,) = [s for s in report['steps'] if s['name'] == 'browser_inventory']
                self.assertEqual(step['inventory'], dict(unique_tests=1, phases=2))
                run.side_effect = RuntimeError('upgrade failed')
                with self.assertRaisesRegex(RuntimeError, 'upgrade failed'):
                    execute_ready(self.base, self.root, preflight_only=preflight)
                reports = [json.loads(p.read_text()) for p in folder.parent.glob('*/result.json')]
                (failed,) = [r for r in reports if r['command'] == report['command'] and r['status'] == 'failed']
                self.assertEqual(failed['first_failure'], 'db_upgrades')

    def test_ready_only_runs_regressions_present_in_a_selected_browser_plan(self):
        record = ReadyRun(self.root)
        with patch('ci_ready.check_generated') as generate, patch('ci_ready.check_inventory', return_value={}), \
                patch('ci_ready.discover', return_value={('chromium', 'file', 'id'): 'file'}) as inventory, \
                patch('ci_ready.run_check') as run:
            (record.folder / 'browser.jsonl').write_text('{"id":"id","project":"chromium","status":"passed"}\n')
            for files in [['country.spec.ts'], ['staffing314.spec.ts']]:
                check_ready(dict(scope='selected', browser_shards=1, browser_files=files), record, self.root)
            self.assertEqual(generate.call_count, 2)
            inventory.assert_called_once()
            run.assert_called_once()
            args = run.call_args.args[0]
            self.assertIn('scripts/local-bu.py', args)
            self.assertIn('899px', args[-1])
            self.assertNotIn('139', args[-1])

    def test_ready_identifies_working_inputs_without_staging_and_matches_commit_tree(self):
        clean = candidate(self.base, self.root)
        self.write('api/openapi.yaml', 'staged')
        self.git('add', 'api/openapi.yaml')
        self.write('api/openapi.yaml', 'working')
        self.write('new file', 'content')
        (self.root / API_CLIENT).unlink()
        before = self.git('diff', '--cached')
        dirty = candidate(self.base, self.root)
        self.assertTrue(dirty['dirty'])
        self.assertNotEqual(clean['tree'], dirty['tree'])
        self.assertEqual(self.git('diff', '--cached'), before)
        self.git('add', '-A')
        self.git('commit', '-qm', 'candidate')
        self.assertEqual(dirty['tree'], self.git('rev-parse', 'HEAD^{tree}'))

    def test_split_index_preview_preserves_repository_indexes(self):
        self.git('config', 'core.splitIndex', 'true')
        self.git('config', 'splitIndex.maxPercentChange', '0')
        self.git('update-index', '--split-index')
        git_dir = self.root / '.git'
        before = {p.name: p.read_bytes() for p in git_dir.glob('*index*') if p.is_file()}
        hook = git_dir / 'hooks/post-index-change'
        hook.parent.mkdir(exist_ok=True)
        hook.write_text('#!/bin/sh\ntouch .git/index-notification\n')
        hook.chmod(0o755)
        self.write('docs/new.md', 'working input')
        self.assertEqual(self.report()['current']['scope'], 'docs')
        tree = candidate(self.base, self.root)['tree']
        self.assertEqual(before, {p.name: p.read_bytes() for p in git_dir.glob('*index*') if p.is_file()})
        self.assertFalse((git_dir / 'index-notification').exists())
        self.git('add', '-A')
        self.assertTrue((git_dir / 'index-notification').is_file())
        self.assertEqual(tree, self.git('write-tree'))

    def test_preview_with_no_existing_index_leaves_it_absent(self):
        index = self.root / '.git/index'
        index.unlink()
        self.write('docs/new.md', 'included')
        tree = candidate(self.base, self.root)['tree']
        self.assertEqual(self.report()['current']['scope'], 'docs')
        self.assertFalse(index.exists())
        self.git('add', '-A')
        self.assertEqual(tree, self.git('write-tree'))

    def test_generation_uses_git_modes_and_directory_replacements(self):
        self.write('previous-dir/child', 'old')
        self.write('previous-file', 'old')
        self.git('add', '-A')
        self.git('commit', '-qm', 'original shape')
        (self.root / 'previous-dir/child').unlink()
        (self.root / 'previous-dir').rmdir()
        (self.root / 'previous-file').unlink()
        self.write('previous-file/child', 'new')
        self.write('previous-dir', 'new')
        self.git('config', 'core.fileMode', 'false')
        self.git('add', '--chmod=+x', 'previous-dir')
        self.write('Makefile', 'generate:\n\ttest -x previous-dir && test -f previous-file/child\n')
        check_generated(self.root)
        self.assertFalse((self.root / 'previous-dir').stat().st_mode & 0o100)

    def test_no_candidate_and_changed_during_execution(self):
        folder = execute_ready(self.base, self.root)
        result = json.loads((folder / 'result.json').read_text())
        self.assertEqual((result['status'], result['scope'], result['steps']), ('no_candidate', 'none', []))
        self.write('docs/guides/notes.md', 'first')
        with patch('ci_ready.check_ready', side_effect=lambda *args, **kwargs: self.write('docs/guides/notes.md', 'second')):
            with self.assertRaisesRegex(ValueError, '候选已变化'):
                execute_ready(self.base, self.root)
        reports = [json.loads(p.read_text()) for p in folder.parent.glob('*/result.json')]
        self.assertEqual(sorted(r['status'] for r in reports), ['failed', 'no_candidate'])

    def test_generated_detects_deleted_outputs_and_accepts_identical_rewrites(self):
        self.write('original', 'keep')
        self.write('Makefile', 'generate:\n\tcp original output\n')
        self.write('output', 'keep')
        check_generated(self.root)
        self.write('Makefile', 'generate:\n\trm output\n')
        with self.assertRaisesRegex(SystemExit, 'output'):
            check_generated(self.root)
        self.assertEqual((self.root / 'output').read_text(), 'keep')

    def test_symlink_generation_input_and_hidden_index_entry_are_rejected(self):
        self.write('Makefile', 'generate:\n\t@true\n')
        (self.root / 'link').symlink_to('Makefile')
        with self.assertRaisesRegex(ValueError, 'generation input'):
            check_generated(self.root)
        self.git('update-index', '--assume-unchanged', 'api/openapi.yaml')
        self.write('api/openapi.yaml', 'hidden')
        with self.assertRaisesRegex(ValueError, '索引隐藏'):
            candidate(self.base, self.root)

    def test_interruption_and_parallel_directories_preserve_attempts(self):
        from concurrent.futures import ThreadPoolExecutor
        with ThreadPoolExecutor(max_workers=2) as pool:
            attempts = list(pool.map(ReadyRun, [self.root, self.root]))
        self.assertNotEqual(attempts[0].folder, attempts[1].folder)
        self.write('docs/guides/notes.md', 'candidate')
        with patch('ci_ready.run_check', side_effect=KeyboardInterrupt), self.assertRaises(KeyboardInterrupt):
            execute_ready(self.base, self.root)
        reports = [json.loads(p.read_text()) for p in attempts[0].folder.parent.glob('*/result.json')]
        interrupted, = [r for r in reports if r['status'] == 'interrupted']
        self.assertEqual(interrupted['steps'][0]['status'], 'interrupted')
        self.assertEqual(interrupted['first_failure'], 'docs')

    def test_failed_attempt_is_retained_when_identical_candidate_passes(self):
        self.write('Makefile', '.PHONY: docs\ndocs:\n\t@test -f .local/ready\n')
        self.git('add', 'Makefile')
        self.git('commit', '-qm', 'test document checker')
        base = self.git('rev-parse', 'HEAD')
        self.write('docs/guides/example.md', 'candidate')
        with self.assertRaises(subprocess.CalledProcessError):
            execute_ready(base, self.root)
        first_path, = (self.root / '.local/ci-ready').glob('*/result.json')
        first_bytes = first_path.read_bytes()
        self.write('.local/ready', '')
        second = execute_ready(base, self.root)
        first = json.loads(first_bytes)
        self.assertEqual(first_path.read_bytes(), first_bytes)
        self.assertEqual(first['first_failure'], 'docs')
        retry = json.loads((second / 'result.json').read_text())
        self.assertEqual(first['candidate'], retry['candidate'])
        self.assertEqual((first['status'], retry['status']), ('failed', 'passed'))

    def test_generation_compares_content_even_if_length_and_timestamp_match(self):
        self.write('output', 'old')
        self.write('Makefile', 'generate:\n\tcp -p output stamp\n\tprintf new >output\n\ttouch -r stamp output\n\trm stamp\n')
        with self.assertRaisesRegex(SystemExit, 'output'):
            check_generated(self.root)
        self.assertEqual((self.root / 'output').read_text(), 'old')
