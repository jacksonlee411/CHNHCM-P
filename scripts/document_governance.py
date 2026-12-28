"""Read-only document governance checks, using only the Python standard library.

This deliberately parses the repository's small Markdown convention, not all of
CommonMark. Code fences are excluded from document headings, links and anchors.
"""

from datetime import date
from html.parser import HTMLParser
import json
import os
from pathlib import Path, PurePosixPath
import posixpath
import re
import subprocess
from urllib.parse import unquote, urlsplit


DOCUMENT_ID = re.compile(r'CHNHCM-[0-9]{3}\Z')
STABLE_ID = re.compile(r'(?:M(?:0[1-9]|1[0-9]|20)|X0[1-6])-(?:BR|SCN|AC)-(?!000)[0-9]{3}\Z')
STABLE_ID_MENTION = re.compile(r'\b(?:M\d{2}|X\d{2})-(?:BR|SCN|AC)-\d{3}\b')
STABLE_ANCHOR = re.compile(r'(?:m(?:0[1-9]|1[0-9]|20)|x0[1-6])-(?:br|scn|ac)-(?!000)[0-9]{3}\Z')
STABLE_ANCHOR_CANDIDATE = re.compile(r'[mx][0-9]{2}-(?:br|scn|ac)-[0-9]{3}\Z', re.IGNORECASE)
HEADINGS = re.compile(r'^(#{1,6})[ \t]+(.+?)[ \t]*#*[ \t]*$', re.MULTILINE)
IGNORED_DIRS = {'.git', '.local', 'node_modules', 'dist', '__pycache__'}
ASSET_STATES = {'registered', 'extracted', 'implemented', 'verified'}
TYPE_DIRECTORIES = {
    'governance': 'docs/governance/', 'decision': 'docs/adr/',
    'architecture': 'docs/architecture/', 'preservation': 'docs/assets/',
    'plan': 'docs/plans/', 'business_spec': 'docs/specs/',
    'functional_spec': 'docs/specs/', 'technical_design': 'docs/specs/',
    'guide': 'docs/guides/',
}
STATUSES = {'planned', 'draft', 'in_review', 'active', 'superseded', 'retired', 'cancelled'}
LEGACY_REPORTS = {'docs/verification/bootstrap.md', 'docs/verification/009-m02-terminology.md'}
REPORT_PURPOSES = {
    'acceptance': '业务验收', 'retest': '问题复验', 'review': '方案评审', 'assessment': '实施评审与问题排查',
    'technical': '技术验证', 'handoff': '环境与交付交接', 'governance': '治理检查',
}
EVIDENCE_ACCESS = {
    'repository': '本仓报告', 'public_ci': '本仓报告及公开 CI',
    'mixed': '本仓报告，部分原件需权限', 'restricted': '本仓仅有摘要，原件需权限',
}
PRIVATE_REPORT_NOTICE = '本次验收使用私有组织样本。原报告和附件由原仓保管，获权维护者可核对原始结果。'


def markdown_body(text):
    """Remove code blocks and HTML comments, preserving line numbers."""
    output = []
    fence = None
    comment = False
    inline_mask = mask_inline_code(text).split('\n') if '<!--' in text else []
    for number, line in enumerate(text.split('\n')):
        marker = re.match(r'^ {0,3}(`{3,}|~{3,})(.*)$', line)
        if fence is None and not comment and marker:
            fence = marker.group(1)
            output.append('')
        elif fence is not None:
            if marker and marker.group(1)[0] == fence[0] and len(marker.group(1)) >= len(fence) and not marker.group(2).strip():
                fence = None
            output.append('')
        elif not comment and line.startswith(('    ', '\t')):
            output.append('')
        else:
            if comment or '<!--' in line:
                line, comment = visible_comment_text(line, inline_mask[number], comment)
            output.append(line)
    return '\n'.join(output)


def visible_comment_text(line, inline_mask, comment):
    visible = []
    while line:
        if comment:
            close = line.find('-->')
            if close < 0:
                break
            visible.append(' ' * (close + 3))
            line = line[close + 3:]
            inline_mask = inline_mask[close + 3:]
            comment = False
        else:
            start = inline_mask.find('<!--')
            if start < 0:
                visible.append(line)
                break
            visible.append(line[:start])
            line = line[start:]
            inline_mask = inline_mask[start:]
            comment = True
    return ''.join(visible), comment


def link_definitions(text):
    """Resolve the reference labels supported by this repository's convention."""
    definitions = {}
    for match in re.finditer(r'^ {0,3}\[([^\]]+)\]:\s*(?:<([^>]+)>|(\S+))', markdown_prose(text), re.MULTILINE):
        definitions[' '.join(match.group(1).split()).casefold()] = match.group(2) or match.group(3)
    return definitions


