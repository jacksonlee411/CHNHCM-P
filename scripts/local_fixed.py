"""Resume an explicitly selected, retained API/Web build. No build or upgrade."""
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
from urllib.parse import quote
import urllib.request

import local_runtime as runtime


def add_command(commands):
    resume = commands.add_parser("resume-fixed", help="resume a verified, existing fixed build")
    resume.add_argument("--project", required=True)
    resume.add_argument("--from-web", type=int, required=True)
    resume.add_argument("--web-port", type=int, required=True)
    resume.add_argument("--manifest-sha256", required=True)


def digest(path):
    with path.open("rb") as file:
        result = sha256()
        for block in iter(lambda: file.read(1024 * 1024), b""):
            result.update(block)
    return result.hexdigest()


def fixed_build(expected):
    folder = runtime.BIN
    manifest = folder / "fixed-build.json"
    server = folder / "server"
    web = folder / "web"
    if (any(p.resolve() != p for p in (manifest, server, web)) or
            not manifest.is_file() or not server.is_file() or not os.access(server, os.X_OK) or
            not (web / "index.html").is_file()):
        raise RuntimeError("Expected this profile's retained API, Web and manifest")
    data = manifest.read_bytes()
    if sha256(data).hexdigest() != expected:
        raise RuntimeError("Retained build manifest differs from the approved digest")
    build = json.loads(data)
    if (not isinstance(build, dict) or not re.fullmatch("[a-f0-9]{40}", build.get("baseCommit", "")) or
            not build.get("sourceSHA256") or digest(server) != build.get("apiSHA256")):
        raise RuntimeError("Retained API or build identity differs from the manifest")
    files = {}
    for path in web.rglob("*"):
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            raise RuntimeError("Unexpected file in retained Web build")
        if path.is_file():
            files[path.relative_to(web).as_posix()] = digest(path)
    if not files or files != build.get("webSHA256"):
        raise RuntimeError("Retained Web files differ from the manifest")
    return build


def database_identity():
    database = runtime.database_container()
    if not database:
        raise RuntimeError("A retained database container is required")
    labels = json.loads(runtime.docker_read(["inspect", "--format", "{{json .Config.Labels}}", database["id"]]))
    if (labels.get("com.docker.compose.project.working_dir") != str(runtime.ROOT / "deploy/local") or
            labels.get("io.chnhcm.profile", "default") != runtime.PROFILE or
            labels.get("io.chnhcm.temporary", "false") != str(runtime.temporary_profile()).lower()):
        raise RuntimeError("Database labels do not match the registered checkout and profile")
    # This Compose service has exactly one writable data volume. A second
    # mount below it could mask the actual PGDATA even if the parent matches.
    layout = json.loads(runtime.docker_read(["inspect", "--format",
        '{"mounts":{{json .Mounts}},"tmpfs":{{if index .HostConfig "Tmpfs"}}true{{else}}false{{end}}}',
        database["id"]]))
    mounts = layout["mounts"]
    if (layout["tmpfs"] or len(mounts) != 1 or mounts[0].get("Type") != "volume" or
            mounts[0].get("Name") != runtime.PROJECT + "_database" or
            mounts[0].get("Destination") != "/var/lib/postgresql" or mounts[0].get("RW") is not True):
        raise RuntimeError("Retained database mounts differ from the local Compose service")
    return database


def same_database(original):
    current = database_identity()
    if current["id"] != original["id"]:
        raise RuntimeError("Database identity changed; inspect the retained state")
    return current["running"]


