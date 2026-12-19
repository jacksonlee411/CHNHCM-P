#!/usr/bin/env python3
"""Check actual Playwright inventories before running an admitted CI shard."""
import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import tempfile

from ci_policy import ROOT, POLICY, browser_files, validate_plan
from ci_coverage import inventory_part
from ci_shards import FULL_BROWSER, ISOLATED, selected_browser_count
from ci_browser_groups import partition, verify_entries


EMPTY_PAYROLL_ENTRY = '000-payroll-empty223.spec.ts'
EMPTY_PAYROLL_TITLE = '223 首次进入工资工作台、取消建期及恢复无效查询'
PAYROLL_ENTRY = 'payroll045.spec.ts'
ENTERPRISE_ENTRY = 'enterprise304.spec.ts'

PREFLIGHT_CASES = (
    ('operation-permissions.spec.ts', 'TL380/382 在途日志失效、历史切换和原上界刷新'),
    ('staffing307.spec.ts', 'Staffing307 admin 双对象桌面布局及取消'),
    ('staffing309.spec.ts', '309 grade admin V01 AC017/020/021/022/023/028/030'),
    ('staffing312-hierarchy.spec.ts', '139 查询者聚焦结构日期后收到默认日期仍可输入并查询'),
    ('staffing314.spec.ts', '314 T04 双维查询、返回与固定选择 899px'),
)
PREFLIGHT_TITLES = tuple(title for _, title in PREFLIGHT_CASES)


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
                if locations is not None:
                    locations[key] = (spec['line'], spec['title'])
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


# Playwright 1.55 test options with a required operand. A dangling option
# must not consume the discovery reporter. Leave selector parsing to Playwright.
REQUIRES_VALUE = {
    '--browser', '-c', '--config', '--global-timeout', '-g', '--grep', '--grep-invert',
    '--max-failures', '--output', '--project', '--repeat-each', '--reporter', '--retries',
    '--shard', '--timeout', '--trace', '--tsconfig', '--update-source-method', '-j', '--workers',
}


def discovery_options(args):
    """Inspect switches without rewriting selectors or their literal values."""
    options = set()
    tokens = iter(args)
    for token in tokens:
        # Commander expands a cluster of valueless -x flags before parsing
        # the next switch. Other short test options take the attached value.
        option = re.sub(r'^-x+', '-', token)
        if option in REQUIRES_VALUE and next(tokens, None) is None:
            raise ValueError('missing Playwright option value')
        options.add(option.partition('=')[0])
    return options


def discover(args, expected_titles=(), locations=None, *, suite=''):
    # Discovery runs before there is a disposable database. UI and watch
    # dispatch outside Playwright's list-only runner. The driver has already
    # removed its own separator, so another one would hide the JSON override.
    if os.environ.get('PWTEST_WATCH') or discovery_options(args) & {'--', '--ui', '--ui-host', '--ui-port'}:
        raise ValueError('browser discovery requires non-interactive list mode')
    # Fix list mode before any supplied option can consume it as a value.
    # Override the execution reporter last without changing selection order.
    result = subprocess.check_output(['corepack', 'pnpm', 'exec', 'playwright', 'test',
                                     '--config', 'tests/e2e/playwright.config.ts', '--list',
                                     *args, '--reporter=json'], cwd=ROOT,
                                     env={**os.environ, 'CHNHCM_BROWSER_SUITE': suite or 'inventory'})
    return inventory(json.loads(result), expected_titles, locations)


def enterprise_setup(cases, dependencies):
    setup = {key: owner for key, owner in cases.items() if key[0] in dependencies}
    if (len(setup) != 5 or {key[0] for key in setup} != set(dependencies)
            or set(setup.values()) != {ENTERPRISE_ENTRY} or list(cases)[:5] != list(setup)):
        raise ValueError('missing or misplaced enterprise dependencies')
    return setup


