import json
import os
from pathlib import Path
import re
import signal
import subprocess
import tempfile
import unittest
from collections import Counter
from unittest.mock import call, patch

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


class PayrollSuiteTests(unittest.TestCase):
    """Synthetic discovery and reports only. No browser, payroll fixture or database."""

    deps = ['enterprise-maintenance']
    workbench = 'payroll-entry040.spec.ts'
    payroll = browser.PAYROLL_ENTRY

    def fixture(self, workbench=56, payroll=6, *, mock_discovery=True):
        self.cases, self.details = {}, {}
        entries = {browser.ENTERPRISE_ENTRY: 5, browser.EMPTY_PAYROLL_ENTRY: 1,
                   self.workbench: workbench, self.payroll: payroll, 'payroll226.spec.ts': 1}
        entries.update(dict.fromkeys((owner for owner, _ in browser.PREFLIGHT_CASES), 1))
        titles = dict(browser.PREFLIGHT_CASES)
        titles[browser.EMPTY_PAYROLL_ENTRY] = browser.EMPTY_PAYROLL_TITLE
        sequences = {}
        for owner, count in entries.items():
            project = self.deps[0] if owner == browser.ENTERPRISE_ENTRY else 'chromium'
            source = 'shared.ts' if owner in (self.workbench, self.payroll) else owner
            details = {}
            for i in range(count):
                key = (project, source, f'{owner}-{i}')
                self.cases[key] = owner
                details[key] = (i + 1, titles.get(owner, key[2]))
            self.details.update(details)
            sequences[owner] = grouping.sequence_digest(owner, details)
        self.setup = dict(list(self.cases.items())[:5])
        weights = dict.fromkeys(list(entries)[1:], 120)
        self.enterContext(patch.dict(shards.SECONDS, browser_order=list(entries), browser=weights,
                                    browser_sequences=sequences))
        if mock_discovery:
            return self.enterContext(patch.object(browser, 'discover', side_effect=self.discover))

    def discover(self, args, expected_titles=(), locations=None, *, suite=''):
        paths = list(args)
        option = next((x for x in paths if x in ('--grep', '--grep-invert')), None)
        if option:
            pattern = paths[paths.index(option) + 1]
            paths = paths[:paths.index(option)]
        result = {}
        for key, owner in self.cases.items():
            if key not in self.setup:
                if suite and (suite == 'payroll045') != (owner == self.payroll):
                    continue
                if paths and not any(re.search(path, owner) for path in paths):
                    continue
                if option and bool(re.search(pattern, self.details[key][1])) != (option == '--grep'):
                    continue
            result[key] = owner
            if locations is not None:
                locations[key] = self.details[key]
        return result

    def test_check_inventory_counts_physical_setups_but_preserves_logical_shards(self):
        self.fixture()
        for files, total, unique, counts in (
                ([browser.ENTERPRISE_ENTRY], 1, 5, [5]),
                ([self.workbench], 1, 61, [61]),
                ([self.payroll], 1, 11, [11]),
                ([self.workbench, self.payroll], 1, 67, [72]),
                ([self.workbench, self.payroll], 2, 67, [61, 11])):
            with self.subTest(files=files, total=total):
                result = browser.check_inventory(files, total)
                self.assertEqual(result['unique_tests'], unique)
                self.assertEqual(sorted(result['shard_counts']), sorted(counts))
                self.assertEqual(result['executions'], sum(counts))

    def test_full_coverage_keeps_preflight_and_one_receipt_for_mixed_shard(self):
        self.fixture(workbench=1)
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / 'coverage'
            result = browser.check_inventory([], 1, split=True, coverage_output=output)
            parts = json.loads(output.read_text())
        self.assertEqual(result['shard_counts'], [10, 19])
        self.assertEqual(len(parts), 2)
        remaining = {k: v for k, v in self.cases.items() if v not in dict(browser.PREFLIGHT_CASES)}
        self.assertEqual(parts[1], browser.inventory_part([(*k, v) for k, v in remaining.items()],
                                                         remaining.values()))
        result = browser.check_inventory(list(set(remaining.values())), 1)
        self.assertEqual((result['unique_tests'], result['executions'], result['shard_counts']),
                         (14, 19, [19]))

    def test_main_uses_original_selectors_and_profile_without_payroll_configuration(self):
        discover = self.fixture()
        selectors = browser.arguments([self.workbench])
        expected = self.discover(selectors)
        runs = browser.verified_runs(([self.workbench], [], expected), self.deps, False)
        discover.assert_called_once_with(selectors)
        with patch.object(browser, 'run_phase') as run:
            browser.run_verified(runs, False)
            browser.run_verified(runs, True)
        self.assertEqual(run.call_args_list, [call(expected, selectors, []),
                                              call(expected, selectors, ['--profile', 'ci-browser'])])

    def test_limited_first_discovery_cannot_reorder_then_recover(self):
        discover = self.fixture()
        files = [self.workbench, self.payroll]
        args = browser.arguments(files)
        initial = self.discover(args)

        def reorder_once(paths, **kwargs):
            if discover.call_count == 2 and paths == args:
                return dict(reversed(initial.items()))
            return self.discover(paths, **kwargs)

        discover.side_effect = reorder_once
        with self.assertRaisesRegex(ValueError, 'ordered'):
            browser.check_inventory(files, 1)
        self.assertEqual(discover.call_count, 2)

    def test_mixed_fixture_duplicate_ids_rejected_even_for_selected_files(self):
        self.fixture()
        dep = next(iter(self.setup))
        key = next(k for k, owner in self.cases.items() if owner == self.payroll)
        duplicate = (*key[:2], dep[2])
        self.cases[duplicate] = self.cases.pop(key)
        self.details[duplicate] = self.details.pop(key)
        with self.assertRaisesRegex(ValueError, 'duplicate browser identity'):
            browser.check_inventory([self.workbench], 1)

    def test_cli_keeps_original_line_grep_and_native_shard_selection(self):
        discover = self.fixture()
        files = [self.workbench, self.payroll]
        selected = self.discover(browser.arguments(files))
        args = browser.arguments([self.workbench + ':106', self.payroll + ':827'])
        args += ['--grep-invert', 'excluded', '--grep', 'selected']
        ordinary = self.discover([], suite='ordinary')
        payroll = self.discover([], suite='payroll045')
        ordinary = {k: v for k, v in ordinary.items() if k in selected}
        discover.side_effect = [self.setup, ordinary, payroll]
        self.assertEqual(browser.smoke_suites(args, selected, self.deps), ['ordinary', 'payroll045'])
        self.assertEqual(discover.call_args_list, [call(browser.arguments([browser.ENTERPRISE_ENTRY])),
                                                  call(args, suite='ordinary'), call(args, suite='payroll045')])
        for option in (['--shard=1/2'], ['--shard', '1/2']):
            for changed in (dict(reversed(ordinary.items())), dict(list(ordinary.items())[:-1])):
                discover.side_effect = [ordinary, changed]
                self.assertEqual(browser.smoke_suites(args + option, ordinary, self.deps), ['ordinary'])
                with self.assertRaises(ValueError):
                    browser.smoke_suites(args + option, ordinary, self.deps)

    def test_payroll_line_and_title_filters_do_not_expand_to_the_whole_entry(self):
        discover = self.fixture()
        line = browser.arguments([self.payroll + ':827'])
        payroll = [k for k, owner in self.cases.items() if owner == self.payroll]
        for args, keys in ((line, payroll[:4]), (line + ['--grep', 'single'], payroll[1:2])):
            selected = self.setup | dict.fromkeys(keys, self.payroll)
            discover.reset_mock()
            discover.side_effect = [self.setup, selected]
            self.assertEqual(browser.smoke_suites(args, selected, self.deps), ['payroll045'])
            self.assertEqual(discover.call_args_list, [call(browser.arguments([browser.ENTERPRISE_ENTRY])),
                                                      call(args, suite='payroll045')])
            discover.side_effect = [self.setup, self.discover([], suite='payroll045')]
            with self.assertRaises(ValueError):
                browser.smoke_suites(args, selected, self.deps)

    def test_payroll_rejects_incomplete_or_replaced_dependency_even_if_suites_agree(self):
        self.fixture()
        args = browser.arguments([self.payroll])
        selected = self.discover(args)
        self.assertEqual(browser.smoke_suites(args, selected, self.deps), ['payroll045'])
        first, *rest = selected.items()
        key, owner = first
        for bad in (dict(rest), {(*key[:2], 'replacement'): owner, **dict(rest)},
                    {key: 'wrong', **dict(rest)}, dict([rest[0], first, *rest[1:]])):
            with self.assertRaises(ValueError):
                browser.smoke_suites(args, bad, self.deps)
        with self.assertRaises(ValueError):
            browser.smoke_suites(args + ['--no-deps'], selected, self.deps)

    def test_narrowed_inventory_and_both_suite_lists_require_exact_order_and_owner(self):
        discover = self.fixture()
        files = [self.workbench, self.payroll]
        filters = ['--grep-invert', 'excluded']
        phase = (files, filters, self.discover(browser.arguments(files)))
        for target, suite in ((self.workbench, ''), (self.workbench, 'ordinary'),
                              (self.payroll, ''), (self.payroll, 'payroll045')):
            for defect in ('missing', 'order', 'owner'):
                def wrong(args, **kw):
                    cases = self.discover(args, **kw)
                    if args == browser.arguments([target]) + filters and kw.get('suite', '') == suite:
                        if defect == 'missing':
                            del cases[next(iter(self.setup))]
                        elif defect == 'order':
                            return dict(reversed(cases.items()))
                        else:
                            cases[next(reversed(cases))] = 'wrong.spec.ts'
                    return cases
                discover.side_effect = wrong
                with self.subTest(target=target, suite=suite, defect=defect), self.assertRaises(ValueError):
                    browser.verified_runs(phase, self.deps, True)

    def test_mixed_execution_uses_two_fresh_reports_and_stops_on_first_failure(self):
        self.fixture()
        _, phases, deps, enabled = browser.plan_parts([self.workbench, self.payroll], 1, False)
        runs = browser.verified_runs(phases[0], deps, enabled)
        self.assertEqual([s for s, _, _ in runs], ['ordinary', 'payroll045'])
        for failure in ('first', 'cancel', 'second', 'reuse', 'none'):
            folders = []

            def driver(command):
                i = len(folders)
                folder = Path(command[command.index('--output') + 1]).parent
                self.assertNotIn(folder, folders)
                folders.append(folder)
                self.assertEqual(command[3:command.index('--')], [['--profile', 'ci-browser'], ['--payroll045']][i])
                self.assertEqual(command[-1:], browser.arguments([[self.workbench, self.payroll][i]]))
                expected = runs[0 if failure == 'reuse' else i][2]
                rows = [dict(project=p, id=ident, status='passed') for p, _, ident in expected]
                (folder / 'browser.jsonl').write_text(''.join(json.dumps(r) + '\n' for r in rows))
                if failure == 'cancel':
                    raise KeyboardInterrupt
                if failure == ['first', 'second'][i]:
                    raise subprocess.CalledProcessError(1, command)

            with self.subTest(failure=failure), tempfile.TemporaryDirectory() as tmp, \
                    patch.object(browser, 'ROOT', Path(tmp)), patch.object(browser, 'run_driver', driver):
                if failure == 'none':
                    browser.run_verified(runs, True)
                else:
                    error = {'cancel': KeyboardInterrupt, 'reuse': ValueError}.get(failure, subprocess.CalledProcessError)
                    with self.assertRaises(error):
                        browser.run_verified(runs, True)
                self.assertEqual(len(folders), 1 if failure in ('first', 'cancel') else 2)

    def test_only_list_processes_before_database_selection(self):
        self.fixture(workbench=3, mock_discovery=False)
        calls = []

        def listing(command, *, cwd, env):
            self.assertEqual(command[:8], ['corepack', 'pnpm', 'exec', 'playwright', 'test',
                                           '--config', 'tests/e2e/playwright.config.ts', '--list'])
            self.assertEqual(command[-1], '--reporter=json')
            args, suite = command[8:-1], env['CHNHCM_BROWSER_SUITE']
            calls.append((suite, args))
            selected = self.discover(args, suite='' if suite == 'inventory' else suite)
            suites = []
            for key, owner in selected.items():
                project, source, ident = key
                line, title = self.details[key]
                spec = dict(file=source, line=line, title=title, id=ident, tests=[dict(projectName=project)])
                suites.append(dict(file=owner, specs=[spec]))
            return json.dumps(dict(suites=suites))

        paths = browser.arguments([self.workbench, self.payroll])
        ordinary, payroll = [paths[0]], [paths[1]]
        with patch.object(browser.subprocess, 'check_output', listing), patch.object(browser, 'run_driver') as run:
            self.assertEqual(browser.check_inventory([self.workbench, self.payroll], 1)['executions'], 19)
            self.assertEqual(calls, [('inventory', []), ('inventory', paths), ('inventory', paths),
                                     ('inventory', ordinary), ('ordinary', ordinary),
                                     ('inventory', payroll), ('payroll045', payroll)])
            calls.clear()
            self.assertEqual(browser.smoke_suites(paths, browser.discover(paths), self.deps),
                             ['ordinary', 'payroll045'])
            self.assertEqual(calls, [('inventory', paths), ('inventory', browser.arguments([browser.ENTERPRISE_ENTRY])),
                                     ('ordinary', paths), ('payroll045', paths)])
            run.assert_not_called()

    def test_discovery_overrides_execution_reporter_and_never_exports_suite(self):
        spec = dict(file='sample.spec.ts', id='a', title='sample', tests=[dict(projectName='chromium')])
        with patch.dict(os.environ, CHNHCM_BROWSER_SUITE='ordinary'), \
                patch.object(browser.subprocess, 'check_output', return_value=json.dumps({'specs': [spec]})) as invoke:
            for shard in (['--shard', '1/3'], ['--shard=1/3']):
                args = ['--reporter', 'list', 'sample.spec.ts:33', '--grep', 'sample', '--grep-invert', 'skip', *shard]
                for suite in ('', 'ordinary', 'payroll045'):
                    browser.discover(args, ['sample'], suite=suite)
                    self.assertEqual(invoke.call_args.args[0][7:], ['--list', *args, '--reporter=json'])
                    self.assertEqual(invoke.call_args.kwargs['env']['CHNHCM_BROWSER_SUITE'], suite or 'inventory')
                    self.assertEqual(os.environ['CHNHCM_BROWSER_SUITE'], 'ordinary')
            self.assertEqual(invoke.call_count, 6)

    def test_unsafe_discovery_stops_before_any_process_or_driver(self):
        with patch.object(browser.subprocess, 'check_output') as invoke, patch.object(browser, 'run_driver') as run:
            for args in (['--output'], ['--grep-invert'], ['-g'], ['--project'], ['--reporter'], ['--shard'],
                         ['--', 'sample.spec.ts'], ['--ui'], ['--ui-port', '8100'], ['--ui-host=localhost'],
                         ['-x-ui'], ['-xx-ui-port=8100'], ['-x-'], ['-xg'], ['-xx-reporter']):
                with self.subTest(args=args), self.assertRaises(ValueError):
                    browser.discover(args)
            with patch.dict(os.environ, PWTEST_WATCH='1'), self.assertRaises(ValueError):
                browser.discover([])
            invoke.assert_not_called()
            run.assert_not_called()

    def test_selector_values_remain_literal_including_switch_names(self):
        spec = dict(file='sample.spec.ts', id='sample', tests=[dict(projectName='chromium')])
        with patch.object(browser.subprocess, 'check_output', return_value=json.dumps({'specs': [spec]})) as invoke:
            for pattern in ('--ui', '--', '--output', '-x-ui', '--no-deps'):
                args = ['-xg', 'sample', '--grep-invert', pattern]
                browser.discover(args)
                self.assertEqual(invoke.call_args.args[0][7:], ['--list', *args, '--reporter=json'])
                self.assertNotIn('--no-deps', browser.discovery_options(args))
        self.assertIn('--no-deps', browser.discovery_options(['-x-no-deps']))

    def test_invalid_discovery_report_stops_before_next_suite(self):
        self.fixture(mock_discovery=False)
        paths = browser.arguments([self.workbench, self.payroll])
        phase = ([self.workbench, self.payroll], [], self.discover(paths))
        for report in ('not JSON', '{"errors":["listing failed"]}', '{}'):
            with patch.object(browser.subprocess, 'check_output', return_value=report) as invoke, \
                    patch.object(browser, 'run_driver') as run, self.assertRaises(ValueError):
                browser.run_verified(browser.verified_runs(phase, self.deps, True), True)
            self.assertEqual(invoke.call_count, 1)
            run.assert_not_called()
