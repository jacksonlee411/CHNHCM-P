"""Check the deployment boundary without a live profile or credentials."""
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
import uuid

import local_runtime as runtime

spec = importlib.util.spec_from_file_location("local_bu", Path(__file__).with_name("local-bu.py"))
bu = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bu)


class FirstBusinessTest(unittest.TestCase):
    def setUp(self):
        self.instance = str(uuid.uuid4())
        self.policy = dict(instanceId=self.instance, requestId=str(uuid.uuid4()), operation="stop",
                           expectedVersion=str(uuid.uuid4()))
        self.operator = dict(instanceId=self.instance, login="operator", password="synthetic")
        self.config = dict(instance=self.instance, login="admin", password="synthetic",
                           api_password="test-api", database_password="test-admin")
        for change in (patch.object(runtime, "PROFILE", "test-first-business"),
                       patch.dict(os.environ, {"CHNHCM_LOCAL_PROFILE": "test-first-business", "EXTRA": "private"}),
                       patch.object(runtime, "registered_profile", return_value={"temporary": False}),
                       patch.object(runtime, "connection", return_value=dict(ports=dict(api=1, database=2), webOrigin="local")),
                       patch.object(runtime, "database_container", return_value=dict(running=True)),
                       patch.object(bu, "configuration", return_value=self.config),
                       patch.object(runtime, "lifecycle_lock"), patch.object(subprocess, "run")):
            change.start()
            self.addCleanup(change.stop)
        subprocess.run.return_value.returncode = 0

    def invoke(self, command, data):
        with patch("sys.argv", ["local-bu.py", command]), patch("sys.stdin", io.StringIO(data)), \
                patch("sys.stdout", new_callable=io.StringIO) as out:
            bu.main()
            return out.getvalue()

    def test_subprocess_isolation(self):
        for name, data, role, url in (
                ("country-catalog", self.operator, "chnhcm_api:test-api", "CHNHCM_DATABASE_URL"),
                ("personnel-policy", self.policy, "postgres:test-admin", "CHNHCM_ADMIN_DATABASE_URL")):
            out = self.invoke(name, json.dumps(data))
            self.assertNotIn("synthetic", out)
            self.assertNotIn("test-", out)
            call = subprocess.run.call_args
            self.assertEqual(call.args, ([str(bu.BIN / "upgrader"), "-mode", name],))
            self.assertEqual(call.kwargs["env"], dict(CHNHCM_INSTANCE_ID=self.instance,
                             **{url: f"postgres://{role}@127.0.0.1:2/chnhcm?sslmode=disable"}))
            expected = dict(login="operator", password="synthetic") if name == "country-catalog" else data
            self.assertEqual(json.loads(call.kwargs["input"]), expected)
            self.assertTrue(call.kwargs["capture_output"])
            self.assertIn(self.policy["requestId"] if name == "personnel-policy" else name, out)
        self.assertEqual(runtime.lifecycle_lock.return_value.__enter__.call_count, 2)

    def test_no_implicit_or_stopped_target(self):
        for name in bu.BUSINESS_COMMANDS:
            with patch.dict(os.environ, {}, clear=True), self.assertRaises(RuntimeError):
                self.invoke(name, "{}")
            with patch.object(runtime, "registered_profile", return_value={}), self.assertRaises(RuntimeError):
                self.invoke(name, "{}")
            for db in (None, {"running": False}):
                with patch.object(runtime, "database_container", return_value=db), self.assertRaises(RuntimeError):
                    self.invoke(name, "{}")
        bu.configuration.assert_not_called()
        subprocess.run.assert_not_called()

    def test_reject_invalid_input(self):
        for name, data in (("country-catalog", self.operator), ("personnel-policy", self.policy)):
            for invalid in ("null", "{}", json.dumps(dict(data, instanceId="other")), json.dumps(dict(data, skip=True)),
                            json.dumps(data) + "{}", '{"instanceId":"other",' + json.dumps(data)[1:],
                            json.dumps({**self.operator, **self.policy})):
                with self.assertRaises((RuntimeError, ValueError)):
                    self.invoke(name, invalid)
        subprocess.run.assert_not_called()

    def test_failure_does_not_echo_credentials(self):
        subprocess.run.return_value = subprocess.CompletedProcess([], 1, "synthetic", "test-admin")
        for name, data in (("country-catalog", self.operator), ("personnel-policy", self.policy)):
            with self.assertRaises(RuntimeError) as caught:
                self.invoke(name, json.dumps(data))
            self.assertNotRegex(str(caught.exception), "synthetic|test-admin|postgres://")

    def test_first_hire_declaration_and_lock(self):
        for enterprise, extra in ((None, {}), (dict(EnterpriseCode="AC", EnterpriseName="合成企业",
                                                     Start="2025-01-01"), {"Until": "2027-04-01"})):
            if enterprise:
                self.config["enterprise"] = enterprise
            rule = dict(Version="T02-employee-1", From="2026-12-15", **extra)
            out = self.invoke("first-hire-rule", json.dumps(dict(instanceId=self.instance, **rule)))
            self.assertEqual(out.strip(), "first-hire-rule completed")
            call = subprocess.run.call_args
            self.assertEqual(call.args, ([str(bu.BIN / "upgrader"), "-mode", "initialize"],))
            self.assertEqual(call.kwargs["env"], dict(CHNHCM_INSTANCE_ID=self.instance,
                             CHNHCM_ADMIN_DATABASE_URL="postgres://postgres:test-admin@127.0.0.1:2/chnhcm?sslmode=disable"))
            self.assertTrue(call.kwargs["capture_output"])
            self.assertEqual(json.loads(call.kwargs["input"]), dict(
                Instance=self.instance, Login="admin", Password="synthetic", FirstHireRuleOnly=True,
                FirstHireRule=rule, **(enterprise or dict(EnterpriseCode="LOCAL", EnterpriseName="本地学习企业"))))
        self.assertEqual(runtime.lifecycle_lock.return_value.__enter__.call_count, 2)

    def test_first_hire_wrong_profile(self):
        data = json.dumps(dict(instanceId=self.instance, Version="T02-employee-1", From="2026-12-15"))
        for info in ({"temporary": True}, {"purpose": "unknown"}):
            with patch.object(runtime, "registered_profile", return_value=info), self.assertRaises(RuntimeError):
                self.invoke("first-hire-rule", data)
        with patch.object(runtime, "PROFILE", "default"), patch.dict(os.environ, {"CHNHCM_LOCAL_PROFILE": "default"}), \
                self.assertRaises(RuntimeError):
            self.invoke("first-hire-rule", data)
        bu.configuration.assert_not_called()
        subprocess.run.assert_not_called()

    def test_first_hire_strict_input(self):
        rule = dict(instanceId=self.instance, Version="T02-employee-1", From="2026-12-15")
        for change in (dict(instanceId=str(uuid.uuid4())), dict(Version="T02-employee-historical-fixture", Until="2027-04-01"),
                       dict(Version="unknown"), dict(From=" "), dict(From=1), dict(Until=None), dict(Until=""),
                       dict(HistoricalFixtureFrom="2025-01-01"), dict(DevelopmentFixture=True), dict(Login="other"),
                       dict(FirstHireRuleOnly=False), dict(fromDate="2026-12-15"), dict(Password="synthetic")):
            with self.subTest(change=change), self.assertRaises(RuntimeError):
                self.invoke("first-hire-rule", json.dumps(rule | change))
        for key in rule:
            with self.assertRaises(RuntimeError):
                self.invoke("first-hire-rule", json.dumps({k: v for k, v in rule.items() if k != key}))
        for invalid in (json.dumps(rule) + "{}", json.dumps(rule)[:-1] + ', "From":"2026-12-15"}'):
            with self.assertRaises(ValueError):
                self.invoke("first-hire-rule", invalid)
        for values in (dict(login="reader"), dict(enterprise=dict(EnterpriseCode="AC", EnterpriseName="合成企业",
                                                                  EmploymentFixture=True))):
            with patch.dict(self.config, values), self.assertRaises(RuntimeError):
                self.invoke("first-hire-rule", json.dumps(rule))
        subprocess.run.assert_not_called()

    def test_first_hire_no_retry(self):
        subprocess.run.return_value = subprocess.CompletedProcess([], 1, "synthetic", "unknown field FirstHireRuleOnly")
        with self.assertRaises(RuntimeError) as caught:
            self.invoke("first-hire-rule", json.dumps(dict(instanceId=self.instance,
                                                         Version="T02-employee-1", From="2026-12-15")))
        subprocess.run.assert_called_once()
        self.assertNotRegex(str(caught.exception), "synthetic|test-admin|unknown field|postgres://")

