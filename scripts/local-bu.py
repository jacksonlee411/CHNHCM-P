#!/usr/bin/env python3
"""Own only this checkout's BU runtime; credentials are stored outside the repository."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request
import uuid

import local_fixed
import local_runtime as runtime
from local_runtime import (ROOT, CONFIG, PROCESSES, PROJECT, read_private,
                           write_private, processes, stop_processes)

BIN = runtime.BIN
LOG = ROOT / ".local" / "runtime" / runtime.PROFILE
DEVELOPMENT_LOGIN_PASSWORD = "admin1234567"


def build_fixed_web(dist, web_env):
    with tempfile.TemporaryDirectory(dir=dist.parent, prefix=".web-build-") as workspace:
        staged = Path(workspace) / "web"
        previous = Path(workspace) / "previous"
        run(["corepack", "pnpm", "--filter", "@chnhcm/web", "exec", "vite", "build", "--outDir", str(staged)], web_env)
        if not (staged / "index.html").is_file():
            raise RuntimeError("Fixed Web build did not produce index.html")
        if dist.exists():
            dist.rename(previous)
        try:
            staged.rename(dist)
        except OSError:
            if previous.exists():
                previous.rename(dist)
            raise


def empty_payroll_start(args, conn, database):
    """Check the original registration under the lifecycle lock, before writing it."""
    info = runtime.registered_profile()
    config = read_private(CONFIG, {})
    requested = getattr(args, "empty_payroll", False)
    mark = "empty_payroll"
    if not requested and mark not in info and mark not in config:
        return False
    if (runtime.PROFILE == "default" or os.environ.get("CHNHCM_LOCAL_PROFILE") != runtime.PROFILE
            or info.get("temporary") is not True or not runtime.PORTS.is_file()
            or runtime.ports() != conn["ports"]
            or set(conn["ports"].values()).intersection(runtime.DEFAULT_PORTS.values())):
        raise RuntimeError("Select this checkout's named temporary profile with explicit independent ports")
    if args.first_hire or args.sensitive_profile or any(k in config for k in (
            "first_hire", "sensitive_profile", "hire_history_from")):
        raise RuntimeError("Empty payroll startup cannot include development fixtures")
    if mark in info or mark in config:
        if info.get(mark) is not True or config.get(mark) is not True:
            raise RuntimeError("Incomplete empty payroll registration")
    elif not args.temporary or CONFIG.exists() or database is not None or runtime.processes():
        raise RuntimeError("Empty payroll startup requires a new temporary profile")
    return True


def configuration(create=False, empty_payroll=False):
    if CONFIG.exists():
        return read_private(CONFIG)
    if not create:
        raise RuntimeError("runtime not initialized; run up first")
    config = dict(instance=str(uuid.uuid4()), database_password=secrets.token_urlsafe(32),
                  api_password=secrets.token_urlsafe(32),
                  login="admin", password=DEVELOPMENT_LOGIN_PASSWORD,
                  reader_login="reader", reader_password=DEVELOPMENT_LOGIN_PASSWORD)
    if empty_payroll:
        config["empty_payroll"] = True
    write_private(CONFIG, config)
    return config


def environment(config, conn):
    env = os.environ.copy()
    env.update(CHNHCM_POSTGRES_IMAGE=(ROOT / "deploy/local/postgres-image.txt").read_text().strip(),
               CHNHCM_LOCAL_PROFILE=runtime.PROFILE,
               CHNHCM_TEMPORARY=str(runtime.temporary_profile()).lower(),
               CHNHCM_POSTGRES_SHM_SIZE=str(config.get("database_shm_size", "64m")),
               CHNHCM_POSTGRES_PASSWORD=config["database_password"], CHNHCM_POSTGRES_PORT=str(conn["ports"]["database"]),
               CHNHCM_INSTANCE_ID=config["instance"], CHNHCM_ORIGIN=conn["webOrigin"],
               CHNHCM_INSECURE_LOCAL="1", CHNHCM_HTTP_ADDR=f"127.0.0.1:{conn['ports']['api']}")
    for key, user, password in [("CHNHCM_ADMIN_DATABASE_URL", "postgres", "database_password"),
                               ("CHNHCM_DATABASE_URL", "chnhcm_api", "api_password")]:
        env[key] = f"postgres://{user}:{config[password]}@127.0.0.1:{conn['ports']['database']}/chnhcm?sslmode=disable"
    return env


def run(args, env, data=None):
    # Never interpolate credentials into shell commands or command-line arguments.
    subprocess.run(args, cwd=ROOT, env=env, input=json.dumps(data) if data else None,
                   text=True, check=True)


def compose(env, *args):
    run(["docker", "compose", "-p", PROJECT, "-f", "deploy/local/compose.yaml", *args], env)


def synchronize_login_passwords(config, env):
    for login_key, password_key in [("login", "password"), ("reader_login", "reader_password")]:
        if config[password_key] == DEVELOPMENT_LOGIN_PASSWORD:
            continue
        run([str(BIN / "upgrader"), "-mode", "local-password"], env,
            dict(Instance=config["instance"], Login=config[login_key],
                 PreviousPassword=config[password_key], Password=DEVELOPMENT_LOGIN_PASSWORD))
        config[password_key] = DEVELOPMENT_LOGIN_PASSWORD
        write_private(CONFIG, config)


def start_existing_database(env):
    args = ["docker", "compose", "-p", PROJECT, "-f", "deploy/local/compose.yaml"]
    existing = subprocess.run(args + ["ps", "--all", "--quiet", "postgres"],
                              cwd=ROOT, env=env, text=True, capture_output=True, check=True)
    if existing.stdout.strip():
        # start retains the existing container's WAL setting; up may recreate it.
        ids = existing.stdout.split()
        if len(ids) != 1:
            raise RuntimeError("Expected one database container for this checkout")
        compose(env, "start", "postgres")
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline:
            state = subprocess.run(["docker", "inspect", "--format",
                                    "{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}", ids[0]],
                                   env=env, text=True, capture_output=True, check=True).stdout.strip()
            if state == "running healthy":
                return True
            if state.startswith(("exited", "dead")) or state == "running unhealthy":
                raise RuntimeError("Existing database did not start with its original configuration")
            time.sleep(0.2)
        raise RuntimeError("Existing database readiness timeout; its configuration was retained")
    volume = subprocess.run(["docker", "volume", "inspect", PROJECT + "_database"],
                            env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if volume.returncode == 0:
        raise RuntimeError("Database volume exists without its container; restore the original database configuration before migrating. No volume was changed.")
    return False


def report_database_settings(existing):
    database = runtime.database_container()
    if not database or not database["running"]:
        raise RuntimeError("Expected the running database of this profile")
    result = subprocess.run([
        "docker", "exec", "--user", "postgres", database["id"],
        "psql", "-XAtw", "-h", "/var/run/postgresql", "-U", "postgres", "-d", "postgres",
        "-v", "ON_ERROR_STOP=1", "-c", "SHOW wal_level; SHOW max_locks_per_transaction; SHOW max_connections",
    ], cwd=ROOT, capture_output=True, text=True, timeout=15)
    values = result.stdout.splitlines()
    if (result.returncode or len(values) != 3 or values[0] not in ("minimal", "replica", "logical")
            or not all(value.isdecimal() for value in values[1:])):
        raise RuntimeError("Cannot verify database settings; retained the container and volume")
    wal, locks, connections = values
    print(f"PostgreSQL wal_level={wal} max_locks_per_transaction={locks} max_connections={connections}",
          file=sys.stderr)
    if not existing and (wal, locks) != ("replica", "384"):
        raise RuntimeError("Unexpected initial database settings; retained the container and volume")


def start_stamp(pid):
    info = runtime.process_info(pid)
    return info["start"] if info else None


def start(name, args, env, owned):
    LOG.mkdir(parents=True, exist_ok=True)
    with (LOG / f"{name}.log").open("ab") as out:
        p = subprocess.Popen(args, cwd=ROOT, env=env, stdout=out, stderr=subprocess.STDOUT,
                             start_new_session=True, stdin=subprocess.DEVNULL)
    owned[name] = dict(pid=p.pid, start=start_stamp(p.pid))
    write_private(PROCESSES, owned)


def wait_ready(address):
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        try:
            with opener.open(address, timeout=1) as result:
                if result.status == 200:
                    return
        except OSError:
            pass
        time.sleep(0.2)
    raise RuntimeError("runtime readiness timeout; inspect sanitized logs in .local/runtime")


def destroy_temporary():
    resource_commands = (["ps", "-aq", "--filter", f"label=com.docker.compose.project={PROJECT}"],
                         ["network", "ls", "-q", "--filter", f"label=com.docker.compose.project={PROJECT}"],
                         ["volume", "ls", "-q", "--filter", f"label=com.docker.compose.project={PROJECT}"])
    if not runtime.temporary_profile():
        # An absent profile is an idempotent cleanup; an old database is not.
        if not runtime.PROFILE_INFO.exists() and not CONFIG.exists() and not any(
                runtime.docker_read(command) for command in resource_commands):
            print("Temporary profile is already absent.")
            return
        raise RuntimeError("Only an explicitly temporary profile can be destroyed; persistent data retained")
    ids = runtime.docker_read(["ps", "-aq", "--filter", f"label=com.docker.compose.project={PROJECT}"]).split()
    if ids:
        for line in runtime.docker_read(["inspect", "--format", "{{json .Config.Labels}}", *ids]).splitlines():
            labels = json.loads(line)
            if labels.get("com.docker.compose.project.working_dir") != str(ROOT / "deploy/local"):
                raise RuntimeError("Compose container belongs to another checkout; nothing was removed")
    stop_processes()
    config = read_private(CONFIG)
    if config:
        env = environment(config, runtime.connection())
    else:
        env = dict(os.environ, CHNHCM_POSTGRES_IMAGE=(ROOT / "deploy/local/postgres-image.txt").read_text().strip(),
                   CHNHCM_POSTGRES_PASSWORD="unused", CHNHCM_POSTGRES_PORT=str(runtime.ports()["database"]))
    compose(env, "down", "--volumes")
    for command in resource_commands:
        if runtime.docker_read(command):
            raise RuntimeError("Temporary resources remain; profile metadata retained for retry")
    if BIN.exists():
        shutil.rmtree(BIN)
    for path in (CONFIG, runtime.PORTS, runtime.PROFILE_INFO, runtime.STATE / "synthetic-bonus-register.json"):
        path.unlink(missing_ok=True)
    print("Removed this temporary profile's containers, network, volume and private configuration; sanitized logs retained.")


def install_smoke_policy_fixture(command, env):
    connection = json.loads(subprocess.check_output(command + ["connection"], cwd=ROOT, env=env))
    with (ROOT / "tests/fixtures/access/policy.sql").open() as fixture:
        subprocess.run(["docker", "exec", "-i", connection["project"] + "-postgres-1",
                        "psql", "-Xq", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "chnhcm"],
                       cwd=ROOT, env=env, stdin=fixture, check=True)


def smoke(args):
    profile = args.profile or "smoke-" + uuid.uuid4().hex[:12]
    env = dict(os.environ, CHNHCM_LOCAL_PROFILE=profile)
    command = ["python3", "scripts/local-bu.py"]
    # Bind together so the three selected ports cannot coincide. Preflight still
    # detects any competing allocation after these sockets are released.
    sockets = [socket.socket() for _ in range(3)]
    try:
        for sock in sockets:
            sock.bind(("127.0.0.1", 0))
        ports = [sock.getsockname()[1] for sock in sockets]
    finally:
        for sock in sockets:
            sock.close()
    configured = False
    primary_error = None
    try:
        run(command + ["configure", "--temporary", "--purpose", "自动浏览器验收",
                       "--web-port", str(ports[0]), "--api-port", str(ports[1]), "--db-port", str(ports[2])], env)
        configured = True
        print(f"Temporary Chromium profile: {profile}; Web=http://127.0.0.1:{ports[0]}; API={ports[1]}; DB={ports[2]}", flush=True)
        run(command + ["up", "--first-hire", "--sensitive-profile"] + (["--fixed-web"] if getattr(args, "fixed_web", False) else []), env)
        install_smoke_policy_fixture(command, env)
        extra = args.playwright_args
        if extra[:1] == ["--"]:
            extra = extra[1:]
        client = subprocess.Popen(["corepack", "pnpm", "test:smoke", *extra], cwd=ROOT, env=env,
                                  start_new_session=True)
        try:
            result = client.wait()
            if result:
                raise subprocess.CalledProcessError(result, "Chromium business flows")
        finally:
            if client.poll() is None:
                os.killpg(client.pid, signal.SIGTERM)
                try:
                    client.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    os.killpg(client.pid, signal.SIGKILL)
                    client.wait()
    except BaseException as error:
        primary_error = error
        raise
    finally:
        if configured:
            try:
                run(command + ["destroy"], env)
            except (OSError, subprocess.CalledProcessError):
                print(f"Temporary cleanup failed; retry with CHNHCM_LOCAL_PROFILE={profile} python3 scripts/local-bu.py destroy", flush=True)
                if primary_error is None:
                    raise


BUSINESS_COMMANDS = ("personnel-policy", "country-catalog", "first-hire-rule")


def unique_object(pairs):
    data = dict(pairs)
    if len(data) != len(pairs):
        raise ValueError("Duplicate request field")
    return data


def first_hire_declaration(config, data):
    rule = {k: v for k, v in data.items() if k != "instanceId"}
    if (set(rule) not in ({"Version", "From"}, {"Version", "From", "Until"})
            or rule["Version"] != "T02-employee-1"
            or not all(isinstance(v, str) and v.strip() for v in data.values())):
        raise RuntimeError("Expected the formal FirstHireRule Version, From and optional Until")
    enterprise = config.get("enterprise", dict(EnterpriseCode="LOCAL", EnterpriseName="本地学习企业"))
    if (config["login"] != "admin" or not isinstance(enterprise, dict)
            or set(enterprise) not in ({"EnterpriseCode", "EnterpriseName"},
                                       {"EnterpriseCode", "EnterpriseName", "Start"})):
        raise RuntimeError("Expected the original enterprise and administrator declaration")
    # A pre-guard upgrader rejects this unknown field. Never retry without it.
    return dict(Instance=config["instance"], **enterprise, Login=config["login"], Password=config["password"],
                FirstHireRuleOnly=True, FirstHireRule=rule)


def first_business(command, conn):
    profile = runtime.registered_profile()
    if os.environ.get("CHNHCM_LOCAL_PROFILE") != runtime.PROFILE or not profile:
        raise RuntimeError("Explicitly select a registered CHNHCM_LOCAL_PROFILE")
    if command == "first-hire-rule" and (runtime.PROFILE == "default" or profile.get("temporary") is not False):
        raise RuntimeError("Select a named persistent profile for the first hire rule")
    database = runtime.database_container()
    if not database or not database["running"]:
        raise RuntimeError("This profile's database must be running")
    config = configuration()
    data = json.load(sys.stdin, object_pairs_hook=unique_object)
    if not isinstance(data, dict) or data.get("instanceId") != config["instance"]:
        raise RuntimeError("Expected this profile's instanceId")
    receipt = ""
    mode = command
    if command == "first-hire-rule":
        data = first_hire_declaration(config, data)
        mode = "initialize"
        connection = "CHNHCM_ADMIN_DATABASE_URL"
    elif command == "country-catalog":
        del data["instanceId"]
        if set(data) != {"login", "password"} or not all(isinstance(v, str) and v for v in data.values()):
            raise RuntimeError("Expected operator login and password on stdin")
        connection = "CHNHCM_DATABASE_URL"
    else:
        if data.keys() - {"instanceId", "requestId", "operation", "expectedVersion", "registration",
                          "hireCheck", "validUntil", "ordinaryDays", "evidenceDays", "materialDays",
                          "materialEvidenceDays", "contactDays", "contactEvidenceDays"}:
            raise RuntimeError("Unexpected personnel policy field")
        receipt = " " + str(uuid.UUID(str(data.get("requestId"))))
        connection = "CHNHCM_ADMIN_DATABASE_URL"
    # Never forward unrelated credentials or expose child diagnostics.
    env = {"CHNHCM_INSTANCE_ID": config["instance"], connection: environment(config, conn)[connection]}
    result = subprocess.run([str(BIN / "upgrader"), "-mode", mode], cwd=ROOT, env=env,
                            input=json.dumps(data), text=True, capture_output=True)
    if result.returncode:
        raise RuntimeError(command + " failed. Check current authorization and request.")
    print(command + " completed" + receipt)


def local_channel(args):
    # Neither the API nor its caller supplies a database address, key, amount
    # or business date. Read an archived original from this profile only.
    if (os.environ.get("CHNHCM_LOCAL_PROFILE") != runtime.PROFILE
            or not runtime.temporary_profile() or args.channel != "LOCAL_TEST"):
        raise RuntimeError("仅限明确选择的本树临时 LOCAL_TEST 实例")
    db = runtime.database_container()
    if not db or not db["running"]:
        raise RuntimeError("临时实例的数据库未运行")
    conn = runtime.connection()
    runtime.verify_api(conn)
    config = configuration()
    root = runtime.STATE / "channel"
    if (not root.is_dir() or root.is_symlink() or root.stat().st_mode & 0o077
            or root.stat().st_uid != os.getuid()):
        raise RuntimeError("请核对独立出具方的私有原件目录")
    digest = args.original
    if len(digest) != 64 or any(c not in "0123456789abcdef" for c in digest):
        raise RuntimeError("请选择本实例的渠道原件")
    original = root / (digest + ".json")
    if original.is_symlink() or not original.is_file():
        raise RuntimeError("本地渠道原件不可用")
    raw = original.read_bytes()
    if hashlib.sha256(raw).hexdigest() != digest:
        raise RuntimeError("本地渠道原件已变更")
    try:
        issuer = str(uuid.UUID(json.loads(raw)["Statement"]["Issuer"]))
    except (ValueError, TypeError, KeyError, AttributeError) as err:
        raise RuntimeError("本地渠道来源无法核实") from err
    # Resolve only an issuer already registered by the test administrator.
    # Never replace an older trust record when a later run starts.
    entries = [p for p in root.glob("offices_*.json") if issuer in p.stem.split("_")[1:]]
    if len(entries) != 1:
        raise RuntimeError("本地出具方登记缺失或不唯一")
    directory = entries[0]
    for path in (original, directory):
        if (path.is_symlink() or not path.is_file() or path.stat().st_mode & 0o077
                or path.stat().st_uid != os.getuid()):
            raise RuntimeError("本地渠道原件或签发人登记不可用")
    key = "CHNHCM_ADMIN_DATABASE_URL"
    env = {key: environment(config, conn)[key], "CHNHCM_INSTANCE_ID": config["instance"],
           "CHNHCM_CHANNEL_DIRECTORY": str(directory), "CHNHCM_CHANNEL": args.channel,
           "CHNHCM_TEMPORARY": "true"}
    worker = BIN / "local-channel"
    # Only an explicit, local administrative request builds the writer.
    subprocess.run(["go", "build", "-tags=localchannel", "-o", str(worker), "./cmd/worker"],
                   cwd=ROOT, check=True)
    result = subprocess.run([str(worker)], cwd=ROOT, input=raw, env=env, capture_output=True)
    if result.returncode:
        raise RuntimeError("本地渠道拒绝受理，请核对签发机构、承诺和实付原件")
    print("渠道原件已核对", digest)


def execute(args):
    if args.command == "local-channel":
        return local_channel(args)
    if args.command == "list":
        print(json.dumps(runtime.profile_inventory(), ensure_ascii=False, indent=2))
        return
    if args.command == "set-default":
        if runtime.PROFILE != "default" and runtime.registered_profile().get("temporary") is not False:
            raise RuntimeError("Select a registered persistent profile of this checkout")
        write_private(runtime.PREFERENCE, runtime.PROFILE)
        print("Checkout default profile:", runtime.PROFILE)
        return
    if args.command == "destroy":
        destroy_temporary()
        return
    if args.command == "configure":
        if args.temporary:
            runtime.register_profile(temporary=True, purpose=args.purpose)
        runtime.configure(dict(web=args.web_port, api=args.api_port, database=args.db_port))
        runtime.register_profile(purpose=args.purpose)
        print("Saved checkout ports:", json.dumps(runtime.connection()["ports"]))
        return
    if args.command == "verify":
        with runtime.verify_step("configuration"):
            conn = runtime.connection()
        if args.api_only:
            runtime.verify_api(conn, diagnostics=True)
        else:
            runtime.verify_target(conn, args.origin, diagnostics=True)
        print("Verified this checkout's " + ("API" if args.api_only else "Web/API") + " ownership and readiness.")
        return
    if args.command == "resume-fixed":
        conn = local_fixed.resume(args, configuration, environment, wait_ready, LOG)
        print(f"Retained Web {conn['webOrigin']} and API {conn['apiOrigin']} ready")
        return
    conn = runtime.connection()
    if args.command == "connection":
        print(json.dumps(conn))
        return
    if args.command == "credentials-path":
        configuration()
        print(CONFIG)
        return
    if args.command in BUSINESS_COMMANDS:
        first_business(args.command, conn)
        return
    database = runtime.database_container()
    if args.command in ("up", "migrate"):
        # Inspect ownership and collisions before credentials, signals or DB writes.
        runtime.preflight(conn, database)
    empty = False
    if args.command == "up":
        empty = empty_payroll_start(args, conn, database)
        info = runtime.register_profile(temporary=True if args.temporary else None, purpose=args.purpose)
        if empty and not info.get("empty_payroll"):
            write_private(runtime.PROFILE_INFO, dict(info, empty_payroll=True))
    config = configuration(args.command == "up", empty_payroll=empty)
    env = environment(config, conn)
    if args.command == "access-admin":
        # Recovery remains available while either application listener is down.
        # database_container() verified the profile, bound port and retained volume.
        if not database or not database["running"]:
            raise RuntimeError("Access recovery requires this profile's running database")
        request = json.load(sys.stdin)
        request.setdefault("instanceId", config["instance"])
        run([str(BIN / "upgrader"), "-mode", "access-admin"], env, request)
        return
    if args.command == "login-passwords":
        runtime.verify_api(conn)
        run(["go", "build", "-o", str(BIN / "upgrader"), "./cmd/upgrader"], env)
        synchronize_login_passwords(config, env)
        print("Applied the development login password; database credentials and business data retained.")
        return
    if args.command == "restart-api":
        runtime.verify_api(conn)
        if args.keep_build and (not runtime.temporary_profile() or not (BIN / "server").is_file()):
            raise RuntimeError("Reusing the running build requires this checkout's temporary API profile")
        runtime.stop_processes(["api"])
        owned = processes()
        if not args.keep_build:
            run(["go", "build", "-o", str(BIN / "server"), "./cmd/server"], env)
        api_env = {k: v for k, v in env.items() if k not in ["CHNHCM_ADMIN_DATABASE_URL", "CHNHCM_POSTGRES_PASSWORD"]}
        start("api", [str(BIN / "server")], api_env, owned)
        wait_ready(conn["apiOrigin"] + "/readyz")
        runtime.verify_api(conn)
        print("Restarted this profile's API; frontend and database retained.")
        return
    if args.command == "migrate":
        stop_processes()
        BIN.mkdir(parents=True, exist_ok=True)
        run(["go", "build", "-o", str(BIN / "upgrader"), "./cmd/upgrader"], env)
        if not start_existing_database(env):
            raise RuntimeError("No existing database to migrate; use up for a fresh installation")
        run([str(BIN / "upgrader"), "-mode", "migrate"], env)
        write_private(CONFIG, config)
        print("Migration complete with the original database configuration.")
        return
    if args.command == "down":
        stop_processes()
        compose(env, "stop")
        print("Stopped this checkout's runtime; database volume retained.")
        return
    if args.command == "status":
        compose(env, "ps")
        for name, proc in processes().items():
            print(name, "running" if start_stamp(proc["pid"]) == proc["start"] else "stopped")
        return
    stop_processes()
    BIN.mkdir(parents=True, exist_ok=True)
    for name in ["server", "upgrader"]:
        run(["go", "build", "-o", str(BIN / name), "./cmd/" + name], env)
    # Compose up can replace a healthy retained container when the image or
    # command changes. Only new installations take the new server settings.
    existing = start_existing_database(env)
    if not existing:
        compose(env, "up", "-d", "--wait", "--no-recreate")
    report_database_settings(existing)
    run([str(BIN / "upgrader"), "-mode", "migrate"], env)
    synchronize_login_passwords(config, env)
    env = environment(config, conn)
    run([str(BIN / "upgrader"), "-mode", "runtime-roles"], env,
        dict(API=config["api_password"]))
    enable_sensitive = args.sensitive_profile and not config.get("sensitive_profile")
    if enable_sensitive:
        config["sensitive_profile"] = True
    enable_hire = args.first_hire and not config.get("first_hire")
    if enable_hire:
        config["first_hire"] = True
        # Only new disposable browser fixtures need the 2024 arrival for
        # the 2025 payroll cases. Retain every already initialized period.
        if runtime.temporary_profile():
            config["hire_history_from"] = "2024-01-01"
    for login, password, read_only in [(config["login"], config["password"], False),
                                        (config["reader_login"], config["reader_password"], True)]:
        enterprise = config.get("enterprise", dict(EnterpriseCode="LOCAL", EnterpriseName="本地学习企业"))
        temporary = runtime.temporary_profile() and not empty
        declaration = dict(Instance=config["instance"], **enterprise, Login=login, Password=password,
                           ReadOnly=read_only, DevelopmentFixture=temporary)
        if temporary:
            declaration["NewAccountFixture"] = dict(PersonnelProfile="reader" if read_only else "registrar",
                                                    SensitiveProfile=bool(config.get("sensitive_profile") and not read_only),
                                                    FirstHire=bool(config.get("first_hire") and not read_only))
        if enable_sensitive and not read_only:
            declaration["SensitiveProfileFixture"] = True
        if enable_hire and not read_only:
            declaration.update(HireIdentityFixture=True, EmploymentFixture=True)
        if empty and not read_only:
            # Only in the original deployment declaration. Never use the
            # separate persistent-only first-hire-rule command here.
            declaration["FirstHireRule"] = dict(Version="T02-employee-1", From="2024-01-01")
        elif config.get("first_hire") and not read_only:
            declaration["FirstHireRule"] = dict(Version="T02-employee-1", From="2027-04-01", HistoricalFixtureFrom=config.get("hire_history_from", "2026-01-01"))
        run([str(BIN / "upgrader"), "-mode", "initialize"], env, declaration)
    if empty:
        print("空库验收模式已跳过国家及行政区划目录自动导入")
    for catalog in (() if empty else ("country-catalog", "geoarea-catalog")):
        run([str(BIN / "upgrader"), "-mode", catalog, "-skip-unauthorized-catalog"], env,
            dict(login=config["login"], password=config["password"]))
    write_private(CONFIG, config)
    # Each process receives only the credential class it needs.
    owned = {}
    api_env = {k: v for k, v in env.items() if k not in ["CHNHCM_ADMIN_DATABASE_URL", "CHNHCM_POSTGRES_PASSWORD"]}
    web_env = {k: v for k, v in env.items() if not k.startswith("CHNHCM_")}
    web_env["CHNHCM_LOCAL_PROFILE"] = runtime.PROFILE
    start("api", [str(BIN / "server")], api_env, owned)
    wait_ready(conn["apiOrigin"] + "/readyz")
    runtime.verify_api(conn)
    if not args.no_web:
        info = read_private(runtime.PROFILE_INFO, {})
        fixed_web = args.fixed_web or info.get("fixedWeb", False)
        if fixed_web:
            # A retained environment serves its own build, so later source edits
            # cannot silently change its frontend while its API stays frozen.
            dist = BIN / "web"
            build_fixed_web(dist, web_env)
            sources = subprocess.check_output(["git", "ls-files", "--cached", "--others", "--exclude-standard", "--",
                "cmd", "internal", "db", "api", "apps/web", "packages", "go.mod", "go.sum", "pnpm-lock.yaml"], cwd=ROOT, text=True).splitlines()
            manifest = dict(baseCommit=subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
                sourceSHA256={name: hashlib.sha256((ROOT / name).read_bytes()).hexdigest() for name in sorted(set(sources)) if (ROOT / name).is_file()},
                apiSHA256=hashlib.sha256((BIN / "server").read_bytes()).hexdigest(),
                webSHA256={str(p.relative_to(dist)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(dist.rglob("*")) if p.is_file()})
            (BIN / "fixed-build.json").write_text(json.dumps(manifest, indent=2)+"\n")
            info["fixedWeb"] = True
            write_private(runtime.PROFILE_INFO, info)
            command = ["corepack", "pnpm", "--filter", "@chnhcm/web", "exec", "vite", "preview", "--outDir", str(dist)]
        else:
            command = ["corepack", "pnpm", "dev"]
        start("web", command, web_env, owned)
        wait_ready(conn["webOrigin"] + "/__chnhcm_local_runtime")
        runtime.verify_target(conn)
    print(f"BU API ready: {conn['apiOrigin']}" if args.no_web else
          f"BU runtime ready: {conn['webOrigin']} (API: {conn['apiOrigin']})")
    print("Local credentials are stored outside the repository:", CONFIG)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    local_fixed.add_command(commands)
    up = commands.add_parser("up")
    up.add_argument("--no-web", action="store_true", help="start database and API only")
    up.add_argument("--first-hire", action="store_true", help="enable the synthetic Employee hire rule and local operator grants")
    up.add_argument("--sensitive-profile", action="store_true", help="enable synthetic bank and health purposes for the local registrar")
    up.add_argument("--fixed-web", action="store_true", help="serve a profile-owned fixed frontend build with this API")
    up.add_argument("--temporary", action="store_true", help="mark a new named profile as disposable")
    up.add_argument("--empty-payroll", action="store_true", help="start a new named temporary payroll instance without fixtures or automatic catalogs")
    up.add_argument("--purpose", help="short local environment purpose")
    for command in ("down", "status", "credentials-path", "migrate", "connection", "restart-api", "login-passwords", "access-admin", *BUSINESS_COMMANDS):
        subparser = commands.add_parser(command)
        if command == "restart-api":
            subparser.add_argument("--keep-build", action="store_true", help="reload deployment configuration on a temporary profile with the same API binary")
    configure = commands.add_parser("configure")
    configure.add_argument("--temporary", action="store_true")
    configure.add_argument("--purpose")
    for name in ("web", "api", "db"):
        configure.add_argument(f"--{name}-port", type=int, required=True)
    verify = commands.add_parser("verify")
    verify.add_argument("--origin", help="exact expected Web origin; checked before contacting services")
    verify.add_argument("--api-only", action="store_true")
    channel = commands.add_parser("local-channel", help="核对临时实例的独立签发原件")
    channel.add_argument("--channel", choices=["LOCAL_TEST"], required=True)
    channel.add_argument("--original", required=True)
    commands.add_parser("list", help="list CHNHCM profiles without reading credentials")
    commands.add_parser("set-default", help="use the selected persistent profile as this checkout's default")
    commands.add_parser("destroy", help="remove only the selected explicitly temporary profile")
    browser = commands.add_parser("smoke", help="run Chromium in an automatically reclaimed temporary profile")
    browser.add_argument("--profile", help="optional named temporary profile, for CI cleanup")
    browser.add_argument("--fixed-web", action="store_true", help="verify a profile-owned production frontend build")
    browser.add_argument("playwright_args", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    if args.command == "smoke":
        smoke(args)
    elif args.command in ("local-channel", "configure", "set-default", "resume-fixed", "up", "down", "destroy", "migrate", "restart-api", "login-passwords", "access-admin", *BUSINESS_COMMANDS):
        with runtime.lifecycle_lock():
            execute(args)
    else:
        execute(args)


if __name__ == "__main__":
    def cancel(signum, frame):
        raise KeyboardInterrupt
    signal.signal(signal.SIGTERM, cancel)
    try:
        main()
    except KeyboardInterrupt:
        raise SystemExit(130)
    except (RuntimeError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error))
    except (OSError, ValueError, KeyError, TypeError):
        raise SystemExit("Invalid local runtime state or unavailable service; no credential values are displayed.")
