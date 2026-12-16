import copy
import io
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from datetime import datetime, timezone
from unittest.mock import patch
import zipfile

import ci_coverage as coverage
import ci_policy as policy
from ci_impact import full, journey_consumers
from test_git_isolation import isolate_git


class Runs:
    def __init__(self):
        self.info = {}
        self.jobs = {}
        self.records = {}
        self.final = {}

    def pages(self, path, key=None):
        if path.startswith('commits/'):
            return [self.pr]
        if key == 'workflow_runs':
            head = path.partition('head_sha=')[2].split('&')[0]
            return [v for v in self.info.values() if not head or v['head_sha'] == head]
        rid = int(path.split('/')[2])
        if key == 'artifacts':
            artifacts = []
            if rid in self.records:
                artifacts.append(dict(id=rid, name=f'ci-coverage-{self.records[rid]["attempt"]}', expired=False))
            if rid in self.final:
                artifacts.append(dict(id=1000 + rid, name=f'ci-evidence-{self.final[rid]["attempt"]}', expired=False))
            return artifacts
        return self.jobs[rid]

    def raw(self, path):
        buf = io.BytesIO()
        aid = int(path.split('/')[2])
        with zipfile.ZipFile(buf, 'w') as out:
            if aid >= 1000:
                out.writestr('ci-evidence.json', json.dumps(self.final[aid - 1000]))
            else:
                out.writestr('ci-coverage.json', json.dumps(self.records[aid]))
        return buf.getvalue()

    def json(self, path):
        if path.startswith('pulls/'):
            return self.pr
        return self.info[int(path.split('/')[-1])]


