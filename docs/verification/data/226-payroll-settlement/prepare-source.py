"""Prepare and retire the local 226 fixture operator on the C checkout's fixed instance."""
import argparse
import json
import os
from pathlib import Path
import secrets
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("action", choices=["enable", "disable"])
parser.add_argument("archive", type=Path)
args = parser.parse_args()
archive = args.archive.resolve(strict=True)
repo = Path.cwd().resolve()
if archive.is_relative_to(repo) or archive.stat().st_mode & 0o077:
    raise SystemExit("请使用仓外私有交接目录")
conn = json.loads(subprocess.check_output(["python3", "scripts/local-bu.py", "connection"]))
if (repo != Path("/home/jason/projects/CHNHCM-P-wt-dev-c") or
        conn["profile"] != "default" or conn["project"] != "chnhcm-bu-b788c5a1e515" or
        conn["ports"] != {"web": 4380, "api": 8380, "database": 54370}):
    raise SystemExit("请核对 C 树固定实例")
subprocess.run(["python3", "scripts/local-bu.py", "verify", "--origin", conn["webOrigin"]], check=True)
container = conn["project"] + "-postgres-1"
program = "/tmp/chnhcm-226-source-operator"
source = repo / "internal/bootstrap/testdata/payroll226source/main.go"
with tempfile.TemporaryDirectory() as temp:
    binary = Path(temp) / "source-operator"
    subprocess.run(["go", "build", "-o", str(binary), str(source)], env={**os.environ, "CGO_ENABLED": "0"}, check=True)
    subprocess.run(["docker", "cp", str(binary), container + ":" + program], check=True)
    try:
        if args.action == "disable":
            subprocess.run(["docker", "exec", container, program, "disable"], check=True)
        else:
            key = archive / "226-preparer"
            if not key.exists():
                descriptor = os.open(key, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
                with os.fdopen(descriptor, "w") as f:
                    f.write(secrets.token_urlsafe(32))
            if key.is_symlink() or key.stat().st_mode & 0o077:
                raise SystemExit("临时经办资料须保存在私有文件")
            subprocess.run(["docker", "exec", "-i", container, program],
                           input=json.dumps({"Password": key.read_text()}), text=True, check=True)
    finally:
        subprocess.run(["docker", "exec", container, "rm", "-f", program], check=True)
