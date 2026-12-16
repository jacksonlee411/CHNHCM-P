import json
from pathlib import Path
import subprocess
import tempfile
import unittest

from design_revisions import historical_source_exists
from test_git_isolation import isolate_git


class HistoricalSourceLinksTest(unittest.TestCase):
    def setUp(self):
        isolate_git(self)
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.git('init', '-q')
        self.source = 'internal/original.go'
        self.report_path = 'docs/verification/result.md'
        self.registry = 'docs/governance/registry.json'
        self.write(self.source, 'package original\n')
        self.base = self.commit('tested baseline')
        self.record = {'path': self.report_path, 'status': 'final',
                       'base_commit': self.base, 'working_tree': 'dirty'}

    def git(self, *args):
        return subprocess.check_output(
            ['git', '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.test', *args],
            cwd=self.root, stderr=subprocess.DEVNULL, text=True).strip()

    def write(self, path, data):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(data)

    def commit(self, title):
        self.git('add', '.')
        self.git('commit', '-qm', title)
        return self.git('rev-parse', 'HEAD')

    def register(self, **changes):
        record = {**self.record, **changes}
        self.write(self.registry, json.dumps({'governance': {'verification_records': [record]}}))

    def check(self, target, **changes):
        return historical_source_exists(self.root, {**self.record, **changes}, target)

    def test_only_final_reports_and_real_code_at_the_tested_commit(self):
        (self.root / self.source).unlink()
        self.assertTrue(self.check(self.source, working_tree='clean'))
        self.assertTrue(self.check('internal'))
        self.assertFalse(self.check(self.source, status='draft'))
        self.assertFalse(self.check(self.source, base_commit=None))
        self.assertFalse(self.check(self.source, base_commit='0' * 40))
        self.assertFalse(self.check(self.source, base_commit=self.git('rev-parse', 'HEAD^{tree}')))
        self.assertFalse(self.check('docs/missing.txt'))
        self.assertFalse(self.check('internal/../docs/missing.txt'))

    def test_first_final_snapshot_survives_later_archive_link_updates(self):
        new = 'internal/new.go'
        old_report = '[源码](../../internal/new.go) [计划](../plans/plan.md)\n'
        self.write(self.report_path, old_report)
        self.register(status='draft')
        self.commit('draft report')
        self.register()
        self.write(new, 'package first\n')
        self.commit('freeze final report and code')
        self.write(self.report_path, old_report.replace('../plans/', '../archive/plans/'))
        (self.root / new).unlink()
        self.commit('archive plan and retire source')
        self.assertTrue(self.check(new))
        self.assertFalse(self.check(new, working_tree='clean'))

    def test_source_first_added_with_erratum_cannot_prove_original_run(self):
        later = 'internal/later.go'
        link = '[源码](../../internal/later.go)\n'
        self.write(self.report_path, link)
        self.register()
        self.commit('original final without that source')
        self.write(later, 'package later\n')
        self.write(self.report_path, link + '勘误\n')
        self.commit('later correction and new source')
        (self.root / later).unlink()
        self.commit('retire later file')
        for state in ('dirty', 'clean'):
            with self.subTest(state=state):
                self.assertFalse(self.check(later, working_tree=state))

    def test_new_citation_cannot_use_an_uncited_file_in_the_old_snapshot(self):
        other = 'internal/unrelated.go'
        self.write(other, 'package other\n')
        self.write(self.report_path, '`[示例](../../internal/unrelated.go)`\n')
        self.register()
        self.commit('final report and unrelated code')
        (self.root / other).unlink()
        self.write(self.report_path, '[新增引用](../../internal/unrelated.go)\n')
        self.commit('change citation')
        self.assertFalse(self.check(other))

    def test_backfilled_registration_uses_the_original_report_and_source(self):
        early, late = 'internal/early.go', 'internal/late.go'
        links = '[原件](../../internal/early.go) [缺件](../../internal/late.go)\n'
        self.write(self.report_path, links)
        self.write(early, 'package early\n')
        self.commit('save older report before the registry was populated')
        self.assertTrue(self.check(early))
        self.register()
        (self.root / early).unlink()
        self.write(late, 'package late\n')
        self.write(self.report_path, links + '整理归档链接\n')
        self.commit('backfill registration and correct links')
        (self.root / late).unlink()
        self.assertTrue(self.check(early))
        self.assertFalse(self.check(late))
