"""Measure department queries and complete select-and-review actions on a verified background."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime
import hashlib
import json
import math
import os
from pathlib import Path
import subprocess
import sys
import time
import uuid
from urllib.parse import urlencode
from zoneinfo import ZoneInfo

from matrix import fixtures, ROOT
from policy import sparse_reads
from frozen import workbook_oracle
sys.path.insert(0, str(ROOT/'tests/capacity/query131'))
from lists import case, expected, resource
from growth import save, sql
from owned_cold import cold_restart
from tree_scope_targets import limits

BASE = '/api/v1/departments'
LISTS = ('scope-large', 'scope-large-last', 'scope-path')
CHOICES = ('start-enterprise', 'resolve-enterprise', 'start-large', 'resolve-large', 'start-path', 'resolve-path')


def graph(private, source, shape, day):
    dated_paths = {}
    if shape == 'wide':
        original = json.loads((source/'tree300-synthetic.json').read_text())
        assert original['completed'] and len(original['nodes']) == 87343
        nodes = original['nodes']
    elif shape == 'r6':
        rows, _ = expected('synthetic', source, day, include_parent=True)
        nodes = [dict(id=r['id'], code=r['code'], name=r['name'], parentId=r['parentId']) for r in rows.values()]
        dated_paths = {r['id']: (r['path'], r['pathMode'], r['pathBusinessAt']) for r in rows.values()}
    else:
        original = workbook_oracle(source)
        nodes = []
        for code, obj in original.objects.items():
            if obj['kind'] == 'departments':
                record = original.record_at(original.frames[original.heads[code]], day)
                parent = original.objects[record[2]]
                nodes.append(dict(id=obj['id'], code=code, name=record[1],
                                  parentId=parent['id'] if parent['kind']=='departments' else None))
    state_file = private/'timeline20-concurrent-state.json'
    if state_file.exists():
        state = json.loads(state_file.read_text())
        for i, obj in enumerate(o for o in state['objects'] if o['kind']=='department'):
            name = max((r for r in obj['records'] if r['effectiveDate']<=day), key=lambda r:r['effectiveDate'])['name']
            nodes.append(dict(id=obj['id'],code=f'CAP12520-department-{i:02d}',name=name,parentId=None))
    return nodes, dated_paths


def visible_ids(rows, allowed):
    # The list sorts the displayed code. Normalizing its case changes the
    # position of characters such as '_', even with all-uppercase input.
    visible = (row for row in rows if allowed is None or row['id'] in allowed)
    return [row['id'] for row in sorted(visible, key=lambda row: (row['code'], row['id']))]


def check_page(page, ids, number, path_query, day, nodes):
    assert page['businessAt'] == day and page['page'] == number, 'business date or page number differs'
    want = ids[(number-1)*20:number*20]
    assert [row['id'] for row in page['items']] == want, 'page identities or order differ'
    for row in page['items']:
        expected = nodes[row['id']]
        assert row['code'] == expected['code'] and row['name'] == expected['name'], 'current code or name differs'
        shown = row['path']
        assert shown.get('departmentPath') == expected['expectedPath'], 'displayed department path differs'
        assert (shown.get('pathMode'), shown.get('pathBusinessAt')) == (expected['pathMode'], expected['pathBusinessAt']), 'path date or mode differs'
        assert len(shown.get('pathVersion', '')) == 64 and not shown.get('pathSegments'), 'list path evidence differs'
    if path_query:
        assert 'count' not in page
        assert bool(page.get('hasMore')) == (number*20 < len(ids))
        assert bool(page.get('nextCursor')) == (number*20 < len(ids))
    else:
        assert page['count'] == len(ids), 'authorized count differs'
    return want


def operation(client, name, query, ids, day, released, nodes, can_export):
    started = time.perf_counter()
    sample = dict(ok=False, queueMS=(started-released)*1000, steps=[])
    draft = None
    finished = None
    def call(method, path, body=None):
        step = dict(method=method, path=path.split('?')[0])
        sample['steps'].append(step)
        try:
            value, ms = client.call(method, path, body)
            step.update(status=200, ms=ms)
            return value
        except Exception as error:
            step.update(status=getattr(error,'status',None), code=getattr(error,'code',None))
            raise
    try:
        path_query = 'filterField' in query
        if name in LISTS:
            number = max(1,(len(ids)+19)//20) if name=='scope-large-last' else 1
            page = call('GET',BASE+'?'+urlencode(dict(query,page=number,pageSize=20)))
            finished = time.perf_counter()
            check_page(page, ids, number, path_query, day, nodes)
        else:
            body = dict(query=query, page=1, pageSize=20, sort='code')
            first = call('POST',BASE+'/selection/start',dict(body,selection=dict(mode='allMatching',excludedIds=[])))
            finished = time.perf_counter()
            draft = first['summary']
            def verify(reply, number):
                assert reply['pageState']=='available' and reply['businessAt']==day and reply['summary']==draft
                want = check_page(reply['page'],ids,number,path_query,day,nodes)
                assert sorted(reply['selectedIds'])==sorted(want) and sorted(reply['memberIds'])==sorted(want)
                assert draft['selectedCount']==len(ids)
                assert draft['queryKey'] == reply['page']['queryKey'] and draft['revision'] >= 1
                assert draft['canExport'] == can_export, 'draft export eligibility differs from the role grant'
            second = None
            if name.startswith('resolve-'):
                body.update(page=2,draftId=draft['draftId'],expectedRevision=draft['revision'])
                if path_query:
                    body['cursor'] = first['page']['nextCursor']
                finished = None
                second = call('POST',BASE+'/selection/resolve',body)
                finished = time.perf_counter()
            verify(first, 1)
            if second is not None:
                verify(second, 2)
        sample.update(ok=True, ms=(finished-released)*1000)
    except Exception as error:
        sample.update(error=type(error).__name__, status=getattr(error,'status',None),
                      code=getattr(error,'code',None), ms=((finished or time.perf_counter())-released)*1000)
        if isinstance(error, AssertionError) and error.args:
            sample['semanticError'] = str(error)
    return sample, draft


def aggregate(samples, count, target):
    values = sorted(s['ms'] for s in samples)
    def percentile(p):
        return values[math.ceil(len(values)*p)-1] if values else None
    errors = sum(not s['ok'] for s in samples)
    return dict(planned=count, sent=len(samples), errors=errors, errorRate=errors/len(samples) if samples else None,
                actualHTTP=sum(len(s['steps']) for s in samples),
                httpErrors=sum(step.get('status') != 200 for s in samples for step in s['steps']),
                semanticErrors=sum(not s['ok'] and all(step.get('status') == 200 for step in s['steps']) for s in samples),
                completeDraftsChecked=sum('completeMembershipVerified' in s for s in samples),
                completeDraftsVerified=sum(s.get('completeMembershipVerified', False) for s in samples),
                cancelHTTP=sum('cancelStatus' in s for s in samples),
                draftsReleased=sum(s.get('cancelStatus') == 204 for s in samples),
                p50MS=percentile(.50), p95MS=percentile(.95),
                p99MS=percentile(.99), maxMS=values[-1] if values else None, targetMS=target,
                passed=len(values)==count and not errors and all(math.isfinite(v) and v>=0 for v in values) and percentile(.95)<=target)


def check_captured_members(container, instance, results, names, expected):
    # The product saves canonical UUID order across bounded blocks. Read the
    # entire committed set after all timed responses and before releasing a
    # draft. A same-count substitution on a later page must fail the sample.
    drafts = [(sample, draft.get('draftId', ''), expected[name]) for (sample, draft), name in zip(results, names, strict=True) if draft]
    if not drafts:
        return
    try:
        quoted = ','.join("'" + str(uuid.UUID(draft)) + "'::uuid" for _, draft, _ in drafts)
        observed = json.loads(sql(container, f"""
            SELECT coalesce(json_object_agg(draft_id, json_build_array(n, selected, digest)), '{{}}')
            FROM (
                SELECT draft_id, sum(cardinality(members)) n, sum(bit_count(selected)) selected,
                       encode(sha256(convert_to(string_agg(array_to_string(members, ','), ',' ORDER BY first_id), 'UTF8')), 'hex') digest
                FROM organization.department_selection_block
                WHERE instance_id='{uuid.UUID(instance)}' AND draft_id IN ({quoted})
                GROUP BY draft_id
            ) blocks"""))
    except (ValueError, RuntimeError):
        observed = {}
    for sample, draft, want in drafts:
        sample['completeMembershipVerified'] = observed.get(draft) == want
        if not sample['completeMembershipVerified']:
            sample.update(ok=False, membershipError='complete draft identity or selected set could not be verified')


def run(args):
    private = args.private.resolve()
    assert private.is_relative_to(Path.home()/'.local/state/chnhcm-tasks') and not args.output.exists()
    proof = json.loads((private/'capacity143-background.json').read_text())
    container = resource(private)
    actual = subprocess.check_output(['docker','inspect','--format','{{.Id}}',container],text=True).strip()
    assert proof['completeInputVerified'] and proof['containerID']==actual and proof['container']==container
    day = datetime.now(ZoneInfo('Asia/Shanghai')).date().isoformat()
    graph_nodes, dated_paths = graph(private, args.source.resolve(), proof['shape'], day)
    count = int(sql(container,'SELECT count(*) FROM organization.department'))
    assert count == len(graph_nodes) >= proof['departments']
    by_id, children, path, branch, wide, deep, large, shape = fixtures(graph_nodes)
    for node in graph_nodes:
        facts = dated_paths.get(node['id'])
        if facts is None:
            # Both tree inputs and the extra maintenance fixtures are active
            # on this business day. R6 originals carry their dated path above.
            facts = (' / '.join(n['name'] for n in path(node['id'])), 'active', day)
        node['expectedPath'], node['pathMode'], node['pathBusinessAt'] = facts
    all_nodes = sorted(by_id.values(), key=lambda n:(n['code'].lower(), n['id']))
    large_nodes = branch(large['id'])
    large_nodes.sort(key=lambda n:(n['code'].lower(), n['id']))
    allowed = None
    if args.role=='sparse-reader':
        allowed = {n['id'] for n in all_nodes[::100]} | {large['id'], wide, deep['id'], children[wide][-1]['id']}
        # Designate spread-out members in this actual subtree so that sparse
        # grants still exercise a second page. Keep the remaining members hidden.
        if len(allowed.intersection(n['id'] for n in large_nodes)) < 21:
            stride = max(1, len(large_nodes)//25)
            allowed.update(n['id'] for n in large_nodes[::stride][:25])
    scope = dict(scopeDepartmentId=large['id'])
    path_query = dict(scope,filterField='departmentPath',filterOperator='contains',filterValue=large['name'])
    enterprise_ids, subtree_ids = visible_ids(all_nodes, allowed), visible_ids(large_nodes, allowed)
    assert len(subtree_ids)>20 and len(enterprise_ids)>20
    # The large branch includes its root. The term is the root's name and the
    # sparse fixture grants the minimal reference path separately from row read.
    path_ids = visible_ids([n for n in large_nodes if large['name'].casefold() in n['expectedPath'].casefold()], allowed)
    work = {}
    for name in args.cases:
        if name.endswith('enterprise'):
            work[name] = ({},enterprise_ids)
        elif name.endswith('path'):
            work[name] = (path_query,path_ids)
        else:
            work[name] = (scope,subtree_ids)
    expected_drafts = {name: [len(rows), len(rows), hashlib.sha256(','.join(sorted(rows)).encode()).hexdigest()]
                       for name, (_,rows) in work.items() if name in CHOICES}
    for key in ('CHNHCM_CAPACITY_DIAGNOSTICS','CHNHCM_QUERY131_STATS','CHNHCM_CAPACITY_PROFILE','CHNHCM_CAPACITY_SPLIT_CONSTRAINTS'):
        os.environ.pop(key,None)
    case.BIN = args.binary.resolve()
    binary_digest = hashlib.sha256(case.BIN.read_bytes()).hexdigest()
    scheduled = 100 if args.responsibility=='C125-01' and args.phase=='cold' else 200
    if args.diagnostic:
        scheduled = args.sessions
    report = dict(role=args.role,sessions=args.sessions,phase=args.phase,shape=proof['shape'],businessAt=day,
                  completeInputSHA256=proof['sourceFactsSHA256'],graph=shape,scopePopulation=len(large_nodes),
                  visibleScope=len(subtree_ids),visibleEnterprise=len(enterprise_ids),binarySHA256=binary_digest,
                  responsibility=args.responsibility,diagnostic=args.diagnostic,completed=False,passed=False,
                  displayedPathCompared=True,
                  expectedDrafts=expected_drafts, independentLogins=0,
                  groups={},coldResets=[],cleanupHTTP=0,cleanupErrors=[],warmups=[])
    save(args.output,report)
    server = case.Server(private,private)
    def authenticate():
        clients = []
        sessions = set()
        login = 'reader' if args.role=='sparse-reader' else args.role
        for _ in range(args.sessions):
            c = case.Client()
            c.base = server.base
            session,_ = c.call('POST','/api/v1/session/login',dict(login=login,password='admin1234567'))
            cookies = tuple((cookie.name, cookie.value) for cookie in c.jar)
            assert session['login']==login and cookies and cookies not in sessions, 'expected independent login sessions'
            sessions.add(cookies)
            c.csrf = session['csrf']
            clients.append(c)
        report['independentLogins'] += len(sessions)
        return clients,session
    samples = {name:[] for name in work}
    def summarize():
        for name, rows in samples.items():
            target = limits(name,args.sessions,phase=args.phase)['stageTargetMS'] if name in LISTS else {1:1000,20:5000}[args.sessions]
            summary = aggregate(rows, scheduled, target)
            if name in LISTS:
                policy = limits(name,args.sessions,phase=args.phase)
                summary['longTermTargetMS'] = policy['longTermTargetMS']
                summary['longTermPassed'] = len(rows)==scheduled and not summary['errors'] and summary['p95MS']<=policy['longTermTargetMS']
            report['groups'][name] = summary
        save(args.output,report)
    try:
        server.start()
        assert server.info['apiConnectionLimit']==12
        clients, session = authenticate()
        authenticated = time.monotonic()
        with sparse_reads(private,session,allowed,args.output.stem,container), ThreadPoolExecutor(max_workers=args.sessions) as pool, args.output.with_suffix('.attempts.jsonl').open('x') as journal:
            def wave(names, warmup):
                if datetime.now(ZoneInfo('Asia/Shanghai')).date().isoformat() != day:
                    raise RuntimeError('business day changed before dispatch; retain prior samples and rebuild the oracle')
                released = time.perf_counter()
                jobs = [pool.submit(operation,c,name,*work[name],day,released,by_id,args.role=='admin')
                        for c,name in zip(clients,names,strict=True)]
                results = [j.result() for j in jobs]
                check_captured_members(container, session['instanceId'], results, names, expected_drafts)
                for name,(sample,_) in zip(names,results,strict=True):
                    journal.write(json.dumps(dict(case=name,warmup=warmup,sample=sample))+'\n')
                    (report['warmups'] if warmup else samples[name]).append(sample)
                journal.flush()
                for c,name,(sample,draft) in zip(clients,names,results,strict=True):
                    if draft:
                        try:
                            report['cleanupHTTP'] += 1
                            c.call('POST',BASE+'/selection/cancel',dict(draftId=draft['draftId'],expectedRevision=draft['revision']),want=204)
                            sample['cancelStatus'] = 204
                        except Exception as error:
                            sample['cancelStatus'] = getattr(error,'status',None)
                            report['cleanupErrors'].append(dict(case=name,status=getattr(error,'status',None),error=type(error).__name__))
                summarize()
                if report['cleanupErrors']:
                    raise RuntimeError('draft cleanup failed; preceding operations retained')
            if args.phase != 'cold':
                for name in work:
                    for _ in range(2):
                        wave([name]*args.sessions, True)
                if not all(s['ok'] for s in report['warmups']):
                    raise RuntimeError('preparation failed before formal requests')
            # Mixed waves rotate operations across independent clients. All
            # measured cells receive the same complete denominator.
            if args.phase=='mixed':
                schedule = list(work)*scheduled
            else:
                schedule = [name for name in work for _ in range(scheduled)]
            for i in range(0,len(schedule),args.sessions):
                if datetime.now(ZoneInfo('Asia/Shanghai')).date().isoformat() != day:
                    raise RuntimeError('business day changed; retain the attempted samples and rebuild the oracle')
                if time.monotonic()-authenticated>600:
                    clients,_=authenticate()
                    authenticated=time.monotonic()
                if args.phase=='cold':
                    def save_reset(proof):
                        report['coldResets'].append(proof)
                        save(args.output,report)
                    cold_restart(server,clients,args.cache_helper,binary_digest,str(i),save_reset,
                                 expected_container_id=proof['containerID'])
                wave(schedule[i:i+args.sessions],False)
        report['completed'] = True
    finally:
        server.close()
        summarize()
        report['passed'] = report['completed'] and all(v['passed'] for v in report['groups'].values()) and not report['cleanupErrors']
        save(args.output,report)
    return report['passed']


if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('private',type=Path)
    p.add_argument('output',type=Path)
    p.add_argument('--source',type=Path,required=True,help='independent original graph, workbook or R6 prototype directory')
    p.add_argument('--binary',type=Path,required=True)
    p.add_argument('--cache-helper',type=Path)
    p.add_argument('--phase',choices=['warm','cold','mixed'],required=True)
    p.add_argument('--role',choices=['admin','reader','sparse-reader'],required=True)
    p.add_argument('--sessions',choices=[1,20],type=int,required=True)
    p.add_argument('--responsibility',choices=['C125-01','C125-11'],required=True)
    p.add_argument('--cases',nargs='+',choices=LISTS+CHOICES,required=True)
    p.add_argument('--diagnostic',action='store_true',help='one wave per case, excluded from formal capacity')
    args=p.parse_args()
    if len(set(args.cases))!=len(args.cases) or (args.phase=='mixed' and len(args.cases)<2):
        p.error('supply distinct operations, at least two for mixed load')
    if args.phase=='cold' and not (args.cache_helper and args.cache_helper.is_file()):
        p.error('cold phase requires the cache verifier binary')
    raise SystemExit(0 if run(args) else 1)
