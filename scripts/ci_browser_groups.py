"""Plan Playwright partitions from discovered project, definition, id and owner."""
from collections import defaultdict
import hashlib
import json
import re

from ci_shards import SECONDS, browser_groups, browser_seconds

DECLARATIONS = {'first-hire.spec.ts', 'access-management.spec.ts',
                'payroll225.spec.ts', 'payroll226.spec.ts'}
TRIAL = 'payroll-trial043.spec.ts'
MENUS = {'payroll-entry040.spec.ts', 'payroll045.spec.ts'}


def units_for(owner, cases):
    """Return indivisible units; line numbers never identify a cross-file scenario."""
    labels = {}
    declarations = {}
    variants = defaultdict(list)
    menu_displays = defaultdict(list)
    for key, (line, title) in cases.items():
        _, src, _ = key
        if owner in DECLARATIONS:
            if src != owner or not line:
                raise ValueError('cannot group shared declarations by line')
            labels[key] = declarations.setdefault(line, title)
        elif owner in MENUS:
            # The net pay loop interleaves two flows on the same line.
            # Keep each desktop flow with its zoomed counterpart, even
            # when their declarations are separate.
            if src != owner:
                raise ValueError('unexpected payroll menu source')
            name = title.removesuffix(' 原生 200%').removesuffix(' 1440×900')
            labels[key] = name
            menu_displays[name].append(title[len(name):])
        elif owner.endswith('043.spec.ts'):
            pair = re.fullmatch(r'(.+)（(桌面|原生 200%)）', title)
            if not pair or src != (owner if owner == TRIAL else 'payroll043-cases.ts'):
                raise ValueError('unrecognized 043 scenario')
            variants[pair[1]].append(pair[2])
            labels[key] = '' if owner == TRIAL else pair[1]
        elif owner == 'staffing308.spec.ts':
            labels[key] = src
        else:
            labels[key] = ''
    if any(pair != ['桌面', '原生 200%'] for pair in variants.values()):
        raise ValueError('043 requires desktop followed by native zoom')
    for displays in menu_displays.values():
        if displays == [' 1440×900', ' 原生 200%']:
            continue
        # Some 040 simulations only have a desktop scenario.
        if owner == 'payroll-entry040.spec.ts' and displays in ([''], ['', ' 原生 200%']):
            continue
        raise ValueError('missing or misordered payroll menu displays')
    return labels


def sequence_digest(owner, cases):
    # Capture ordered definition, membership and titles. Line shifts that
    # preserve declaration boundaries do not invalidate measured groups.
    units = units_for(owner, cases)
    rows = [(owner, *key, title, units[key]) for key, (_, title) in cases.items()]
    return hashlib.sha256(json.dumps(rows, separators=(',', ':')).encode()).hexdigest()


def verify_entries(whole, details, dependencies):
    required = set(SECONDS['browser']) | {'enterprise304.spec.ts'}
    if not required <= set(whole.values()):
        raise ValueError('missing registered browser entry')
    grouped = defaultdict(dict)
    for key, owner in whole.items():
        if key[0] != 'chromium' and key[0] not in dependencies:
            raise ValueError('unregistered browser project')
        grouped[owner][key] = details[key]
    if (list(grouped) != SECONDS['browser_order']
            or list(whole) != [key for cases in grouped.values() for key in cases]):
        raise ValueError('browser entry order or membership changed')
    for owner, cases in grouped.items():
        if sequence_digest(owner, cases) != SECONDS['browser_sequences'][owner]:
            raise ValueError('refresh scenario membership and weights for ' + owner)


def partition(selected, details, dependencies, total, *, split=False):
    by_file = defaultdict(dict)
    for key, owner in selected.items():
        if key[0] not in dependencies:
            if key[0] != 'chromium':
                raise ValueError('unregistered browser project')
            by_file[owner][key] = details[key]
    setup = {key for key in selected if key[0] in dependencies}
    if not by_file:
        if total == 1 and setup:
            return [setup]
        raise ValueError('missing browser business cases')
    members = defaultdict(set)
    weights = {}
    for owner, cases in by_file.items():
        labels = units_for(owner, cases)
        for key, label in labels.items():
            unit = (owner, label)
            members[unit].add(key)
            if label:
                weights[unit] = SECONDS['browser_units'].get(owner, {}).get(label, 120)
            else:
                weights[unit] = browser_seconds(owner, split=split)
    groups = browser_groups(weights, total)
    parts = [setup.union(*(members[u] for u in group)) for group in groups]
    return parts