class DatabaseSettingsTest(unittest.TestCase):
    def test_existing_and_new_clusters(self):
        with (patch.object(runtime, "database_container", return_value=dict(id="test", running=True)),
              patch.object(subprocess, "run") as query, patch("sys.stderr", io.StringIO()) as output):
            for wal in ("logical", "replica"):
                query.return_value = subprocess.CompletedProcess([], 0, wal + "\n64\n100\n", "")
                bu.report_database_settings(True)
                self.assertIn(f"wal_level={wal} max_locks_per_transaction=64", output.getvalue())
                with self.assertRaises(RuntimeError):
                    bu.report_database_settings(False)
            query.return_value = subprocess.CompletedProcess([], 0, "replica\n384\n100\n", "")
            bu.report_database_settings(False)
            for code, text in [(1, ""), (0, "unknown\n384\n100\n"), (0, "replica\n")]:
                query.return_value = subprocess.CompletedProcess([], code, text, "")
                with self.assertRaises(RuntimeError):
                    bu.report_database_settings(True)


class EmptyPayrollTest(unittest.TestCase):
    def setUp(self):
        outer = tempfile.TemporaryDirectory()
        self.addCleanup(outer.cleanup)
        self.root = Path(outer.name)
        name = "test-empty-payroll"
        for obj, fields in (
            (runtime, dict(PROFILE=name, PROFILE_INFO=self.root / "profile.json", PORTS=self.root / "ports.json",
                           CONFIG=self.root / "runtime.json", PROCESSES=self.root / "processes.json")),
            (bu, dict(CONFIG=self.root / "runtime.json", BIN=self.root / "bin")),
        ):
            for key, value in fields.items():
                p = patch.object(obj, key, value)
                p.start()
                self.addCleanup(p.stop)
        for item in (patch.dict(os.environ, {"CHNHCM_LOCAL_PROFILE": name}, clear=True),
                     patch.object(runtime, "docker_read", return_value=""),
                     patch.object(runtime, "preflight"), patch.object(runtime, "verify_api"),
                     patch.object(runtime, "lifecycle_lock"), patch.object(bu, "run"),
                     patch.object(bu, "stop_processes"), patch.object(bu, "compose"),
                     patch.object(bu, "start_existing_database", return_value=False),
                     patch.object(bu, "report_database_settings"),
                     patch.object(bu, "wait_ready"), patch.object(bu, "start")):
            item.start()
            self.addCleanup(item.stop)
        self.info = runtime.register_profile(temporary=True)
        runtime.write_private(runtime.PORTS, dict(web=41204, api=41205, database=41206))

    def up(self, *args):
        with patch("sys.argv", ["local-bu.py", "up", "--no-web", *args]), patch("sys.stdout", io.StringIO()) as log:
            bu.main()
            return log.getvalue()

    def denied(self, *args):
        bu.stop_processes.reset_mock()
        bu.run.reset_mock()
        prior = runtime.read_private(runtime.PROFILE_INFO, {})
        with self.assertRaises(RuntimeError):
            self.up(*args)
        bu.stop_processes.assert_not_called()
        bu.run.assert_not_called()
        self.assertEqual(prior, runtime.read_private(runtime.PROFILE_INFO, {}))

    def test_new_database_only(self):
        self.up("--temporary", "--empty-payroll")
        self.assertEqual(bu.compose.call_args.args[1:], ("up", "-d", "--wait", "--no-recreate"))
        bu.report_database_settings.assert_called_once_with(False)
        bu.run.reset_mock()
        bu.compose.reset_mock()
        bu.start_existing_database.return_value = True
        self.up()
        bu.compose.assert_not_called()
        bu.report_database_settings.assert_called_with(True)
        self.assertEqual(sum(c.args[0][-1] == "migrate" for c in bu.run.call_args_list), 1)

    def test_origin_and_restarts(self):
        for args in (("--temporary", "--empty-payroll"), (), ("--empty-payroll",)):
            bu.run.reset_mock()
            self.assertIn("空库验收模式已跳过国家及行政区划目录自动导入", self.up(*args))
            init = [c.args[2] for c in bu.run.call_args_list if c.args[0][-1] == "initialize"]
            self.assertEqual(len(init), 2)
            self.assertEqual([v["ReadOnly"] for v in init], [False, True])
            for v in init:
                self.assertIs(v["DevelopmentFixture"], False)
                self.assertFalse(any("Fixture" in k and k != "DevelopmentFixture" for k in v))
            self.assertEqual(init[0]["FirstHireRule"], dict(Version="T02-employee-1", From="2024-01-01"))
            self.assertNotIn("FirstHireRule", init[1])
            # Automatic import must not even be attempted, regardless of current permissions.
            self.assertFalse(any(set(c.args[0]) & {"country-catalog", "geoarea-catalog"} for c in bu.run.call_args_list))
        self.denied("--first-hire")
        self.denied("--sensitive-profile")
        runtime.write_private(runtime.PROFILE_INFO, self.info)
        self.denied()
        runtime.write_private(runtime.PROFILE_INFO, dict(self.info, empty_payroll=True, temporary=False))
        self.denied()

    def test_prior_state_and_identity(self):
        flags = ("--temporary", "--empty-payroll")
        self.denied("--empty-payroll")
        self.denied(*flags, "--first-hire")
        self.denied(*flags, "--sensitive-profile")
        with patch.dict(os.environ, {}, clear=True):
            self.denied(*flags)
        with patch.object(runtime, "database_container", return_value={"running": False}):
            self.denied(*flags)
        with patch.object(runtime, "docker_read", side_effect=["", "orphan_database"]):
            self.denied(*flags)
        for info in ({}, dict(self.info, temporary=False), dict(self.info, worktree="elsewhere"),
                     dict(self.info, project="wrong"), dict(self.info, empty_payroll=True)):
            runtime.write_private(runtime.PROFILE_INFO, info)
            self.denied(*flags)
        # A crash between registration and private configuration is not a new profile.
        self.denied()
        runtime.write_private(runtime.PROFILE_INFO, self.info)
        with patch.object(runtime, "PROFILE", "default"), patch.dict(os.environ, {"CHNHCM_LOCAL_PROFILE": "default"}):
            runtime.write_private(runtime.PROFILE_INFO, dict(self.info, profile="default"))
            self.denied(*flags)
        runtime.write_private(runtime.PROFILE_INFO, self.info)
        runtime.write_private(bu.CONFIG, {})
        self.denied(*flags)
        bu.CONFIG.unlink()
        runtime.PORTS.unlink()
        self.denied(*flags)
        runtime.write_private(runtime.PORTS, runtime.DEFAULT_PORTS)
        self.denied(*flags)

    def test_ordinary_temporary_cannot_change_mode(self):
        self.up("--temporary")
        self.assertNotIn("empty_payroll", runtime.registered_profile())
        self.assertTrue(any("country-catalog" in c.args[0] for c in bu.run.call_args_list))
        self.denied("--temporary", "--empty-payroll")
