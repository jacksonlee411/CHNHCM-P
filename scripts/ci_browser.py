#!/usr/bin/env python3
"""Check actual Playwright inventories before running an admitted CI shard."""
import argparse
from collections import Counter, defaultdict
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

from ci_policy import ROOT, POLICY, browser_files, validate_plan
from ci_coverage import inventory_part
from ci_shards import FULL_BROWSER, SECONDS, balanced_groups, browser_seconds, selected_browser_count


EMPTY_PAYROLL_ENTRY = '000-payroll-empty223.spec.ts'
EMPTY_PAYROLL_TITLE = '223 首次进入工资工作台、取消建期及恢复无效查询'

PREFLIGHT_CASES = (
    ('operation-permissions.spec.ts', 'TL380/382 在途日志失效、历史切换和原上界刷新'),
    ('staffing307.spec.ts', 'Staffing307 admin 双对象桌面布局及取消'),
    ('staffing309.spec.ts', '309 grade admin V01 AC017/020/021/022/023/028/030'),
    ('staffing312-hierarchy.spec.ts', '139 查询者聚焦结构日期后收到默认日期仍可输入并查询'),
    ('staffing314.spec.ts', '314 T04 双维查询、返回与固定选择 899px'),
)
PREFLIGHT_TITLES = tuple(title for _, title in PREFLIGHT_CASES)
PAYROLL_ENTRY = 'payroll045.spec.ts'
SUITE_ENV = 'CHNHCM_BROWSER_SUITE'


def title_args(titles):
    # Playwright grep matches the full title including the project and suite.
    return ['--grep', '(?:' + '|'.join(re.escape(title) for title in titles) + ')$']


def inventory(report, expected_titles=(), locations=None):
    if report.get('errors'):
        raise ValueError('Playwright discovery errors')
    found = {}
    titles = []

    def entry_path(value):
        path = Path(value)
        if path.is_absolute():
            path = path.relative_to(report['config']['rootDir'])
        return path.as_posix()

    def visit(suite, owner=None):
        # File filters select the entry suite. spec.file can point to a
        # shared helper imported by several distinct entry suites.
        if not owner and suite.get('file', '').endswith('.spec.ts'):
            owner = entry_path(suite['file'])
        for spec in suite.get('specs', []):
            for test in spec['tests']:
                key = (test['projectName'], spec['file'], spec['id'])
                if key in found:
                    raise ValueError('duplicate discovered test')
                entry = owner or entry_path(spec['file'])
                # Playwright runs ordinary files in discovery order with one worker.
                # Any earlier business case could already have created a pay period.
                if entry == EMPTY_PAYROLL_ENTRY or spec.get('title') == EMPTY_PAYROLL_TITLE:
                    if (entry != EMPTY_PAYROLL_ENTRY or spec.get('title') != EMPTY_PAYROLL_TITLE
                            or key[0] != 'chromium' or any(k[0] == 'chromium' for k in found)):
                        raise ValueError('empty payroll case must run once, first in chromium')
                found[key] = entry
                if locations is not None and owner in SECONDS['browser_halves'] and test['projectName'] == 'chromium':
                    if entry_path(spec['file']) != owner:
                        raise ValueError(f'cannot select shared declarations by line in {owner}')
                    locations[owner][spec['line']] += 1
                if expected_titles and test['projectName'] == 'chromium':
                    titles.append(spec['title'])
        for child in suite.get('suites', []):
            visit(child, owner)
    visit(report)
    if not found:
        raise ValueError('empty Playwright inventory')
    if expected_titles and sorted(titles) != sorted(expected_titles):
        raise ValueError('missing or ambiguous preflight browser case')
    return found