def database_command(action, database):
    subprocess.run(["docker", action, database["id"]], cwd=runtime.ROOT,
                   check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def wait_database(original):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if runtime.docker_read(["inspect", "--format", "{{.State.Health.Status}}", original["id"]]) == "healthy":
            return
        time.sleep(0.2)
    raise RuntimeError("Retained database readiness timeout")


# Wait for a one-byte release on stdin. An interrupted parent closes its end
# of the pipe before registration, so an unrecorded server can never listen.
_GATE = """import os,sys
if os.read(0, 1) == b'1':
    os.dup2(os.open(os.devnull, os.O_RDONLY), 0)
    os.execvp(sys.argv[1], sys.argv[1:])
"""


def start_recorded(name, command, env, owned, log):
    log.mkdir(parents=True, exist_ok=True)
    with (log / (name + ".log")).open("ab") as out:
        proc = subprocess.Popen([sys.executable, "-I", "-S", "-c", _GATE, *command],
                                cwd=runtime.ROOT, env=env, start_new_session=True,
                                stdin=subprocess.PIPE, stdout=out, stderr=subprocess.STDOUT)
    with proc.stdin as gate:
        info = runtime.process_info(proc.pid)
        if not info or info["group"] != proc.pid or info["session"] != proc.pid:
            raise RuntimeError("Could not record the retained process")
        owned[name] = dict(pid=proc.pid, start=info["start"])
        try:
            runtime.write_private(runtime.PROCESSES, owned)
        except BaseException:
            # No release was sent. Only an atomic write that actually
            # completed can have added this child to the recovery set.
            if name not in runtime.processes():
                del owned[name]
            raise
        gate.write(b"1")
    return proc


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        raise RuntimeError("Unexpected redirect from retained Web build")


def verify_running(conn, database, build):
    if not same_database(database):
        raise RuntimeError("Retained database is not running")
    saved = runtime.processes()
    if set(saved) != {"web", "api"} or not all(runtime.owned_process(p) for p in saved.values()):
        raise RuntimeError("Expected both registered processes for the requested profile")
    runtime.preflight(conn, database)
    runtime.verify_target(conn, conn["webOrigin"])
    if digest(Path("/proc") / str(saved["api"]["pid"]) / "exe") != build["apiSHA256"]:
        raise RuntimeError("Running API differs from the retained API")
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    for name, expected in build["webSHA256"].items():
        url = conn["webOrigin"] + "/" + quote(name)
        with client.open(url, timeout=5) as response:
            if response.status != 200 or sha256(response.read()).hexdigest() != expected:
                raise RuntimeError("Served Web content differs from the retained Web build")


def rollback(owned, database, old_ports, target, saved_ports, started):
    recorded = runtime.processes()
    if recorded != owned:
        raise RuntimeError("Unexpected process records; inspect before recovery")
    if recorded:
        runtime.stop_processes(recorded)
    if started and same_database(database):
        database_command("stop", database)
    if same_database(database) != database["running"]:
        raise RuntimeError("Could not restore database state")
    if runtime.ports() == old_ports:
        return
    if runtime.ports() != target:
        raise RuntimeError("Port registration changed; inspect before recovery")
    if saved_ports:
        runtime.write_private(runtime.PORTS, old_ports)
    else:
        runtime.PORTS.unlink()


def resume(args, configuration, environment, wait_ready, log):
    """Called under the profile lifecycle lock by local-bu.py."""
    if (os.environ.get("CHNHCM_LOCAL_PROFILE") != runtime.PROFILE or args.project != runtime.PROJECT or
            runtime.registered_profile().get("fixedWeb") is not True):
        raise RuntimeError("An explicit matching fixed profile and project are required")
    current = runtime.connection()
    old = current["ports"]
    if old["web"] != args.from_web:
        raise RuntimeError("Registered Web port changed; read connection again")
    conn = runtime.connection(dict(old, web=args.web_port))
    build = fixed_build(args.manifest_sha256)
    database = database_identity()
    runtime.preflight(conn, database)
    if runtime.processes():
        if conn != current or not database["running"]:
            raise RuntimeError("Stop the registered runtime before changing its Web port")
        verify_running(conn, database, build)
        return conn
    if database["running"]:
        raise RuntimeError("Stop the database before resuming a retained build")
    env = environment(configuration(), conn)
    api = {k: v for k, v in env.items() if k not in ("CHNHCM_ADMIN_DATABASE_URL", "CHNHCM_POSTGRES_PASSWORD")}
    web = {k: v for k, v in env.items() if not k.startswith("CHNHCM_")}
    web["CHNHCM_LOCAL_PROFILE"] = runtime.PROFILE
    had_ports = runtime.PORTS.exists()
    owned = {}
    children = []
    started = False
    try:
        if conn != current:
            runtime.write_private(runtime.PORTS, conn["ports"])
        if same_database(database):
            raise RuntimeError("Database was started by another command")
        database_command("start", database)
        started = True
        wait_database(database)
        children.append(start_recorded("api", [str(runtime.BIN / "server")], api, owned, log))
        wait_ready(conn["apiOrigin"] + "/readyz")
        runtime.verify_api(conn)
        preview = ["corepack", "pnpm", "--filter", "@chnhcm/web", "exec", "vite", "preview",
                   "--outDir", str(runtime.BIN / "web")]
        children.append(start_recorded("web", preview, web, owned, log))
        wait_ready(conn["webOrigin"] + "/__chnhcm_local_runtime")
        verify_running(conn, dict(database, running=True), build)
    except BaseException:
        try:
            rollback(owned, database, old, conn["ports"], had_ports, started)
            for child in children:
                child.wait(timeout=2)
        except Exception:
            raise RuntimeError("Incomplete recovery; inspect connection, status and container before retry") from None
        raise
    return conn
