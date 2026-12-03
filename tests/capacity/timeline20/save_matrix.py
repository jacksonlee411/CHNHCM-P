#!/usr/bin/env python3
"""20-record ordinary corrections against a complete, owned background.

Preparation, formal timing and restart recovery are separate invocations.
Twenty clients own twenty independent objects. Never retry a failed write;
resolve its original identity outside timing. The historical cold phase retains
host cache. The evicted phase verifies zero resident pages before each wave.
"""
import argparse
import copy
from datetime import date, timedelta
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import math
import os
from pathlib import Path
import subprocess
import sys
import threading
import time
import uuid

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / 'tests/capacity/storage130'))
from growth import case, resource, save, sql
sys.path.insert(0, str(ROOT / 'tests/capacity'))
from owned_cold import cold_restart
from stage143 import stage_target_ms
from verify_background import SHAPES

CLOSED_WITHOUT_WRITE = {'not_applied', 'rejected', 'no_change'}


def login(base):
    c = case.Client(); c.base = base
    value, _ = c.call('POST', '/api/v1/session/login', dict(login='admin', password='admin1234567'))
    c.csrf = value['csrf']
    return c



def correct_receipt(receipt, obj, record, key):
    return (receipt.get('outcome') == 'accepted' and receipt.get('submissionId') == key
            and receipt.get('departmentId' if obj['kind']=='department' else 'buId') == obj['id']
            and bool(receipt.get('sourceVersion')) and receipt['sourceVersion'] != obj['source']
            and receipt.get('targetRecordId') == record['recordId'] and bool(receipt.get('targetRevision'))
            and receipt['targetRevision'] != record['revision'])


def recover_attempts(client, entries, objects, persist):
    attempts = [row for row in entries if row['type'] == 'attempt']
    originals = {row['key']: row['receipt'] for row in entries if row['type'] == 'receipt'}
    for row in entries:
        if row['type'] == 'resolution' and row['resolution']['outcome'] in CLOSED_WITHOUT_WRITE:
            assert row['key'] not in originals or originals[row['key']] == row['resolution']
            originals[row['key']] = row['resolution']
    keys = {row['key'] for row in attempts}
    assert len(keys) == len(attempts) and originals.keys() <= keys
    by_route = {obj['route']: obj for obj in objects}
    for obj in objects:
        obj['source'] = obj['originalSource']
        obj['records'] = copy.deepcopy(obj['originalRecords'])
    accepted = []
    outcomes = {status: 0 for status in CLOSED_WITHOUT_WRITE}
    newly_resolved = 0
    for row in attempts:
        key, route = row['key'], row['route']
        namespace = 'organization' if '/business-units' in route else 'departments'
        actual, _ = client.call('POST', f'/api/v1/{namespace}/submissions/{key}/resolve')
        assert actual['submissionId'] == key and actual['outcome'] in {'accepted'} | CLOSED_WITHOUT_WRITE
        if key in originals:
            assert all(actual.get(k) == v for k, v in originals[key].items() if k != 'currentChanged')
        else:
            newly_resolved += 1
            # The original command may have committed between the attempt and
            # the response journal. Retain its terminal without sending it again.
            persist(dict(type='resolution', phase=row['phase'], key=key, route=route, resolution=actual))
            if actual['outcome'] == 'accepted':
                persist(dict(type='receipt', phase=row['phase'], key=key, route=route, receipt=actual))
        if actual['outcome'] != 'accepted':
            outcomes[actual['outcome']] += 1
            continue
        accepted.append(actual)
        if row['phase'] == 'prepare':
            continue
        object_route, target = route.rsplit('/records/', 1)
        record_id, action = target.split('/')
        obj = by_route[object_route]
        record = next(record for record in obj['records'] if record['recordId'] == record_id)
        body = row['body']
        assert action == 'correct' and body['expectedSourceVersion'] == obj['source']
        assert body['expectedRecordRevision'] == record['revision'] and correct_receipt(actual, obj, record, key)
        record.update(revision=actual['targetRevision'], name=body['changes']['name'])
        obj['source'] = actual['sourceVersion']
    heads = {obj['id']: obj['source'] for obj in objects}
    for receipt in accepted:
        identity = receipt.get('departmentId') or receipt['buId']
        assert receipt['currentChanged'] == (heads[identity] != receipt['sourceVersion'])
    assert len(attempts) == len(accepted) + sum(outcomes.values())
    return dict(recoveredReceipts=len(accepted), recoveredNotApplied=outcomes['not_applied'],
                recoveredRejected=outcomes['rejected'], recoveredNoChange=outcomes['no_change'],
                allAttemptIdentitiesResolved=True, currentChangedCompared=len(accepted),
                previouslyMissingTerminals=newly_resolved)


