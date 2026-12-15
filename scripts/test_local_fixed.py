"""Temporary files and test-owned children only. Never connect to a real database."""
from argparse import Namespace
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import Mock, patch

import local_fixed as fixed
import local_runtime as runtime


class FixedBuildTest(unittest.TestCase):
    def fixture(self, context):
        value = context.start()
        self.addCleanup(context.stop)
        return value

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name) / "checkout"
        self.bin = self.root / ".local/bin/test"
        (self.bin / "web").mkdir(parents=True)
        self.state = Path(tmp.name) / "private"
        self.fixture(patch.multiple(runtime, ROOT=self.root, BIN=self.bin, PROFILE="test",
                                    PROJECT="chnhcm-bu-test", STATE=self.state,
                                    PORTS=self.state / "ports.json", PROCESSES=self.state / "processes.json",
                                    PROFILE_INFO=self.state / "profile.json"))
        self.fixture(patch.dict(os.environ, {"CHNHCM_LOCAL_PROFILE": "test"}, clear=True))
        runtime.write_private(runtime.PROFILE_INFO, dict(worktree=str(self.root), profile="test",
                              project=runtime.PROJECT, fixedWeb=True, temporary=True))
        self.server = self.bin / "server"
        self.server.write_bytes(b"not executable code")
        self.server.chmod(0o700)
        self.index = self.bin / "web/index.html"
        self.index.write_bytes(b"retained")
        self.manifest = self.bin / "fixed-build.json"
        self.manifest.write_text(json.dumps(dict(baseCommit="a" * 40, sourceSHA256={"src": "1" * 64},
            apiSHA256=fixed.digest(self.server), webSHA256={"index.html": fixed.digest(self.index)})))
        self.args = Namespace(project=runtime.PROJECT, from_web=runtime.ports()["web"], web_port=24060,
                              manifest_sha256=hashlib.sha256(self.manifest.read_bytes()).hexdigest())
        self.db = dict(id="original", running=False)
        self.database = self.fixture(patch.object(fixed, "database_identity", return_value=self.db))
        self.preflight = self.fixture(patch.object(runtime, "preflight"))
        self.start = self.fixture(patch.object(fixed, "database_command"))
        self.fixture(patch.object(fixed, "wait_database"))
        self.spawn = self.fixture(patch.object(fixed, "start_recorded"))
        self.fixture(patch.object(runtime, "verify_api"))
        self.verify = self.fixture(patch.object(fixed, "verify_running"))
        self.docker = self.fixture(patch.object(runtime, "docker_read", side_effect=AssertionError))
        self.wait = Mock()

    def resume(self):
        return fixed.resume(self.args, dict, lambda config, conn: dict(CHNHCM_ADMIN_DATABASE_URL="admin",
            CHNHCM_POSTGRES_PASSWORD="database", CHNHCM_DATABASE_URL="api"), self.wait, self.root / "logs")

    def test_resume_cli_holds_lifecycle_lock_and_skips_up(self):
        spec = importlib.util.spec_from_file_location("local_bu", Path(__file__).with_name("local-bu.py"))
        bu = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(bu)
        args = ["local-bu.py", "resume-fixed", "--project", runtime.PROJECT,
                "--from-web", str(self.args.from_web), "--web-port", str(self.args.web_port),
                "--manifest-sha256", self.args.manifest_sha256]
        with patch.object(sys, "argv", args), patch.object(runtime, "lifecycle_lock") as lock, \
                patch.object(bu, "run", side_effect=AssertionError), patch("builtins.print"), \
                patch.object(fixed, "resume") as resume:
            def inside(parsed, *rest):
                lock.return_value.__enter__.assert_called_once()
                lock.return_value.__exit__.assert_not_called()
                self.assertEqual(vars(parsed), dict(vars(self.args), command="resume-fixed"))
                self.assertEqual(rest, (bu.configuration, bu.environment, bu.wait_ready, bu.LOG))
                return runtime.connection()
            resume.side_effect = inside
            bu.main()
            resume.assert_called_once()
            lock.return_value.__exit__.assert_called_once()
        self.start.assert_not_called()

    def test_database_profile_labels_must_belong_to_checkout(self):
        labels = {"com.docker.compose.project.working_dir": str(self.root / "deploy/local"),
                  "io.chnhcm.profile": "test", "io.chnhcm.temporary": "true"}
        layout = dict(tmpfs=False, mounts=[dict(Type="volume", Name=runtime.PROJECT + "_database",
                                                Destination="/var/lib/postgresql", RW=True)])
        self.docker.side_effect = lambda args: json.dumps(layout if "Tmpfs" in args[2] else current)
        with patch.object(runtime, "database_container", return_value=self.db):
            current = labels
            self.assertEqual(ORIGINAL_DATABASE(), self.db)
            for key in labels:
                current = dict(labels, **{key: "foreign"})
                with self.subTest(label=key), self.assertRaisesRegex(RuntimeError, "labels"):
                    ORIGINAL_DATABASE()
        self.start.assert_not_called()

    def test_reject_shadow_mount_before_any_state_change(self):
        self.database.side_effect = ORIGINAL_DATABASE
        volume = dict(Type="volume", Name=runtime.PROJECT + "_database",
                      Destination="/var/lib/postgresql", RW=True)
        shadow = dict(Type="volume", Name="other", Destination="/var/lib/postgresql/18/docker", RW=True)
        labels = {"com.docker.compose.project.working_dir": str(self.root / "deploy/local"),
                  "io.chnhcm.profile": "test", "io.chnhcm.temporary": "true"}
        def inspect(args):
            if args[0] == "ps":
                return self.db["id"]
            self.assertEqual(args[0], "inspect")
            self.assertNotIn(".Config.Env", args[2])
            if ".Config.Labels" in args[2]:
                return json.dumps(labels)
            if "Tmpfs" in args[2]:
                return json.dumps(dict(mounts=mounts, tmpfs=tmpfs))
            bindings = {"5432/tcp": [{"HostIp": "127.0.0.1", "HostPort": str(runtime.ports()["database"])}]}
            return json.dumps(dict(running=False, bindings=bindings, mounts=mounts))
        self.docker.side_effect = inspect
        for mounts, tmpfs in (([volume, shadow], False), ([volume, dict(shadow, Type="bind")], False),
                              ([dict(volume, RW=False)], False), ([volume], True)):
            with self.subTest(mounts=mounts, tmpfs=tmpfs), self.assertRaisesRegex(RuntimeError, "mount"):
                self.resume()
            self.assertFalse(runtime.PORTS.exists())
            self.start.assert_not_called()
            self.spawn.assert_not_called()
        mounts, tmpfs = [volume], False
        self.assertEqual(self.resume()["ports"]["web"], self.args.web_port)
        self.start.assert_called_once_with("start", self.db)

    def test_explicit_registration_and_ports_before_start(self):
        for name, value in [("project", "other"), ("from_web", 10000), ("web_port", 22),
                            ("web_port", runtime.ports()["api"]), ("manifest_sha256", "b"*64)]:
            with self.subTest(name=name), patch.object(self.args, name, value), self.assertRaises(RuntimeError):
                self.resume()
        for change in ({}, {"CHNHCM_LOCAL_PROFILE": "test", "CHNHCM_WEB_PORT": "4000"}):
            with patch.dict(os.environ, change, clear=True), self.assertRaises(RuntimeError):
                self.resume()
        for key, value in [("worktree", "/different"), ("fixedWeb", False)]:
            original = runtime.registered_profile()
            runtime.write_private(runtime.PROFILE_INFO, dict(original, **{key: value}))
            with self.assertRaises(RuntimeError):
                self.resume()
            runtime.write_private(runtime.PROFILE_INFO, original)
        self.database.side_effect = RuntimeError("wrong volume")
        with self.assertRaisesRegex(RuntimeError, "wrong volume"):
            self.resume()
        self.start.assert_not_called()
        self.assertFalse(runtime.PORTS.exists())

    def test_closed_file_set_and_server_match(self):
        for path in [self.server, self.index, self.manifest]:
            original = path.read_bytes()
            path.write_bytes(original + b" ")
            with self.assertRaises(RuntimeError):
                self.resume()
            path.write_bytes(original)
        extra = self.index.parent / "other"
        extra.write_text("extra")
        with self.assertRaises(RuntimeError):
            self.resume()
        extra.unlink()
        extra.symlink_to(self.server)
        with self.assertRaises(RuntimeError):
            self.resume()
        self.start.assert_not_called()

    def test_live_or_foreign_listener_is_never_stopped(self):
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            listener.listen()
            self.args.web_port = listener.getsockname()[1]
            self.preflight.side_effect = ORIGINAL_PREFLIGHT
            with self.assertRaisesRegex(RuntimeError, "occupied"):
                self.resume()
            self.assertTrue(listener.getsockopt(socket.SOL_SOCKET, socket.SO_ACCEPTCONN))
        self.start.assert_not_called()
        self.assertFalse(runtime.PORTS.exists())

    def test_reuses_build_and_origin_without_leaking_database_to_web(self):
        conn = self.resume()
        self.assertEqual(runtime.connection(), conn)
        self.assertEqual(conn["ports"], dict(runtime.DEFAULT_PORTS, web=self.args.web_port))
        api, web = self.spawn.call_args_list
        self.assertEqual(api.args[2], {"CHNHCM_DATABASE_URL": "api"})
        self.assertEqual(web.args[2], {"CHNHCM_LOCAL_PROFILE": "test"})
        self.assertIn(str(self.bin / "web"), web.args[1])
        self.db["running"] = True
        runtime.write_private(runtime.PROCESSES, {"web": {}, "api": {}})
        self.args.from_web = self.args.web_port
        self.assertEqual(self.resume(), conn)
        self.start.assert_called_once()
        self.assertEqual(self.verify.call_count, 2)
        self.args.web_port += 1
        with self.assertRaises(RuntimeError):
            self.resume()
        self.assertEqual(runtime.connection(), conn)

    def test_verify_live_process_and_bytes_on_repeat(self):
        self.verify.side_effect = ORIGINAL_VERIFY
        conn = runtime.connection()
        self.args.web_port = self.args.from_web
        self.db["running"] = True
        runtime.write_private(runtime.PROCESSES, {"web": {"pid": 2}, "api": {"pid": 1}})
        self.fixture(patch.object(runtime, "owned_process", return_value=True))
        target = self.fixture(patch.object(runtime, "verify_target"))
        opener = self.fixture(patch.object(fixed.urllib.request, "build_opener"))
        reply = opener.return_value.open.return_value.__enter__.return_value
        reply.status = 200
        reply.read.return_value = self.index.read_bytes()
        served = [fixed.digest(self.server)]
        self.fixture(patch.object(fixed, "digest", side_effect=lambda path:
                     served[0] if path == Path("/proc/1/exe") else ORIGINAL_DIGEST(path)))
        self.assertEqual(self.resume(), conn)
        target.assert_called_once_with(conn, conn["webOrigin"])
        opener.return_value.open.assert_called_once_with(conn["webOrigin"] + "/index.html", timeout=5)
        reply.read.return_value = b"different page"
        with self.assertRaisesRegex(RuntimeError, "Served Web"):
            self.resume()
        served[0] = "wrong"
        with self.assertRaisesRegex(RuntimeError, "Running API"):
            self.resume()
        self.start.assert_not_called()
        self.spawn.assert_not_called()

    def test_post_start_failure_restores_absent_or_explicit_ports(self):
        state = dict(self.db)
        self.database.side_effect = lambda: state.copy()
        def change(action, db):
            self.assertEqual(db["id"], "original")
            state.update(running=action == "start")
        self.start.side_effect = change
        for saved in [False, True]:
            if saved:
                runtime.write_private(runtime.PORTS, dict(runtime.DEFAULT_PORTS, web=22241))
                self.args.from_web = 22241
            before = runtime.ports()
            self.wait.side_effect = KeyboardInterrupt()
            with self.assertRaises(KeyboardInterrupt):
                self.resume()
            self.assertEqual(runtime.ports(), before)
            self.assertEqual(runtime.PORTS.exists(), saved)
            self.assertFalse(state["running"])

    def test_changed_database_during_rollback_fails_closed(self):
        self.database.side_effect = [self.db, self.db, dict(id="replacement", running=True)]
        self.wait.side_effect = RuntimeError("failed readiness")
        with self.assertRaisesRegex(RuntimeError, "Incomplete recovery"):
            self.resume()
        self.start.assert_called_once_with("start", self.db)
        self.assertEqual(runtime.ports()["web"], self.args.web_port)


    def test_external_start_is_never_stopped(self):
        self.database.side_effect = [self.db, dict(self.db, running=True), dict(self.db, running=True)]
        with self.assertRaisesRegex(RuntimeError, "Incomplete recovery"):
            self.resume()
        self.start.assert_not_called()
        self.spawn.assert_not_called()

    def test_process_failure_does_not_stop_unrelated_record(self):
        foreign = {"web": {"pid": 1, "start": "unrelated"}}
        def fail(*args):
            runtime.write_private(runtime.PROCESSES, foreign)
            raise RuntimeError("interrupted")
        self.spawn.side_effect = fail
        with patch.object(runtime, "stop_processes") as stop, self.assertRaisesRegex(RuntimeError, "Incomplete"):
            self.resume()
        stop.assert_not_called()
        self.assertEqual(runtime.processes(), foreign)
        self.start.assert_called_once_with("start", self.db)

    def test_lost_registration_preserves_running_database_and_current_port(self):
        state = dict(self.db)
        self.database.side_effect = lambda: state.copy()
        def change(action, database):
            state["running"] = action == "start"
        self.start.side_effect = change
        def released(name, command, env, owned, log):
            owned[name] = dict(pid=111 if name == "api" else 112, start="test")
            runtime.write_private(runtime.PROCESSES, owned)
            return Mock()
        self.spawn.side_effect = released
        def disappear(url):
            if url.endswith("/readyz"):
                return
            current = runtime.processes()
            del current["api"]
            runtime.write_private(runtime.PROCESSES, current)
            raise RuntimeError("injected missing API registration")
        self.wait.side_effect = disappear
        with patch.object(runtime, "stop_processes") as stop, self.assertRaisesRegex(RuntimeError, "Incomplete recovery"):
            self.resume()
        stop.assert_not_called()
        self.start.assert_called_once_with("start", self.db)
        self.assertTrue(state["running"])
        self.assertEqual(runtime.ports()["web"], self.args.web_port)
        self.assertEqual(set(runtime.processes()), {"web"})

    def test_real_gated_child_with_missing_registration_is_not_touched(self):
        owned = {}
        child = ORIGINAL_START("api", [sys.executable, "-c", "import time;time.sleep(30)"],
                               {}, owned, self.root / "logs")
        try:
            old = runtime.ports()
            current = dict(old, web=self.args.web_port)
            runtime.write_private(runtime.PORTS, current)
            runtime.PROCESSES.unlink()
            with self.assertRaisesRegex(RuntimeError, "Unexpected process records"):
                fixed.rollback(owned, self.db, old, current, False, True)
            self.assertIsNone(child.poll())
            self.assertEqual(runtime.ports(), current)
            self.start.assert_not_called()
        finally:
            child.terminate()
            child.wait(timeout=3)

    def test_no_exec_until_registration_succeeds(self):
        marker = self.root / "launched"
        command = [sys.executable, "-c", "open('launched', 'w').close()"]
        write = runtime.write_private
        for after in (False, True):
            def fail(path, data):
                if after:
                    write(path, data)
                raise KeyboardInterrupt
            children = []
            spawn = subprocess.Popen
            def capture(*args, **kwargs):
                children.append(spawn(*args, **kwargs))
                return children[-1]
            owned = {}
            with patch.object(runtime, "write_private", fail), patch.object(subprocess, "Popen", capture):
                with self.assertRaises(KeyboardInterrupt):
                    ORIGINAL_START("api", command, {}, owned, self.root / "logs")
            self.assertEqual(children[0].wait(timeout=3), 0)
            self.assertFalse(marker.exists())
            self.assertEqual(runtime.PROCESSES.exists(), after)
            self.assertEqual(owned, runtime.processes())
            runtime.stop_processes()
        child = ORIGINAL_START("api", command, {}, {}, self.root / "logs")
        self.assertEqual(child.wait(timeout=3), 0)
        self.assertTrue(marker.exists())


ORIGINAL_DIGEST = fixed.digest
ORIGINAL_VERIFY = fixed.verify_running
ORIGINAL_DATABASE = fixed.database_identity
ORIGINAL_PREFLIGHT = runtime.preflight
ORIGINAL_START = fixed.start_recorded