def verify_partition(whole, shards, dependencies):
    counts = Counter(key for shard in shards for key in shard)
    if any(not shard for shard in shards) or set(counts) != set(whole):
        raise ValueError('empty shard, missing or unknown test')
    if any(count != 1 and key[0] not in dependencies for key, count in counts.items()):
        raise ValueError('non-dependency test runs more than once')
    return {'unique_tests': len(whole), 'executions': sum(counts.values()),
            'shard_counts': list(map(len, shards)),
            'inventory_sha256': hashlib.sha256(json.dumps(sorted(whole)).encode()).hexdigest()}


def selected_files(scope, root=ROOT):
    return browser_files(json.loads((root / POLICY).read_text()), root) if scope == 'geography' else []


def arguments(files):
    filters = []
    for selector in files:
        path, separator, line = selector.partition(':')
        filters.append('(?:^|/)' + re.escape(path) + '$' + separator + line)
    return filters


def shard_files(selected, total, dependencies, locations=None):
    entries = sorted({owner for key, owner in selected.items() if key[0] not in dependencies})
    if not entries and total == 1:
        return [sorted(set(selected.values()))]
    weights = {}
    for entry in entries:
        seconds = browser_seconds(entry)
        if entry not in SECONDS['browser_halves']:
            weights[(entry,)] = seconds
            continue
        # Keep parameterized cases on the same declaration together, in source order.
        counts = locations[entry]
        lines = sorted(counts)
        if len(lines) < 2:
            raise ValueError(f'{entry} needs two distinct declarations')
        seen, count = 0, counts.total()
        for index, line in enumerate(lines[:-1], 1):
            seen += counts[line]
            if seen * 2 >= count:
                break
        for section in [lines[:index], lines[index:]]:
            selectors = tuple(f'{entry}:{line}' for line in section)
            weights[selectors] = seconds * sum(counts[line] for line in section) / count
    return [[selector for unit in group for selector in unit]
            for group in balanced_groups(list(weights), total, weights.__getitem__)]


def discover(args, expected_titles=(), locations=None, *, suite=''):
    result = subprocess.check_output(['corepack', 'pnpm', 'exec', 'playwright', 'test',
                                     '--config', 'tests/e2e/playwright.config.ts',
                                     *args, '--list', '--reporter=json'], cwd=ROOT,
                                     env={**os.environ, SUITE_ENV: suite or 'inventory'})
    return inventory(json.loads(result), expected_titles, locations)


def smoke_suites(args, selected, dependencies):
    """Keep CLI filtering intact, including grep exclusions and declaration lines."""
    setup = {key: owner for key, owner in selected.items() if key[0] in dependencies}
    payroll = {key: owner for key, owner in selected.items()
               if key not in setup and owner == PAYROLL_ENTRY}
    if not payroll:
        # A native Playwright shard is computed from the complete file set.
        # Excluding 045 can move a boundary even when this shard had no 045.
        if (any(arg.partition('=')[0] == '--shard' for arg in args)
                and discover(args, suite='ordinary') != selected):
            raise ValueError('native --shard changes the selected cases; use scripts/ci_browser.py run')
        return ['ordinary']
    if set(dependencies) != {key[0] for key in setup} or '--no-deps' in args:
        raise ValueError('payroll045 requires its setup dependencies')
    ordinary = {key: owner for key, owner in selected.items() if key not in payroll}
    groups = []
    if ordinary.keys() != setup.keys():
        groups.append(('ordinary', ordinary))
    groups.append(('payroll045', payroll | setup))
    for suite, expected in groups:
        # Compare owners too: declarations may live in a shared helper.
        if discover(args, suite=suite) != expected:
            raise ValueError(f'{suite} browser cases or dependencies differ from selection')
    return [suite for suite, _ in groups]


def profile_args(selected, ci):
    if PAYROLL_ENTRY in selected.values():
        dependencies = json.loads((ROOT / POLICY).read_text())['dependency_projects']
        if all(owner == PAYROLL_ENTRY or key[0] in dependencies for key, owner in selected.items()):
            return ['--payroll045']
    return ['--profile', 'ci-browser'] if ci else []


