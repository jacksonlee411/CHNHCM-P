"""Reconcile the published timing groups with the numerical obligations in plan 143."""
import argparse
import csv
import math
import sys
from collections import Counter, defaultdict
from pathlib import Path

from tree_scope_targets import limits
from stage143 import stage_target_ms


def obligations():
    subtree = ('start-large', 'resolve-large', 'start-path', 'resolve-path')
    enterprise = ('start-enterprise', 'resolve-enterprise')
    listings = ('scope-large', 'scope-large-last', 'scope-path')
    for role in ('admin', 'reader', 'sparse-reader'):
        for sessions in (1, 20):
            selection_ms = 1000 if sessions == 1 else 5000
            for phase in ('warm', 'cold'):
                count = 200 if phase == 'warm' else 100
                for shape, operations in [('r6', subtree + enterprise), ('frozen', enterprise)]:
                    for operation in operations:
                        yield 'C125-01', (shape, phase, sessions, role, operation), count, selection_ms
            for shape in ('wide', 'frozen'):
                for phase in ('warm', 'cold', 'mixed'):
                    for operation in listings + subtree:
                        target = limits(operation, sessions, phase=phase)['stageTargetMS'] if operation in listings else selection_ms
                        yield 'C125-11', (shape, phase, sessions, role, operation), 200, target
    for shape in ('r6', 'frozen'):
        for kind in ('bu', 'department'):
            for position in (1, 11, 20):
                for sessions in (1, 20):
                    operation = f'{kind}/record-{position}/{sessions}'
                    yield 'C125-06', (shape, 'evicted', sessions, 'admin', operation), 200, 500
    for action in ('save', 'pair'):
        for kind in ('bu', 'dep'):
            yield 'C125-04', ('r6', 'single-cold', 1, 'admin', f'{kind}/{action}/single-cold'), 100, 500
            yield 'C125-04', ('r6', 'cold', 20, 'admin', f'cold/mixed/{kind}/{action}'), 50, 500
        for lane in ('BU', 'Department', 'mixed'):
            yield 'C125-04', ('r6', 'cold', 20, 'admin', f'cold/{lane}/{action}'), 100, 500
    yield 'C125-04', ('r6', 'mixed', 20, 'admin', 'mixed/mixed-actions/all'), 1200, None
    for kind in ('bu', 'dep'):
        for action in ('list', 'detail', 'source', 'save', 'pair', 'resolve'):
            target = 1000 if (kind, action) == ('dep', 'list') else 300 if action in ('list', 'detail') else 500
            yield 'C125-04', ('r6', 'mixed', 20, 'admin', f'mixed/mixed-actions/{kind}/{action}'), 100, target


def reconcile(metrics, binary):
    by_key = defaultdict(list)
    for row in metrics:
        if row['binary'] == binary and row['diagnostic'] == 'False':
            key = row['input'], row['phase'], int(row['sessions']), row['role'], row['operation']
            by_key[key].append(row)
    for owner, key, count, previous in obligations():
        shape, phase, sessions, role, operation = key
        target = stage_target_ms(previous, sessions)
        results = sorted(by_key.get(key, []), key=lambda r: r['ended_at'])
        exclusive = [r for r in results if r['exclusive'] == 'True']
        group = exclusive[-1] if exclusive else results[-1] if results else None
        status = 'missing'
        previous_status = None
        if group:
            if not exclusive or int(group['planned']) != count or int(group['attempted']) != count:
                status = 'needs-complete-exclusive-run'
            elif group['errors'] != '0':
                status = 'errors'
            elif int(group['timed']) != count:
                status = 'needs-complete-timing'
            elif group['input_cleanup_ok'] != 'True':
                status = 'needs-cleanup-check'
            elif phase in ('evicted', 'cold', 'single-cold') and group['cold_verified'] != 'True':
                status = 'needs-cold-proof'
            elif owner in ('C125-01', 'C125-11') and group['displayed_path_checked'] != 'True':
                status = 'needs-displayed-path-check'
            elif operation.startswith(('start-', 'resolve-')) and int(group['complete_drafts_checked'] or 0) != count:
                status = 'needs-full-membership-check'
            elif (group['previous_stage_target_ms'] != str(previous if previous is not None else '')
                  or group['stage_target_ms'] != str(target if target is not None else '')
                  or group['target_ms'] not in (group['previous_stage_target_ms'], group['stage_target_ms'])):
                status = 'target-mismatch'
            elif target is None:
                status = 'complete-see-subgroups'
            else:
                p95 = float(group['p95_ms'] or 'nan')
                valid = math.isfinite(p95) and p95 >= 0
                run_met = valid and p95 <= float(group['target_ms'])
                if group['threshold_met'] != str(run_met):
                    status = 'run-verdict-mismatch'
                else:
                    previous_status = 'passed' if valid and p95 <= previous else 'over-target'
                    status = 'passed' if valid and p95 <= target else 'over-target'
        yield dict(owner=owner, input=shape, phase=phase, sessions=sessions, role=role,
                   operation=operation, planned=count, previous_stage_target_ms=previous,
                   previous_stage_result=previous_status or status, target_ms=target, result=status,
                   run=group['run'] if group else '', attempts_recorded=len(results))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('metrics', type=Path)
    parser.add_argument('coverage', type=Path)
    parser.add_argument('--binary', required=True, help='full SHA-256 of the product build being assessed')
    parser.add_argument('--compare-binary', help='show earlier build evidence alongside the current verdict')
    args = parser.parse_args()
    for binary in (args.binary, args.compare_binary):
        if binary is not None and (len(binary) != 64 or any(c not in '0123456789abcdef' for c in binary)):
            parser.error('use the full product SHA-256')
    with args.metrics.open(newline='') as f:
        metrics = list(csv.DictReader(f))
    rows = list(reconcile(metrics, args.binary))
    for row in rows:
        row['binary'] = args.binary
    if args.compare_binary:
        for row, earlier in zip(rows, reconcile(metrics, args.compare_binary), strict=True):
            row.update(comparison_binary=args.compare_binary, comparison_result=earlier['result'],
                       comparison_run=earlier['run'])
    with args.coverage.open('w', newline='') as f:
        writer = csv.DictWriter(f, fieldnames=rows[0].keys(), lineterminator='\n')
        writer.writeheader()
        writer.writerows(rows)
    outcomes = Counter(row['result'] for row in rows)
    print(dict(outcomes), file=sys.stderr)
    raise SystemExit(int(any(key not in ('passed', 'complete-see-subgroups') for key in outcomes)))