def link_occurrences(body, definitions):
    """Return (start, end, label, target) for actual links, not their mentions."""
    links = []
    for match in re.finditer(r'!?\[([^\]\n]*)\]\(\s*(?:<([^>]+)>|([^\s)]+))(?:\s+["\'][^\n]*?["\'])?\s*\)', body):
        links.append((match.start(), match.end(), match.group(1), match.group(2) or match.group(3)))
    for match in re.finditer(r'!?\[([^\]\n]+)\]\[([^\]\n]*)\]', body):
        key = ' '.join((match.group(2) or match.group(1)).split()).casefold()
        if key in definitions and not any(start <= match.start() < end for start, end, _, _ in links):
            links.append((match.start(), match.end(), match.group(1), definitions[key]))
    for match in re.finditer(r'(?<![!\]])\[([^\]\n]+)\](?![\[(:])', body):
        key = ' '.join(match.group(1).split()).casefold()
        if key in definitions and not any(start <= match.start() < end for start, end, _, _ in links):
            links.append((match.start(), match.end(), match.group(1), definitions[key]))
    return sorted(links)


def markdown_links(text):
    """Return simple inline and reference-style destinations, excluding code."""
    return [target for _, _, _, target in link_occurrences(markdown_prose(text), link_definitions(text))]


def markdown_prose(text):
    """Exclude fences and matched inline code, including longer backtick runs."""
    return mask_inline_code(markdown_body(text))


def mask_inline_code(body):
    markers = list(re.finditer(r'`+', body))
    output, cursor, index = [], 0, 0
    while index < len(markers):
        marker = markers[index]
        prefix = body[:marker.start()]
        escaped = (len(prefix) - len(prefix.rstrip('\\'))) % 2 == 1
        if escaped:
            index += 1
            continue
        closing = next((other for other in range(index + 1, len(markers))
                        if markers[other].group() == marker.group()), None)
        if closing is None:
            index += 1
            continue
        end = markers[closing].end()
        output.append(body[cursor:marker.start()])
        output.append(re.sub(r'[^\n]', ' ', body[marker.start():end]))
        cursor, index = end, closing + 1
    output.append(body[cursor:])
    return ''.join(output)


class AnchorParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.anchors = []

    def handle_starttag(self, tag, attrs):
        if tag == 'a':
            anchor = next((value for key, value in attrs if key == 'id'), None)
            if anchor:
                self.anchors.append(anchor)


def markdown_anchors(text):
    """Return the IDs on actual anchor elements, excluding code examples."""
    if '<a' not in text.lower():
        return []
    parser = AnchorParser()
    parser.feed(markdown_prose(text))
    parser.close()
    return parser.anchors


def markdown_sections(text):
    sections = {fragment: " " + fragment.upper() if re.fullmatch(r"[mx]\d\d-(br|ac|scn|tl)-\d{3}", fragment) else ""
                for fragment in markdown_anchors(text)}
    for level, title in HEADINGS.findall(markdown_body(text)):
        # Plain numbered headings have a GitHub fragment. Use an explicit anchor for richer Markdown.
        number = re.match(r"(\d+(?:\.\d+)*) ", title)
        if len(level) > 1 and number and re.fullmatch(r"[\w .、，：/（）()\-]+", title):
            fragment = re.sub(r"[^\w -]", "", title.lower()).replace(" ", "-")
            sections[fragment] = " §" + number[1]
    return sections


def heading_errors(text, label, numbered=True):
    errors = []
    headings = HEADINGS.findall(markdown_body(text))
    if not headings or len(headings[0][0]) != 1 or sum(len(level) == 1 for level, _ in headings) != 1:
        errors.append(f'{label}: exactly one leading H1 required')
    counters = []
    for hashes, title in headings:
        level = len(hashes)
        if level == 1 or not numbered:
            continue
        match = re.match(r'^([1-9][0-9]*(?:\.[1-9][0-9]*)*)\s+\S', title)
        if level > 4 or not match:
            errors.append(f'{label}: numbered H2-H4 required: {hashes} {title}')
            continue
        numbers = [int(value) for value in match.group(1).split('.')]
        depth = level - 1
        if len(numbers) != depth or depth > len(counters) + 1:
            errors.append(f'{label}: heading level/number mismatch: {title}')
            continue
        expected = counters[:depth - 1] + [(counters[depth - 1] + 1) if len(counters) >= depth else 1]
        if numbers != expected:
            errors.append(f'{label}: discontinuous heading number: {title}; expected {".".join(map(str, expected))}')
        counters = numbers
    return errors