def database_suites(selected, dependencies):
    """Keep discovery order within each database, including shared definitions."""
    if PAYROLL_ENTRY not in selected.values():
        return [('ordinary', selected)]
    setup = enterprise_setup(selected, dependencies)
    ordinary = {k: v for k, v in selected.items() if v != PAYROLL_ENTRY}
    payroll = {k: v for k, v in selected.items() if k in setup or v == PAYROLL_ENTRY}
    groups = [('ordinary', ordinary)] if len(ordinary) > len(setup) else []
    return groups + [('payroll045', payroll)]


def verify_selection(actual, expected):
    if list(actual.items()) != list(expected.items()):
        raise ValueError('browser discovery differs from the ordered selection')


def smoke_suites(args, selected, dependencies):
    """Validate the driver's original CLI against each suite before allocating either DB."""
    groups = database_suites(selected, dependencies)
    if PAYROLL_ENTRY in selected.values():
        if '--no-deps' in discovery_options(args):
            raise ValueError('payroll045 requires its setup dependencies')
        # CLI filters might already have dropped or replaced a dependency.
        verify_selection(enterprise_setup(selected, dependencies), discover(arguments([ENTERPRISE_ENTRY])))
    for suite, expected in groups:
        # Even an ordinary-only native --shard can move when 045 is excluded.
        verify_selection(discover(args, suite=suite), expected)
    return [suite for suite, _ in groups]


def plan_parts(files, total, split):
    dependencies = json.loads((ROOT / POLICY).read_text())['dependency_projects']
    details = {}
    whole = discover([], locations=details)
    if EMPTY_PAYROLL_ENTRY not in whole.values():
        raise ValueError('missing empty payroll case in full inventory')
    if len({key[2] for key in whole}) != len(whole):
        raise ValueError('duplicate browser identity')
    if len({title for line, title in details.values()}) != len(details):
        raise ValueError('ambiguous browser titles')
    setup = enterprise_setup(whole, dependencies).keys()
    verify_entries(whole, details, dependencies)
    selected = {k: owner for k, owner in whole.items() if not files or owner in files or k in setup}
    if files:
        if not set(files) <= set(selected.values()):
            raise ValueError('consumer files absent from inventory')
        verify_selection(discover(arguments(files)), selected)
    phases = []
    remaining = dict(selected)
    if split:
        early = {k: owner for k, owner in selected.items()
                 if k in setup or (owner, details[k][1]) in PREFLIGHT_CASES}
        if len(early) != len(setup) + len(PREFLIGHT_CASES):
            raise ValueError('missing or ambiguous preflight case')
        phases.append(([], title_args(PREFLIGHT_TITLES), early))
        remaining = {k: v for k, v in selected.items() if k in setup or k not in early}
    for keys in partition(remaining, details, dependencies, total, split=split):
        expected = {key: owner for key, owner in selected.items() if key in keys}
        owners = {owner for key, owner in expected.items() if key not in setup}
        if not owners and (set(selected) != setup or total != 1):
            raise ValueError('empty browser business shard')
        if set(ISOLATED) <= owners or not setup <= keys:
            raise ValueError('invalid database isolation or incomplete setup')
        entries = sorted(owners or set(expected.values()))
        excluded = [details[k][1] for k, owner in whole.items() if owner in owners and k not in keys]
        filters = ['--grep-invert', title_args(excluded)[1]] if excluded else []
        phases.append((entries, filters, expected))
    verify_partition(selected, [expected for _, _, expected in phases], dependencies)
    return selected, phases, dependencies, PAYROLL_ENTRY in whole.values()


def verified_runs(phase, dependencies, has_payroll):
    entries, filters, expected = phase
    selectors = arguments(entries) + filters
    verify_selection(discover(selectors), expected)
    if not has_payroll:
        return [('ordinary', selectors, expected)]
    runs = []
    for suite, cases in database_suites(expected, dependencies):
        # The driver discovers again before choosing a profile. Narrow the
        # entry filters too so it cannot split a mixed shard a second time.
        owners = set(cases.values())
        args = arguments([e for e in entries if e in owners]) + filters
        if args != selectors:
            verify_selection(discover(args), cases)
        verify_selection(discover(args, suite=suite), cases)
        runs.append((suite, args, cases))
    return runs


