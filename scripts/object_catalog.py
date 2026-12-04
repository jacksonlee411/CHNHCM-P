"""Validate type ownership, implementation slice coverage, and release evidence."""
from collections import Counter
import csv
import json
from pathlib import Path
import re
import subprocess

REGISTER = Path('internal/bootstrap/objectcatalog/register.json')
SURVEY = Path('docs/verification/data/406-detail-object-survey/objects.csv')
MODELS = {'业务对象／业务记录', '受控参考对象', '轻量配置项', '规则配置'}


def previous_keys(root):
    # Compare local edits with HEAD and a PR with its common integration base.
    refs = ['HEAD']
    base = subprocess.run(['git', 'merge-base', 'HEAD', 'origin/main'], cwd=root,
                          capture_output=True, text=True)
    if base.returncode == 0:
        refs.append(base.stdout.strip())
    keys = set()
    for ref in set(refs):
        previous = subprocess.run(['git', 'show', f'{ref}:{REGISTER}'], cwd=root,
                                  capture_output=True, text=True)
        if previous.returncode == 0:
            keys.update(row['key'] for row in json.loads(previous.stdout)['objects'])
    return keys


# These descriptions are delivered to every authorized installation.
BUSINESS_FIELDS = ('name', 'identity', 'unit', 'dates', 'menu', 'roles', 'entrySummary', 'lifecycle')
VERIFICATION_FIELDS = ('selection', 'verifiedScope', 'reviewConditions')
LOCAL_REFERENCE = re.compile(
    r'(?:localhost|127(?:\.\d+){3}|0\.0\.0\.0|\[::1\])(?=[:/\s）)]|$)|file://|'
    r'wt-dev-[a-z]\b|端口\s*[:：]?\s*\d{2,5}(?!\d)|(?<!\d)\d{2,5}\s*(?:端口|可定位)|'
    r'(?:/home/|/Users/|/tmp/|(?<![A-Za-z0-9])[A-Za-z]:[\\/])|'
    r'(?<![0-9a-f])[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}(?![0-9a-f])', re.I)


def repository_file(root, value, directories):
    if not isinstance(value, str) or not value.startswith(directories):
        return False
    path = Path(value)
    return (value == path.as_posix() and '..' not in path.parts
            and (root / path).resolve().is_relative_to(root) and (root / path).is_file())


def release_errors(root, row, reports):
    key = row['key']
    issues = []
    for field in VERIFICATION_FIELDS:
        if not isinstance(row.get(field), str) or not row[field].strip():
            issues.append(f'{key}: 缺少验证说明 {field}')
    for field, directories in [('pageSource', ('apps/web/', 'packages/ui/')), ('serverSource', ('internal/', 'cmd/'))]:
        if not repository_file(root, row.get(field), directories):
            issues.append(f'{key}: 实现定位无效 {field}')
    evidence = row.get('evidence')
    if (not isinstance(evidence, list) or not evidence
            or any(not repository_file(root, ref, 'docs/verification/') or ref not in reports for ref in evidence)):
        issues.append(f'{key}: 缺少已登记的验证证据')
    cases = row.get('testCases')
    if not isinstance(cases, list) or not cases:
        issues.append(f'{key}: 缺少可复跑用例')
    else:
        for case in cases:
            if not isinstance(case, dict):
                issues.append(f'{key}: 用例须登记文件和名称')
                continue
            path, name = case.get('file'), case.get('name')
            if not repository_file(root, path, ('internal/', 'tests/', 'apps/')) or not isinstance(name, str) or not name.strip():
                issues.append(f'{key}: 用例定位无效 {path}')
                continue
            found = False
            if path.endswith('_test.go'):
                source = (root / path).read_text(encoding='utf-8')
                found = name.startswith('Test') and re.search(r'^func ' + re.escape(name) + r'\(', source, re.M)
            elif path.endswith('.spec.ts'):
                source = (root / path).read_text(encoding='utf-8')
                found = re.search(r"""^\s*test\s*\(\s*(['"`])""" + re.escape(name) + r'\1\s*,',
                                  source, re.M)
            if not found:
                issues.append(f'{key}: 用例 {name} 未在 {path} 定位')
    return issues