def run(a):
    private = a.private.resolve(); assert not private.is_relative_to(ROOT)
    assert private.stat().st_mode & 0o777 == 0o700 and not a.output.exists()
    container = resource(private)
    marker_path = private / 'capacity143-background.json'
    if not marker_path.exists() and a.phase != 'evicted':
        marker_path = private / 'tree300-frozen.json'
    marker = json.loads(marker_path.read_text())
    assert marker['completeInputVerified'] and marker['model'] == 'm02-compact-5'
    assert marker['containerID'] == subprocess.check_output(['docker', 'inspect', '--format', '{{.Id}}', container], text=True).strip()
    batch143 = marker_path.name == 'capacity143-background.json'
    if batch143:
        base_bu, base_department, base_sources = SHAPES[marker['shape']]
        assert (marker['businessUnits'], marker['departments'], marker['decodedSources']) == (base_bu, base_department, base_sources)
        assert len(marker['sourceFactsSHA256']) == 64 and marker['container'] == container
    else:
        base_bu, base_department = 1, 87343
        assert marker['decodedSources'] in (87344, 132290)
    case.BIN = a.binary.resolve()
    for key in ('CHNHCM_QUERY131_STATS', 'CHNHCM_CAPACITY_DIAGNOSTICS', 'CHNHCM_CAPACITY_PROFILE', 'CHNHCM_CAPACITY_SPLIT_CONSTRAINTS'):
        os.environ.pop(key, None)
    state_path = private / 'timeline20-concurrent-state.json'
    journal = private / 'timeline20-concurrent-receipts.jsonl'
    result = dict(phase=a.phase, completed=False, groups=[], binarySHA256=hashlib.sha256(case.BIN.read_bytes()).hexdigest(), driverSHA256=hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
                  apiConnections=12, recordCount=20, coldDefinition=('stopped owned PostgreSQL volume; per-file eviction verified before restart' if a.phase == 'evicted'
                                  else 'restart with host filesystem cache retained' if a.phase == 'cold' else None),
                  backgroundBefore=json.loads(sql(container, "SELECT json_build_object('departments',(SELECT count(*) FROM organization.department),'businessUnits',(SELECT count(*) FROM organization.business_unit),'departmentSources',(SELECT sum(cardinality(source_refs)) FROM organization.department_history),'buSources',(SELECT sum(cardinality(source_refs)) FROM organization.bu_history))")))
    if batch143:
        result['previousStageTargetMS'] = 500
    else:
        result['targetMS'] = 500
    save(a.output, result)
    result['fixtureProofSHA256'] = hashlib.sha256(marker_path.read_bytes()).hexdigest()
    prefix = json.loads(state_path.read_text())['objects'] if a.resume_preparation and state_path.exists() else []
    assert not a.resume_preparation or a.phase == 'prepare'
    for kind, field, original in [('department','departments',base_department),('bu','businessUnits',base_bu)]:
        prepared = sum(o['kind']==kind for o in prefix) if a.phase == 'prepare' else 20
        extra = result['backgroundBefore'][field] - original - prepared
        assert extra == 0 or (a.resume_preparation and extra == 1 and prepared < 20 and journal.exists())
    assert result['backgroundBefore']['departmentSources'] + result['backgroundBefore']['buSources'] >= marker['decodedSources']
    if a.diagnostic:
        class DiagnosticServer(case.Server):
            def start(self):
                directory=private/(a.output.stem+'-stages-'+str(len(result['diagnosticRuns'])))
                directory.mkdir(mode=0o700)
                result['diagnosticRuns'].append(directory.name)
                os.environ['CHNHCM_CAPACITY_DIAGNOSTICS']=str(directory)
                try:
                    return super().start()
                finally:
                    os.environ.pop('CHNHCM_CAPACITY_DIAGNOSTICS', None)
        result.update(diagnosticOnly=True,diagnosticRuns=[])
        server=DiagnosticServer(private,private)
    else:
        server=case.Server(private,private)
    clients = []
    lock = threading.Lock()
    def persist(value):
        with lock:
            with journal.open('a') as f:
                journal.chmod(0o600); f.write(json.dumps(value, ensure_ascii=False)+'\n'); f.flush(); os.fsync(f.fileno())
    existing_attempts = {}
    existing_receipts = {}
    prior_routes = {}
    previously_closed = set()
    if a.resume_preparation:
        for encoded in journal.read_text().splitlines():
            row = json.loads(encoded)
            if row['phase'] != 'prepare':
                continue
            if row['type'] == 'resolution' and row['resolution']['outcome'] in CLOSED_WITHOUT_WRITE:
                previously_closed.add(row['key'])
            if row['type'] == 'attempt':
                prior_routes[row['key']] = row['route']
                existing_attempts[(row['route'],json.dumps(row['body'],sort_keys=True))] = row['key']
            if row['type'] == 'receipt':
                existing_receipts[row['key']] = row['receipt']

    def command(c, route, body, want=200):
        prior = existing_attempts.get((route,json.dumps(body,sort_keys=True)))
        if prior and prior not in previously_closed:
            if prior in existing_receipts:
                return existing_receipts[prior], 0
            namespace = 'organization' if '/business-units' in route else 'departments'
            resolved, _ = c.call('POST',f'/api/v1/{namespace}/submissions/{prior}/resolve')
            assert resolved['submissionId'] == prior and resolved['outcome'] in {'accepted'} | CLOSED_WITHOUT_WRITE
            persist(dict(type='resolution',phase='prepare',key=prior,route=route,resolution=resolved))
            if resolved['outcome'] == 'accepted':
                persist(dict(type='receipt',phase='prepare',key=prior,route=route,receipt=resolved))
                return resolved, 0
        key = str(uuid.uuid4())
        persist(dict(type='attempt', phase=a.phase, key=key, route=route, body=body))
        try:
            v, ms = c.call('POST', route, body, key, want=want)
        except Exception as e:
            persist(dict(type='failure', phase=a.phase, key=key, status=getattr(e, 'status', None), code=getattr(e, 'code', None)))
            raise
        persist(dict(type='receipt', phase=a.phase, key=key, route=route, receipt=v))
        assert v['outcome'] == 'accepted'
        return v, ms
    def restart():
        server.stop(); subprocess.run(['docker', 'restart', container], check=True, stdout=subprocess.DEVNULL)
        for _ in range(120):
            if subprocess.run(['docker', 'exec', container, 'pg_isready', '-U', 'postgres'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0: break
            time.sleep(.25)
        else: raise RuntimeError('owned database not ready')
        server.start()
        for c in clients: c.base = server.base
    try:
        server.start()
        assert server.info['apiConnectionLimit'] == 12
        clients.extend(login(server.base) for _ in range(20))
        roles_prepared = time.monotonic()
        if a.phase == 'prepare':
            if batch143:
                enterprise_start = date.fromisoformat(sql(container, 'SELECT lower(valid_range)::text FROM organization.enterprise'))
                start = max(date(2000,1,1), enterprise_start)
                # End all twenty BU setup records before creating the managed
                # departments, leaving a historical gap for paired BU maintenance.
                dates = {kind:[(start+timedelta(days=offset+7*i)).isoformat() for i in range(20)]
                         for kind,offset in [('bu',0),('department',140)]}
            else:
                dates = {kind:[f'{2000+i}-01-01' for i in range(20)] for kind in ('bu','department')}
            if a.resume_preparation:
                for key, route in prior_routes.items():
                    if key in previously_closed or key in existing_receipts:
                        continue
                    namespace = 'organization' if '/business-units' in route else 'departments'
                    resolved, _ = clients[0].call('POST',f'/api/v1/{namespace}/submissions/{key}/resolve')
                    assert resolved['submissionId'] == key and resolved['outcome'] in {'accepted'} | CLOSED_WITHOUT_WRITE
                    persist(dict(type='resolution',phase='prepare',key=key,route=route,resolution=resolved))
                    if resolved['outcome']=='accepted':
                        persist(dict(type='receipt',phase='prepare',key=key,route=route,receipt=resolved))
                        existing_receipts[key]=resolved
                    else:
                        previously_closed.add(key)
                state = json.loads(state_path.read_text()) if state_path.exists() else dict(objects=[], generatedThroughRealHTTP=True)
                assert state['generatedThroughRealHTTP'] and journal.exists() and len(state['objects'])<=40
                for obj in state['objects']:
                    detail,_=clients[0].call('GET',obj['route'])
                    assert detail['headSourceVersion']==obj['source'] and len(detail['timeline'])==20
                    for actual,want in zip(detail['timeline'],obj['records'],strict=True): assert all(actual[k]==want[k] for k in want)
            else:
                assert not state_path.exists() and not journal.exists()
                state = dict(objects=[], generatedThroughRealHTTP=True)
            for kind, route, field in [('bu', 'business-units', 'buId'), ('department', 'departments', 'departmentId')]:
                for i in range(20):
                    ordinal=i+(20 if kind=='department' else 0)
                    if ordinal<len(state['objects']):
                        assert state['objects'][ordinal]['kind']==kind
                        continue
                    body = dict(code=f'CAP12520-{kind}-{i:02d}', name=f'20条容量{kind}-{i}-0', effectiveDate=dates[kind][0], operationType='CREATE', operationReason='NEW_ORGANIZATION')
                    if kind == 'department': body.update(managementBuId=state['objects'][i]['id'], parentDepartmentId=None)
                    v, _ = command(clients[i], '/api/v1/'+route, body, want=201)
                    obj = dict(kind=kind, id=v[field], route='/api/v1/'+route+'/'+v[field], source=v['sourceVersion'], records=[])
                    for position in range(20):
                        if position:
                            body = dict(expectedSourceVersion=obj['source'], anchorRecordId=obj['records'][-1]['recordId'], effectiveDate=dates[kind][position], operationType='CHANGE', operationReason='NAME_ADJUSTMENT', changes=dict(name=f'20条容量{kind}-{i}-{position}'))
                            v, _ = command(clients[i], obj['route']+'/records', body, want=201)
                            obj['source'] = v['sourceVersion']
                        obj['records'].append(dict(recordId=v.get('targetRecordId') or v['selectedRecordId'], revision=v['targetRevision'], name=f'20条容量{kind}-{i}-{position}', effectiveDate=dates[kind][position]))
                    detail, _ = clients[i].call('GET', obj['route'])
                    assert len(detail['timeline']) == 20
                    for actual, expected in zip(detail['timeline'], obj['records'], strict=True):
                        assert all(actual[k] == expected[k] for k in expected if k!='revision')
                        # ADD changes the preceding end boundary and therefore
                        # its revision. Capture current concurrency tokens only
                        # after independently checking the complete values/IDs.
                        expected['revision']=actual['revision']
                    obj['originalSource'] = obj['source']; obj['originalRecords'] = json.loads(json.dumps(obj['records']))
                    state['objects'].append(obj); save(state_path, state)
            result.update(preparedObjects=40, generatedSources=800)
        else:
            state = json.loads(state_path.read_text()); assert state['generatedThroughRealHTTP'] and len(state['objects']) == 40
            if a.phase == 'recover':
                restart(); entries = [json.loads(line) for line in journal.read_text().splitlines()]
                previous = copy.deepcopy(state['objects'])
                recovery = recover_attempts(clients[0], entries, state['objects'], persist)
                assert recovery['recoveredReceipts'] >= 800
                for obj in state['objects']:
                    for source, expected in [('', obj['records']), (obj['originalSource'], obj['originalRecords'])]:
                        detail, _ = clients[0].call('GET', obj['route']+('?'+'sourceVersion='+source if source else ''))
                        assert len(detail['timeline']) == 20
                        if source:
                            assert detail['resolvedSourceVersion'] == source and detail['readOnly'] is True
                        else:
                            assert detail['headSourceVersion'] == obj['source']
                        for actual, want in zip(detail['timeline'], expected, strict=True): assert all(actual[k] == want[k] for k in want)
                changed = sum(old != new for old, new in zip(previous, state['objects'], strict=True))
                if changed:
                    save(state_path, state)
                result.update(recovery, currentAndOriginalObjects=40, reconciledCheckpointObjects=changed)
            else:
                kinds = [a.kind] if a.kind else ['bu', 'department']
                positions = [a.position-1] if a.position else [0, 10, 19]
                session_counts = [a.sessions] if a.sessions else ([20] if a.phase == 'cold' else [1, 20])
                result['plannedGroups'] = len(kinds) * len(positions) * len(session_counts)
                for kind in kinds:
                    objects = [o for o in state['objects'] if o['kind'] == kind]
                    for position in positions:
                        for sessions in session_counts:
                            batch_id = uuid.uuid4().hex[:10]
                            expected = sessions if a.diagnostic else 200
                            group = dict(kind=kind, position=position, recordPosition=position+1, sessions=sessions, expected=expected, samples=[], warmups=[], resets=0, coldProofs=[])
                            group['targetMS'] = stage_target_ms(500, sessions) if batch143 else 500
                            result['groups'].append(group); save(a.output, result)
                            def write(i, gate, ordinal):
                                obj=objects[i]; record=obj['records'][position]; name=f'{a.phase}-{batch_id}-{kind}-{position}-{ordinal}'
                                body=dict(expectedSourceVersion=obj['source'],expectedRecordRevision=record['revision'],changes=dict(name=name))
                                key=str(uuid.uuid4()); route=obj['route']+'/records/'+record['recordId']+'/correct'
                                persist(dict(type='attempt',phase=a.phase,key=key,route=route,body=body))
                                gate.wait(); started=time.perf_counter(); accepted=None; status=None
                                try:
                                    accepted,ms=clients[i].call('POST',route,body,key); status=200
                                    assert correct_receipt(accepted,obj,record,key)
                                    sample=dict(ok=True,status=200,ms=ms)
                                    if a.diagnostic:
                                        sample['capacityRequest']=clients[i].request_id
                                except Exception as e:
                                    sample=dict(ok=False,status=getattr(e,'status',status),code=getattr(e,'code',None),error=type(e).__name__,ms=getattr(e,'elapsed_ms',(time.perf_counter()-started)*1000))
                                    recovery='/api/v1/'+('organization' if kind=='bu' else 'departments')+'/submissions/'+key+'/resolve'
                                    try:
                                        resolved,_=clients[i].call('POST',recovery)
                                        assert resolved['submissionId'] == key and resolved['outcome'] in {'accepted'} | CLOSED_WITHOUT_WRITE
                                    except Exception as recovery_error:
                                        sample.update(unresolved=True, recoveryError=type(recovery_error).__name__)
                                        persist(dict(type='unresolved',phase=a.phase,key=key,route=route))
                                        return sample
                                    persist(dict(type='resolution',phase=a.phase,key=key,route=route,resolution=resolved))
                                    accepted=resolved if resolved['outcome']=='accepted' else None;sample['resolvedOutcome']=resolved['outcome']
                                if accepted:
                                    persist(dict(type='receipt',phase=a.phase,key=key,route=route,receipt=accepted))
                                    if not correct_receipt(accepted,obj,record,key):
                                        sample.update(ok=False,inconsistentReceipt=True)
                                        return sample
                                    obj['source']=accepted['sourceVersion'];record.update(revision=accepted['targetRevision'],name=name)
                                return sample
                            if a.phase=='warm':
                                for wave in range(2):
                                    gate=threading.Barrier(sessions)
                                    with ThreadPoolExecutor(max_workers=sessions) as pool:
                                        futures=[pool.submit(write,i,gate,-1-wave*sessions-i) for i in range(sessions)]
                                        group['warmups'].extend(f.result() for f in futures)
                                    save(state_path,state);save(a.output,result)
                                assert all(s['ok'] for s in group['warmups']), 'warmup failure retained; formal group not admitted'
                            for wave in range(expected//sessions):
                                if a.phase == 'evicted':
                                    if time.monotonic() - roles_prepared >= 600:
                                        clients[:] = [login(server.base) for _ in range(20)]
                                        roles_prepared = time.monotonic()
                                    def record_reset(reset):
                                        group['coldProofs'].append(reset)
                                        save(a.output, result)
                                    cold_restart(server, clients, a.cache_helper, result['binarySHA256'],
                                                 f'{kind}-{position+1}-{sessions}-{wave}', record_reset,
                                                 expected_container_id=marker['containerID'])
                                    group['resets'] += 1
                                elif a.phase == 'cold':
                                    restart()
                                    group['resets'] += 1
                                gate=threading.Barrier(sessions)
                                with ThreadPoolExecutor(max_workers=sessions) as pool:
                                    futures=[pool.submit(write,i,gate,wave*sessions+i) for i in range(sessions)]
                                    group['samples'].extend(f.result() for f in futures)
                                save(state_path,state);save(a.output,result)
                                if any(s.get('unresolved') or s.get('inconsistentReceipt') for s in group['samples'][-sessions:]):
                                    raise RuntimeError('unresolved original submissions retained; stop before subsequent writes')
                            values=sorted(s['ms'] for s in group['samples'])
                            group.update(p50MS=values[math.ceil(len(values)*.5)-1],p95MS=values[math.ceil(len(values)*.95)-1],p99MS=values[math.ceil(len(values)*.99)-1],maximumMS=max(values),errors=sum(not s['ok'] for s in group['samples']))
                            group['passed']=len(values)==expected and group['errors']==0 and (a.diagnostic or group['p95MS']<=group['targetMS'])
                            group['capacityComplete']=not a.diagnostic and len(values)==200
                            group['httpRequests'] = len(values) + sum('resolvedOutcome' in s for s in group['samples'])
                            group['errorRate'] = group['errors']/len(values)
                            save(a.output,result)
        result['completed']=True
    finally:
        server.close()
        results = result['groups']
        planned = result.get('plannedGroups', 0)
        timing = a.phase in ('cold', 'evicted', 'warm')
        result['passed'] = result['completed'] and (not timing or (len(results) == planned > 0 and all(g.get('passed', False) for g in results)))
        save(a.output, result)
    return result['passed']


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('private', type=Path)
    p.add_argument('output', type=Path)
    p.add_argument('--binary', type=Path, required=True)
    p.add_argument('--phase', choices=['prepare','warm','cold','evicted','recover'], required=True)
    p.add_argument('--cache-helper', type=Path, help='static cache verifier for the evicted phase')
    p.add_argument('--kind', choices=['bu','department'])
    p.add_argument('--position', choices=[1,11,20], type=int)
    p.add_argument('--sessions', choices=[1,20], type=int)
    p.add_argument('--resume-preparation', action='store_true', help='resolve preparation attempts by original submission and continue the incomplete object')
    p.add_argument('--diagnostic', action='store_true', help='instrument one selected wave, excluded from capacity evidence')
    args = p.parse_args()
    if args.diagnostic and not (args.phase=='evicted' and args.kind and args.position and args.sessions):
        p.error('diagnostics select one evicted kind, record position and session count')
    if args.phase == 'evicted' and not (args.cache_helper and args.cache_helper.is_file()):
        p.error('evicted requires --cache-helper')
    if args.phase == 'cold' and args.sessions == 1:
        p.error('the retained-cache historical control uses 20 sessions')
    if args.phase in ('prepare', 'recover') and any((args.kind, args.position, args.sessions)):
        p.error('group selectors apply only to measurement phases')
    raise SystemExit(0 if run(args) else 1)
