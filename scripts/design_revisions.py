"""Resolve local design revisions without rewriting the imported baseline."""
import re

from document_governance import historical_source_exists


def resolve_hashes(adopted_files, revisions):
    expected = {item['target_path']: item['adopted_sha256'] for item in adopted_files}
    if len(expected) != len(adopted_files):
        raise ValueError('duplicate adopted design path')
    latest_revisions = {}
    for revision in revisions:
        rid = revision.get('id', '')
        number = revision.get('revision', 1)
        if not isinstance(rid, str) or not re.fullmatch(r'CHNHCM-[0-9]{3}', rid):
            raise ValueError('duplicate or invalid local revision ID')
        if type(number) is not int or number < 1:
            raise ValueError('invalid local revision number')
        if number != latest_revisions.get(rid, 0) + 1:
            raise ValueError('duplicate or invalid local revision sequence')
        latest_revisions[rid] = number
        seen_paths = set()
        if not revision.get('files'):
            raise ValueError('empty local design revision')
        for item in revision['files']:
            path = item['path']
            if path not in expected or path in seen_paths:
                raise ValueError('unknown or duplicate revised design path: ' + path)
            seen_paths.add(path)
            if item['before_sha256'] != expected[path]:
                raise ValueError('broken revision chain: ' + path)
            after = item['after_sha256']
            if not re.fullmatch(r'[0-9a-f]{64}', after) or after == expected[path]:
                raise ValueError('invalid or unchanged revision digest: ' + path)
            expected[path] = after
    return expected
