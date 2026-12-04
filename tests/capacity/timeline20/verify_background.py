"""Bind a complete, independently verified capacity input to its disposable database."""
import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / 'tests/capacity/storage130'))
from growth import resource, sql

# Count the unmodified source input. Disjoint inputs can share both object counts.
SHAPES = {'r6': (2023, 22104, 1104206), 'wide': (1, 87343, 87344), 'frozen': (1, 87343, 132290)}


def sorted_facts(source, destination):
    counts = {'BU': 0, 'department': 0}
    with gzip.open(source, 'rt') as stream, tempfile.TemporaryFile(dir=destination.parent) as staging:
        for line in stream:
            kind, obj, revision, number, digest = json.loads(line)
            if len(bytes.fromhex(digest)) != 32 or not isinstance(number, int):
                raise ValueError('invalid history digest record')
            counts[kind] += 1
            staging.write(f'{kind}\t{obj}\t{revision}\t{number}\t{digest}\n'.encode())
        staging.seek(0)
        with destination.open('xb') as ordered:
            subprocess.run(['sort', '-T', str(destination.parent), '-S', '64M'], stdin=staging,
                           stdout=ordered, env=dict(os.environ, LC_ALL='C'), check=True)
    return counts


def verify(args):
    private = args.private.resolve()
    if not private.is_relative_to(Path.home()/'.local/state/chnhcm-tasks') or private.stat().st_mode & 0o077:
        raise ValueError('task-owned private fixture required')
    container = resource(private)
    marker = private/'capacity143-background.json'
    existing = None
    if args.after:
        existing=json.loads(marker.read_text())
        if args.after.exists() or existing['shape']!=args.shape or existing['container']!=container:
            raise ValueError('post-run report or input ownership differs')
    elif marker.exists():
        raise FileExistsError(marker)
    reference = args.reference.resolve(strict=True)
    if reference.is_relative_to(private):
        raise ValueError('expected source digests must come from the independent original input')
    output = subprocess.check_output([str(args.binary.resolve()), '-mode', 'verify-history', '-input', str(private)])
    report = json.loads(output)
    actual = private/report['sourceDigestFile']
    nbu, ndep, total = SHAPES[args.shape]
    if report['decodedSources'] < total or (not existing and report['decodedSources'] != total):
        raise ValueError('decoded source count differs from the selected input')
    with tempfile.TemporaryDirectory(dir=private) as scratch:
        expected_file, actual_file = (Path(scratch)/n for n in ('expected', 'actual'))
        counts = sorted_facts(reference, expected_file)
        actual_sources = sorted_facts(actual, actual_file)
        if sum(counts.values()) != total or (not existing and actual_sources != counts):
            raise ValueError('source populations differ')
        digest = hashlib.sha256()
        matched, appended = 0, 0
        previous = None
        with expected_file.open('rb') as expected, actual_file.open('rb') as observed:
            want = next(expected, None)
            for got in observed:
                identity = got.rsplit(b'\t', 1)[0]
                if previous == identity:
                    raise ValueError('duplicate source identity')
                previous = identity
                if want == got:
                    digest.update(want)
                    matched += 1
                    want = next(expected, None)
                elif not existing or (want and identity >= want.rsplit(b'\t', 1)[0]):
                    raise ValueError('original decoded history identity or contents differ')
                else:
                    appended += 1
            if want or matched != total:
                raise ValueError('original decoded history is incomplete')
    actual_counts = json.loads(sql(container, """SELECT json_build_array(
        (SELECT count(*) FROM organization.business_unit), (SELECT count(*) FROM organization.department),
        (SELECT sum(cardinality(source_refs)) FROM organization.bu_history),
        (SELECT sum(cardinality(source_refs)) FROM organization.department_history),
        (SELECT contract FROM organization.storage_contract))"""))
    if existing:
        container_id = subprocess.check_output(['docker','inspect','--format','{{.Id}}',container],text=True).strip()
        if existing['sourceFactsSHA256']!=digest.hexdigest() or existing['containerID']!=container_id:
            raise ValueError('post-run original or database identity differs')
        if actual_counts[0] < nbu or actual_counts[1] < ndep or actual_counts[2:] != [actual_sources['BU'],actual_sources['department'],'m02-compact-5']:
            raise ValueError('post-run populations differ')
        with args.after.open('x') as f:
            json.dump(dict(matchedOriginals=matched, additionalSources=appended, currentCounts=actual_counts,
                           inputSHA256=digest.hexdigest(), passed=True),f,indent=2)
            f.write('\n')
        return
    if actual_counts != [nbu, ndep, counts['BU'], counts['department'], 'm02-compact-5']:
        raise ValueError('database populations or model differ from original')
    proof = dict(shape=args.shape, businessUnits=nbu, departments=ndep, originalSources=counts,
                 decodedSources=total, model=actual_counts[-1], sourceFactsSHA256=digest.hexdigest(),
                 completeInputVerified=True, container=container, containerID=subprocess.check_output(
                     ['docker','inspect','--format','{{.Id}}',container], text=True).strip())
    with marker.open('x') as f:
        marker.chmod(0o600)
        json.dump(proof, f, indent=2)
        f.write('\n')
    print(json.dumps(proof))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('private', type=Path)
    parser.add_argument('shape', choices=SHAPES)
    parser.add_argument('--reference', type=Path, required=True)
    parser.add_argument('--binary', type=Path, required=True)
    parser.add_argument('--after',type=Path,help='new report comparing all originals after appended business writes')
    verify(parser.parse_args())
