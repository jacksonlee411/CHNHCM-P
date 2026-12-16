"""Match actual test inventories and successful jobs across candidates of one PR."""
from datetime import datetime, timedelta, timezone
import hashlib
import io
import json
import re
import subprocess
from urllib.parse import urlencode
import zipfile

from ci_candidate import ROOT, SHA, git, run, selection_inputs
from ci_impact import SELECTION_KEYS, select
from ci_shards import FULL_BROWSER, FULL_INTEGRATION, root_matches

WORKFLOW = '.github/workflows/ci.yml'
POLICY = '.github/ci-scopes.json'


def selection_for(base, checkout, root=ROOT):
    with selection_inputs(base, checkout, root) as (paths, regular, tree):
        return select(paths, json.loads((tree / POLICY).read_text()), regular, tree)


def job_names(plan, kind):
    if kind == 'browser' and not plan['remote_browser']:
        return []
    prefix = 'diagnostic ' if plan['event'] == 'workflow_dispatch' else ''
    count = plan[kind + '_shards']
    return [f'{prefix}{kind} shard {i}/{count}' for i in range(1, count + 1)]


def distinct_rows(rows, key='id'):
    # Check identity across pages before filtering out unrelated results.
    distinct = {}
    for row in rows:
        number = row[key]
        if type(number) is not int or number < 1 or distinct.setdefault(number, row) != row:
            raise ValueError('ambiguous or invalid GitHub identity: ' + key)
    return list(distinct.values())


def run_rows(api, rid, kind):
    suffix = '?filter=all' if kind == 'jobs' else ''
    rows = distinct_rows(api.pages(f'actions/runs/{rid}/{kind}{suffix}', kind))
    for row in rows:
        linked = row.get('workflow_run') or {}
        if str(row.get('run_id', rid)) != str(rid) or str(linked.get('id', rid)) != str(rid):
            raise ValueError('conflicting workflow run identity')
    return rows


def latest_jobs(jobs):
    latest, slots = {}, set()
    for job in distinct_rows(jobs):
        name = job['name']
        if type(job.get('run_attempt')) is not int or job['run_attempt'] < 1:
            raise ValueError('missing or invalid job attempt')
        slot = (name, job['run_attempt'])
        if slot in slots:
            raise ValueError('ambiguous job within one attempt')
        slots.add(slot)
        if name not in latest or (job['run_attempt'], job['id']) > (latest[name]['run_attempt'], latest[name]['id']):
            latest[name] = job
    return latest


def unpack_evidence(data, filename='ci-evidence.json'):
    limit = 524288 if filename == 'ci-coverage.json' else 65536
    if len(data) > limit * 2:
        raise ValueError('oversize CI evidence')
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        items = z.infolist()
        if len(items) != 1 or items[0].filename != filename or items[0].file_size > limit:
            raise ValueError('invalid CI evidence archive')
        return json.loads(z.read(items[0]))


SUITES = {'integration': FULL_INTEGRATION, 'browser': FULL_BROWSER}
READ_ERRORS = (ValueError, KeyError, TypeError, AttributeError, OSError, subprocess.SubprocessError, zipfile.BadZipFile)


def inventory_part(identities, members):
    data = json.dumps(sorted(identities), separators=(',', ':')).encode()
    return dict(digest=hashlib.sha256(data).hexdigest(), members=sorted(set(members)))


def inventory_units(inventories):
    units = {'preflight': {}}
    for suite, count in SUITES.items():
        parts = inventories[suite]
        if len(parts) != count + 1:
            raise ValueError('incomplete full shard inventory')
        for number, part in enumerate(parts):
            if not part['members'] or not re.fullmatch('[0-9a-f]{64}', part['digest']):
                raise ValueError('missing shard members or digest')
            name = f'{suite} shard {number}/{count}' if number else 'preflight'
            units.setdefault(name, {})[suite] = part
    return units


def affected(parts, delta):
    if delta is None:
        return False
    if 'integration' in parts and delta['integration_shards']:
        pattern = re.compile(delta['integration_filter'])
        if any(root_matches(pattern, name) for name in parts['integration']['members']):
            return True
    return ('browser' in parts and bool(delta['browser_shards'])
            and (not delta['browser_files'] or
                 not set(delta['browser_files']).isdisjoint(parts['browser']['members'])))