class CoverageTests(unittest.TestCase):
    def setUp(self):
        self.plan = dict(remote_browser=True, schema=2, repo='owner/repo', event='pull_request', ref='refs/pull/4/merge',
                         pr=4, contract='policy', run_id='30', tree='current', head='head', base='base',
                         **full('complete diff'))
        self.inventories = {kind: [coverage.inventory_part([str(i)], [f'Test{i}' if kind == 'integration'
                                                                     else f'case{i}.spec.ts'])
                                   for i in range(count + 1)] for kind, count in coverage.SUITES.items()}
        self.units = coverage.inventory_units(self.inventories)
        self.api = Runs()
        self.add_source(10)
        self.delta = {}
        self.selection = patch.object(coverage, 'delta_from',
                                      side_effect=lambda prior, *_: self.delta.get(int(prior['run_id'])))
        self.selection.start()
        self.addCleanup(self.selection.stop)

    def add_source(self, rid):
        plan = dict(self.plan, run_id=str(rid), coverage_attempt=1, carried={})
        self.api.info[rid] = dict(id=rid, run_attempt=1, head_sha=plan['head'], event='pull_request', path=coverage.WORKFLOW,
                                  head_repository=dict(full_name=plan['repo']), pull_requests=[])
        self.api.records[rid] = dict(attempt=1, plan=plan, inventories=copy.deepcopy(self.inventories))
        self.api.jobs[rid] = [dict(name=name, run_attempt=1, id=rid * 100 + i, runner_id=999,
                                   status='completed', conclusion='success')
                              for i, name in enumerate(['quality', *self.units])]

    def job(self, rid, name):
        return next(j for j in self.api.jobs[rid] if j['name'] == name)

    def declare_carried(self, rid, names):
        # Partial full runs can omit slots only when quality actually recorded
        # the earlier receipts. A missing row alone is never evidence.
        self.api.records[rid]['plan']['carried'] = {
            n: dict(run=10, job=self.job(10, n)['id']) for n in names}

    def credits(self):
        return coverage.find_carried(self.api, self.plan, 'feature/fix', self.inventories)

    def test_document_followup_gates_and_main_reuse_require_real_source_jobs(self):
        with tempfile.TemporaryDirectory() as folder:
            for kind, parts in self.inventories.items():
                Path(folder, f'ci-{kind}.json').write_text(json.dumps(parts))
            event = dict(pull_request=dict(head=dict(repo={'full_name': 'owner/repo'}, ref='feature/fix')))
            result = policy.schedule(self.plan, event, dict(RUNNER_TEMP=folder, GITHUB_RUN_ATTEMPT='1'), self.api)
            candidate = result['plan']
            self.api.records[30] = json.loads(Path(folder, 'ci-coverage.json').read_text())
        self.assertEqual(set(candidate['carried']), set(self.units))
        self.assertFalse(any(result[key] for key in ('run_preflight', 'run_integration', 'run_browser')))
        self.api.jobs[30] = [dict(self.job(10, 'quality'), name=n, id=i, conclusion='skipped', runner_id=None)
                             for i, n in enumerate(('preflight', 'integration shard 1/27', 'browser shard 1/48'), 3010)]
        self.api.pr = dict(number=4, state='open', draft=False, base={'sha': 'base', 'ref': 'main'},
                           head={'sha': 'head', 'ref': 'feature/fix', 'repo': {'full_name': 'owner/repo'}})
        for kind in coverage.SUITES:
            results = {'quality': 'success', 'integration': 'success', 'preflight': 'skipped', kind+'-shard': 'skipped'}
            self.assertIn('previous successful', policy.gate(candidate, kind, results, self.api, {'GITHUB_RUN_ID': '30'}))
        coverage.verify_carried(self.api, candidate, self.units)
        self.api.pr.update(number=4, merged_at=datetime.now(timezone.utc).isoformat(), merge_commit_sha='merged')
        self.api.pr['head']['repo'] = {'full_name': 'owner/repo'}
        self.api.info[30] = dict(self.api.info[10], id=30, created_at=self.api.pr['merged_at'], run_attempt=1,
                                 status='completed', conclusion='success')
        self.api.jobs[30] = [dict(self.job(10, 'quality'), name=n, id=i)
                             for i, n in enumerate(('quality', 'integration', 'browser'), 3000)]
        self.api.final[30] = dict(schema=2, attempt=1, plan=candidate)
        with patch.object(policy, 'git', return_value='base head'), patch.object(policy, 'selection_for', return_value=candidate):
            push = dict(self.plan, event='push', checkout='merged', ref='refs/heads/main', scope='reuse',
                        browser_shards=0, integration_shards=0, run_id='40')
            source = policy.find_reuse(push, self.api)
            self.assertEqual((source['reuse_run'], source['reuse_attempt']), ('30', 1))
            push.update(source)
            results = {'quality': 'success', 'preflight': 'skipped', 'integration': 'success',
                       'integration-shard': 'skipped', 'browser-shard': 'skipped'}
            for kind in coverage.SUITES:
                policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
                with patch.dict(self.api.info[30], run_attempt=2), self.assertRaises(ValueError):
                    policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
                later = dict(self.api.info[30], id=31, conclusion='failure')
                with patch.dict(self.api.info, {31: later}), self.assertRaises(ValueError):
                    policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
                with patch.dict(self.job(10, 'browser shard 2/48'), conclusion='failure'), self.assertRaises(ValueError):
                    policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
            self.api.info[10]['head_sha'] = self.api.records[10]['plan']['head'] = 'previous'
            for kind in coverage.SUITES:
                policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
                with patch.dict(self.api.info[10], pull_requests=[{'number': 4}, {'number': 9}]), self.assertRaises(ValueError):
                    policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
                old = self.api.info[10]
                conflict = dict(old, pull_requests=[{'number': 9}], conclusion='failure')
                for first, second in ((old, conflict), (conflict, old)):
                    with patch.dict(self.api.info, {10: first, 11: second}), self.assertRaises(ValueError):
                        policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
                unrelated = dict(conflict, id=11)
                with patch.dict(self.api.info, {11: unrelated}):
                    policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
                actual = self.api.jobs[10]
                other = dict(self.job(10, 'browser shard 2/48'), conclusion='failure')
                for rows in (actual + [other], [other] + actual):
                    with patch.dict(self.api.jobs, {10: rows}), self.assertRaises(ValueError):
                        policy.gate(push, kind, results, self.api, {'GITHUB_RUN_ID': '40'})
        # A later failed partial rerun invalidates the prior success at the gate.
        self.api.info[10]['run_attempt'] = 2
        self.api.jobs[10].append(dict(self.job(10, 'browser shard 2/48'), run_attempt=2, id=1999, conclusion='failure'))
        with self.assertRaisesRegex(ValueError, 'prior|previous'):
            coverage.verify_carried(self.api, candidate, self.units)

    def selected_between(self):
        # A (10) full, B (20) selected, C (30) full. B has only a final
        # artifact, never an inventory. Both suites number the DB jobs /27.
        self.add_source(20)
        head, tree = 'b' * 40, 'c' * 40
        info = self.api.info[20]
        info.update(status='completed', conclusion='success', head_sha=head, run_attempt=1)
        plan = self.api.records.pop(20)['plan']
        del plan['carried'], plan['coverage_attempt']
        plan.update(scope='selected', base='a' * 40, head=head, tree=tree, checkout='d' * 40,
                    browser_shards=0, reason='test package')
        self.api.final[20] = dict(schema=2, attempt=1, plan=plan)
        self.api.jobs[20] = [j for j in self.api.jobs[20] if not j['name'].startswith('browser shard')]
        self.api.jobs[20].extend(dict(self.job(20, 'quality'), name=n, id=i)
                                 for i, n in enumerate(('integration', 'browser'), 2050))
        self.job(20, 'preflight').update(conclusion='skipped', runner_id=None)
        self.api.pr = dict(number=4, state='open', draft=False, base={'ref': 'main', 'sha': 'base'},
                           head={'ref': 'feature/fix', 'repo': {'full_name': 'owner/repo'}, 'sha': 'head'})
        return plan

    def selected_failure_fixture(self):
        # The synthetic SHAs must never reach the checkout. Let the real job
        # checks decide whether the selected run supersedes older evidence.
        plan = self.selected_between()
        for name, result in [('selected_merge_matches', True), ('selection_for', plan)]:
            fixture = patch.object(coverage, name, return_value=result)
            fixture.start()
            self.addCleanup(fixture.stop)

    def test_selected_failure_reopens_old_upgrade_even_when_failed_slot_already_replaced(self):
        self.selected_failure_fixture()
        browser = {f'browser shard {i}/48' for i in range(1, 49)}
        for status in ('failure', 'cancelled', 'timed_out', None):
            for n in (16, 17):
                with self.subTest(status=status, n=n), patch.dict(
                        self.job(20, f'integration shard {n}/27'), conclusion=status):
                    self.assertEqual(set(self.credits()), browser)
        self.job(20, 'integration shard 16/27')['conclusion'] = 'failure'
        self.add_source(25)
        self.api.jobs[25] = [self.job(25, 'quality'), self.job(25, 'integration shard 16/27')]
        self.declare_carried(25, self.units.keys() - {j['name'] for j in self.api.jobs[25]})
        self.assertEqual(set(self.credits()), browser | {'integration shard 16/27'})
        self.assertEqual(self.credits()['integration shard 16/27']['run'], 25)
        del self.api.records[25]['plan']['carried']['preflight']
        self.api.jobs[25].append(dict(self.job(25, 'quality'), name='preflight', id=2501))
        self.assertEqual(self.credits()['preflight']['run'], 25)

    def test_failed_full_same_number_blocks_moved_units_but_not_other_slots(self):
        self.add_source(20)
        self.job(20, 'integration shard 16/27')['conclusion'] = 'failure'
        self.assertEqual(self.units.keys() - self.credits().keys(), {'integration shard 16/27'})
        parts = self.api.records[20]['inventories']['integration']
        parts[0], parts[16] = parts[16], parts[0]
        self.api.jobs[20] = [self.job(20, 'quality'), self.job(20, 'integration shard 16/27')]
        self.declare_carried(20, self.units.keys() - {j['name'] for j in self.api.jobs[20]})
        self.assertEqual(self.units.keys() - self.credits().keys(), {'integration shard 16/27', 'preflight'})
        self.api.jobs[20].append(dict(self.job(20, 'quality'), id=2097, name='browser'))
        parts.pop()
        self.assertEqual(set(self.credits()), {f'browser shard {i}/48' for i in range(1, 49)})

    def test_selected_evidence_requires_its_own_browser_gate(self):
        plan = self.selected_between()
        self.api.info[20].update(run_attempt=2)
        self.api.final[20]['attempt'] = 2
        rows = self.api.jobs[20]
        with patch.object(coverage, 'selection_for', return_value=plan), patch.object(
                coverage, 'selected_merge_matches', return_value=True):
            rows.append(dict(self.job(20, 'integration'), run_attempt=2, id=2901))
            self.assertNotIn('preflight', self.credits())
            rows.append(dict(self.job(20, 'browser'), run_attempt=2, id=2902))
            self.assertEqual(self.credits().keys(), self.units.keys())

    def test_missing_db_failure_detail_cannot_hide_a_failed_selected_layer(self):
        self.selected_failure_fixture()
        self.job(20, 'integration')['conclusion'] = 'failure'
        self.api.jobs[20].remove(self.job(20, 'integration shard 17/27'))
        self.assertEqual(set(self.credits()), {f'browser shard {i}/48' for i in range(1, 49)})

        browser = {f'browser shard {i}/48' for i in range(1, 49)}
        for job in self.api.jobs[20]:
            if job['name'].startswith('integration shard'):
                job.update(conclusion='skipped', runner_id=None)
        for outcome in ('failure', 'cancelled', 'timed_out'):
            with self.subTest(outcome=outcome), patch.dict(self.job(20, 'integration'), conclusion=outcome):
                self.assertEqual(set(self.credits()), browser)
        self.api.jobs[20] = [self.job(20, 'integration'), self.job(20, 'browser')]
        self.assertEqual(set(self.credits()), browser)
        self.add_source(25)
        self.api.jobs[25] = [self.job(25, 'quality'), self.job(25, 'integration shard 17/27')]
        self.declare_carried(25, self.units.keys() - {j['name'] for j in self.api.jobs[25]})
        self.assertEqual(set(self.credits()), browser | {'integration shard 17/27'})

    def test_quality_rejecting_draft_before_any_db_job_does_not_supersede_full(self):
        self.selected_failure_fixture()
        rejected = self.job(20, 'quality')
        rejected.update(conclusion='failure')
        gate = self.job(20, 'integration')
        gate.update(conclusion='failure')
        self.api.jobs[20] = [rejected, gate, self.job(20, 'preflight'), self.job(20, 'browser')]
        self.assertEqual(set(self.credits()), set(self.units))
        # The absence of jobs is ambiguous if an earlier attempt could have executed them.
        self.api.info[20]['run_attempt'] = 2
        rejected['run_attempt'] = gate['run_attempt'] = 2
        self.assertEqual(set(self.credits()), {f'browser shard {i}/48' for i in range(1, 49)})

    def test_failed_full_gate_missing_scheduled_db_details_blocks_only_unproven_work(self):
        self.add_source(20)
        self.api.jobs[20].append(dict(self.job(20, 'quality'), name='integration', id=2099, conclusion='failure'))
        for missing in ('integration shard 16/27', 'preflight'):
            with self.subTest(missing=missing):
                job = self.job(20, missing)
                with patch.dict(job, conclusion='skipped', runner_id=None):
                    self.assertEqual(self.units.keys() - self.credits().keys(), {missing})
                with patch.dict(self.api.jobs, {20: [j for j in self.api.jobs[20] if j != job]}):
                    self.assertEqual(self.units.keys() - self.credits().keys(), {missing})
                    carried = {missing: dict(run=10, job=self.job(10, missing)['id'])}
                    with patch.dict(self.api.records[20]['plan'], carried=carried):
                        self.assertEqual(self.credits()[missing], carried[missing])
        self.api.jobs[20].remove(self.job(20, 'integration shard 16/27'))
        parts = self.api.records[20]['inventories']['integration']
        parts[0], parts[16] = parts[16], parts[0]
        self.api.jobs[20].remove(self.job(20, 'preflight'))
        with patch.dict(self.api.records[20]['plan'], carried={'preflight': dict(run=10, job=1001)}):
            self.assertEqual(self.units.keys() - self.credits().keys(), {'integration shard 16/27', 'preflight'})

    def test_first_preflight_failure_blocks_execution_not_independent_db_receipts(self):
        self.add_source(20)
        quality = self.job(20, 'quality')
        early = self.job(20, 'preflight')
        gate = dict(quality, name='integration', id=2099, conclusion='failure')
        self.declare_carried(20, policy.job_names(self.plan, 'browser'))
        self.api.jobs[20] = [quality, early, gate, dict(quality, id=2097, name='browser')]
        self.api.info[20]['run_attempt'] = 1
        for status in ('failure', 'cancelled', 'timed_out'):
            with self.subTest(status=status), patch.dict(early, conclusion=status):
                credits = self.credits()
                self.assertEqual(self.units.keys() - credits.keys(), {'preflight'})
                self.assertEqual({v['run'] for v in credits.values()}, {10})
        db = set(policy.job_names(self.plan, 'integration'))
        with patch.dict(early, conclusion='failure'):
            with patch.dict(early, runner_id=None):
                self.assertEqual(self.units.keys() - self.credits().keys(), db | {'preflight'})
            with patch.dict(self.api.records, {10: self.api.records[10]}, clear=True):
                self.assertEqual(self.units.keys() - self.credits().keys(), db | {'preflight'})
            # No earlier proof for one position. The failed preflight cannot issue it.
            missing = 'integration shard 17/27'
            with patch.dict(self.job(10, missing), conclusion='cancelled'):
                self.assertEqual(self.units.keys() - self.credits().keys(), {missing, 'preflight'})
            # A real same-number failure always wins over the apparent dependency.
            with patch.dict(self.api.jobs, {20: [quality, early, gate,
                                                dict(quality, name=missing, id=2098, conclusion='failure')]}):
                self.assertEqual(self.units.keys() - self.credits().keys(), db | {'preflight'})
        # If preflight actually passed, missing planned jobs are still blocking.
        self.assertEqual(self.units.keys() - self.credits().keys(), db)
        # A later attempt cannot rule out earlier DB execution.
        early.update(conclusion='failure', run_attempt=2)
        gate['run_attempt'] = self.api.info[20]['run_attempt'] = 2
        self.assertEqual(self.units.keys() - self.credits().keys(), db | {'preflight'})

    def test_selected_success_checks_readable_checkout_before_rebuilding_missing_ref(self):
        isolate_git(self)
        plan = self.selected_between()
        with tempfile.TemporaryDirectory() as tmp:
            def git(*args):
                return coverage.git(*args, root=tmp)

            git('init', '-q', '-b', 'main')
            git('config', 'user.email', 'ci@example.invalid')
            git('config', 'user.name', 'Fixture')
            git('commit', '--allow-empty', '-qm', 'base')
            base = git('rev-parse', 'HEAD')
            Path(tmp, 'file').write_text('topic')
            git('add', '.')
            git('commit', '-qm', 'topic')
            head, tree = git('rev-parse', 'HEAD'), git('rev-parse', 'HEAD^{tree}')
            plan.update(head=head, base=base, tree=tree)
            self.api.info[20]['head_sha'] = head
            correct = git('commit-tree', tree, '-p', base, '-p', head, '-m', 'merge')
            reversed_parents = git('commit-tree', tree, '-p', head, '-p', base, '-m', 'reversed')
            wrong_tree = git('commit-tree', base + '^{tree}', '-p', base, '-p', head, '-m', 'different')
            with patch.object(coverage, 'selection_for', return_value=plan):
                for checkout in (correct, 'd' * 40, reversed_parents, wrong_tree, head, tree):
                    with self.subTest(checkout=checkout), patch.dict(plan, checkout=checkout):
                        credits = coverage.find_carried(self.api, self.plan, 'feature/fix', self.inventories, tmp)
                        self.assertEqual('integration shard 27/27' in credits, checkout in (correct, 'd' * 40))

    def test_selected_success_looks_through_only_proven_evidence(self):
        plan = self.selected_between()
        db = 'integration shard 27/27'
        with patch.object(coverage, 'selection_for', return_value=plan.copy()), \
                patch.object(coverage, 'selected_merge_matches', side_effect=lambda p, _: p['tree'] == 'c' * 40):
            placeholder = dict(self.job(20, 'preflight'), name='browser shard 1/0', id=2096)
            self.api.jobs[20].append(placeholder)
            with patch.dict(placeholder, runner_id=123):
                self.assertNotIn(db, self.credits())
            all_credits = self.credits()
            self.assertEqual(set(all_credits), set(self.units))
            self.assertEqual({ref['run'] for ref in all_credits.values()}, {10})
            for target, changes in [(plan, {'scope': 'full'}), (plan, {'contract': 'other'}),
                                    (plan, {'tree': 'f' * 40}), (plan, {'pr': 5}),
                                    (plan, {'reason': 'forged'}), (plan, {'carried': {}}),
                                    (self.api.final[20], {'attempt': 2}),
                                    (self.job(20, 'browser'), {'conclusion': 'failure'})]:
                with self.subTest(changes=changes), patch.dict(target, changes):
                    self.assertNotIn(db, self.credits())
            with patch.dict(self.api.final, {}, clear=True):
                self.assertNotIn(db, self.credits())
            self.api.records.pop(10)
            self.assertEqual(self.credits(), {})

    def test_skipped_preflight_expression_and_selected_browser_jobs(self):
        plan = self.selected_between()
        db = 'integration shard 16/27'
        # Actual /jobs names for skipped jobs in #177, run 49143827807.
        skipped = self.job(20, 'preflight')
        skipped['name'] = "github.event_name == 'workflow_dispatch' && 'diagnostic preflight' || 'preflight'"
        with patch.object(coverage, 'selection_for', return_value=plan), \
                patch.object(coverage, 'selected_merge_matches', return_value=True):
            self.assertEqual(self.credits()[db]['run'], 10)
            with patch.dict(skipped, conclusion='success', runner_id=999):
                self.assertNotIn(db, self.credits())
            with patch.dict(skipped, name='other skipped job'):
                self.assertNotIn(db, self.credits())
            plan.update(browser_files=['case1.spec.ts'], browser_shards=1)
            self.assertNotIn(db, self.credits())
            browser = dict(self.job(20, 'quality'), name='browser shard 1/1', id=2080)
            self.api.jobs[20].append(browser)
            self.assertEqual(self.credits()[db]['run'], 10)
            with patch.dict(browser, runner_id=None):
                self.assertNotIn(db, self.credits())

    def test_new_attempt_after_integration_blocks_final_evidence_and_main_reuse(self):
        plan = self.selected_between()
        name = 'integration shard 1/27'
        # C actually ran preflight, only the DB slot is inherited from A.
        candidate = dict(self.plan, carried={name: dict(run=10, job=self.job(10, name)['id'])},
                         coverage_attempt=1)
        self.api.records[30] = dict(attempt=1, plan=candidate, inventories=self.inventories)
        self.api.jobs[30] = [dict(self.job(10, 'quality'), name=n, id=i)
                             for i, n in enumerate(['quality', 'browser', 'integration',
                                                   *(n for n in self.units if n != name)], 3000)]
        self.api.info[30] = dict(self.api.info[10], id=30, created_at=datetime.now(timezone.utc).isoformat(),
                                 run_attempt=1, status='completed', conclusion='success')
        self.api.final[30] = dict(schema=2, attempt=1, plan=candidate)
        results = {n: 'success' for n in ('quality', 'preflight', 'integration', 'browser-shard', 'integration-shard')}
        with patch.object(coverage, 'selection_for', return_value=plan), \
                patch.object(coverage, 'selected_merge_matches', side_effect=lambda p, _: p['tree'] == 'c' * 40):
            for kind in ('integration', 'browser'):
                policy.gate(candidate, kind, results, self.api, {'GITHUB_RUN_ID': '30'})
            self.api.jobs[20].append(dict(self.job(20, 'integration shard 16/27'),
                                          run_attempt=2, id=2999, conclusion='failure'))
            for kind in ('browser', 'integration'):
                with self.assertRaisesRegex(ValueError, 'previous DB'):
                    policy.gate(candidate, kind, results, self.api, {'GITHUB_RUN_ID': '30'})
            self.api.info[20].update(run_attempt=2, conclusion='failure')
            self.api.pr.update(merged_at=self.api.info[30]['created_at'], merge_commit_sha='merged')
            with patch.object(policy, 'git', return_value='base head'), \
                    patch.object(policy, 'selection_for', return_value=candidate), \
                    self.assertRaisesRegex(ValueError, 'previous DB'):
                policy.find_reuse(dict(self.plan, checkout='merged'), self.api)

    def browser_between(self):
        prior = self.selected_between()
        prior.update(integration_filter='', integration_shards=0, browser_files=[], browser_shards=48)
        self.api.jobs[20] = [j for j in self.api.jobs[20] if not j['name'].startswith('integration shard')]
        self.api.jobs[20].extend(dict(self.job(10, name), id=2100+i)
                                 for i, name in enumerate(policy.job_names(prior, 'browser')))
        return prior

    def test_selected_browser_failure_cannot_hide_in_a_reused_preflight_or_moved_slot(self):
        self.browser_between()
        self.api.final.clear()
        self.api.info[20]['conclusion'] = 'failure'
        self.job(20, 'browser')['conclusion'] = 'failure'
        db = set(policy.job_names(self.plan, 'integration'))
        web = self.job(20, 'browser shard 1/48')
        for outcome in ('failure', 'cancelled', 'timed_out', None):
            for name in ('browser shard 1/48', 'browser shard 1/3'):
                with self.subTest(outcome=outcome, name=name), patch.dict(web, name=name, conclusion=outcome):
                    self.assertEqual(set(self.credits()), db)
        self.api.jobs[20] = [self.job(20, 'quality'), self.job(20, 'browser'), self.job(20, 'integration')]
        self.assertEqual(set(self.credits()), db)
        web['conclusion'] = 'failure'
        self.api.jobs[20].append(web)
        self.add_source(25)
        self.api.jobs[25] = [self.job(25, 'quality'), self.job(25, web['name'])]
        self.declare_carried(25, self.units.keys() - {j['name'] for j in self.api.jobs[25]})
        self.assertEqual(set(self.credits()), db | {web['name']})

    def test_missing_selected_manifest_never_lets_partial_other_slots_cover_an_earlier_green(self):
        self.browser_between()
        self.api.final.clear()
        self.api.info[20].update(conclusion='cancelled')
        unaffected = set(policy.job_names(self.plan, 'integration'))
        claims = {n: dict(run=10, job=self.job(10, n)['id']) for n in ('preflight', 'browser shard 48/48')}
        keep = [self.job(20, n) for n in ('quality', 'preflight', 'integration')]
        for denominator in (3, 48):
            partial = [dict(self.job(20, f'browser shard {i}/48'), name=f'browser shard {i}/{denominator}')
                       for i in (1, 2)]
            for extra in ([], [dict(self.job(20, 'browser'), conclusion=None)],
                          [dict(self.job(20, 'browser'), status='in_progress')],
                          [dict(self.job(20, 'browser'), runner_id=None)],
                          [dict(self.job(20, 'browser'), run_attempt=2, conclusion='cancelled')]):
                rows = keep + partial + extra
                with (self.subTest(denominator=denominator, gate=extra), patch.dict(self.api.jobs, {20: rows}),
                      patch.dict(self.api.info[20], run_attempt=max(job['run_attempt'] for job in rows))):
                    self.assertEqual(set(self.credits()), unaffected)
                    self.assertFalse(coverage.find_carried(self.api, self.plan, 'topic', self.inventories, claims=claims))

    def test_full_unknown_gate_and_absent_dispatch_only_preserve_proven_jobs(self):
        self.add_source(20)
        name = 'browser shard 48/48'
        self.api.jobs[20].remove(self.job(20, name))
        self.assertEqual(self.units.keys() - self.credits().keys(), {name})
        self.api.jobs[20].append(dict(self.job(20, 'quality'), id=2097, name='browser', conclusion=None))
        self.assertEqual(self.units.keys() - self.credits().keys(), {name})
        self.api.jobs[20].remove(self.job(20, 'preflight'))
        self.assertEqual(self.units.keys() - self.credits().keys(), {name, 'preflight'})

    def test_browser_new_attempt_rechecked_at_both_gates_and_main(self):
        self.browser_between()
        name = 'browser shard 48/48'
        candidate = dict(self.plan, carried={name: dict(run=10, job=self.job(10, name)['id'])},
                         coverage_attempt=1)
        self.api.records[30] = dict(attempt=1, plan=candidate, inventories=self.inventories)
        self.api.jobs[30] = [dict(self.job(10, 'quality'), name=n, id=i)
                             for i, n in enumerate(['quality', 'browser', 'integration',
                                                   *(n for n in self.units if n != name)], 3000)]
        self.api.info[30] = dict(self.api.info[10], id=30, created_at=datetime.now(timezone.utc).isoformat(),
                                 run_attempt=1, status='completed', conclusion='success')
        self.api.final[30] = dict(schema=2, attempt=1, plan=candidate)
        results = {n: 'success' for n in ('quality', 'preflight', 'integration', 'browser-shard', 'integration-shard')}
        prior = self.api.final[20]['plan']
        with patch.object(coverage, 'selection_for', return_value=prior), \
                patch.object(coverage, 'selected_merge_matches', return_value=True):
            for kind in coverage.SUITES:
                policy.gate(candidate, kind, results, self.api, {'GITHUB_RUN_ID': '30'})
            self.api.jobs[20].append(dict(self.job(20, 'browser shard 1/48'),
                                          run_attempt=2, id=2999, conclusion='cancelled'))
            self.api.info[20].update(run_attempt=2, conclusion='failure')
            for kind in coverage.SUITES:
                with self.assertRaisesRegex(ValueError, 'previous'):
                    policy.gate(candidate, kind, results, self.api, {'GITHUB_RUN_ID': '30'})
            self.api.pr.update(merged_at=self.api.info[30]['created_at'], merge_commit_sha='merged')
            with patch.object(policy, 'git', return_value='base head'), \
                    patch.object(policy, 'selection_for', return_value=candidate), \
                    self.assertRaisesRegex(ValueError, 'previous'):
                policy.find_reuse(dict(self.plan, checkout='merged'), self.api)

    def test_failed_cancelled_unallocated_and_changed_shards_run_on_new_candidate(self):
        self.add_source(20)
        self.job(20, 'browser shard 1/48')['conclusion'] = 'failure'
        self.job(20, 'browser shard 2/48')['conclusion'] = 'cancelled'
        self.job(20, 'integration shard 2/27')['runner_id'] = None
        self.delta[20] = dict(browser_files=['case3.spec.ts'], browser_shards=1, integration_shards=0)
        self.api.records[20]['inventories']['browser'][4] = coverage.inventory_part(['old-id'], ['case4.spec.ts'])
        expected = {'browser shard 1/48', 'browser shard 2/48', 'browser shard 3/48',
                    'browser shard 4/48', 'integration shard 2/27'}
        carried = self.credits()
        self.assertEqual(set(self.units) - carried.keys(), expected)
        output = policy.plan_outputs(dict(self.plan, carried=carried), {'pull_request': {'head': {}}}, {})
        self.assertEqual([r['shard'] for r in output['browser_matrix']], [1, 2, 3, 4])
        self.assertEqual([r['shard'] for r in output['integration_matrix']], [2])
        self.assertFalse(output['run_preflight'])

    def test_inherited_slots_bind_to_the_actual_run_that_executed_them(self):
        self.add_source(20)
        self.api.jobs[20] = [self.job(20, 'quality'), self.job(20, 'browser shard 4/48')]
        self.declare_carried(20, self.units.keys() - {j['name'] for j in self.api.jobs[20]})
        self.delta[10] = dict(browser_files=[], browser_shards=0, integration_shards=4, integration_filter='^Test1$')
        got = self.credits()
        self.assertNotIn('integration shard 1/27', got)
        self.assertEqual(got['browser shard 4/48']['run'], 20)
        self.assertEqual(got['browser shard 1/48']['run'], 10)
        self.assertEqual(got['preflight']['run'], 10)

    def test_newer_failure_from_a_different_partition_reopens_its_layer(self):
        self.add_source(20)
        self.declare_carried(20, policy.job_names(self.plan, 'integration'))
        self.api.jobs[20] = [self.job(20, 'quality'),
                             dict(self.job(20, 'browser shard 1/48'), name='browser shard 1/2', conclusion='failure')]
        self.assertEqual(set(self.credits()), {f'integration shard {n}/27' for n in range(1, 28)})

    def test_historical_matrices_never_cover_the_current_matrix(self):
        previous = self.api.records[10]
        for total in (9, 10, 18):
            with self.subTest(shards=total):
                previous['plan'].update(contract='previous-contract', integration_shards=total)
                previous['inventories']['integration'] = self.inventories['integration'][:total + 1]
                names = (['quality', 'preflight'] + policy.job_names(previous['plan'], 'integration')
                         + policy.job_names(previous['plan'], 'browser'))
                historical = [dict(self.job(10, 'quality'), name=n, id=1000 + i)
                              for i, n in enumerate(names)]
                with self.assertRaisesRegex(ValueError, 'incomplete full shard inventory'):
                    coverage.inventory_units(previous['inventories'])
                with patch.dict(self.api.jobs, {10: historical}):
                    self.assertFalse(self.credits())

    def test_last_shard_must_match_the_source_quality_attempt_and_latest_result(self):
        name = 'integration shard 27/27'
        self.assertEqual(len(self.units), 76)
        self.assertEqual(set(self.credits()), set(self.units))
        self.api.info[10]['run_attempt'] = 2
        self.api.records[10]['attempt'] = self.api.records[10]['plan']['coverage_attempt'] = 2
        for job in self.api.jobs[10]:
            if job['name'] != name:
                job['run_attempt'] = 2
        self.assertEqual(self.units.keys() - self.credits().keys(), {name})
        self.api.jobs[10].append(dict(self.job(10, name), run_attempt=2, id=2001))
        self.assertEqual(self.credits()[name], dict(run=10, job=2001))
        self.api.info[10]['run_attempt'] = 3
        self.api.jobs[10].append(dict(self.job(10, name), run_attempt=3, id=3001, conclusion='failure'))
        self.assertEqual(self.units.keys() - self.credits().keys(), {name})

    def test_other_pr_fork_contract_missing_jobs_and_diagnostic_have_no_credit(self):
        for field, value in [('pr', 2), ('contract', 'changed'), ('scope', 'selected'), ('ref', 'refs/heads/main')]:
            with self.subTest(field=field), patch.dict(self.api.records[10]['plan'], {field: value}):
                self.assertFalse(self.credits())
        for field, value in [('event','workflow_dispatch'), ('head_repository', {'full_name': 'fork/repo'}),
                             ('path','another.yml'), ('id',31), ('pull_requests',[{'number': 2}])]:
            with self.subTest(field=field), patch.dict(self.api.info[10], {field: value}):
                self.assertFalse(self.credits())
        with patch.dict(self.api.records[10], attempt=2):
            self.assertFalse(self.credits())
        with patch.object(coverage, 'checkpoint', return_value=None):
            self.assertFalse(self.credits())
        self.job(10, 'quality')['conclusion'] = 'failure'
        self.assertFalse(self.credits())

    def test_shared_runtime_changes_require_every_slot_and_preflight(self):
        self.delta[10] = full('shared source')
        self.assertFalse(self.credits())
        self.delta[10] = dict(integration_shards=0, browser_shards=1, browser_files=['case0.spec.ts'])
        self.assertEqual(set(self.units) - self.credits().keys(), {'preflight'})

    def test_light_quality_checks_both_merge_trees_after_a_docs_only_push(self):
        previous = 'a' * 40
        self.api.info[10]['head_sha'] = self.api.records[10]['plan']['head'] = previous
        with patch.object(coverage, 'selection_for', return_value={'scope': 'docs'}):
            record, source = coverage.documentation_checkpoint(self.api, self.plan, previous, Path('.'))
            self.assertEqual(record['inventories'], self.inventories)
            self.assertEqual(source['job'], self.job(10, 'quality')['id'])
            self.delta[10] = full('new migration on base')
            self.assertIsNone(coverage.documentation_checkpoint(self.api, self.plan, previous, Path('.')))
        with patch.object(coverage, 'selection_for', return_value={'scope': 'selected'}):
            self.assertIsNone(coverage.documentation_checkpoint(self.api, self.plan, previous, Path('.')))

    def test_earlier_sources_must_have_one_pr_one_job_and_one_artifact(self):
        self.add_source(20)
        old = self.api.info[20]
        plan = self.api.records[20]['plan']
        prior = old['head_sha'] = plan['head'] = 'a' * 40
        quality = self.job(20, 'quality')
        self.api.records[30] = dict(attempt=1, inventories=self.inventories,
                                    plan=dict(self.plan, coverage_attempt=1, carried={},
                                              quality_source=dict(run=20, job=quality['id'])))
        current = self.api.records[30]['plan']
        with patch.object(coverage, 'selection_for', return_value={'scope': 'docs'}):
            coverage.verify_carried(self.api, current, [], verify_quality=True)
            for owners in ([{'number': 4}, {'number': 9}], [{'number': 9}, {'number': 4}]):
                with patch.dict(old, pull_requests=owners):
                    with self.assertRaises(ValueError):
                        coverage.documentation_checkpoint(self.api, self.plan, prior, Path('.'))
                    with self.assertRaises(ValueError):
                        coverage.verify_carried(self.api, current, [], verify_quality=True)
            with patch.dict(self.api.info, {21: dict(old, pull_requests=[{'number': 9}])}):
                with self.assertRaises(ValueError):
                    coverage.documentation_checkpoint(self.api, self.plan, prior, Path('.'))
            for extra in (dict(quality, conclusion='failure'), dict(quality, id=2099)):
                with patch.dict(self.api.jobs, {20: self.api.jobs[20] + [extra]}):
                    self.assertFalse(self.credits())
                    with self.assertRaises(ValueError):
                        coverage.verify_carried(self.api, current, [], verify_quality=True)
            original = self.api.pages

            def duplicate_artifact(path, key):
                rows = original(path, key)
                if 'runs/20/artifacts' in path:
                    rows.append(dict(rows[0], expired=True))
                return rows

            with patch.object(self.api, 'pages', side_effect=duplicate_artifact):
                self.assertFalse(self.credits())
                with self.assertRaises(ValueError):
                    coverage.verify_carried(self.api, current, [], verify_quality=True)

    def test_quality_only_requires_visible_attempts_at_lookup_and_both_gates(self):
        self.add_source(20)
        self.add_source(30)
        old = self.api.info[10]
        prior = old['head_sha'] = self.api.records[10]['plan']['head'] = 'a' * 40
        followup = self.api.info[20]['head_sha'] = self.api.records[20]['plan']['head'] = 'b' * 40
        source = dict(run=10, job=self.job(10, 'quality')['id'])
        self.api.records[20]['plan']['quality_source'] = source
        current = self.api.records[30]['plan']
        current.update(quality_source=source)
        self.api.jobs[30].extend(dict(self.job(30, 'quality'), name=n, id=4000+i)
                                 for i, n in enumerate(coverage.SUITES))
        now = datetime.now(timezone.utc).isoformat()
        self.api.info[30].update(created_at=now, run_attempt=1, status='completed', conclusion='success')
        self.api.final[30] = dict(schema=2, attempt=1, plan=current)
        self.api.pr = dict(number=4, state='open', draft=False, merged_at=now, merge_commit_sha='merged',
                           base=dict(ref='main', sha='base'),
                           head=dict(ref='feature', repo=dict(full_name='owner/repo'), sha='head'))
        push = dict(self.plan, checkout='merged', scope='reuse', event='push', run_id='40', ref='refs/heads/main',
                    browser_shards=0, integration_shards=0)
        retry = dict(self.job(10, 'preflight'), id=5010, run_attempt=2)
        with (patch.object(coverage, 'selection_for', return_value={'scope': 'docs'}),
              patch.object(policy, 'git', return_value='base head'),
              patch.object(policy, 'selection_for', return_value=current)):
            push.update(policy.find_reuse(push, self.api))
            self.assertEqual(push['reuse_run'], '30')
            for attempt, extra, valid in [(2, [], False), (None, [], False), (3, [dict(retry, run_attempt=3)], False),
                                          (1, [retry], False), (2, [dict(retry, runner_id=None)], False),
                                          (2, [retry], True)]:
                with (self.subTest(attempt=attempt, valid=valid, jobs=len(extra)),
                      patch.dict(old, run_attempt=attempt),
                      patch.dict(self.api.jobs, {10: self.api.jobs[10] + extra})):
                    for head in (prior, followup):
                        with self.subTest(previous=head):
                            if valid:
                                match = coverage.documentation_checkpoint(self.api, self.plan, head, Path('.'))
                                self.assertEqual(match[1], source)
                            else:
                                with self.assertRaises(ValueError):
                                    coverage.documentation_checkpoint(self.api, self.plan, head, Path('.'))
                    with self.subTest(step='schedule'), tempfile.TemporaryDirectory() as folder:
                        for kind, parts in self.inventories.items():
                            Path(folder, f'ci-{kind}.json').write_text(json.dumps(parts))
                        env = dict(RUNNER_TEMP=folder, GITHUB_RUN_ATTEMPT='1')
                        event = dict(pull_request=self.api.pr)
                        if valid:
                            policy.schedule(current, event, env, self.api)
                        else:
                            with self.assertRaises(ValueError):
                                policy.schedule(current, event, env, self.api)
                    for plan, result in ((current, 'success'), (push, 'skipped')):
                        results = dict(quality='success', integration='success', preflight=result,
                                       **{'integration-shard': result, 'browser-shard': result})
                        for kind in coverage.SUITES:
                            with self.subTest(event=plan['event'], gate=kind):
                                env = {'GITHUB_RUN_ID': plan['run_id']}
                                if valid:
                                    policy.gate(plan, kind, results, self.api, env)
                                else:
                                    with self.assertRaises(ValueError):
                                        policy.gate(plan, kind, results, self.api, env)

    def test_source_change_between_job_and_record_reads_invalidates_quality_and_credits(self):
        old = self.api.info[10]
        prior = old['head_sha'] = self.api.records[10]['plan']['head'] = 'a' * 40
        plan = dict(self.plan, coverage_attempt=1, carried={}, quality_source=dict(run=10, job=1000))
        self.api.records[30] = dict(attempt=1, inventories=self.inventories, plan=plan)
        for change in (dict(run_attempt=2), dict(pull_requests=[dict(number=9)]), dict(head_sha='changed')):
            with (self.subTest(change=change), patch.object(coverage, 'selection_for', return_value={'scope': 'docs'}),
                  patch.object(self.api, 'json', side_effect=[dict(old, **change), dict(old, **change),
                                                            old, dict(old, **change)])):
                with self.assertRaises(ValueError):
                    coverage.documentation_checkpoint(self.api, self.plan, prior, Path('.'))
                with self.assertRaises(ValueError):
                    self.credits()
                with self.assertRaises(ValueError):
                    coverage.verify_carried(self.api, plan, [], verify_quality=True)

    def test_multiple_docs_pushes_reference_the_original_runtime_quality(self):
        self.add_source(20)
        previous = 'a' * 40
        self.api.info[20]['head_sha'] = self.api.records[20]['plan']['head'] = previous
        source = {'run': 10, 'job': self.job(10, 'quality')['id']}
        self.api.records[20]['plan']['quality_source'] = source
        with patch.object(coverage, 'selection_for', return_value={'scope': 'docs'}):
            actual, ref = coverage.documentation_checkpoint(self.api, self.plan, previous, Path('.'))
            self.assertEqual((actual, ref), (self.api.records[10], source))

    def test_full_rerun_then_partial_retry_must_show_real_jobs_after_quality(self):
        self.add_source(20)
        record = self.api.records[20]
        record.update(attempt=2)
        record['plan'].update(quality_attempt=2, coverage_attempt=2)
        info = self.api.info[20]
        info.update(run_attempt=2)
        old = self.api.jobs[20]
        retry = [dict(j, id=j['id'] + 5000, run_attempt=2) for j in old]
        self.api.jobs[20] = old + retry
        for name in ('preflight', 'browser shard 2/48', 'integration shard 3/27'):
            failed = next(j for j in retry if j['name'] == name)
            with self.subTest(name=name), patch.dict(failed, conclusion='failure'):
                self.assertEqual(self.units.keys() - self.credits().keys(), {name})
                info.update(run_attempt=3)
                passed = dict(failed, run_attempt=3, id=9999, conclusion='success')
                self.api.jobs[20].append(passed)
                self.assertEqual(self.credits()[name], dict(run=20, job=9999))
                with patch.dict(passed, runner_id=None):
                    self.assertNotIn(name, self.credits())
                self.api.jobs[20].pop()
                self.assertFalse(self.credits())
                info.update(run_attempt=2)
            with patch.dict(self.api.jobs, {20: old + [j for j in retry if j != failed]}):
                self.assertNotIn(name, self.credits())
            with patch.dict(self.job(20, name), conclusion='failure'):
                self.assertEqual(self.credits()[name]['job'], failed['id'])
        with patch.dict(record['plan'], carried={'preflight': dict(run=10, job=1001)}):
            self.assertFalse(self.credits())

    def test_main_gates_bind_full_rebuild_then_partial_retry_until_the_last_gate(self):
        now = datetime.now(timezone.utc).isoformat()
        self.api.pr = dict(number=4, merged_at=now, merge_commit_sha='merged', base={'ref': 'main'},
                           head={'ref': 'feature/fix', 'repo': {'full_name': 'owner/repo'}, 'sha': 'head'})
        self.add_source(30)
        info = self.api.info[30]
        info.update(created_at=now, run_attempt=3, status='completed', conclusion='success')
        plan = self.api.records[30]['plan']
        plan.update(coverage_attempt=2, quality_attempt=2, fresh_full=True)
        self.api.records[30]['attempt'] = 2
        self.api.final[30] = dict(schema=2, attempt=3, plan=plan)
        name = 'browser shard 2/48'
        old = self.api.jobs[30]
        rebuilt = [dict(j, run_attempt=2, id=j['id'] + 1000) for j in old]
        rebuilt.extend(dict(rebuilt[0], name=n, id=5000+i) for i, n in enumerate(coverage.SUITES))
        failed = next(j for j in rebuilt if j['name'] == name)
        failed.update(conclusion='failure')
        retry = dict(failed, id=6000, run_attempt=3, conclusion='success')
        self.api.jobs[30] = old + rebuilt + [retry, dict(retry, id=6001, name='browser')]
        push = dict(self.plan, checkout='merged', scope='reuse', event='push', run_id='40', ref='refs/heads/main',
                    browser_shards=0, integration_shards=0)
        result = dict(quality='success', integration='success', preflight='skipped',
                      **{'integration-shard': 'skipped', 'browser-shard': 'skipped'})
        with patch.object(policy, 'git', return_value='base head'), patch.object(policy, 'selection_for', return_value=plan):
            push.update(policy.find_reuse(push, self.api))
            self.assertEqual((push['reuse_run'], push['reuse_attempt']), ('30', 3))
            placeholder = dict(retry, name='browser shard 1/0', runner_id=None, conclusion='skipped')
            for partial in ([retry], [placeholder]):
                with (self.subTest(last=partial[0]['name']), patch.dict(failed, conclusion='success'),
                      patch.dict(self.api.jobs, {30: old + rebuilt + partial})):
                    with self.assertRaises(ValueError):
                        policy.find_reuse(push, self.api)
                    for kind in coverage.SUITES:
                        with self.assertRaises(ValueError):
                            policy.gate(push, kind, result, self.api, {'GITHUB_RUN_ID': '40'})
            for kind in coverage.SUITES:
                policy.gate(push, kind, result, self.api, {'GITHUB_RUN_ID': '40'})
                for changes in (dict(id=7777), dict(runner_id=None), dict(conclusion='cancelled')):
                    with patch.dict(retry, changes), self.assertRaises(ValueError):
                        policy.gate(push, kind, result, self.api, {'GITHUB_RUN_ID': '40'})
                without = [j for j in self.api.jobs[30] if j['name'] != name or j['run_attempt'] == 1]
                with patch.dict(self.api.jobs, {30: without}), self.assertRaises(ValueError):
                    policy.gate(push, kind, result, self.api, {'GITHUB_RUN_ID': '40'})
                with patch.dict(self.api.final[30], attempt=4), patch.dict(info, run_attempt=4), self.assertRaises(ValueError):
                    policy.gate(push, kind, result, self.api, {'GITHUB_RUN_ID': '40'})

    def test_only_preflight_after_full_credits_requires_real_job_through_main(self):
        self.api.pr = dict(number=4, state='open', draft=False, base=dict(ref='main', sha='base'),
                           head=dict(ref='feature/fix', repo=dict(full_name='owner/repo'), sha='head'))
        self.job(10, 'preflight')['conclusion'] = 'failure'
        carried = self.credits()
        self.assertEqual(self.units.keys() - carried.keys(), {'preflight'})
        self.add_source(30)
        candidate = self.api.records[30]['plan']
        candidate.update(carried=carried, quality_attempt=1)
        timestamp = datetime.now(timezone.utc).isoformat()
        self.api.info[30].update(created_at=timestamp, run_attempt=1, status='completed', conclusion='success')
        self.api.pr.update(merged_at=timestamp, merge_commit_sha='merged')
        self.api.final[30] = dict(schema=2, attempt=1, plan=candidate)
        early, quality = self.job(30, 'preflight'), self.job(30, 'quality')
        gates = [quality, dict(quality, name='integration', id=8000), dict(quality, name='browser', id=8001)]
        results = dict(quality='success', preflight='success', integration='success',
                       **{'integration-shard': 'skipped', 'browser-shard': 'skipped'})
        with patch.object(policy, 'git', return_value='base head'), patch.object(policy, 'selection_for', return_value=candidate):
            for rows in ([], [dict(early, runner_id=None)], [dict(early, conclusion='failure')], [early]):
                with self.subTest(rows=rows), patch.dict(self.api.jobs, {30: gates + rows}):
                    for kind in coverage.SUITES:
                        if rows == [early]:
                            policy.gate(candidate, kind, results, self.api, {'GITHUB_RUN_ID': '30'})
                        else:
                            with self.assertRaises(ValueError):
                                policy.gate(candidate, kind, results, self.api, {'GITHUB_RUN_ID': '30'})
                    if rows == [early]:
                        self.assertEqual(policy.find_reuse(dict(self.plan, checkout='merged'), self.api)['reuse_run'], '30')
                    else:
                        with self.assertRaises(ValueError):
                            policy.find_reuse(dict(self.plan, checkout='merged'), self.api)
            self.add_source(31)
            self.api.info[31].update(run_attempt=1, status='completed', conclusion='failure')
            self.assertFalse(policy.find_reuse(dict(self.plan, checkout='merged'), self.api))

    def test_quality_rerun_cannot_resurrect_receipts_from_before_this_run(self):
        event = dict(pull_request=dict(head=dict(repo={'full_name': 'owner/repo'}, ref='topic')))
        self.add_source(30)
        self.job(30, 'browser shard 2/48')['conclusion'] = 'failure'
        with tempfile.TemporaryDirectory() as folder:
            for kind, parts in self.inventories.items():
                Path(folder, f'ci-{kind}.json').write_text(json.dumps(parts))
            output = policy.schedule(self.plan, event, dict(RUNNER_TEMP=folder, GITHUB_RUN_ATTEMPT='2'), self.api)
            self.assertEqual(output['plan']['coverage_attempt'], 2)
            self.assertFalse(output['plan']['carried'])
            self.assertEqual((len(output['integration_matrix']), len(output['browser_matrix'])), (27, 48))
            self.assertTrue(output['run_preflight'])

    def test_explicit_fresh_full_schedules_all_jobs_with_existing_green_evidence(self):
        event = dict(pull_request=dict(head=dict(repo={'full_name': 'owner/repo'}, ref='feature/fix')))
        with tempfile.TemporaryDirectory() as folder:
            for kind, parts in self.inventories.items():
                Path(folder, f'ci-{kind}.json').write_text(json.dumps(parts))
            outputs = policy.schedule(dict(self.plan, fresh_full=True), event,
                                      dict(RUNNER_TEMP=folder, GITHUB_RUN_ATTEMPT='1',
                                           CI_FULL_PR_HEAD=self.plan['head']), self.api)
        self.assertFalse(outputs['plan']['carried'])
        self.assertEqual((len(outputs['integration_matrix']), len(outputs['browser_matrix'])), (27, 48))
        self.assertTrue(outputs['run_preflight'])

    def test_browser_approval_does_not_hold_integration_or_preflight(self):
        event = dict(pull_request=dict(head=dict(repo={'full_name': 'owner/repo'}, ref='topic')))
        with tempfile.TemporaryDirectory() as folder:
            for kind, parts in self.inventories.items():
                Path(folder, f'ci-{kind}.json').write_text(json.dumps(parts))
            env = dict(RUNNER_TEMP=folder, GITHUB_RUN_ATTEMPT='1', CI_FULL_PR_HEAD='older-head')
            # Approval for the browser suite must preserve verified DB work.
            db_job = 'integration shard 1/27'
            with patch.object(coverage, 'find_carried', return_value={db_job: self.job(10, db_job)}):
                result = policy.schedule(self.plan, event, dict(env, CI_FULL_BROWSER_HEAD=self.plan['head']), self.api)
                self.assertTrue(result['run_browser'])
                self.assertEqual(len(result['integration_matrix']), 26)
            for carried in ({}, {'preflight': self.job(10, 'preflight')},
                            {'integration shard 1/27': self.job(10, 'integration shard 1/27')},
                            {'browser shard 1/48': self.job(10, 'browser shard 1/48')}):
                with self.subTest(carried=carried), patch.object(coverage, 'find_carried', return_value=carried):
                    result = policy.schedule(dict(self.plan, remote_browser=False), event, env, self.api)
                    self.assertTrue(result['run_integration'])
                    self.assertEqual(result['run_preflight'], 'preflight' not in carried)
                    self.assertFalse(result['run_browser'])
                    self.assertEqual(len(result['integration_matrix']), 27 - int('integration shard 1/27' in carried))

    def test_db_only_preflight_cannot_cover_requested_chromium(self):
        self.api.records[10]['plan']['remote_browser'] = False
        self.api.jobs[10] = [job for job in self.api.jobs[10] if 'browser shard' not in job['name']]
        self.assertEqual(set(self.credits()), {n for n in self.units if n.startswith('integration shard')})
        self.plan['remote_browser'] = False
        self.assertEqual(set(self.credits()), {n for n in self.units if 'integration' in self.units[n]})

    def test_forged_omission_is_rejected_by_the_gate(self):
        credits = self.credits()
        self.api.records[30] = dict(attempt=1, plan=dict(self.plan, carried={}, coverage_attempt=1),
                                    inventories=self.inventories)
        with self.assertRaisesRegex(ValueError, 'current quality'):
            coverage.verify_carried(self.api, dict(self.plan, carried=credits, coverage_attempt=1), self.units)

    def test_journey_uses_transitive_entry_files_and_detects_global_setup(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            folder = root / 'tests/e2e'
            folder.mkdir(parents=True)
            (folder/'grade-journey.ts').touch()
            (folder/'helper.ts').write_text("export * from './grade-journey'")
            (folder/'a.spec.ts').write_text("import('./helper')")
            (folder/'b.spec.ts').write_text("import './grade-journey'")
            (folder/'nested').mkdir()
            (folder/'nested/a.spec.ts').write_text("import '../grade-journey.js'")
            path = 'tests/e2e/grade-journey.ts'
            self.assertEqual(journey_consumers(path, root), {'a.spec.ts', 'b.spec.ts', 'nested/a.spec.ts'})
            (folder/'runtime-setup.ts').write_text("require('./helper')")
            self.assertFalse(journey_consumers(path, root))


class MergeTreeTests(unittest.TestCase):
    def test_reconstructed_merge_and_new_base_use_actual_content(self):
        isolate_git(self)
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp) / 'origin'
            repo.mkdir()
            git = lambda *args: coverage.git(*args, root=repo)
            git('init', '-q', '-b', 'main')
            git('config', 'user.email', 'ci@example.invalid')
            git('config', 'user.name', 'Fixture')
            (repo / '.github').mkdir()
            (repo / coverage.POLICY).write_bytes((coverage.ROOT / coverage.POLICY).read_bytes())
            git('add', '.')
            git('commit', '-qm', 'base')
            git('branch', 'topic')
            (repo / 'docs').mkdir()
            (repo / 'docs/base.md').write_text('base changes before the topic merges')
            git('add', '.')
            git('commit', '-qm', 'main')
            base = git('rev-parse', 'HEAD')
            git('checkout', '-q', 'topic')
            (repo / 'go.mod').write_text('shared runtime')
            git('add', '.')
            git('commit', '-qm', 'feature')
            head = git('rev-parse', 'HEAD')
            prior = dict(base=base, head=head, tree=git('merge-tree', '--write-tree', base, head))
            git('checkout', '-q', 'main')
            (repo / 'docs/base.md').write_text('only documentation advanced')
            git('commit', '-qam', 'new main')
            git('merge', '-q', '--no-ff', '-m', 'current candidate', head)
            current = dict(tree=git('rev-parse', 'HEAD^{tree}'))
            clone = Path(tmp) / 'fresh'
            subprocess.run(['git', 'clone', '--quiet', '--no-local', str(repo), str(clone)], cwd=tmp, check=True)
            self.assertNotEqual(subprocess.run(['git', 'cat-file', '-e', prior['tree']], cwd=clone).returncode, 0)
            self.assertEqual(coverage.delta_from(prior, current, clone)['scope'], 'docs')
            (clone / 'go.mod').write_text('new shared change')
            coverage.git('add', 'go.mod', root=clone)
            self.assertEqual(coverage.delta_from(prior, dict(tree=coverage.git('write-tree', root=clone)), clone)['scope'], 'full')