def safe_path(root, value):
    if not isinstance(value, str) or not value or '\x00' in value or '\\' in value:
        return None
    path = PurePosixPath(value)
    if path.is_absolute() or '..' in path.parts or str(path) != value:
        return None
    candidate = root / value
    if not candidate.resolve().is_relative_to(root.resolve()):
        return None
    return candidate


def private_blob_member(reference):
    """Return the file within a pinned custodial repository URL, without fetching it."""
    if not isinstance(reference, str):
        return None
    match = re.fullmatch(r'https://github\.com/jacksonlee411/CHNHCM/blob/[0-9a-f]{40}/([^?#]+)', reference)
    if not match:
        return None
    member = unquote(match[1])
    path = PurePosixPath(member)
    if path.is_absolute() or not path.parts or '..' in path.parts or '\x00' in member or '\\' in member or str(path) != member:
        return None
    return member


def asset_reference_exists(root, reference, checkout_files):
    if private_blob_member(reference) is not None:
        return True
    path = safe_path(root, reference)
    if path is None or reference not in checkout_files or not path.is_file():
        return False
    resolved = path.resolve().relative_to(root.resolve())
    return (str(resolved) in checkout_files
            and IGNORED_DIRS.isdisjoint((*PurePosixPath(reference).parts, *resolved.parts)))


def inventory_evidence_errors(root, inventory):
    errors = []
    listed = subprocess.check_output(['git', 'ls-files', '--cached', '--others', '--exclude-standard', '-z'], cwd=root)
    checkout_files = set(os.fsdecode(listed).split('\0'))

    def inspect(record, label, check_targets=False):
        state = record.get('state', record)
        if not isinstance(state, dict):
            errors.append(f'{label}: asset state must be an object')
            return
        if 'state' in record and not ASSET_STATES <= state.keys():
            errors.append(f'{label}: four asset states required')
        for key in state.keys() & (ASSET_STATES | {'complete_asset_verified'}):
            if type(state[key]) is not bool:
                errors.append(f'{label}.{key}: asset state must be boolean')
        if state.get('verified') and not any(record.get(key) for key in (
                'new_evidence', 'evidence', 'adoption_evidence', 'delivery_evidence')):
            errors.append(f'{label}: verified adoption requires evidence')
        for key, value in record.items():
            if key == 'state':
                continue
            field = f'{label}.{key}'
            if key == 'new_evidence' or (key == 'target_files' and (check_targets or state.get('implemented'))):
                if not isinstance(value, list):
                    errors.append(f'{field}: file references must be an array')
                    continue
                for ref in value:
                    if not asset_reference_exists(root, ref, checkout_files):
                        errors.append(f'{field}: missing or invalid reference: {ref}')
            elif key in {'source_record', 'evidence'} or key.endswith('_evidence'):
                if not asset_reference_exists(root, value, checkout_files):
                    errors.append(f'{field}: missing or invalid reference: {value}')
            elif isinstance(value, dict):
                inspect(value, field)
            elif isinstance(value, list):
                for index, entry in enumerate(value):
                    if isinstance(entry, dict):
                        inspect(entry, f'{field}[{index}]')

    for section in ('assets', 'external_verification_sources', 'native_verification_assets',
                    'experience_templates', 'third_party_dependencies'):
        for entry in inventory.get(section, []):
            label = entry.get('id') or entry.get('document') or entry.get('name')
            if section in ('assets', 'native_verification_assets') and 'state' not in entry:
                errors.append(f'{label}: missing asset states')
            if section in ('assets', 'native_verification_assets', 'external_verification_sources'):
                state = entry.get('state')
                if not isinstance(entry.get('new_evidence'), list) or (
                        isinstance(state, dict) and state.get('verified') and not entry['new_evidence']):
                    errors.append(f'{label}: new_evidence array required with references for a verified asset')
            if section == 'experience_templates' and 'source_record' not in entry:
                errors.append(f'{label}: missing source_record')
            if section == 'native_verification_assets' and 'target_files' not in entry:
                errors.append(f'{label}: missing target_files')
            inspect(entry, label, check_targets=section == 'native_verification_assets')
    return errors


def original_dirty_report_commit(git, base, path):
    registry = 'docs/governance/registry.json'
    history = git('log', '--full-history', '--reverse', '--topo-order', '--ancestry-path',
                  '--format=%H', f'{base}..HEAD', '--', registry, path).decode().splitlines()
    first_saved = None
    saw_draft = False
    for commit in [base, *history]:
        data = git('show', f'{commit}:{registry}')
        records = json.loads(data).get('governance', {}).get('verification_records', []) if data else []
        entry = next((r for r in records if r.get('path') == path), None)
        if entry is None:
            if first_saved is None and git('cat-file', '-t', f'{commit}:{path}').strip() == b'blob':
                first_saved = commit
        elif entry.get('status') == 'draft':
            saw_draft = True
        elif entry.get('status') == 'final':
            if entry.get('base_commit') != base or entry.get('working_tree') != 'dirty':
                return None
            # Older reports can predate their ledger entry. A later import or
            # erratum cannot supply source that was absent in the original.
            return commit if saw_draft or first_saved is None else first_saved
    return None if saw_draft else first_saved


