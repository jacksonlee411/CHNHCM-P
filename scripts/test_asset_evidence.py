from pathlib import Path
import subprocess
import tempfile
import unittest

from document_governance import inventory_evidence_errors
from test_git_isolation import isolate_git


class AssetEvidenceTest(unittest.TestCase):
    def setUp(self):
        isolate_git(self)
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        subprocess.run(['git', 'init', '-q'], cwd=self.root, check=True)
        self.report = 'docs/verification/report.md'
        (self.root / self.report).parent.mkdir(parents=True)
        (self.root / self.report).write_text('受限原件入口')
        self.private = 'https://github.com/jacksonlee411/CHNHCM/blob/' + 'a' * 40 + '/docs/source.json'
        self.asset = {'id': 'font', 'state': {'registered': True, 'extracted': True,
                                              'implemented': True, 'verified': True},
                      'new_evidence': [self.report]}

    def errors(self, section, item):
        return inventory_evidence_errors(self.root, {section: [item]})

    def test_whole_and_partial_adoptions_check_each_declared_file(self):
        self.assertEqual([], self.errors('assets', self.asset))
        self.asset['new_evidence'] = ['missing.md']
        self.assertTrue(self.errors('assets', self.asset))
        self.asset['state']['verified'] = False
        self.assertTrue(self.errors('assets', self.asset))
        self.asset['new_evidence'] = []
        self.asset['adoptions'] = [{'verified': True, 'complete_asset_verified': False, 'evidence': self.report}]
        self.assertEqual([], self.errors('assets', self.asset))
        self.asset['adoptions'][0]['evidence'] = 'missing.md'
        self.assertTrue(self.errors('assets', self.asset))
        self.asset['adoptions'][0] = {'verified': 'false', 'evidence': self.report}
        self.assertTrue(self.errors('assets', self.asset))

    def test_missing_and_malformed_evidence_cannot_qualify_a_verified_item(self):
        for evidence in ([], self.report, [None], [self.report, 'missing.md']):
            with self.subTest(evidence=evidence):
                self.asset['new_evidence'] = evidence
                self.assertTrue(self.errors('assets', self.asset))
        self.asset['new_evidence'] = []
        self.asset['design_evidence'] = self.report
        self.assertTrue(self.errors('assets', self.asset))

    def test_target_files_distinguish_planned_work_and_implemented_adoptions(self):
        adoption = {'implemented': False, 'target_files': ['apps/future.tsx']}
        self.asset['adoptions'] = [adoption]
        self.assertEqual([], self.errors('assets', self.asset))
        adoption['implemented'] = True
        self.assertTrue(self.errors('assets', self.asset))
        adoption['target_files'] = [self.private]
        self.assertEqual([], self.errors('assets', self.asset))
        self.assertTrue(self.errors('native_verification_assets', self.asset))
        self.asset['target_files'] = [self.report]
        self.assertEqual([], self.errors('native_verification_assets', self.asset))

    def test_supplemental_records_resolve_public_and_pinned_private_pointers(self):
        template = {'document': 'CHNHCM-138', 'source_record': self.private, 'verified': True,
                    'adoption_evidence': self.report}
        self.assertEqual([], self.errors('experience_templates', template))
        for reference in ('missing.json', 'docs/invalid\x00name', self.private.replace('a' * 40, 'main'),
                          self.private.replace('/docs/', '/%2e%2e/'), self.private + '%00', self.private + '?raw=true'):
            with self.subTest(reference=reference):
                template['source_record'] = reference
                self.assertTrue(self.errors('experience_templates', template))
        external = {'id': 'external', 'new_evidence': [self.report, self.private]}
        self.assertEqual([], self.errors('external_verification_sources', external))
        external['new_evidence'].append('missing.json')
        self.assertTrue(self.errors('external_verification_sources', external))

    def test_directory_transient_output_and_external_symlink_are_not_persistent_files(self):
        (self.root / '.local').mkdir()
        (self.root / '.local/result').touch()
        (self.root / 'temporary-output').symlink_to(self.root / '.local', target_is_directory=True)
        with tempfile.TemporaryDirectory() as elsewhere:
            original = Path(elsewhere) / 'result.txt'
            original.touch()
            (self.root / 'link').symlink_to(original)
            for reference in ('.local/result', 'temporary-output/result', 'docs/verification', '../result.txt', 'link'):
                with self.subTest(reference=reference):
                    self.asset['new_evidence'] = [reference]
                    self.assertTrue(self.errors('assets', self.asset))

    def test_ignored_output_cannot_be_the_only_evidence_in_a_checkout(self):
        for name in ('original.log', 'local.log', 'retained.log'):
            (self.root / name).write_text('fixture')
        subprocess.run(['git', 'add', 'original.log'], cwd=self.root, check=True)
        (self.root / '.gitignore').write_text('*.log\n!retained.log\n')
        for name in ('original.log', 'retained.log'):
            self.asset['new_evidence'] = [name]
            self.assertEqual([], self.errors('assets', self.asset))
        self.asset['new_evidence'] = ['local.log']
        self.assertTrue(self.errors('assets', self.asset))
