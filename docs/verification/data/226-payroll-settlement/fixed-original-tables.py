"""Compare the pre-00075 compensation, payroll and configuration rows on the fixed C instance."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("stage", choices=["before", "after"])
parser.add_argument("archive", type=Path)
args = parser.parse_args()
archive = args.archive.resolve(strict=True)
if archive.is_relative_to(Path.cwd().resolve()) or archive.stat().st_mode & 0o077:
    raise SystemExit("请选择仓外私有备份目录")
conn = json.loads(subprocess.check_output(["python3", "scripts/local-bu.py", "connection"]))
if conn["profile"] != "default" or conn["project"] != "chnhcm-bu-b788c5a1e515" or conn["ports"]["database"] != 54370:
    raise SystemExit("请核对 C 树固定实例")
cmd = ["docker", "exec", "-i", conn["project"] + "-postgres-1", "psql", "-qXAt", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "chnhcm"]

def sql(query):
    return subprocess.check_output(cmd, text=True, input=query).strip()

record = archive / "original-domain-tables.json"
version = sql("SELECT max(version_id) FROM public.goose_db_version WHERE is_applied")
if args.stage == "before":
    assert version == "74"
    tables = sql("SELECT schemaname || '.' || tablename FROM pg_tables WHERE schemaname IN ('payroll','compensation','configuration') ORDER BY 1").splitlines()
else:
    assert version == "75"
    previous = json.loads(record.read_text())
    tables = sorted(previous)
assert tables and all(re.fullmatch(r'(payroll|compensation|configuration)\.[a-z_0-9]+', table) for table in tables)
queries = ["BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY"]
for table in tables:
    queries.append("SELECT json_build_object('table',%s,'rows',count(*),'digest',md5(string_agg(to_jsonb(r)::text,',' ORDER BY to_jsonb(r)::text))) FROM %s r" % ("'"+table+"'", table))
queries.append("COMMIT")
facts = {}
for line in sql(";\n".join(queries)+";").splitlines():
    item = json.loads(line)
    facts[item.pop("table")] = item
if args.stage == "before" and not record.exists():
    with record.open("x") as out:
        record.chmod(0o600)
        json.dump(facts, out, sort_keys=True)
else:
    old = json.loads(record.read_text())
    changed = [name for name in tables if facts[name] != old[name]]
    if changed:
        raise SystemExit("原始行数或摘要不符 " + "、".join(changed))
print(json.dumps({"stage": args.stage, "version": version, "tables": len(facts),
                  "originalTrialRows": facts["payroll.trial"]["rows"],
                  "tablesSHA256": hashlib.sha256(json.dumps(facts,sort_keys=True).encode()).hexdigest()}))