def historical_source_exists(root, record, relative):
    """Resolve a retired source at the tested base or the original dirty report."""
    if not record or record.get('status') != 'final':
        return False
    base = record.get('base_commit')
    if not isinstance(base, str) or not re.fullmatch(r'[0-9a-f]{40}', base):
        return False
    if safe_path(root, relative) is None or relative.split('/')[0] not in {
            'internal', 'tests', 'scripts', 'api', 'apps', 'packages', 'db', 'cmd'}:
        return False

    def git(*args):
        result = subprocess.run(['git', *args], cwd=root, capture_output=True)
        return result.stdout if result.returncode == 0 else b''

    def contains_source(commit):
        return git('cat-file', '-t', f'{commit}:{relative}').strip() in {b'blob', b'tree'}

    if git('cat-file', '-t', base).strip() != b'commit':
        return False
    if contains_source(base):
        return True
    if record.get('working_tree') != 'dirty':
        return False
    path = record.get('path')
    report = safe_path(root, path)
    if report is None or not path.startswith('docs/verification/') or not report.is_file():
        return False

    commit = original_dirty_report_commit(git, base, path)
    if commit is None or not contains_source(commit):
        return False
    original = git('show', f'{commit}:{path}').decode()
    for target in markdown_links(original):
        url = urlsplit(target)
        if not url.scheme and not url.netloc and url.path:
            resolved = posixpath.normpath(posixpath.join(posixpath.dirname(path), unquote(url.path)))
            if resolved == relative:
                return True
    return False


def is_date(value):
    if not isinstance(value, str) or not re.fullmatch(r'\d{4}-\d{2}-\d{2}', value):
        return False
    try:
        date.fromisoformat(value)
        return True
    except ValueError:
        return False


def query_check_errors(root, report, reports):
    """Check evidence references and recorded counts. Actual plans run in integration."""
    if 'query_checks' not in report:
        return []
    checks = report['query_checks']
    label = f"{report['path']}: query_checks"
    if not isinstance(checks, list) or not checks:
        return [f'{label} requires at least one check']
    errors = []
    for i, check in enumerate(checks):
        prefix = f'{label}[{i}]'
        if not isinstance(check, dict):
            errors.append(f'{prefix}: expected an object')
            continue
        for key in ('entry', 'metric'):
            if not isinstance(check.get(key), str) or not check[key].strip():
                errors.append(f'{prefix}: missing {key}')
        source = safe_path(root, check.get('source'))
        if not source or not source.is_file() or source.suffix not in ('.go', '.sql') or source.name.endswith('_test.go'):
            errors.append(f'{prefix}: missing query source')
        evidence = check.get('evidence')
        if not isinstance(evidence, str) or evidence not in reports:
            errors.append(f'{prefix}: registered evidence required')
        file = safe_path(root, check.get('test_file'))
        test = check.get('test')
        if not (file and file.is_file() and file.name.endswith('_test.go')
                and isinstance(test, str) and re.fullmatch(r'Test[A-Z0-9_]\w*', test)
                and re.search(rf'(?m)^func {test}\(\w+ \*testing\.T\)[ \t]+\{{', file.read_text(encoding='utf-8'))):
            errors.append(f'{prefix}: missing Go regression test')
        samples = check.get('samples')
        if not isinstance(samples, list) or len(samples) < 2:
            errors.append(f'{prefix}: at least two sizes required')
            continue
        sizes = set()
        for sample in samples:
            if not isinstance(sample, dict) or not all(
                    type(sample.get(k)) is int and sample[k] > 0 for k in ('size', 'observed', 'limit')):
                errors.append(f'{prefix}: expected positive integer size, observed and limit')
                continue
            if sample['size'] in sizes:
                errors.append(f'{prefix}: repeated sample size')
            sizes.add(sample['size'])
            if sample['observed'] > sample['limit']:
                errors.append(f"{prefix}: size {sample['size']} exceeds budget "
                              f"({sample['observed']} > {sample['limit']})")
    return errors


