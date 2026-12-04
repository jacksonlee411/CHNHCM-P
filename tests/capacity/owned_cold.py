"""Evict the stopped capacity fixture's own PostgreSQL volume, then restart its API."""
import json
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[2]


def cold_restart(server, clients, helper, binary_digest, tag, record, *, expected_container_id=None):
    container = server.info['container']
    allowed = {'chnhcm-storage126-product': ('chnhcm-storage126-product-data','storage126-product'),
               'chnhcm-storage130-b': ('chnhcm-storage130-b-data','storage130')}
    assert container in allowed
    volume, task = allowed[container]
    info = json.loads(subprocess.check_output(['docker','inspect','--format',
        '{"id":{{json .Id}},"labels":{{json .Config.Labels}},"mounts":{{json .Mounts}}}',container]))
    if expected_container_id is not None:
        assert expected_container_id == info['id']
    labels = info['labels']
    assert labels.get('io.chnhcm.task') == task and labels.get('io.chnhcm.temporary') == 'true'
    if container == 'chnhcm-storage130-b':
        assert labels.get('io.chnhcm.parent-task') == 'storage130'
    assert any(m['Type']=='volume' and m['Name']==volume and m['Destination']=='/var/lib/postgresql' for m in info['mounts'])
    helper = helper.resolve()
    assert helper.is_file()
    server.stop()
    subprocess.run(['docker','stop','--time','30',container],stdout=subprocess.DEVNULL,check=True)
    image = (ROOT/'deploy/local/postgres-image.txt').read_text().strip()
    try:
        completed = subprocess.run(['docker','run','--rm','--network','none','--read-only','--user','postgres',
            '--mount',f'type=volume,src={volume},dst=/data,readonly',
            '--mount',f'type=bind,src={helper},dst=/125-cache,readonly',
            '--env','CHNHCM_T07_CACHE=1','--entrypoint','/125-cache',image],capture_output=True,text=True)
        try:
            reset = json.loads(completed.stdout)
        except json.JSONDecodeError:
            reset = {'passed': False, 'error': 'cache helper did not return a report'}
        reset.update(tag=tag, helperExit=completed.returncode, apiRebuilt=False,
                     apiBinarySHA256=binary_digest, volume=volume)
        record(reset)
        if completed.returncode or not reset['passed'] or reset.get('residentPagesAfter') != 0 or not reset.get('files'):
            raise RuntimeError('owned database cache eviction incomplete')
    finally:
        subprocess.run(['docker','start',container],stdout=subprocess.DEVNULL,check=True)
    for _ in range(120):
        if subprocess.run(['docker','exec',container,'pg_isready','-h','127.0.0.1','-U','postgres','-d','storage126'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL).returncode==0:
            break
        time.sleep(.25)
    else:
        raise RuntimeError('owned database did not resume')
    server.start()
    for client in clients:
        client.base = server.base