def check_inventory(files, total, split=False, coverage_output=None):
    dependencies = json.loads((ROOT / POLICY).read_text())['dependency_projects']
    locations = defaultdict(Counter)
    whole = discover([], locations=locations)
    if EMPTY_PAYROLL_ENTRY not in whole.values():
        raise ValueError('missing empty payroll case in full inventory')
    selected = discover(arguments(files)) if files else whole
    expected = {key for key, owner in whole.items() if not files or owner in files or key[0] in dependencies}
    if set(selected) != expected or not set(files) <= set(selected.values()):
        raise ValueError('consumer files absent from configuration or selection differs from full inventory')
    early = title_args(PREFLIGHT_TITLES)
    shards = [discover(early, PREFLIGHT_TITLES)] if split else []
    remaining = ['--grep-invert', early[1]] if split else []
    repeat_setup = [0] * len(shards)
    for group in shard_files(selected, total, dependencies, locations):
        selectors = arguments(group) + remaining
        shard = discover(selectors)
        suites = smoke_suites(selectors, shard, dependencies)
        repeat_setup.append((len(suites) - 1) * sum(key[0] in dependencies for key in shard))
        shards.append(shard)
    result = verify_partition(selected, shards, dependencies)
    # A mixed shard is one logical unit for reuse. Its two fresh databases
    # each require the complete setup project.
    result['executions'] += sum(repeat_setup)
    result['shard_counts'] = [n + extra for n, extra in zip(result['shard_counts'], repeat_setup, strict=True)]
    if split and coverage_output:
        parts = [inventory_part([(*key, owner) for key, owner in shard.items()], shard.values())
                 for shard in shards]
        coverage_output.write_text(json.dumps(parts))
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('command', choices=['check', 'run', 'preflight'])
    parser.add_argument('--scope', choices=['full', 'geography'], help='local inventory only; CI uses CI_PLAN')
    parser.add_argument('--shard', type=int)
    parser.add_argument('--coverage-output', type=Path, help='write the checked full partition for PR reuse')
    args = parser.parse_args()
    if os.environ.get('CI_PLAN'):
        plan = json.loads(os.environ['CI_PLAN'])
        validate_plan(plan, os.environ)
        scope = plan['scope']
        total, files = plan['browser_shards'], plan['browser_files']
        if not total:
            raise ValueError('browser suite is not in the current plan')
    elif args.scope:
        scope = args.scope
        files = selected_files(args.scope)
        total = selected_browser_count(files) if files else FULL_BROWSER
    else:
        parser.error('CI_PLAN or an explicit local --scope is required')
    early = title_args(PREFLIGHT_TITLES)
    split = scope == 'full'
    remaining = ['--grep-invert', early[1]] if split else []
    if args.command == 'check':
        print(json.dumps(check_inventory(files, total, split, args.coverage_output)))
    else:
        if args.command == 'preflight':
            if scope != 'full' or args.shard is not None:
                parser.error('preflight requires a full selection and no shard')
            selected_args = early
        else:
            if args.shard is None:
                parser.error('run requires a shard')
            if not 1 <= args.shard <= total:
                parser.error('invalid browser shard')
            dependencies = json.loads((ROOT / POLICY).read_text())['dependency_projects']
            locations = defaultdict(Counter)
            selected = discover(arguments(files), locations=locations)
            groups = shard_files(selected, total, dependencies, locations)
            selected_args = arguments(groups[args.shard - 1]) + remaining
        selected = discover(selected_args, PREFLIGHT_TITLES if args.command == 'preflight' else ())
        print(json.dumps({'phase': args.command, 'shard': args.shard, 'total': total, 'tests': sorted(selected)}), flush=True)
        # Pass an argument vector directly: file patterns never enter a shell.
        profile = profile_args(selected, bool(os.environ.get('CI_PLAN')))
        os.execvp('python3', ['python3', 'scripts/local-bu.py', 'smoke', *profile, '--', *selected_args])


if __name__ == '__main__':
    main()
