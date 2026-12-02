"""Back up the C tree's 00074 acceptance instance before the 226 upgrade."""
from datetime import datetime
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

repo = Path.cwd().resolve()
sys.path.insert(0, str(repo / "scripts"))
import local_runtime as runtime

def sha(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()

os.umask(0o077)
conn = runtime.connection()
if (repo != Path("/home/jason/projects/CHNHCM-P-wt-dev-c") or os.uname().nodename != "DESKTOP-R1L1LM1" or
        conn["profile"] != "default" or conn["project"] != "chnhcm-bu-b788c5a1e515" or
        conn["ports"] != {"web": 4380, "api": 8380, "database": 54370}):
    raise SystemExit("请核对 C 树的路径、主机、固定 profile 和端口")
runtime.verify_target(conn)
box = conn["project"] + "-postgres-1"
state = json.loads(subprocess.check_output(["docker","inspect",box]))[0]
assert state["Config"]["Labels"]["com.docker.compose.project"] == conn["project"]
assert any(m.get("Name") == conn["project"] + "_database" for m in state["Mounts"])
db = ["docker", "exec", box]
version = subprocess.check_output(db+["psql","-qXAt","-U","postgres","-d","chnhcm","-c",
                                     "SELECT max(version_id) FROM public.goose_db_version WHERE is_applied"],text=True).strip()
assert version == "74"
root = runtime.STATE_ROOT / "acceptance-backups" / ("226-payroll-4380-"+datetime.now().strftime("%Y%m%dT%H%M%S"))
root.mkdir(parents=True, mode=0o700)
for name, args in [("database.dump", ["pg_dump","-Fc","-U","postgres","-d","chnhcm"]),
                   ("roles.sql", ["pg_dumpall","--globals-only","-U","postgres"])]:
    with (root/name).open("wb") as f:
        subprocess.run(db+args, stdout=f, check=True)
for source in (runtime.CONFIG, runtime.PORTS, runtime.PROFILE_INFO, runtime.PROCESSES):
    if source.exists():
        shutil.copy2(source, root/source.name)
for name in ("server", "upgrader", "fixed-build.json"):
    shutil.copy2(runtime.BIN/name, root/name)
shutil.copytree(runtime.BIN/"web", root/"web")
old = json.loads((root/"fixed-build.json").read_text())
assert sha(root/"server") == old["apiSHA256"]
assert all(sha(root/"web"/p) == digest for p,digest in old["webSHA256"].items())
print(json.dumps({"archive": str(root), "databaseSHA256": sha(root/"database.dump"), "origin": conn["webOrigin"],
                  "project": conn["project"], "volume": conn["project"]+"_database", "version": version}))
