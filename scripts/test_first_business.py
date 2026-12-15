"""Check the deployment boundary without a live profile or credentials."""
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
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
        self.config = dict(instance=self.instance, api_password="test-api", database_password="test-admin")
        for change in (patch.dict(os.environ, {"CHNHCM_LOCAL_PROFILE": runtime.PROFILE, "EXTRA": "private"}),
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