def delta_from(prior, current, root):
    if prior['tree'] == current['tree']:
        return None
    # Superseded GitHub merge refs need not survive. The parents normally remain
    # reachable; accept a reconstructed merge tree only if its object ID matches.
    try:
        kind = git('cat-file', '-t', prior['tree'], root=root)
    except subprocess.CalledProcessError:
        rebuilt = git('merge-tree', '--write-tree', prior['base'], prior['head'], root=root)
        if rebuilt.partition('\n')[0] != prior['tree']:
            raise ValueError('previous merge tree cannot be reconstructed')
        kind = 'tree'
    if kind != 'tree':
        raise ValueError('invalid previous merge tree')
    return selection_for(prior['tree'], current['tree'], root)


def checkpoint(api, rid, attempt):
    artifacts = run_rows(api, rid, 'artifacts')
    matches = [a for a in artifacts if a['name'] == f'ci-coverage-{attempt}' and not a['expired']]
    if len(matches) != 1:
        return None
    return unpack_evidence(api.raw(f'actions/artifacts/{matches[0]["id"]}/zip'), 'ci-coverage.json')


def require_attempts(jobs, latest):
    # filter=all includes partial reruns. A newer attempt without any visible
    # jobs cannot establish that the old quality or shard still applies.
    attempts = {job['run_attempt'] for job in jobs}
    if (type(latest) is not int or latest < 1 or len(attempts) != latest
            or any(type(a) is not int or not 1 <= a <= latest for a in attempts)):
        raise ValueError('incomplete workflow attempts')
    if latest > 1 and not any(j.get('runner_id') and j['run_attempt'] == latest for j in jobs):
        raise ValueError('rerun has no visible allocation')


def require_same_run(api, info):
    # Recheck after reading jobs and artifacts. A rerun can start while the
    # earlier pages are being read, even if those pages agreed with each other.
    current = api.json(f'actions/runs/{info["id"]}')
    for field in ('id', 'event', 'path', 'head_sha', 'run_attempt', 'status', 'conclusion'):
        if current.get(field) != info.get(field):
            raise ValueError('source workflow changed while reading evidence')
    if ({p['number'] for p in info['pull_requests']} != {p['number'] for p in current['pull_requests']}
            or (info.get('head_repository') or {}).get('full_name') !=
            (current.get('head_repository') or {}).get('full_name')):
        raise ValueError('source ownership changed while reading evidence')


def source_jobs(api, info):
    jobs = run_rows(api, info['id'], 'jobs')
    require_attempts(jobs, info['run_attempt'])
    return latest_jobs(jobs)


def same_pr_run(info, plan):
    owners = {item['number'] for item in info['pull_requests']}
    if (info['event'] != 'pull_request' or info['path'] != WORKFLOW
            or not 0 < int(info['id']) < int(plan['run_id']) or (owners and plan['pr'] not in owners)):
        return False
    if len(owners) > 1:
        raise ValueError('ambiguous PR ownership of an earlier run')
    if (info.get('head_repository') or {}).get('full_name') != plan['repo']:
        if owners:
            raise ValueError('conflicting source repository for the same PR')
        return False
    return True


def source_checkpoint(api, info, jobs, plan):
    quality = jobs.get('quality', {})
    if quality.get('status') != 'completed' or quality.get('conclusion') != 'success' or not quality.get('runner_id'):
        return None
    attempt = quality['run_attempt']
    record = checkpoint(api, info['id'], attempt)
    if not record or record['attempt'] != attempt:
        return None
    prior = record['plan']
    if (prior.get('coverage_attempt') != attempt or prior.get('quality_attempt', attempt) != attempt
            or (attempt > 1 and (prior.get('carried') or prior.get('quality_source')))
            or prior['run_id'] != str(info['id']) or prior['head'] != info['head_sha']
            or prior['scope'] != 'full' or prior['event'] != 'pull_request'
            or prior.get('schema') != 2 or prior.get('integration_filter') != '^Test'
            or prior.get('integration_shards') != FULL_INTEGRATION or prior.get('browser_shards') != FULL_BROWSER
            or any(prior[k] != plan[k] for k in ('repo', 'pr', 'ref', 'contract'))):
        return None
    return record


