import json
from pathlib import Path
import signal
import subprocess
import tempfile
import unittest
from collections import Counter
from unittest.mock import patch

import ci_browser as browser
import ci_browser_groups as grouping
import ci_shards as shards


class BrowserInventoryTests(unittest.TestCase):
    def test_large_entry_uses_discovered_declarations_for_full_and_selected_runs(self):
        entry = 'first-hire.spec.ts'
        specs = [dict(file=entry, line=line, id=str(i), title=f'case {i}', tests=[dict(projectName='chromium')])
                 for i, line in enumerate([15, 15, 31, 97, 123, 123])]
        details = {}
        selected = browser.inventory(dict(suites=[dict(file=entry, specs=specs)]), locations=details)
        self.assertEqual(browser.selected_browser_count([entry]), 3)
        groups = browser.partition(selected, details, [], 3)
        self.assertEqual(set.union(*groups), set(selected))
        for group in groups:
            ids = {key[2] for key in group}
            self.assertEqual('0' in ids, '1' in ids)
            self.assertEqual('4' in ids, '5' in ids)
        with self.assertRaisesRegex(ValueError, 'shared declarations'):
            grouping.units_for(entry, {('chromium', 'shared.ts', 'id'): (11, 'wrong')})

    def test_same_basename_in_distinct_directories_keeps_its_own_entry(self):
        report = {'config': {'rootDir': '/code/tests/e2e'}, 'suites': []}
        for dirname in ['staffing', 'organization']:
            spec = dict(file='journey.ts', id=dirname, tests=[{'projectName': 'chromium'}])
            report['suites'].append(dict(file=f'/code/tests/e2e/{dirname}/edit.spec.ts', specs=[spec]))
        self.assertEqual(set(browser.inventory(report).values()),
                         {'staffing/edit.spec.ts', 'organization/edit.spec.ts'})

    def test_shared_definitions_belong_to_the_selected_entry_suite(self):
        suites = []
        for name in ['grade.spec.ts', 'job.spec.ts']:
            spec = dict(file='shared.ts', id=name, tests=[dict(projectName='chromium')])
            suites.append(dict(file=name, suites=[dict(file='shared.ts', specs=[spec])]))
        tests = browser.inventory(dict(suites=suites))
        self.assertEqual(tests[('chromium', 'shared.ts', 'job.spec.ts')], 'job.spec.ts')
        self.assertEqual(tests[('chromium', 'shared.ts', 'grade.spec.ts')], 'grade.spec.ts')

    def test_first_payroll_entry_requires_an_empty_instance(self):
        entry = '000-payroll-empty223.spec.ts'
        title = '223 首次进入工资工作台、取消建期及恢复无效查询'

        def suite(file, name, project='chromium', identity='id'):
            return dict(file=file, specs=[dict(file=file, title=name, id=identity,
                                               tests=[dict(projectName=project)])])

        def read(*suites):
            return browser.inventory(dict(suites=suites))

        enterprise = suite('enterprise304.spec.ts', 'setup', 'enterprise-maintenance')
        first = suite(entry, title)
        writer = suite('payroll-input043.spec.ts', 'publish calendar')
        self.assertEqual(list(read(enterprise, first, writer).values()),
                         ['enterprise304.spec.ts', entry, 'payroll-input043.spec.ts'])
        self.assertEqual(len(read(first)), 1)
        self.assertEqual(len(read(enterprise, writer)), 2)
        for cases in [(writer, first), (first, suite(entry, title, identity='other')),
                      (suite(entry, title, 'enterprise-maintenance'),),
                      (suite(entry, 'unrelated'),), (suite('payroll223.spec.ts', title),),
                      (first, suite('payroll223.spec.ts', title))]:
            with self.subTest(cases=cases), self.assertRaisesRegex(ValueError, 'empty payroll'):
                read(enterprise, *cases)

    def test_whole_inventory_must_include_the_empty_payroll_case(self):
        existing = {('chromium', 'payroll223.spec.ts', 'id'): 'payroll223.spec.ts'}
        with patch.object(browser, 'discover', return_value=existing):
            with self.assertRaisesRegex(ValueError, 'empty payroll'):
                browser.check_inventory([], 1)

    def test_preflight_requires_each_business_case_exactly_once(self):
        cases = [dict(file='a.spec.ts', id=str(i), title=title, tests=[dict(projectName='chromium')])
                 for i, title in enumerate(browser.PREFLIGHT_TITLES)]
        dependency = dict(cases[0], tests=[dict(projectName='enterprise-maintenance')])
        self.assertEqual(len(browser.inventory({'specs': cases + [dependency]}, expected_titles=browser.PREFLIGHT_TITLES)), len(cases) + 1)
        for bad in [cases[1:], cases + [dict(cases[0], id='duplicate-title')], cases + [dict(cases[0], id='extra', title='other')]]:
            with self.assertRaisesRegex(ValueError, 'missing or ambiguous'):
                browser.inventory({'specs': bad}, expected_titles=browser.PREFLIGHT_TITLES)

    def test_dependency_repeats_are_explicit_and_other_duplicates_fail(self):
        dependency = ('enterprise-maintenance', 'enterprise.spec.ts', 'setup')
        a, b = ('chromium', 'a.spec.ts', 'a'), ('chromium', 'b.spec.ts', 'b')
        whole = {key: key[1] for key in [dependency, a, b]}
        result = browser.verify_partition(whole, [{dependency: '', a: ''}, {dependency: '', b: ''}], ['enterprise-maintenance'])
        self.assertEqual((result['unique_tests'], result['executions']), (3, 4))
        for shards in [[{a: ''}, {}], [{a: ''}, {a: '', b: '', dependency: ''}], [{a: '', b: ''}],
                       [{**whole, ('unknown', 'x', 'x'): ''}]]:
            with self.subTest(shards=shards), self.assertRaises(ValueError):
                browser.verify_partition(whole, shards, ['enterprise-maintenance'])

    def test_discovery_errors_empty_and_duplicate_are_not_success(self):
        spec = {'file': 'a.spec.ts', 'id': 'id', 'tests': [{'projectName': 'chromium'}]}
        self.assertEqual(len(browser.inventory({'suites': [{'specs': [spec]}]})), 1)
        for report in [{}, {'errors': ['compile failed']}, {'suites': [{'specs': [spec, spec]}]}]:
            with self.subTest(report=report), self.assertRaises(ValueError):
                browser.inventory(report)

    def test_weighted_selection_keeps_the_entry_and_the_enterprise_dependency_together(self):
        dependency = ('enterprise-maintenance', 'enterprise304.spec.ts', 'setup')
        cases = {dependency: 'enterprise304.spec.ts', ('chromium', 'shared.ts', 'slow'): 'staffing310.spec.ts',
                 ('chromium', 'shared.ts', 'other'): 'staffing308.spec.ts',
                 ('chromium', 'small.ts', 'new'): 'new.spec.ts'}
        weights = {('staffing310.spec.ts', ''): 600, ('staffing308.spec.ts', 'shared.ts'): 550,
                   ('new.spec.ts', ''): 40}
        groups = shards.browser_groups(weights, 2)
        self.assertEqual([[owner for owner, _ in group] for group in groups],
                         [['staffing310.spec.ts'], ['staffing308.spec.ts', 'new.spec.ts']])
        self.assertEqual(groups, shards.browser_groups(dict(reversed(weights.items())), 2))
        deps = ['enterprise-maintenance']
        self.assertEqual(browser.partition({dependency: 'enterprise304.spec.ts'}, {}, deps, 1), [{dependency}])
        self.assertEqual(browser.arguments(['entry.with.dot.spec.ts']), [r'(?:^|/)entry\.with\.dot\.spec\.ts$'])
        details = {k: (1, k[2]) for k in cases}
        self.assertTrue(all(dependency in g for g in browser.partition(cases, details, deps, 2)))
        with self.assertRaises(ValueError):
            browser.partition(cases, details, deps, 4)

    def test_exclusive_groups_leave_capacity_in_either_order(self):
        a, b = shards.ISOLATED
        for left, right in ((a, b), (b, a)):
            with patch.object(shards, 'browser_seconds', return_value=400):
                weights = {(left, '1'): 310, (left, '2'): 280, (right, '3'): 200}
                groups = shards.browser_groups(weights, 2)
                self.assertEqual([{owner for owner, _ in group} for group in groups], [{left}, {right}])
                with self.assertRaisesRegex(ValueError, 'independent'):
                    shards.browser_groups(weights, 1)
            weights = {(left, str(i)): 100 for i in range(5)} | {(right, str(i)): 82 for i in range(5)}
            for group in shards.browser_groups(weights, 5):
                self.assertEqual(len({owner for owner, _ in group}), 1)
        self.assertEqual(shards.selected_browser_count([a, b]), 5)

    def test_shared_pair_requires_both_displays_and_correct_source(self):
        entry = 'payroll-input043.spec.ts'
        a = ('chromium', 'payroll043-cases.ts', 'one')
        b = (*a[:2], 'two')
        details = {a: (30, '条件（桌面）'), b: (30, '条件（原生 200%）')}
        self.assertEqual(grouping.units_for(entry, details), {a: '条件', b: '条件'})
        for wrong in ({a: details[a]}, {b: details[b], a: details[a]},
                      {a: details[a], b: details[a]}, {('chromium', 'other.ts', 'one'): details[a]}):
            with self.assertRaises(ValueError):
                grouping.units_for(entry, wrong)

    def test_net_pay_pairs_interleaved_flows_by_scenario_not_line(self):
        entry = 'payroll045.spec.ts'
        a, b, c, d = [('chromium', entry, key) for key in 'abcd']
        cases = {a: (20, '首笔 1440×900'), b: (20, '重送 1440×900'),
                 c: (20, '首笔 原生 200%'), d: (20, '重送 原生 200%')}
        self.assertEqual(grouping.units_for(entry, cases),
                         {a: '首笔', b: '重送', c: '首笔', d: '重送'})
        groups = grouping.partition(dict.fromkeys(cases, entry), cases, set(), 2)
        self.assertCountEqual(groups, [{a, c}, {b, d}])
        for wrong in ({a: cases[a]}, {c: cases[c], a: cases[a]},
                      {a: cases[a], ('chromium', 'other.ts', 'c'): cases[c]}):
            with self.assertRaises(ValueError):
                grouping.units_for(entry, wrong)

    def test_menu_simulations_keep_separate_desktop_and_zoom_declarations(self):
        entry = 'payroll-entry040.spec.ts'
        a, b, c = [('chromium', entry, key) for key in 'abc']
        cases = {a: (1, '原件'), b: (2, '原件 原生 200%'), c: (3, '单项')}
        self.assertEqual(grouping.units_for(entry, cases), {a: '原件', b: '原件', c: '单项'})
        with self.assertRaises(ValueError):
            grouping.units_for(entry, {b: cases[b]})

    def test_execution_requires_actual_passes_in_order_including_setup(self):
        planned = [('setup', 'enterprise304.spec.ts', 'a'), ('chromium', 'payroll226.spec.ts', 'b')]
        a, b = [dict(project=p, id=i, status='passed') for p, _, i in planned]
        browser.verify_results(planned, [a, b])
        for rows in ([], [b], [a], [a, b, b], [b, a], [a, dict(b, status='skipped')],
                     [a, dict(b, status='failed')], [a, dict(b, project='setup')]):
            with self.subTest(rows=rows), self.assertRaises(ValueError):
                browser.verify_results(planned, rows)

    def test_registered_entries_and_calibrated_sequences_cannot_disappear(self):
        trial = grouping.TRIAL
        for absent in ('payroll226.spec.ts', trial):
            inventory = {('chromium', owner, owner): owner for owner in shards.SECONDS['browser'] if owner != absent}
            inventory['setup', 'enterprise304.spec.ts', 'x'] = 'enterprise304.spec.ts'
            with self.assertRaisesRegex(ValueError, 'missing registered'):
                grouping.verify_entries(inventory, {}, ['setup'])
        for owner in (trial, 'payroll225.spec.ts'):
            cases = {('chromium', owner, str(i)): (10, f'{i//2}（{view}）')
                     for i, view in enumerate(['桌面', '原生 200%'] * (4 if owner == trial else 3))}
            digest = grouping.sequence_digest(owner, cases)
            removed = dict(list(cases.items())[:-2])
            added = cases | {('chromium', owner, 'x'): (10, 'new（桌面）'),
                             ('chromium', owner, 'y'): (10, 'new（原生 200%）')}
            swapped = dict(list(cases.items())[2:] + list(cases.items())[:2])
            for changed in (removed, added, swapped):
                self.assertNotEqual(grouping.sequence_digest(owner, changed), digest)

    def test_cancel_while_starting_and_again_during_cleanup(self):
        def started():
            signal.raise_signal(signal.SIGTERM)
            return child

        def cleanup():
            signal.raise_signal(signal.SIGINT)
            return -15

        original = signal.getsignal(signal.SIGTERM)
        with patch.object(browser.subprocess, 'Popen') as spawn, patch.object(browser.os, 'killpg') as stop:
            child = spawn.return_value
            child.__enter__.side_effect = started
            child.poll.return_value = None
            child.wait.side_effect = cleanup
            with self.assertRaises(KeyboardInterrupt):
                browser.run_driver(['driver'])
            stop.assert_called_once_with(child.pid, signal.SIGTERM)
            child.wait.assert_called_once_with()
        self.assertIs(signal.getsignal(signal.SIGTERM), original)

    def test_actual_report_must_be_fresh_and_complete_and_the_driver_must_exit_zero(self):
        key = ('chromium', 'a.spec.ts', 'a')
        row = dict(project=key[0], id=key[2], status='passed')
        with tempfile.TemporaryDirectory() as directory, patch.object(browser, 'ROOT', Path(directory)):
            def write_report(command):
                path = Path(command[command.index('--output') + 1]).parent / 'browser.jsonl'
                self.assertFalse(path.exists())
                if records is not None:
                    path.write_text(''.join(json.dumps(record) + '\n' for record in records))

            for records, error in ((None, FileNotFoundError), ([], ValueError), ([row, row], ValueError)):
                with patch.object(browser, 'run_driver', side_effect=write_report), self.assertRaises(error):
                    browser.run_phase([key], [], [])
            with patch.object(browser, 'run_driver', side_effect=subprocess.CalledProcessError(1, 'driver')), self.assertRaises(subprocess.CalledProcessError):
                browser.run_phase([key], [], [])
            records = [row]
            with patch.object(browser, 'run_driver', side_effect=write_report):
                browser.run_phase([key], [], [])

    def test_ordinary_entry_digest_includes_identity_title_and_order(self):
        entry = 'example.spec.ts'
        a, b = [('chromium', entry, i) for i in ('a', 'b')]
        cases = {a: (1, 'one'), b: (2, 'two')}
        expected = grouping.sequence_digest(entry, cases)
        for changed in (dict(reversed(cases.items())), {a: cases[a], b: (2, 'other')},
                        {a: cases[a], ('chromium', entry, 'new'): cases[b]}):
            self.assertNotEqual(grouping.sequence_digest(entry, changed), expected)
