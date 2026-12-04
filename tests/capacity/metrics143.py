"""Export numerical groups from completed 143 exclusivity observations, without request payloads."""
import argparse
import csv
import json
import math
from pathlib import Path

from stage143 import stage_target_ms


def groups(report):
    values = report.get('groups', {})
    if isinstance(values, dict):
        yield from values.items()
    else:
        for row in values:
            yield f"{row['kind']}/record-{row['recordPosition']}/{row['sessions']}", row


def verified_resets(resets, count):
    return (count > 0 and len(resets) == count and all(
        r.get('passed') and r.get('helperExit') == 0 and r.get('files', 0) > 0
        and r.get('residentPagesAfter') == 0 for r in resets))


def measurements(directory):
    slots = sorted([*directory.glob('*-exclusive.json'), *directory.glob('*-slot.json')])
    for file in slots:
        slot = json.loads(file.read_text())
        label = file.stem.rsplit('-', 1)[0]
        data = directory/(label+'.json')
        shape = label.split('-', 1)[0]
        if not slot.get('completed') or not data.is_file() or shape not in ('r6', 'frozen', 'wide'):
            continue
        report = json.loads(data.read_text())
        assert report.get('shape', shape) == shape
        cleanup_ok = bool(report.get('completed') and not report.get('cleanupErrors')
                          and all(s['ok'] for s in report.get('preparation', []) + report.get('cleanup', [])))
        entries = list(groups(report))
        for name, g in entries:
            n = g.get('requests', g.get('sent', len(g.get('samples', []))))
            plan = g.get('planned', g.get('expected', g.get('expectedRequests', report.get('expectedTimedRequests'))))
            sessions = g.get('sessions', report.get('sessions', 20))
            phase = report.get('phase', 'single-cold' if '/single-cold' in name else name.split('/')[0])
            errors = g.get('errors', g.get('failures'))
            if errors is None and 'samples' in g:
                errors = sum(not v['ok'] for v in g['samples'])
            passed = g.get('passed')
            diagnostic = report.get('diagnostic', report.get('diagnosticOnly', False))
            target = g.get('targetMS', report.get('targetMS'))
            previous = g.get('previousStageTargetMS', report.get('previousStageTargetMS', target))
            timed = g.get('timed', n)
            if 'samples' in g:
                timed = sum(isinstance(s.get('ms'), (int, float)) and math.isfinite(s['ms'])
                            and s['ms'] >= 0 for s in g['samples'])
            if diagnostic:
                status = 'diagnostic'
            elif not slot.get('observedExclusive'):
                status = 'overlap'
            elif n != plan or not cleanup_ok:
                status = 'incomplete'
            elif errors:
                status = 'errors'
            elif target is None:
                status = 'see-subgroups'
            else:
                status = 'passed' if passed else 'over-target'
            cold = None
            if 'coldProofs' in g:
                cold = verified_resets(g['coldProofs'], n // sessions)
            elif phase in ('cold', 'single-cold'):
                # A mixed-object subgroup shares its parent wave's eviction.
                sent = report.get('actualTimedRequests', sum(row.get('sent', 0) for _, row in entries))
                cold = verified_resets(report.get('coldResets', []), sent // sessions)
            row = dict(run=label, input=shape, binary=report['binarySHA256'], ended_at=slot['endedAt'],
                       phase=phase, sessions=sessions, role=report.get('role', 'admin'), operation=name,
                       planned=plan, attempted=n, http=g.get('actualHTTP', g.get('httpRequests', n)),
                       errors=errors, error_rate=errors/n if n and errors is not None else None,
                       complete_drafts_checked=g.get('completeDraftsVerified'),
                       displayed_path_checked=report.get('displayedPathCompared', False),
                       p50_ms=g.get('p50MS'), p95_ms=g.get('p95MS'), p99_ms=g.get('p99MS'),
                       max_ms=g.get('maxMS', g.get('maximumMS')), target_ms=target,
                       threshold_met=passed if target is not None and not diagnostic else None,
                       previous_stage_target_ms=previous, stage_target_ms=stage_target_ms(previous, sessions),
                       timed=timed,
                       long_term_ms=g.get('longTermTargetMS'), long_term_met=g.get('longTermPassed'),
                       exclusive=slot.get('observedExclusive'), diagnostic=diagnostic,
                       cold_verified=cold, input_cleanup_ok=cleanup_ok, result=status)
            # Keep the unrounded percentile for inclusive threshold comparisons.
            yield {k: round(v, 6) if isinstance(v, float) and k != 'p95_ms' else v for k, v in row.items()}


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('private', type=Path, nargs='+', help='task directories containing per-run reports and slots')
    parser.add_argument('csv', type=Path)
    args = parser.parse_args()
    rows = [row for directory in args.private for row in measurements(directory)]
    if not rows:
        parser.error('no completed observations with numerical groups')
    with args.csv.open('w', newline='') as output:
        writer = csv.DictWriter(output, fieldnames=rows[0].keys(), lineterminator='\n')
        writer.writeheader()
        writer.writerows(rows)