def documentation_checkpoint(api, plan, previous_head, root):
    if not previous_head or not SHA.fullmatch(previous_head):
        return None
    if previous_head != plan['head'] and selection_for(previous_head, plan['head'], root)['scope'] != 'docs':
        return None
    runs = api.pages(f'actions/workflows/ci.yml/runs?event=pull_request&head_sha={previous_head}', 'workflow_runs')
    for info in sorted(distinct_rows(runs), key=lambda r: r['id'], reverse=True):
        if info['head_sha'] != previous_head or not same_pr_run(info, plan):
            continue
        jobs = source_jobs(api, info)
        record = source_checkpoint(api, info, jobs, plan)
        require_same_run(api, info)
        inherited = record['plan'].get('quality_source') if record else None
        if inherited:
            info = api.json(f'actions/runs/{inherited["run"]}')
            if info['id'] != inherited['run'] or not same_pr_run(info, plan):
                continue
            jobs = source_jobs(api, info)
            record = source_checkpoint(api, info, jobs, plan)
            require_same_run(api, info)
            if not record or record['plan'].get('quality_source') or jobs['quality']['id'] != inherited['job']:
                continue
        if record:
            # The head diff is only a lookup hint. Include every base change
            # and conflict resolution by comparing the actual two merge trees.
            delta = delta_from(record['plan'], plan, root)
            if delta is None or delta['scope'] == 'docs':
                inventory_units(record['inventories'])
                return record, {'run': info['id'], 'job': jobs['quality']['id']}
    return None


def matching_jobs(record, info, jobs, units, names, delta, remote_browser):
    """Only a job that actually ran can issue a receipt for its native shard."""
    prior, attempt = record['plan'], record['attempt']
    original = inventory_units(record['inventories'])
    credits = {}
    for name in names:
        if remote_browser and 'browser' in units[name] and not prior['remote_browser']:
            continue
        job = jobs[name]
        if (name not in prior.get('carried', {}) and job['run_attempt'] >= attempt and job['conclusion'] == 'success'
                and job['status'] == 'completed' and job.get('runner_id')
                and units[name] == original[name] and not affected(units[name], delta)):
            credits[name] = {'run': info['id'], 'job': job['id']}
    return credits


def selected_merge_matches(prior, root):
    # Check the real merge when present. Superseded temporary refs can
    # disappear, in which case only an identical reconstruction is usable.
    base, head, checkout = prior['base'], prior['head'], prior['checkout']
    try:
        kind = git('cat-file', '-t', checkout, root=root)
    except subprocess.CalledProcessError:
        merged = git('merge-tree', '--write-tree', base, head, root=root)
        return merged.partition('\n')[0] == prior['tree']
    return (kind == 'commit' and git('show', '-s', '--format=%P %T', checkout, root=root).split()
            == [base, head, prior['tree']])


