"""Check the 135-row BU CSV and current per-row grants on the verified R6 database."""
import argparse
import csv
from datetime import datetime
import io
import json
from pathlib import Path
import subprocess
import sys
import uuid
from zoneinfo import ZoneInfo

from vanke_csv import protected_text, raw_export
ROOT=Path(__file__).resolve().parents[3]
sys.path.insert(0,str(ROOT/'tests/capacity/storage130'))
from growth import LockSampler, case, resource, save, sql


def run(args):
    private=args.private.resolve()
    proof=json.loads((private/'capacity143-background.json').read_text())
    name=resource(private)
    assert proof['container']==name and proof['shape']=='r6' and proof['completeInputVerified'] and not args.output.exists()
    identity=subprocess.check_output(['docker','inspect','--format','{{.Id}}',name],text=True).strip()
    assert proof['containerID']==identity
    oracle=case.Oracle(private)
    codes=[f'R6_B_{n:05d}' for n in range(137)]
    ids=[oracle.bycode[code][1]['bu_id'] for code in codes]
    today=datetime.now(ZoneInfo('Asia/Shanghai')).date().isoformat()
    frames=oracle.proto['bu']['Frames'][-1]['State']['Timeline']['Records']
    rec=next(r for r in frames if r['Date']<=today and (not r['End'] or today<r['End']))
    # R6 clones remap identifiers, keeping the original prototype's field values.
    expected=[(code,protected_text(rec['Name']),{'active':'启用','inactive':'停用'}[rec['State']],rec['Date']) for code in codes]
    case.BIN=args.binary.resolve()
    server=case.Server(private,private)
    report=dict(completed=False,passed=False,originalSources=proof['decodedSources'],cases={})
    save(args.output,report)
    try:
        c=case.Client()
        c.base=server.start()
        session,_=c.call('POST','/api/v1/session/login',dict(login='reader',password='admin1234567'))
        c.csrf=session['csrf']
        subject=str(uuid.UUID(session['subjectId']))
        instance=str(uuid.UUID(session['instanceId']))
        where=f"instance_id='{instance}' AND principal_id='{subject}'"
        if sql(name,"SELECT to_regclass('access.subject_grant') IS NULL")=='t':
            sql(name,(ROOT/'tests/fixtures/access/policy.sql').read_text())
        scope=where+" AND action IN ('bu.read','bu.export')"
        original=sql(name,"SELECT json_agg(g ORDER BY grant_id) FROM access.subject_grant g WHERE "+scope)
        assert json.loads(original)
        audit=f" FROM access.security_event WHERE actor_subject_id='{subject}' AND action='bu.export'"
        def mutate(statement):
            sql(name,f'BEGIN; SELECT principal_id FROM access.policy_guard WHERE {where} FOR UPDATE; {statement}; UPDATE access.policy_guard SET policy_no=policy_no+1 WHERE {where}; COMMIT;')
        members=','.join("'"+str(uuid.UUID(i))+"'::uuid" for i in ids)
        def grants(action, fields, specified):
            return f"""INSERT INTO access.subject_grant
                SELECT '{instance}'::uuid,gen_random_uuid(),'{subject}'::uuid,'bu',id,'{action}',{fields},'{{}}'::text[]
                FROM unnest(ARRAY[{specified}]) id"""
        def list_page(n):
            return c.call('GET',f'/api/v1/business-units?q=R6_B&page={n}&pageSize=20&sort=code')[0]
        def choice(version):
            return dict(query=dict(q='R6_B'),selection=dict(mode='allMatching',excludedIds=[ids[0],ids[-1]]),expectedSelectionVersion=version)
        def export(label,body,want,redacted=False):
            before=int(sql(name,'SELECT count(*)'+audit))
            sampler = LockSampler(name, private/(args.output.stem+'-'+label+'-locks.jsonl'))
            try:
                start_lsn = sql(name, 'SELECT pg_current_wal_insert_lsn()')
                status,headers,data,cost=raw_export(c,dict(body,sort='code'),server.p.pid,route='/api/v1/business-units/export')
                cost['clusterWALBytes'] = int(sql(name, f"SELECT pg_wal_lsn_diff(pg_current_wal_insert_lsn(), '{start_lsn}'::pg_lsn)"))
            finally:
                lock_observation = sampler.close()
            cost['advisoryLockResidence'] = lock_observation
            report['cases'][label]=dict(cost=cost,status=status)
            save(args.output,report)
            assert lock_observation['samples'] and not lock_observation['errors']
            assert status==want
            if want==200:
                assert data.startswith(b'\xef\xbb\xbf') and headers.get('Content-Disposition')
                rows=list(csv.reader(io.StringIO(data.decode('utf-8-sig'),newline='')))
                want_rows=[list(r) for r in expected[1:-1]]
                if redacted:
                    want_rows[1][1]=''
                assert rows==[['编码','名称','状态','生效日期'],*want_rows]
                event=json.loads(sql(name,"SELECT json_build_array(export_rows,export_fields,request_id IS NOT NULL)"+audit+" ORDER BY occurred_at DESC LIMIT 1"))
                assert event==[135,['code','name','status','effectiveDate'],True]
            else:
                assert 'csv' not in headers.get('Content-Type','') and not headers.get('Content-Disposition')
                report['cases'][label]['errorCode']=json.loads(data)['code']
                assert report['cases'][label]['errorCode']=={403:'ACCESS_DENIED',409:'M02_SELECTION_CHANGED'}[want]
            assert int(sql(name,'SELECT count(*)'+audit))==before+int(want==200)
            report['cases'][label]['passed']=True
            save(args.output,report)
        try:
            mutate(f'DELETE FROM access.subject_grant WHERE {scope}; '+grants('bu.read',"ARRAY['code','name','effectiveDate']",members)+'; '+grants('bu.export',"'{}'::text[]",members))
            first,last=list_page(1),list_page(7)
            assert first['count']==last['count']==137 and len(first['items'])==20 and len(last['items'])==17
            assert first['items'][0]['id']==ids[0] and last['items'][-1]['id']==ids[-1]
            body=choice(first['selectionVersion'])
            before=int(sql(name,'SELECT count(*)'+audit))
            selected,_=c.call('POST','/api/v1/business-units/selection/resolve',body)
            assert selected['selectedCount']==135 and selected['canExport'] and int(sql(name,'SELECT count(*)'+audit))==before
            export('complete',body,200)
            mutate(f"DELETE FROM access.subject_grant WHERE {where} AND action='bu.export' AND scope_id='{ids[2]}'")
            export('revoked-export',body,403)
            mutate(grants('bu.export',"'{}'::text[]","'"+ids[2]+"'::uuid"))
            mutate(f"UPDATE access.subject_grant SET read_fields=ARRAY['code','effectiveDate'] WHERE {where} AND action='bu.read' AND scope_id='{ids[2]}'")
            export('lost-read-field',body,409)
            export('current-fields',choice(list_page(1)['selectionVersion']),200,redacted=True)
            report['completed']=True
        finally:
            restore="SELECT * FROM json_populate_recordset(NULL::access.subject_grant,'"+original.replace("'","''")+"')"
            mutate(f'DELETE FROM access.subject_grant WHERE {scope}; INSERT INTO access.subject_grant '+restore)
            assert sql(name,"SELECT json_agg(g ORDER BY grant_id) FROM access.subject_grant g WHERE "+scope)==original
            report['grantsRestored']=True
    finally:
        server.close()
        report['passed']=report['completed'] and report.get('grantsRestored',False)
        save(args.output,report)


if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('private',type=Path)
    p.add_argument('output',type=Path)
    p.add_argument('--binary',type=Path,required=True)
    run(p.parse_args())
