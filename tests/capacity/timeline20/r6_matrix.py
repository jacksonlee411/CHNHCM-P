"""Run the 125 write and mixed partitions with the additional 20-record fixture in the read oracle."""
import argparse
import json
import os
import subprocess
from pathlib import Path
import sys
import time

ROOT=Path(__file__).resolve().parents[3]
sys.path.insert(0,str(ROOT/'tests/capacity/remediation125'))
import measure
sys.path.insert(0,str(ROOT/'tests/capacity/storage130'))
from growth import resource
from stage143 import stage_target_ms


def twenty_session_stats(samples, previous_ms):
    group = measure.stats(samples, stage_target_ms(previous_ms, 20))
    group['previousStageTargetMS'] = previous_ms
    return group


class PreparedLane(measure.Lane):
    def __init__(self, private, output, binary, helper):
        proof=json.loads((private/'capacity143-background.json').read_text())
        container = resource(private)
        identity = subprocess.check_output(['docker', 'inspect', '--format', '{{.Id}}', container], text=True).strip()
        assert proof['shape'] == 'r6' and proof['completeInputVerified']
        assert (proof['container'], proof['containerID']) == (container, identity)
        super().__init__(private,output,binary)
        try:
            self.cache_helper = helper
            self.expected_container_id = identity
            self.result['inputSHA256'] = proof['sourceFactsSHA256']
            self.result['originalSources'] = proof['decodedSources']
            self.include_prepared_objects(private)
        except BaseException:
            self.close()
            raise

    def include_prepared_objects(self, private):
        objects = json.loads((private/'timeline20-concurrent-state.json').read_text())['objects']
        bus = [obj for obj in objects if obj['kind'] == 'bu']
        deps = [obj for obj in objects if obj['kind'] == 'department']
        assert len(bus) == len(deps) == 20 and len(objects) == 40
        self.result['additionalObjects'] = {'bu': len(bus), 'dep': len(deps)}
        for kind, group in [('bu', bus), ('dep', deps)]:
            for i, obj in enumerate(group):
                code = f"CAP12520-{obj['kind']}-{i:02d}"
                record = max((r for r in obj['records'] if r['effectiveDate'] <= measure.today()), key=lambda r: r['effectiveDate'])
                self.current[code] = dict(name=record['name'], date=record['effectiveDate'], status='active', shortName=None)
                if kind == 'dep':
                    self.current[code]['bu'] = bus[i]['id']
                    self.pathExpected[(code, measure.today())] = record['name']
                self.byid[obj['id']] = code
                self.oracle.bycode[code] = (kind, {'bu_id' if kind == 'bu' else 'department_id': obj['id']})
                self.codes[kind].append(code)
            self.codes[kind].sort()
        counts = self.result['before']['counts']
        assert counts['BU'] == len(self.codes['bu']) and counts['department'] == len(self.codes['dep'])

    def write_job(self, client, kind, action, wave, worker, *, attempt_journal=None):
        return super().write_job(client, kind, action, wave, worker, expected_records=20, attempt_journal=attempt_journal)

    def named_single(self, kind, action):
        clients=self.login()
        samples=[]
        self.result.update(sessions=1,expectedTimedRequests=100,actualTimedRequests=0,unattemptedRequests=[])
        prepared=time.monotonic()
        group=f'{kind}/{action}/single-cold'
        journal_path = self.private / ('143-attempts-' + self.output.stem + '.jsonl')
        with os.fdopen(os.open(journal_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), 'w') as journal:
            for index in range(100):
                if time.monotonic()-prepared>600:
                    self.clients.clear()
                    clients=self.login()
                    prepared=time.monotonic()
                client=clients[0]
                try:
                    job,cleanup=self.write_job(client,kind,action,index,0,attempt_journal=journal)
                except Exception as error:
                    self.result['unattemptedRequests'].append(dict(ordinal=index,reason=type(error).__name__))
                    raise
                self.cold(f'{group}-{index}')
                sample,_=job()
                samples.append(sample)
                self.result['actualTimedRequests']=len(samples)
                self.group(group,samples,500)
                cleanup()
        self.result['completed']=len(samples)==100


def run(args):
    assert not args.output.exists()
    lane=PreparedLane(args.private.resolve(),args.output,args.binary.resolve(),args.cache_helper.resolve())
    try:
        if args.phase=='single':
            lane.named_single(args.kind,args.action)
        elif args.phase=='mixed':
            lane.matrix('mixed', summarize=twenty_session_stats)
        else:
            lane.matrix('cold',actions=['save','pair'],modes=['BU','Department','mixed'],summarize=twenty_session_stats)
        if args.phase!='single':
            r=lane.result
            r['completed']=r['allScheduledGroupsAttempted'] and r['actualTimedRequests']==r['expectedTimedRequests'] and not r['unattemptedRequests']
    finally:
        lane.close()
    return lane.result['passed']


if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('private',type=Path)
    p.add_argument('output',type=Path)
    p.add_argument('--binary',type=Path,required=True)
    p.add_argument('--cache-helper',type=Path,required=True)
    p.add_argument('--phase',choices=['single','cold','mixed'],required=True)
    p.add_argument('--kind',choices=['bu','dep'])
    p.add_argument('--action',choices=['save','pair'])
    args=p.parse_args()
    if (args.phase=='single')!=bool(args.kind and args.action) or (args.phase!='single' and (args.kind or args.action)):
        p.error('single selects exactly one --kind and --action')
    raise SystemExit(0 if run(args) else 1)