def catalog_errors(root, register, contexts, documents, known_keys=()):
    rows = register['objects']
    entries = register['entries']
    keys = Counter(row['key'] for row in rows)
    errors = [f'{key}: 类型键重复' for key, count in keys.items() if count > 1]
    directory = {r['key']: r for r in rows}
    modules = {m for c in contexts for m in c['modules']}
    slices = {(s['module'], s['capability']) for c in contexts for s in c.get('slices', [])}
    delivered = {(s['module'], s['capability']) for c in contexts for s in c.get('slices', [])
                 if s['state'] == 'verified_slice'}
    covered = set()
    contracts = {d['path'] for d in documents['documents'] if d['status'] in ('active', 'in_review')}
    reports = {r['path'] for r in documents['governance']['verification_records']
               if r['status'] == 'final' and r['purpose'] != 'review'
               and any(check['result'] == 'passed' for check in r['results'])}
    for entry, path in entries.items():
        if not re.fullmatch(r'/[a-z][a-z0-9/-]*', path):
            errors.append(f'{entry}: 办理入口须为静态本地菜单路径')
    for row in rows:
        key, module, state = row['key'], row.get('module'), row.get('state')
        if not re.fullmatch(r'[a-z][A-Za-z0-9]*', key) or module not in modules or row.get('model') not in MODELS:
            errors.append(f'{key}: 类型键、所属模块或类别无效')
        if state not in ('design', 'delivered', 'retired'):
            errors.append(f'{key}: 登记状态无效')
        if not all(isinstance(row.get(field), str) and row[field].strip() for field in BUSINESS_FIELDS):
            errors.append(f'{key}: 缺少类型说明')
        if 'aliases' in row:
            aliases = row['aliases']
            if (not isinstance(aliases, list) or not aliases
                    or any(not isinstance(name, str) or not name.strip() or name != name.strip()
                           or LOCAL_REFERENCE.search(name) for name in aliases)
                    or len(set(aliases)) != len(aliases)):
                errors.append(f'{key}: 检索别名须为互异的跨环境页面名称')
        contract = row.get('contract', '')
        if (not repository_file(root, contract, 'docs/')
                or (contract not in contracts and not contract.startswith('docs/architecture/target/'))):
            errors.append(f'{key}: 合同未登记或不存在')
        for field in (*BUSINESS_FIELDS, *VERIFICATION_FIELDS):
            if isinstance(row.get(field), str) and LOCAL_REFERENCE.search(row[field]):
                errors.append(f'{key}: {field} 须使用跨环境说明')
        if state == 'delivered':
            if row.get('entry') not in entries:
                errors.append(f'{key}: 缺少办理入口')
            errors.extend(release_errors(root, row, reports))
        if state == 'retired' and not row.get('retirement'):
            errors.append(f'{key}: 须说明退役去向')
        successor = row.get('replacement')
        if successor and (state != 'retired' or successor == key or successor not in directory):
            errors.append(f'{key}: 替代类型无效')
        parent = row.get('parent')
        seen = {key}
        while parent:
            target = directory.get(parent)
            if parent in seen or target is None or (state == 'delivered' and target['state'] != 'delivered'):
                errors.append(f'{key}: 父对象错误或形成循环')
                break
            seen.add(parent)
            parent = target.get('parent')
        for capability in row.get('slices', []):
            ref = (module, capability)
            if state != 'retired' and ref not in slices:
                errors.append(f'{key}: 未登记的领域切片 {ref}')
            if state == 'delivered':
                covered.add(ref)
        if state == 'delivered' and not row.get('slices'):
            errors.append(f'{key}: 缺少已接入切片归属')
    for module, capability in sorted(delivered - covered):
        errors.append(f'{module}/{capability}: 已交付切片缺少业务对象归属')
    with (root / SURVEY).open(encoding='utf-8-sig') as survey:
        missing = {r['类型键'] for r in csv.DictReader(survey)} - keys.keys()
    errors.extend(f'{key}: 缺少 406 原类型键' for key in sorted(missing))
    errors.extend(f'{key}: 须保留已登记键并注明退役去向' for key in sorted(set(known_keys) - keys.keys()))
    return errors