def validate_governance(root, registry):
    """Validate the v2 snapshot; no claim of Git-history transition auditing."""
    root = Path(root)
    errors = []

    def require(condition, message):
        if not condition:
            errors.append(message)

    def nonempty(value):
        return isinstance(value, str) and bool(value.strip())

    def strings(value):
        return isinstance(value, list) and all(nonempty(item) for item in value)

    def existing_file(value, label):
        path = safe_path(root, value)
        require(path is not None and path.is_file(), f'{label}: missing or unsafe evidence path: {value}')
        return path

    if not isinstance(registry, dict):
        return ['registry must be an object']
    require(registry.get('schema_version') == 2, 'registry schema_version must be 2')
    documents = registry.get('documents')
    governance = registry.get('governance')
    branches = registry.get('fixed_branches')
    if not isinstance(documents, list) or not isinstance(governance, dict) or not isinstance(branches, list):
        return errors + ['registry requires documents, governance and fixed_branches']
    ranges = {}
    for branch in branches:
        if not isinstance(branch, dict) or not isinstance(branch.get('document_range'), dict):
            errors.append('invalid fixed branch record')
            continue
        limits = branch['document_range']
        if not isinstance(branch.get('branch'), str) or type(limits.get('start')) is not int or type(limits.get('end')) is not int:
            errors.append('invalid branch document range')
            continue
        workstream = branch.get('primary_workstream')
        require('primary_workstream' in branch and (workstream is None or nonempty(workstream)),
                f'{branch["branch"]}: primary_workstream must be present and contain text or null')
        ranges[branch['branch']] = range(limits['start'], limits['end'] + 1)

    require(governance.get('legacy_documents') == [], 'legacy_documents must be empty; numbered documents have no format exemption')
    require(nonempty(governance.get('migration_note')), 'governance migration_note required')
    by_id = {}
    registered_paths = {}
    required = {'id', 'title', 'path', 'owner_branch', 'owner_role', 'status', 'type', 'modules', 'scope',
                'owner', 'format', 'review', 'execution_status', 'superseded_by', 'closure', 'archive'}
    for doc in documents:
        if not isinstance(doc, dict):
            errors.append('document record must be an object')
            continue
        label = doc.get('id', '<missing ID>')
        require(required <= doc.keys(), f'{label}: missing metadata fields: {sorted(required - doc.keys())}')
        valid_id = isinstance(label, str) and bool(DOCUMENT_ID.fullmatch(label))
        require(valid_id and label != 'CHNHCM-000', f'invalid document ID: {label}')
        if not valid_id:
            continue
        require(label not in by_id, f'duplicate document ID: {label}')
        by_id[label] = doc
        owner_branch = doc.get('owner_branch')
        require(isinstance(owner_branch, str) and owner_branch in ranges and int(label[-3:]) in ranges[owner_branch],
                f'{label}: document number outside owner_branch range')
        for field in ('title', 'owner_role', 'scope'):
            require(nonempty(doc.get(field)), f'{label}: {field} required')
        require(doc.get('owner') is None or nonempty(doc['owner']), f'{label}: owner must be null or a name')
        modules = doc.get('modules')
        require(strings(modules) and len(modules) == len(set(modules)) and all(re.fullmatch(r'M(?:0[1-9]|1[0-9]|20)|X0[1-6]', module) for module in modules),
                f'{label}: invalid modules')
        status = doc.get('status')
        kind = doc.get('type')
        require(isinstance(status, str) and status in STATUSES, f'{label}: invalid document status: {status}')
        require(isinstance(kind, str) and kind in TYPE_DIRECTORIES, f'{label}: invalid document type: {kind}')
        require(doc.get('format') == 'numbered', f'{label}: document format must be numbered')
        path_value = doc.get('path')
        path = safe_path(root, path_value)
        require(path is not None and path_value.startswith('docs/') and path.suffix == '.md', f'{label}: invalid document path')
        if path is None or not isinstance(path_value, str):
            continue
        require(path_value not in registered_paths, f'duplicate document path: {path_value}')
        registered_paths[path_value] = doc
        require(bool(re.fullmatch(label[-3:] + r'-[a-z0-9]+(?:-[a-z0-9]+)*\.md', path.name)), f'{label}: filename must use its number and a lowercase slug')
        execution = doc.get('execution_status')
        closed = status in ('superseded', 'retired', 'cancelled') or (
            kind == 'plan' and execution in ('completed', 'cancelled'))
        archive = doc.get('archive')
        deferral = doc.get('archive_deferral')
        if closed and path.is_file() and archive is None:
            require(isinstance(deferral, dict), f'{label}: physical archive or substantive handoff deferral required')
        if deferral is not None:
            require(closed and path.is_file() and archive is None, f'{label}: deferral applies only to an unarchived closed document')
            require(isinstance(deferral, dict) and deferral.get('kind') in ('rules_pending', 'handoff_pending')
                    and all(nonempty(deferral.get(key)) for key in ('reason', 'owner_role', 'recheck')),
                    f'{label}: deferral requires a pending rule or handoff, reason, owner and recheck')
        if archive is None:
            require(isinstance(kind, str) and kind in TYPE_DIRECTORIES and path_value.startswith(TYPE_DIRECTORIES[kind]), f'{label}: path does not match document type')
        else:
            require(isinstance(archive, dict), f'{label}: archive must be null or an object')
            require(path.is_file() and not path.is_symlink(), f'{label}: archive requires an existing regular document file')
            if isinstance(archive, dict):
                require(is_date(archive.get('date')) and nonempty(archive.get('reason')), f'{label}: archive date/reason required')
                previous = archive.get('previous_path')
                previous_file = safe_path(root, previous)
                require(previous_file is not None and isinstance(kind, str) and kind in TYPE_DIRECTORIES
                        and previous.startswith(TYPE_DIRECTORIES[kind])
                        and bool(re.fullmatch(label[-3:] + r'-[a-z0-9]+(?:-[a-z0-9]+)*\.md', previous_file.name)),
                        f'{label}: invalid archive previous_path')
                if previous_file is not None and previous.startswith('docs/'):
                    require(path_value == 'docs/archive/' + previous.removeprefix('docs/'),
                            f'{label}: archive path must mirror the full original path below docs/')
                    require(not previous_file.exists() and not previous_file.is_symlink(),
                            f'{label}: original file still exists after physical archival')
            require(path_value.startswith('docs/archive/'), f'{label}: archived document must be in docs/archive/')
            require(closed, f'{label}: effective specification cannot be archived')
        if status == 'planned':
            require(not path.exists(), f'{label}: planned document must not have a file')
        elif status != 'cancelled':
            require(path.is_file(), f'{label}: document file required for {status}')
        if path.exists():
            require(path.is_file() and not path.is_symlink(), f'{label}: document must be a regular local file')
            if path.is_file():
                text = path.read_text(encoding='utf-8')
                lines = text.splitlines()
                require(bool(lines) and lines[0] == f'# {label} {doc.get("title")}', f'{label}: first heading must exactly match ID/title')
                errors.extend(heading_errors(text, path_value))
        review = doc.get('review')
        if review is not None:
            require(isinstance(review, dict), f'{label}: review must be null or an object')
            if isinstance(review, dict):
                require(is_date(review.get('date')) and all(nonempty(review.get(key)) for key in ('reviewer', 'scope')), f'{label}: review date/reviewer/scope required')
                require(review.get('result') in ('accepted', 'changes_requested'), f'{label}: invalid review result')
                existing_file(review.get('evidence'), f'{label} review')
        if status == 'active':
            require(isinstance(review, dict) and review.get('result') == 'accepted', f'{label}: active document requires accepted review')
        require(execution in ('not_started', 'in_progress', 'completed', 'cancelled') if kind == 'plan' else execution is None,
                f'{label}: invalid execution_status for type')
        closure = doc.get('closure')
        if closure is not None:
            require(isinstance(closure, dict) and is_date(closure.get('date')) and nonempty(closure.get('reason')), f'{label}: invalid closure')
        if closed:
            require(isinstance(closure, dict), f'{label}: closure required')
        replacements = doc.get('superseded_by')
        require(strings(replacements) and len(replacements) == len(set(replacements)), f'{label}: superseded_by must be a unique ID array')
        if status == 'superseded':
            require(isinstance(replacements, list) and bool(replacements), f'{label}: superseded document requires a replacement')
    require(nonempty(governance.get('policy_document')) and governance['policy_document'] in by_id, 'governance policy_document must be registered')
    for label, doc in by_id.items():
        replacements = doc.get('superseded_by')
        if not strings(replacements):
            continue
        for replacement in replacements:
            require(replacement in by_id and replacement != label, f'{label}: missing or self replacement: {replacement}')
            if replacement in by_id and replacement != label:
                successor = by_id[replacement]
                require(successor.get('status') in ('active', 'superseded', 'retired'),
                        f'{label}: replacement must be an adopted document: {replacement}')
                successor_path = safe_path(root, successor.get('path'))
                require(successor_path is not None and successor_path.is_file(),
                        f'{label}: replacement document file required: {replacement}')
    visiting, visited = set(), set()

    def visit(label):
        if label in visiting:
            errors.append(f'cyclic document replacement: {label}')
            return
        if label in visited:
            return
        visiting.add(label)
        replacements = by_id[label].get('superseded_by')
        for replacement in replacements if strings(replacements) else []:
            if replacement in by_id:
                visit(replacement)
        visiting.remove(label)
        visited.add(label)

    for label in by_id:
        visit(label)

    reports = governance.get('verification_records')
    report_paths = {}
    private_report_sections = {}
    if not isinstance(reports, list):
        errors.append('governance verification_records must be an array')
        reports = []
    for report in reports:
        if not isinstance(report, dict):
            errors.append('verification record must be an object')
            continue
        value = report.get('path')
        label = f'verification {value}'
        report_fields = {'path', 'related_documents', 'format', 'status', 'date', 'base_commit', 'working_tree',
                         'change_description', 'environment', 'scope', 'results', 'limitations',
                         'purpose', 'conclusion', 'evidence_access'}
        require(report_fields <= report.keys(), f'{label}: missing report metadata fields: {sorted(report_fields - report.keys())}')
        path = existing_file(value, label)
        if path is None or not isinstance(value, str):
            continue
        require(value.startswith('docs/verification/') and path.suffix == '.md', f'{label}: invalid report location')
        require(value not in report_paths and value not in registered_paths, f'{label}: duplicate report path')
        report_paths[value] = report
        related = report.get('related_documents')
        require(strings(related) and bool(related) and len(related) == len(set(related)) and all(item in by_id for item in related), f'{label}: related document IDs required')
        require(report.get('format') in ('numbered', 'legacy'), f'{label}: invalid format')
        legacy_report = report.get('format') == 'legacy' and value in LEGACY_REPORTS
        require(report.get('format') != 'legacy' or legacy_report, f'{label}: legacy report format is restricted to original evidence')
        require(report.get('status') in ('draft', 'final'), f'{label}: invalid report status')
        purpose = report.get('purpose')
        access = report.get('evidence_access')
        require(isinstance(purpose, str) and purpose in REPORT_PURPOSES, f'{label}: invalid report purpose')
        require(isinstance(access, str) and access in EVIDENCE_ACCESS, f'{label}: invalid evidence access')
        conclusion = report.get('conclusion')
        require(nonempty(conclusion) and conclusion.splitlines() == [conclusion],
                f'{label}: one-line conclusion required')
        require(is_date(report.get('date')), f'{label}: invalid date')
        commit = report.get('base_commit')
        unknown_bootstrap = legacy_report and value == 'docs/verification/bootstrap.md' and commit is None
        require(unknown_bootstrap or (isinstance(commit, str) and bool(re.fullmatch(r'[0-9a-f]{40}', commit))), f'{label}: tested base commit required')
        working_tree = report.get('working_tree')
        require(working_tree in ('clean', 'dirty', 'historical-unspecified'), f'{label}: invalid working_tree')
        require(working_tree != 'historical-unspecified' or legacy_report, f'{label}: new reports must identify working tree state')
        require(not unknown_bootstrap or working_tree == 'historical-unspecified', f'{label}: unknown historical baseline must remain explicit')
        for key in ('change_description', 'environment', 'scope'):
            require(nonempty(report.get(key)), f'{label}: {key} required')
        require(strings(report.get('limitations')), f'{label}: limitations must be a string array')
        results = report.get('results')
        require(isinstance(results, list) and bool(results), f'{label}: results required')
        for result in results if isinstance(results, list) else []:
            if not isinstance(result, dict):
                errors.append(f'{label}: result must be an object')
                continue
            require(nonempty(result.get('check')), f'{label}: check description required')
            require(result.get('result') in ('passed', 'failed', 'interrupted', 'not_run'), f'{label}: invalid check result')
            existing_file(result.get('evidence'), label)
            if result.get('private_evidence'):
                require(access in ('mixed', 'restricted'), f'{label}: private evidence requires restricted or mixed access')
        if path.is_file():
            report_text = path.read_text(encoding='utf-8')
            if PRIVATE_REPORT_NOTICE in report_text.splitlines():
                require(access == 'restricted', f'{label}: private report pointer requires restricted access')
            if access == 'restricted':
                private_report_sections[value] = markdown_sections(report_text)
            errors.extend(heading_errors(report_text, value, numbered=not legacy_report))
            for level, title in HEADINGS.findall(markdown_body(report_text)):
                if len(level) == 1:
                    for identifier in re.findall(r'\bCHNHCM-\d{3}\b', title):
                        require(strings(related) and identifier in related, f'{label}: title ID must be in related_documents: {identifier}')

    for value, report in report_paths.items():
        errors.extend(query_check_errors(root, report, report_paths))
        if 'follow_up' in report:
            target = report['follow_up']
            require(isinstance(target, str) and target in report_paths and target != value,
                    f'verification {value}: follow_up must point to another registered report')

    markdown = {}
    for directory, directories, files in os.walk(root):
        directories[:] = [name for name in directories if name not in IGNORED_DIRS]
        for filename in files:
            if not filename.lower().endswith('.md'):
                continue
            path = Path(directory) / filename
            relative = path.relative_to(root).as_posix()
            if not path.resolve().is_relative_to(root.resolve()):
                errors.append(f'Markdown path escapes repository: {relative}')
                continue
            markdown[relative] = path.read_text(encoding='utf-8')
            require(path.parent != root or filename == 'AGENTS.md', f'root Markdown must be AGENTS.md: {relative}')
            exempt = relative.startswith(('docs/architecture/target/', 'docs/templates/'))
            if relative not in registered_paths and relative not in report_paths:
                numbered_name = re.match(r'\d{3}-', filename)
                numbered_title = any(len(level) == 1 and re.match(r'CHNHCM-\d{3}\b', title) for level, title in HEADINGS.findall(markdown_body(markdown[relative])))
                managed = any(relative.startswith(prefix) for prefix in TYPE_DIRECTORIES.values()) or relative.startswith(('docs/verification/', 'docs/archive/'))
                require(not numbered_name and not numbered_title and (exempt or not managed or filename == 'README.md'), f'unregistered document or report: {relative}')

    graph = {}
    global_stable = {}
    for value, text in markdown.items():
        body = markdown_body(text)
        anchors = markdown_anchors(text)
        if not value.startswith(('docs/architecture/target/', 'docs/templates/')):
            document = registered_paths.get(value)
            historical = document is not None and (
                document.get('archive') is not None or document.get('status') in ('superseded', 'retired', 'cancelled'))
            local_stable = set()
            for anchor in anchors:
                if STABLE_ANCHOR_CANDIDATE.fullmatch(anchor):
                    require(bool(STABLE_ANCHOR.fullmatch(anchor)), f'invalid stable ID anchor: {anchor} ({value}); use M01-M20/X01-X06 and 001-999')
                    require(anchor not in local_stable, f'duplicate stable ID anchor in document: {anchor} ({value})')
                    local_stable.add(anchor)
                    if not historical:
                        require(anchor not in global_stable, f'duplicate stable ID anchor: {anchor} ({value})')
                        global_stable[anchor] = value
            definitions = link_definitions(text)
            for _, title in HEADINGS.findall(body):
                prose = markdown_prose(title)
                unlinked = list(prose)
                for start, end, label, target in link_occurrences(prose, definitions):
                    url = urlsplit(target)
                    for identifier in STABLE_ID_MENTION.findall(label):
                        require(bool(STABLE_ID.fullmatch(identifier)), f'{value}: invalid stable ID: {identifier}')
                        require(not (url.scheme or url.netloc) and unquote(url.fragment) == identifier.lower(),
                                f'{value}: stable ID reference must target its own local anchor: {identifier} -> {target}')
                    unlinked[start:end] = ' ' * (end - start)
                for identifier in STABLE_ID_MENTION.findall(''.join(unlinked)):
                    require(bool(STABLE_ID.fullmatch(identifier)), f'{value}: invalid stable ID: {identifier}')
                    require(identifier.lower() in anchors, f'{value}: stable ID heading requires explicit anchor: {identifier}')
        graph[value] = []
        for target in markdown_links(text):
            url = urlsplit(target)
            if url.scheme or url.netloc:
                continue
            resolved = ((root / value).parent / unquote(url.path)).resolve() if url.path else (root / value).resolve()
            if not resolved.is_relative_to(root.resolve()):
                errors.append(f'{value}: link escapes repository: {target}')
                continue
            relative = resolved.relative_to(root.resolve()).as_posix()
            require(resolved.exists() or historical_source_exists(root, report_paths.get(value), relative),
                    f'{value}: broken local link: {target}')
            if relative in markdown:
                graph[value].append(relative)
                fragment = unquote(url.fragment)
                if fragment and relative in private_report_sections:
                    require(fragment in private_report_sections[relative], f'{value}: missing public report section: {target}')
                if STABLE_ANCHOR_CANDIDATE.fullmatch(fragment):
                    require(bool(STABLE_ANCHOR.fullmatch(fragment)), f'{value}: invalid stable ID target: {target}')
                if fragment.startswith(('term-', 'source-')) or STABLE_ANCHOR_CANDIDATE.fullmatch(fragment):
                    require(fragment in markdown_anchors(markdown[relative]), f'{value}: missing explicit target anchor: {target}')
    reachable = set()
    pending = ['docs/index.md']
    while pending:
        value = pending.pop()
        if value not in reachable:
            reachable.add(value)
            pending.extend(graph.get(value, []))
    for value, doc in registered_paths.items():
        if (root / value).is_file():
            require(value in reachable, f'document not reachable from docs/index.md: {value}')
    for value in report_paths:
        require(value in reachable, f'report not reachable from docs/index.md: {value}')
    return errors
