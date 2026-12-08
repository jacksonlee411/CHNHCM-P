"""Compare two exports of the 004 catalog query using the owners recorded in 517."""
import argparse
import csv
import re
from collections import Counter
from pathlib import Path


def catalog(path):
    fields = {}
    with path.open(encoding="utf-8", newline="") as source:
        for schema, table, column, sql_type in csv.reader(source, delimiter="\t"):
            key = ".".join((schema, table, column))
            if key in fields:
                raise ValueError(f"{path} 出现重复物理列 {key}")
            fields[key] = sql_type
    return fields


def assignments(plan):
    result = {}
    for line in plan.read_text(encoding="utf-8").splitlines():
        field = re.match(r"^\| \[([\w]+\.[\w]+\.[\w]+)\]", line)
        owner = re.search(r"\| `wt-dev-([a-f])`(（增项）)? \|", line)
        if field and owner:
            key = field.group(1)
            if key in result:
                raise ValueError(f"517 重复登记 {key}")
            result[key] = owner.group(1).upper() + (" 增项" if owner.group(2) else "")
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", type=Path)
    parser.add_argument("current", type=Path)
    parser.add_argument("--plan", type=Path, default=Path("docs/archive/plans/517-jsonb-column-remediation.md"))
    args = parser.parse_args()
    before, after = catalog(args.baseline), catalog(args.current)
    owner = assignments(args.plan)
    missing = sorted(before.keys() - owner.keys())
    if missing:
        raise ValueError(f"517 缺少基线物理列的实施分支 {', '.join(missing)}")
    removed = sorted(before.keys() - after.keys())
    added = sorted(after.keys() - before.keys())
    changed = sorted(k for k in before.keys() & after.keys() if before[k] != after[k])
    opening = Counter(owner[k] for k in before)
    retired = Counter(owner[k] for k in removed)
    new = Counter(owner.get(k, "待归属") for k in added)
    print("分支\t基线\t已退出\t新增\t实存")
    for group in sorted(opening.keys() | new.keys()):
        start, count, extra = opening[group], retired[group], new[group]
        print(f"{group}\t{start}\t{count}\t{extra}\t{start-count+extra}")
    print(f"全仓\t{len(before)}\t{len(removed)}\t{len(added)}\t{len(after)}")
    print("差异\t实施分支\t完整物理列\t原类型\t现类型")
    for label, keys in (("退出", removed), ("新增", added), ("类型变化", changed)):
        for key in keys:
            print("\t".join((label, owner.get(key, "待归属"), key, before.get(key, ""), after.get(key, ""))))


if __name__ == "__main__":
    main()
