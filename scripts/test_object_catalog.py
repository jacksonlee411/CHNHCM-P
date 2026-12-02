import json
from pathlib import Path
import unittest

from object_catalog import REGISTER, catalog_errors


class ObjectCatalogTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(__file__).resolve().parents[1]
        self.register = json.loads((self.root / REGISTER).read_text())
        self.contexts = json.loads((self.root / 'docs/architecture/contexts.json').read_text())['contexts']
        self.docs = json.loads((self.root / 'docs/governance/registry.json').read_text())

    def errors(self, prior=()):
        return '\n'.join(catalog_errors(self.root, self.register, self.contexts, self.docs, prior))

    def test_unassigned_new_slice(self):
        self.contexts[0]['slices'].append(dict(module='M01', state='verified_slice', capability='新业务'))
        self.assertIn('M01/新业务: 已交付切片缺少业务对象归属', self.errors())

    def test_independent_row_and_release_history(self):
        rows = self.register['objects']
        rows[:] = [r for r in rows if r['key'] not in ('address', 'payTrial')]
        self.assertIn('缺少 406 原类型键', self.errors())
        self.assertIn('payTrial: 须保留', self.errors(['payTrial']))

    def test_duplicate_key_reference_and_contract(self):
        row = dict(self.register['objects'][0], parent='absent', contract='absent.md', evidence='absent.md')
        self.register['objects'].append(row)
        errors = self.errors()
        for issue in ['类型键重复', '父对象错误', '合同未登记', '缺少办理入口或已登记的验证证据']:
            self.assertIn(issue, errors)

    def test_plan_review_cannot_prove_shipment(self):
        self.register['objects'][0]['evidence'] = 'docs/verification/409-business-object-catalog-review.md'
        self.assertIn('缺少办理入口或已登记的验证证据', self.errors())

    def test_design_and_retirement(self):
        row = dict(self.register['objects'][0], key='newType', state='design', slices=[], evidence='')
        self.register['objects'].append(row)
        self.assertEqual('', self.errors())
        row.update(state='retired', replacement='person', retirement='已由人员档案承接')
        self.assertEqual('', self.errors())
        row['replacement'] = 'absent'
        self.assertIn('替代类型无效', self.errors())