def check_inventory(files, total, split=False, coverage_output=None):
    selected, phases, dependencies, has_payroll = plan_parts(files, total, split)
    shards = [expected for _, _, expected in phases]
    result = verify_partition(selected, shards, dependencies)
    # A mixed shard is indivisible for coverage. Its two databases each run
    # the enterprise setup, so count executions separately from identities.
    counts = [sum(len(cases) for _, _, cases in verified_runs(phase, dependencies, has_payroll))
              for phase in phases]
    result.update(shard_counts=counts, executions=sum(counts))
    if split and coverage_output:
        parts = [inventory_part([(*key, owner) for key, owner in shard.items()], shard.values())
                 for shard in shards]
        coverage_output.write_text(json.dumps(parts))
    return result


def run_verified(runs, ci):
    for suite, selectors, cases in runs:
        profile = ['--profile', 'ci-browser'] if ci else []
        if suite == 'payroll045':
            profile = ['--payroll045']
        run_phase(cases, selectors, profile)


def verify_results(expected, rows):
    # One worker, zero retries. A skipped test can still produce exit code zero.
    actual = [(row['project'], row['id'], row['status']) for row in rows]
    if not expected or actual != [(project, ident, 'passed') for project, _, ident in expected]:
        raise ValueError('browser results differ from the ordered shard inventory')


def run_driver(command):
    # A signal can also arrive while Popen establishes ownership. Only mark
    # cancellation in the handler. Do not interrupt the driver's cleanup.
    cancelled = False

    def cancel(signum, frame):
        nonlocal cancelled
        cancelled = True

    previous = {sig: signal.signal(sig, cancel) for sig in (signal.SIGINT, signal.SIGTERM)}
    try:
        with subprocess.Popen(command, cwd=ROOT, start_new_session=True) as child:
            while not cancelled:
                try:
                    code = child.wait(timeout=0.25)
                    break
                except subprocess.TimeoutExpired:
                    continue
            if cancelled:
                if child.poll() is None:
                    try:
                        os.killpg(child.pid, signal.SIGTERM)
                    except ProcessLookupError:
                        pass
                child.wait()
                raise KeyboardInterrupt
            if code:
                raise subprocess.CalledProcessError(code, command)
    finally:
        for sig, handler in previous.items():
            signal.signal(sig, handler)
    if cancelled:
        raise KeyboardInterrupt


def run_phase(selected, selectors, profile):
    # Keep the masked screenshots in the workflow upload tree on failure.
    parent = ROOT / '.local/playwright-results'
    parent.mkdir(parents=True, exist_ok=True)
    folder = Path(tempfile.mkdtemp(dir=parent, prefix='ci-'))
    command = ['python3', 'scripts/local-bu.py', 'smoke', *profile, '--',
               '--output', str(folder / 'results'),
               '--reporter', 'list,' + str(ROOT / 'scripts/ci-ready-reporter.cjs'), *selectors]

    run_driver(command)
    rows = [json.loads(line) for line in (folder / 'browser.jsonl').read_text().splitlines()]
    verify_results(selected, rows)
    shutil.rmtree(folder)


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
    split = scope == 'full'
    if args.command == 'check':
        print(json.dumps(check_inventory(files, total, split, args.coverage_output)))
    else:
        if args.command == 'preflight':
            if scope != 'full' or args.shard is not None:
                parser.error('preflight requires a full selection and no shard')
            index = 0
        else:
            if args.shard is None:
                parser.error('run requires a shard')
            if not 1 <= args.shard <= total:
                parser.error('invalid browser shard')
            index = args.shard - 1 + int(split)
        _, phases, dependencies, has_payroll = plan_parts(files, total, split)
        runs = verified_runs(phases[index], dependencies, has_payroll)
        selected = phases[index][2]
        print(json.dumps({'phase': args.command, 'shard': args.shard, 'total': total, 'tests': sorted(selected)}), flush=True)
        # Pass an argument vector directly: file patterns never enter a shell.
        run_verified(runs, bool(os.environ.get('CI_PLAN')))


if __name__ == '__main__':
    main()