def successful_selection(api, info, jobs, plan, root):
    """A proven green selected run neither issues nor supersedes full receipts."""
    if info.get('status') != 'completed' or info.get('conclusion') != 'success':
        return False
    attempt = info['run_attempt']
    artifacts = run_rows(api, info['id'], 'artifacts')
    matches = [a for a in artifacts if a['name'] == f'ci-evidence-{attempt}' and not a['expired']]
    if len(matches) != 1:
        return False
    evidence = unpack_evidence(api.raw(f'actions/artifacts/{matches[0]["id"]}/zip'))
    prior = evidence['plan']
    # GitHub may leave the workflow's exact job-name expression unevaluated
    # when the job is skipped. Neither a missing job nor an execution qualifies.
    expression = "github.event_name == 'workflow_dispatch' && 'diagnostic preflight' || 'preflight'"
    preflight = jobs.get('preflight', jobs.get(expression, {}))
    if (evidence['schema'] != 2 or evidence['attempt'] != attempt or prior['schema'] != 2
            or prior['run_id'] != str(info['id']) or prior['head'] != info['head_sha']
            or any(prior[k] != plan[k] for k in ('repo', 'pr', 'ref', 'contract', 'event'))
            or prior['scope'] != 'selected' or type(prior['remote_browser']) is not bool
            or 'carried' in prior or 'quality_source' in prior or 'coverage_attempt' in prior
            or preflight.get('conclusion') != 'skipped' or preflight.get('status') != 'completed'
            or preflight.get('runner_id') or not 0 < preflight['run_attempt'] <= attempt
            or not all(SHA.fullmatch(prior[k]) for k in ('head', 'base', 'checkout', 'tree'))):
        return False
    if not selected_merge_matches(prior, root):
        return False
    expected = selection_for(prior['base'], prior['tree'], root)
    if any(prior[key] != expected[key] for key in SELECTION_KEYS):
        return False
    floor = prior.get('quality_attempt', 1)
    if (type(floor) is not int or not 1 <= floor <= attempt
            or jobs['quality']['run_attempt'] != floor or preflight['run_attempt'] < floor
            or jobs['browser']['run_attempt'] != attempt):
        return False
    required = {'quality', 'integration', 'browser', *job_names(prior, 'integration'), *job_names(prior, 'browser')}
    actual = {n for n, job in jobs.items() if re.fullmatch(r'(integration|browser) shard \d+/\d+', n)
              and job['run_attempt'] >= floor and not (job.get('status') == 'completed'
                  and job['conclusion'] == 'skipped' and not job.get('runner_id'))}
    return (actual == required - {'quality', 'integration', 'browser'}
            and all(jobs[n]['status'] == 'completed' and jobs[n]['conclusion'] == 'success'
                    and jobs[n].get('runner_id') and floor <= jobs[n]['run_attempt'] <= attempt for n in required))


def blocked_by_quality(info, jobs):
    # Only a failed first attempt before the common prerequisite can
    # establish non-dispatch without a manifest.
    quality = jobs.get('quality', {})
    return (info.get('run_attempt') == quality.get('run_attempt') == 1
            and quality.get('status') == 'completed'
            and quality.get('conclusion') in ('failure', 'timed_out', 'cancelled')
            and jobs.get('preflight', {}).get('conclusion', 'skipped') == 'skipped')


def blocked_by_preflight(info, jobs, record, recent):
    # On the first full attempt only, a failed prerequisite can prove no
    # numbered job could start. Never mask a real shard or a later attempt.
    job = jobs.get('preflight', {})
    return (not recent and info.get('run_attempt') == record['attempt'] == 1
            and job.get('run_attempt') == 1
            and 'preflight' not in record['plan'].get('carried', {})
            and job.get('status') == 'completed' and job.get('runner_id')
            and job.get('conclusion') in ('failure', 'timed_out', 'cancelled'))


