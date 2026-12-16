"""Allocate sequential jobs by their measured business time on hosted runners."""
import json
import math
import re
from pathlib import Path

FULL_BROWSER = 48
FULL_INTEGRATION = 27
# Retain nine for the index shadow, full diagnostics and ordinary local splitting.
COMPAT_INTEGRATION = 9
COMPAT_FILTERED = 5
LEDGER_ROOT = 'TestCompensationUpgradeFromReleasedLedgers'
LEDGER_PAIR = (LEDGER_ROOT, LEDGER_ROOT + 'SecondHalf')
TIMINGS = '.github/ci-shard-seconds.json'
SECONDS = json.loads((Path(__file__).resolve().parents[1] / TIMINGS).read_text())


ISOLATED = ('access-management.spec.ts', 'first-hire.spec.ts')
BROWSER_BUDGET = 520


def browser_seconds(entry, *, split=False):
    # Unknown files still participate. Calibrate after the first measured run.
    return SECONDS['browser'].get(entry, 120) + (0 if split else SECONDS['browser_preflight'].get(entry, 0))


def browser_capacity(entry):
    return len(SECONDS['browser_units'].get(entry, {})) or 1


def reserved_counts(entries):
    if not set(ISOLATED) <= set(entries):
        return {}
    return {e: min(browser_capacity(e), math.ceil(browser_seconds(e) / BROWSER_BUDGET)) for e in ISOLATED}


def selected_browser_count(files):
    entries = set(files) - {'enterprise304.spec.ts'}
    if not entries:
        return int(bool(files))
    count = math.ceil(sum(map(browser_seconds, entries)) / BROWSER_BUDGET)
    count = max(count, sum(reserved_counts(entries).values()))
    capacity = sum(map(browser_capacity, entries))
    return min(capacity, FULL_BROWSER, count)


def browser_groups(weights, count):
    """Assign ordinary units without sharing a database between incompatible policies."""
    if not 1 <= count <= len(weights):
        raise ValueError('not enough distinct browser units')
    groups = [[] for _ in range(count)]
    loads = [0] * count
    reserved = reserved_counts(owner for owner, _ in weights)
    if sum(reserved.values()) > count:
        raise ValueError('not enough independent databases for staffing policies')
    occupied = [None] * count
    for unit in sorted(weights, key=lambda k: (-weights[k], k)):
        owner = unit[0]
        choices = range(count)
        if owner in reserved:
            other = next(entry for entry in reserved if entry != owner)
            needed = reserved[other] - occupied.count(other)
            choices = [i for i in choices if occupied[i] == owner or
                       (occupied[i] is None and occupied.count(None) > needed)]
        index = min(choices, key=loads.__getitem__)
        if owner in reserved:
            occupied[index] = owner
        groups[index].append(unit)
        loads[index] += weights[unit]
    if not all(groups):
        raise ValueError('empty ordinary browser group')
    return groups


def root_matches(pattern, name):
    # Either exact legacy selector owns the complete original ledger suite.
    return any(pattern.search(n) for n in LEDGER_PAIR) if name in LEDGER_PAIR else bool(pattern.search(name))


def selected_integration_count(pattern, *, diagnostic=False):
    match = re.compile(pattern)
    if diagnostic:
        estimate = sum(t for name, t in SECONDS['integration'].items() if root_matches(match, name))
        return min(COMPAT_FILTERED, max(1, math.ceil(estimate / 500)))
    # This is an estimate only. The compiled inventory, including new and
    # unclassified tests, is authoritative both for checks and for execution.
    times = [t for rows in SECONDS['integration_formal_full_overrides'].values()
             for name, t in rows.items() if root_matches(match, name)]
    return max(1, min(FULL_INTEGRATION, len(times), math.ceil(sum(times) / 800)))


def balanced_groups(items, total, seconds, *, priority=lambda _: 0):
    if not 1 <= total <= len(items) or len(set(items)) != len(items):
        raise ValueError('shards require enough distinct work items')
    groups = [[] for _ in range(total)]
    loads = [0] * total
    for item in sorted(items, key=lambda item: (priority(item), -seconds(item), item)):
        index = min(range(total), key=loads.__getitem__)
        groups[index].append(item)
        loads[index] += max(1, seconds(item))
    return [sorted(group) for group in groups]
