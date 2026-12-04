import unittest

from pr_title import validate_title


class PullRequestTitleTest(unittest.TestCase):
    registry = {'fixed_branches': [{'branch': 'wt-dev-' + seat} for seat in 'abcdef'],
                'main': {'branch': 'main'}}

    def test_fixed_and_topic_branches(self):
        for seat in 'abcdef':
            validate_title('修复目录(' + seat + ')', 'wt-dev-' + seat, self.registry)
        for branch, seat in [('trial/wt-dev-f-catalog', 'f'), ('delivery/payroll-period-c', 'c'),
                             ('fix/014-document-asset-governance', 'a'), ('main', 'main')]:
            with self.subTest(branch=branch):
                validate_title('修复查询(含零行)(' + seat + ')', branch, self.registry)

    def test_format_and_source_must_both_match(self):
        for branch, title in [('wt-dev-f', '修复'), ('wt-dev-f', '修复（f）'), ('wt-dev-f', '修复(F)'),
                              ('wt-dev-f', '修复(f) 后续'), ('wt-dev-f', '(f)'), ('fix/task', '修复(g)'),
                              ('wt-dev-f', '修复(e)'), ('trial/wt-dev-f-catalog', '修复(a)'),
                              ('delivery/payroll-period-c', '修复(f)'), ('main', '同步(f)'),
                              ('fix/task', '修复(e)(f)')]:
            with self.subTest(branch=branch, title=title), self.assertRaises(ValueError):
                validate_title(title, branch, self.registry)