def find_carried(api, plan, branch, inventories, root=ROOT, *, claims=None):
    """Scan newest first, both at scheduling and when rechecking specific claims."""
    units = inventory_units(inventories)
    pending = {name for name, parts in units.items() if plan['remote_browser'] or 'integration' in parts}
    oldest = 0
    if claims:
        pending.intersection_update(claims)
        oldest = min(ref['run'] for ref in claims.values())
    credits = {}
    since = (datetime.now(timezone.utc) - timedelta(days=7)).strftime('%Y-%m-%dT%H:%M:%SZ')
    query = urlencode(dict(branch=branch, event='pull_request', created='>=' + since))
    runs = api.pages('actions/workflows/ci.yml/runs?' + query, 'workflow_runs')
    for info in sorted(distinct_rows(runs), key=lambda r: r['id'], reverse=True):
        if not pending or info['id'] < oldest:
            break
        if not same_pr_run(info, plan):
            continue
        try:
            jobs = source_jobs(api, info)
        except READ_ERRORS:
            break  # An unreadable newer run can supersede older results.
        # A selected run can move an upgrade or browser preflight case into
        # ANY slot, including a number already proved by a newer full run.
        seen = {n for n in pending if n in jobs and jobs[n]['conclusion'] != 'skipped'}
        record = None
        try:
            candidate = source_checkpoint(api, info, jobs, plan)
            if candidate:
                original = inventory_units(candidate['inventories'])
                record = candidate
        except READ_ERRORS:
            pass
        selected = False
        if not record:
            try:
                selected = successful_selection(api, info, jobs, plan, root)
            except READ_ERRORS:
                pass
        require_same_run(api, info)
        if selected:
            continue
        for kind in SUITES:
            recent = {n for n in jobs if re.fullmatch(kind + r' shard \d+/\d+', n)
                      and (jobs[n]['conclusion'] != 'skipped' or jobs[n].get('runner_id'))}
            if not record:
                # Numbered jobs can move across any slot of a selected
                # matrix. No final evidence means no proof of completeness,
                # even if every visible job succeeded and no names overlap.
                gate = jobs.get(kind, {})
                unaffected = (gate.get('status') == 'completed' and gate.get('conclusion') == 'success'
                              and gate.get('runner_id'))
                if recent or not (unaffected or blocked_by_quality(info, jobs)):
                    pending = {n for n in pending if kind not in units[n]}
                continue
            if blocked_by_preflight(info, jobs, record, recent):
                continue
            scheduled = (set(job_names(record['plan'], kind)) | {'preflight'}) - record['plan'].get('carried', {}).keys()
            if recent - scheduled:
                pending = {n for n in pending if kind not in units[n]}
                continue
            missing = {n for n in scheduled if n not in jobs or jobs[n]['conclusion'] == 'skipped'
                       or jobs[n].get('run_attempt', 0) < record['attempt']}
            uncertain = {n for n in recent if jobs[n]['conclusion'] != 'success'
                         or jobs[n].get('status') != 'completed' or not jobs[n].get('runner_id')}
            pending -= missing
            if uncertain or missing:
                # A full manifest proves exactly which units did not move.
                pending = {n for n in pending if kind not in units[n] or units[n] == original[n]}
        seen &= pending
        if seen and record:
            try:
                if any(jobs[n]['conclusion'] == 'failure' for n in seen):
                    pending = {n for n in pending if units[n] == original[n]}
                    seen &= pending
                delta = delta_from(record['plan'], plan, root)
                credits.update(matching_jobs(record, info, jobs, units, seen, delta, plan['remote_browser']))
            except READ_ERRORS:
                pass  # These slots stay scheduled; independently proven slots still count.
        pending -= seen
    return credits


def verify_carried(api, plan, names, root=ROOT, *, verify_quality=False):
    carried = {n: ref for n, ref in plan.get('carried', {}).items() if n in names}
    quality = plan.get('quality_source') if verify_quality else None
    if (carried or quality) and plan.get('coverage_attempt') != 1:
        raise ValueError('rerun quality cannot import older coverage')
    if not carried and not quality:
        return
    current = checkpoint(api, plan['run_id'], plan['coverage_attempt'])
    if not current or current['plan'] != plan or current['attempt'] != plan['coverage_attempt']:
        raise ValueError('current quality coverage record does not match the plan')
    inventory_units(current['inventories'])
    # Re-scan the interval, not just the credited runs: an intervening selected
    # run can now have a failed attempt under the very same shard names.
    if carried:
        pr = api.json(f'pulls/{plan["pr"]}')
        branch = pr['head']['ref']
        if (not branch or pr['number'] != plan['pr'] or pr['head']['repo']['full_name'] != plan['repo']
                or find_carried(api, plan, branch, current['inventories'], root, claims=carried) != carried):
            raise ValueError('previous DB or browser jobs no longer cover this candidate')
    if quality:
        verify_quality_source(api, plan, current['inventories'], root)


def verify_quality_source(api, plan, inventories, root):
    quality = plan['quality_source']
    rid = quality['run']
    info = api.json(f'actions/runs/{rid}')
    if info['id'] != rid or not same_pr_run(info, plan):
        raise ValueError('previous quality belongs to another run or PR')
    jobs = source_jobs(api, info)
    record = source_checkpoint(api, info, jobs, plan)
    require_same_run(api, info)
    if not record:
        raise ValueError('previous PR quality record is unavailable')
    delta = delta_from(record['plan'], plan, root)
    if (jobs['quality']['id'] != quality['job'] or record['plan'].get('quality_source')
            or (delta is not None and delta['scope'] != 'docs')
            or record['inventories'] != inventories):
        raise ValueError('previous runtime quality does not cover this candidate')
