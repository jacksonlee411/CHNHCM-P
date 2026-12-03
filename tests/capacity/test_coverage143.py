import unittest

from coverage143 import obligations, reconcile
from metrics143 import verified_resets
from stage143 import stage_target_ms


class CapacityCoverageTests(unittest.TestCase):
    def test_mixed_subgroups_and_cold_group_denominators_are_explicit(self):
        rows = list(obligations())
        by_key = {key: (owner, count, target) for owner, key, count, target in rows}
        self.assertEqual(len(rows), len(by_key))
        self.assertEqual(by_key['r6', 'cold', 20, 'admin', 'cold/mixed/dep/pair'], ('C125-04', 50, 500))
        self.assertEqual(by_key['wide', 'cold', 1, 'reader', 'scope-path'], ('C125-11', 200, 300))
        self.assertEqual(by_key['frozen', 'cold', 1, 'reader', 'start-enterprise'], ('C125-01', 100, 1000))
        self.assertTrue(all(row['result'] == 'missing' for row in reconcile([], 'binary')))

    def test_prior_green_cannot_hide_a_later_failure_and_other_builds_stay_separate(self):
        base = dict(binary='baseline', diagnostic='False', input='r6', role='reader', phase='cold',
                    sessions='20', operation='start-large', exclusive='True', input_cleanup_ok='True',
                    planned='100', attempted='100', errors='0', target_ms='5000', p95_ms='1000',
                    timed='100', previous_stage_target_ms='5000', stage_target_ms='5000',
                    cold_verified='True', complete_drafts_checked='100', displayed_path_checked='True',
                    threshold_met='True', run='first', ended_at='2026-12-03T01:00:00Z')
        def group(metrics):
            return next(row for row in reconcile(metrics, 'baseline')
                        if row['input'] == 'r6' and row['role'] == 'reader' and row['phase'] == 'cold'
                        and row['sessions'] == 20 and row['operation'] == 'start-large')
        slow = dict(base, run='next', ended_at='2026-12-03T02:00:00Z', p95_ms='5001', threshold_met='False')
        candidate = dict(base, run='candidate', ended_at='2026-12-03T03:00:00Z', binary='candidate')
        self.assertEqual(group([slow, base, candidate])['result'], 'over-target')
        self.assertEqual(group([dict(base, exclusive='False')])['result'], 'needs-complete-exclusive-run')
        self.assertEqual(group([dict(base, complete_drafts_checked='99')])['result'], 'needs-full-membership-check')
        self.assertEqual(group([dict(base, cold_verified='False')])['result'], 'needs-cold-proof')

    def test_only_twenty_session_limits_below_one_second_change(self):
        for previous, current in [(None, None), (300, 1000), (500, 1000), (1000, 1000),
                                  (1500, 1500), (2000, 2000), (5000, 5000)]:
            with self.subTest(previous=previous):
                self.assertEqual(stage_target_ms(previous, 20), current)
                self.assertEqual(stage_target_ms(previous, 1), previous)

    def test_old_cold_samples_and_new_runs_share_the_stage_boundary(self):
        base = dict(binary='baseline', diagnostic='False', input='r6', role='admin', phase='evicted',
                    sessions='20', operation='department/record-11/20', exclusive='True',
                    planned='200', attempted='200', timed='200', errors='0', input_cleanup_ok='True',
                    cold_verified='True', previous_stage_target_ms='500', stage_target_ms='1000',
                    run='cold', ended_at='2026-12-03T01:00:00Z')

        def assess(p95, run_target, **changes):
            row = dict(base, p95_ms=str(p95), target_ms=str(run_target), threshold_met=str(p95 <= run_target))
            row.update(changes)
            return next(r for r in reconcile([row], 'baseline') if r['input'] == 'r6'
                        and r['operation'] == base['operation'])

        for run_target in (500, 1000):
            for p95, old, current in [(500, 'passed', 'passed'), (586.603, 'over-target', 'passed'),
                                      (1000, 'over-target', 'passed'), (1000.0000001, 'over-target', 'over-target')]:
                row = assess(p95, run_target)
                self.assertEqual((row['previous_stage_result'], row['result']), (old, current))
        for changes, expected in [({'attempted':'199'}, 'needs-complete-exclusive-run'),
                                  ({'timed':'199'}, 'needs-complete-timing'), ({'errors':'1'}, 'errors'),
                                  ({'cold_verified':'False'}, 'needs-cold-proof'), ({'diagnostic':'True'}, 'missing'),
                                  ({'target_ms':'2000'}, 'target-mismatch'), ({'input_cleanup_ok':'False'}, 'needs-cleanup-check'),
                                  ({'threshold_met':'True'}, 'run-verdict-mismatch')]:
            self.assertEqual(assess(600, 500, **changes)['result'], expected)

    def test_every_reset_must_prove_zero_resident_pages(self):
        good = dict(passed=True, helperExit=0, files=5, residentPagesAfter=0)
        self.assertTrue(verified_resets([good, good], 2))
        self.assertFalse(verified_resets([good], 2))
        self.assertFalse(verified_resets([good, dict(good, residentPagesAfter=1)], 2))


if __name__ == '__main__':
    unittest.main()
