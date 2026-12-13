from contextlib import redirect_stdout
import importlib.util
import io
import json
import re
import subprocess
import sys
from pathlib import Path
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('integration_shard', Path(__file__).with_name('integration-shard.py'))
sharding = importlib.util.module_from_spec(spec)
spec.loader.exec_module(sharding)


class IntegrationShardingTests(unittest.TestCase):
    def test_full_balances_bootstrap_before_serial_api(self):
        boot, api = sharding.BOOTSTRAP_PACKAGE, 'chnhcm.local/chnhcm/tests/integration'
        weights = {boot: {'TestB1': 800, 'TestB2': 700, 'TestB3': 300}, api: {'TestA1': 900, 'TestA2': 300}}
        roots = [(package, name) for package, group in weights.items() for name in group]
        limited = {name: value for group in weights.values() for name, value in group.items()}
        with patch.dict(sharding.SECONDS, integration=limited, integration_full=weights):
            before = sharding.groups_for(roots, 2, full=False)
            after = sharding.groups_for(roots, 2, full=True)
            self.assertEqual(after, sharding.groups_for(roots[::-1], 2, full=True))
        def load(group, package=None):
            return sum(weights[pkg][name] for pkg, name in group if package is None or pkg == package)

        # Equal job time alone previously concealed a Go package timeout.
        self.assertEqual([load(group) for group in before], [1500, 1500])
        self.assertGreater(max(load(group, boot) for group in before), 1200)
        self.assertEqual(max(load(group, boot) for group in after), 1000)
        self.assertEqual(max(load(group) for group in after), 1700)
        self.assertEqual(sorted(sum(after, [])), sorted(roots))

    def test_full_package_qualified_default_and_sparse_first_phase(self):
        boot, api = sharding.BOOTSTRAP_PACKAGE, 'chnhcm.local/chnhcm/tests/integration'
        roots = [(boot, 'TestSame'), (api, 'TestSame'), (api, 'TestOther')]
        with patch.dict(sharding.SECONDS, integration={'TestSame': 90, 'TestOther': 70},
                        integration_full={boot: {'TestSame': 90}, api: {'TestOther': 70}}):
            self.assertEqual(sharding.groups_for(roots, 2, full=True),
                             [[(boot, 'TestSame')], [(api, 'TestOther'), (api, 'TestSame')]])
            self.assertEqual(sharding.groups_for([roots[1]], 1, full=False), [[roots[1]]])
        sparse = [roots[0], *[(api, f'TestAPI{i}') for i in range(8)]]
        self.assertEqual([len(part) for part in sharding.groups_for(sparse, 9, full=True)], [1] * 9)

    def test_formal_weights_do_not_move_diagnostic_or_limited_groups(self):
        boot = sharding.BOOTSTRAP_PACKAGE
        roots = [(boot, 'TestBootA'), (boot, 'TestBootB'), (boot, 'TestBootC')]
        weights = {boot: {'TestBootA': 30, 'TestBootB': 20, 'TestBootC': 10}}
        old_first = [[roots[0]], roots[1:]]
        with patch.dict(sharding.SECONDS, integration=weights[boot], integration_full=weights,
                        integration_formal_full_overrides={boot: {'TestBootC': 60}}):
            self.assertEqual(sharding.groups_for(roots, 2, full=True, formal=False), old_first)
            self.assertEqual(sharding.groups_for(roots, 2, full=False), old_first)
            self.assertEqual(sharding.groups_for(roots, 2, full=True), [[roots[2]], roots[:2]])

    def test_scope_not_count_controls_preflight_for_real_coverage_entry_points(self):
        import ci_policy
        boot, api = sharding.BOOTSTRAP_PACKAGE, 'chnhcm.local/chnhcm/tests/integration'
        roots = sorted(sharding.PREFLIGHT_ROOTS | {(boot, 'TestBoot'), *{(api, f'TestAPI{i}') for i in range(17)}})
        found = '\n'.join(json.dumps({'Action': 'output', 'Package': pkg, 'Output': name}) for pkg, name in roots)
        def plan(scope, count, event='pull_request', pattern='^Test'):
            return dict(scope=scope, event=event, integration_shards=count, integration_filter=pattern)
        cases = [
            (plan('full', 18), [], 19, 20, True),
            (plan('selected', 9), [], 9, 20, False),
            (plan('selected', 5, pattern='^TestAPI'), [], 5, 17, False),
            (plan('full', 9, event='workflow_dispatch'), [], 10, 20, True),
            (None, [], 9, 20, False),
            (None, ['--after-preflight'], 19, 20, True),
            (None, ['--after-preflight', '--total', '10'], 11, 20, True),
        ]
        for model, args, partitions, count, split in cases:
            out = io.StringIO()
            env = {'CI_PLAN': json.dumps(model)} if model else {}
            with self.subTest(plan=model, args=args), patch('sys.argv', [sys.argv[0], '--check', *args]), \
                 patch.dict(sharding.os.environ, env, clear=True), patch.object(ci_policy, 'validate_plan') as validate, \
                 patch.object(sharding.subprocess, 'run', return_value=subprocess.CompletedProcess([], 0, found)), \
                 redirect_stdout(out):
                self.assertEqual(sharding.main(), 0)
                self.assertEqual(validate.call_count, int(bool(model)))
                counts = json.loads(out.getvalue())['shard_counts']
                self.assertEqual((len(counts), sum(counts)), (partitions, count))
                if split:
                    self.assertEqual(counts[0], 2)
                    if partitions == 19:
                        self.assertEqual(counts[1:], [1] * 18)

    def test_full_preflight_moves_exact_roots_and_rejects_a_renamed_root(self):
        early = sorted(sharding.PREFLIGHT_ROOTS)
        rest = [('other', early[0][1]), ('other', 'TestOther')]
        self.assertEqual(sharding.remaining_roots(early + rest), rest)
        with self.assertRaisesRegex(ValueError, 'missing preflight'):
            sharding.remaining_roots(early[1:] + rest)

    def test_filtered_roots_preserve_packages_and_empty_filter_fails(self):
        roots = [('a', 'TestCountryOne'), ('b', 'TestCountryOne'), ('a', 'TestBUOne')]
        selected = sharding.select_roots(roots, '^TestCountry')
        self.assertEqual(selected, roots[:2])
        self.assertEqual(sorted(sum([sharding.partition(selected, i, 2) for i in [1, 2]], [])), sorted(selected))
        with self.assertRaises(ValueError):
            sharding.select_roots(roots, '^Missing')

    def test_complete_disjoint_deterministic_partition(self):
        roots = [('pkg' + str(i % 2), 'Test' + str(i)) for i in range(247)]
        shards = [sharding.partition(roots, i, 8) for i in range(1, 9)]
        self.assertEqual(sorted(sum(shards, [])), sorted(roots))
        self.assertEqual(sum(map(len, shards)), len(set(sum(shards, []))))
        self.assertTrue(all(shards))
        self.assertEqual(shards[0], sharding.partition(roots[::-1], 1, 8))

    def test_invalid_or_empty_partition_is_not_success(self):
        for roots, shard, total in [([], 1, 8), ([('a', 'TestA')], 0, 1),
                                    ([('a', 'TestA')], 2, 1), ([('a', 'TestA')], 1, 2),
                                    ([('a', 'TestA')] * 2, 1, 1)]:
            with self.subTest(shard=shard, total=total), self.assertRaises(ValueError):
                sharding.partition(roots, shard, total)

    def test_discovery_preserves_package_identity_and_ignores_build_output(self):
        events = [{'Action': 'start', 'Package': 'a'},
                  {'Action': 'output', 'Package': 'a', 'Output': 'TestSame\n'},
                  {'Action': 'output', 'Package': 'b', 'Output': 'TestSame\n'},
                  {'Action': 'output', 'Package': 'a', 'Output': 'ok a 0.1s\n'}]
        self.assertEqual(sharding.discover('\n'.join(map(json.dumps, events))),
                         [('a', 'TestSame'), ('b', 'TestSame')])
        for data in ['', json.dumps(events[1]) + '\n' + json.dumps(events[1])]:
            with self.assertRaises(ValueError):
                sharding.discover(data)

    def test_scope_keeps_package_identity_and_rejects_empty_or_invalid_filter(self):
        roots = [('a', 'TestLocationA'), ('b', 'TestLocationA'), ('b', 'TestOther')]
        self.assertEqual(sharding.select_roots(roots, '^TestLocation'), roots[:2])
        self.assertEqual(sharding.select_roots(roots, '^Test'), roots)
        with self.assertRaises(ValueError):
            sharding.select_roots(roots, '^TestMissing')
        with self.assertRaises(re.error):
            sharding.select_roots(roots, '[')
