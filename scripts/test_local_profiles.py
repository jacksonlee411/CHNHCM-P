"""Disposable lifecycle, persistent-data protection and safe inventory behavior."""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch

import local_runtime as runtime

spec = importlib.util.spec_from_file_location("local_bu", Path(__file__).with_name("local-bu.py"))
bu = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bu)


class LocalProfilesTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name) / "checkout"
        self.root.mkdir()
        self.state = Path(self.temp.name) / "state" / "test-key"
        self.bin = self.root / ".local/bin/task-test"
        for name, value in dict(ROOT=self.root, PROFILE="task-test", KEY="test-key", PROJECT="chnhcm-bu-test-key",
                STATE=self.state, PROFILE_INFO=self.state / "profile.json", CONFIG=self.state / "runtime.json",
                PORTS=self.state / "ports.json", PROCESSES=self.state / "processes.json", BIN=self.bin).items():
            fixture = patch.object(runtime, name, value)
            fixture.start()
            self.addCleanup(fixture.stop)
            if hasattr(bu, name):
                fixture = patch.object(bu, name, value)
                fixture.start()
                self.addCleanup(fixture.stop)
        fixture = patch.dict(os.environ, {}, clear=True)
        fixture.start()
        self.addCleanup(fixture.stop)

    def register(self):
        with patch.object(runtime, "database_container", return_value=None):
            runtime.register_profile(temporary=True, purpose="测试任务")

    def test_payroll045_requires_a_new_browser_database(self):
        with self.assertRaisesRegex(RuntimeError, "cannot use --profile"):
            bu.smoke(argparse.Namespace(profile="task-test", payroll045=True))
        configure = argparse.Namespace(command="configure", temporary=True, purpose=bu.PAYROLL045_PURPOSE)
        up = argparse.Namespace(command="up", first_hire=True)
        self.assertFalse(bu.payroll045_fixture(up, None))
        profile = "smoke-045-112233"
        os.environ["CHNHCM_SMOKE_045"] = profile
        with self.assertRaisesRegex(RuntimeError, "fresh"):
            bu.payroll045_fixture(configure, None)
        with patch.object(runtime, "PROFILE", profile):
            self.assertTrue(bu.payroll045_fixture(configure, None))
            with patch.object(runtime, "database_container", return_value=None):
                runtime.register_profile(temporary=True, purpose=bu.PAYROLL045_PURPOSE)
            runtime.write_private(runtime.PORTS, {})
            self.assertTrue(bu.payroll045_fixture(up, None))
            with self.assertRaisesRegex(RuntimeError, "reuse"):
                bu.payroll045_fixture(configure, None)
            with self.assertRaisesRegex(RuntimeError, "fresh"):
                bu.payroll045_fixture(up, {"running": False})
            runtime.register_profile(temporary=False)
            with self.assertRaisesRegex(RuntimeError, "disposable"):
                bu.payroll045_fixture(up, None)
            runtime.write_private(runtime.CONFIG, {})
            with self.assertRaisesRegex(RuntimeError, "fresh"):
                bu.payroll045_fixture(up, None)

    def test_existing_persistent_configuration_cannot_be_marked_disposable(self):
        runtime.write_private(runtime.CONFIG, {"preserve": "business history"})
        with self.assertRaisesRegex(RuntimeError, "cannot become temporary"):
            runtime.register_profile(temporary=True)
        self.assertFalse(runtime.PROFILE_INFO.exists())
        self.assertEqual(runtime.read_private(runtime.CONFIG), {"preserve": "business history"})

    def test_fixed_web_replaces_generated_assets_only_after_a_complete_build(self):
        dist = self.bin / "web"
        dist.mkdir(parents=True)
        (dist / "index.html").write_text("previous")
        (dist / "old.js").write_text("previous")

        def build(args, env):
            output = Path(args[-1])
            output.mkdir()
            (output / "current.js").write_text("current")
            if env["complete"]:
                (output / "index.html").write_text("current")

        with patch.object(bu, "run", side_effect=build):
            with self.assertRaisesRegex(RuntimeError, "index.html"):
                bu.build_fixed_web(dist, {"complete": False})
            self.assertEqual((dist / "index.html").read_text(), "previous")
            self.assertTrue((dist / "old.js").exists())
            bu.build_fixed_web(dist, {"complete": True})
        self.assertEqual({p.name for p in dist.iterdir()}, {"index.html", "current.js"})
        self.assertEqual((dist / "index.html").read_text(), "current")

    def test_set_default_requires_a_persistent_profile_of_this_checkout(self):
        preference = self.state.parent / "checkout-default" / "preferred-profile.json"
        command = argparse.Namespace(command="set-default")
        with patch.object(runtime, "PREFERENCE", preference):
            with self.assertRaisesRegex(RuntimeError, "registered persistent"):
                bu.execute(command)
            self.register()
            with self.assertRaisesRegex(RuntimeError, "registered persistent"):
                bu.execute(command)
            info = runtime.read_private(runtime.PROFILE_INFO)
            info.update(temporary=False, worktree="/another/checkout")
            runtime.write_private(runtime.PROFILE_INFO, info)
            with self.assertRaisesRegex(RuntimeError, "does not belong"):
                bu.execute(command)
            self.assertFalse(preference.exists())
            info["worktree"] = str(self.root)
            runtime.write_private(runtime.PROFILE_INFO, info)
            bu.execute(command)
            self.assertEqual(runtime.selected_profile(preference), "task-test")

    def test_temporary_marker_survives_regular_start_and_rejects_foreign_identity(self):
        self.register()
        runtime.register_profile()
        self.assertTrue(runtime.temporary_profile())
        info = runtime.read_private(runtime.PROFILE_INFO)
        info["worktree"] = "/another/checkout"
        runtime.write_private(runtime.PROFILE_INFO, info)
        with self.assertRaisesRegex(RuntimeError, "does not belong"):
            runtime.temporary_profile()

    def test_persistent_destroy_rejected_before_stop_or_compose(self):
        runtime.register_profile()
        with patch.object(bu, "stop_processes") as stop, patch.object(bu, "compose") as compose:
            with self.assertRaisesRegex(RuntimeError, "persistent data retained"):
                bu.destroy_temporary()
            stop.assert_not_called()
            compose.assert_not_called()

    def test_orphan_network_without_temporary_marker_is_not_called_cleaned(self):
        def docker(command):
            return "orphan-network" if command[0] == "network" else ""
        with patch.object(runtime, "docker_read", side_effect=docker), patch.object(bu, "compose") as compose:
            with self.assertRaisesRegex(RuntimeError, "persistent data retained"):
                bu.destroy_temporary()
            compose.assert_not_called()

    def test_partial_start_without_credentials_can_be_destroyed_and_retried(self):
        self.register()
        self.bin.mkdir(parents=True)
        (self.bin / "server").write_text("temporary build")
        (self.root / "deploy/local").mkdir(parents=True)
        (self.root / "deploy/local/postgres-image.txt").write_text("postgres:local-test")
        with patch.object(runtime, "docker_read", return_value=""), patch.object(bu, "stop_processes"), patch.object(bu, "compose") as compose:
            bu.destroy_temporary()
            self.assertEqual(compose.call_args.args[1:], ("down", "--volumes"))
            self.assertFalse(runtime.PROFILE_INFO.exists())
            self.assertFalse(self.bin.exists())
            bu.destroy_temporary()
            self.assertEqual(compose.call_count, 1)

    def test_failed_cleanup_retains_marker_for_retry(self):
        self.register()
        (self.root / "deploy/local").mkdir(parents=True)
        (self.root / "deploy/local/postgres-image.txt").write_text("postgres:local-test")
        with patch.object(runtime, "docker_read", return_value=""), patch.object(bu, "stop_processes"), patch.object(bu, "compose", side_effect=RuntimeError("failed")):
            with self.assertRaisesRegex(RuntimeError, "failed"):
                bu.destroy_temporary()
        self.assertTrue(runtime.temporary_profile())

    def test_inventory_lists_stopped_legacy_and_new_profiles_without_credentials(self):
        self.register()
        runtime.CONFIG.write_text("must never be opened by inventory")
        runtime.CONFIG.chmod(0o000)
        def docker(args):
            if args[0] == "ps":
                return json.dumps(dict(Names="chnhcm-bu-legacy-postgres-1", ID="old"))
            if args[0] == "inspect":
                return json.dumps(dict(labels={"com.docker.compose.project": "chnhcm-bu-legacy",
                    "com.docker.compose.project.working_dir": str(self.root / "deploy/local")},
                    status="exited", networks={"chnhcm-bu-legacy_default": {}}, bindings={"5432/tcp": [{"HostPort": "54370"}]}))
            return ""
        with patch.object(runtime, "docker_read", side_effect=docker):
            rows = runtime.profile_inventory()
        self.assertEqual(len(rows), 2)
        self.assertEqual(next(r for r in rows if r["profile"] == "task-test")["purpose"], "测试任务")
        self.assertFalse(next(r for r in rows if r["profile"] == "legacy")["temporary"])
        self.assertEqual(next(r for r in rows if r["profile"] == "legacy")["ports"], {"database": 54370})

    def test_start_and_browser_failure_both_run_cleanup_and_keep_original_error(self):
        for failure, code in (("up", 17), ("fixture", 18), ("browser", 19)):
            calls = []
            def run(command, env):
                calls.append(command[2])
                if failure == "up" and command[2] == "up":
                    raise subprocess.CalledProcessError(17, "up")
            def install(command, env):
                calls.append("fixture")
                if failure == "fixture":
                    raise subprocess.CalledProcessError(18, "fixture")
            with (self.subTest(failure=failure), patch.object(bu, "run", side_effect=run),
                  patch.object(bu, "install_smoke_policy_fixture", side_effect=install),
                  patch.object(bu.subprocess, "Popen") as process):
                process.return_value.wait.return_value = 19
                process.return_value.poll.return_value = 19
                with self.assertRaises(subprocess.CalledProcessError) as error:
                    bu.smoke(argparse.Namespace(profile="task-test", playwright_args=[]))
                self.assertEqual(error.exception.returncode, code)
                self.assertEqual(calls, ["configure", "up"] + ([] if failure == "up" else ["fixture"]) + ["destroy"])

    def test_smoke_discovery_full_mixed_and_directed(self):
        import ci_browser as browser
        (self.root / 'tests/e2e').mkdir(parents=True)
        (self.root / 'tests/e2e' / browser.PAYROLL_ENTRY).touch()
        (self.root / browser.POLICY).parent.mkdir(parents=True)
        (self.root / browser.POLICY).write_text(json.dumps({'dependency_projects': ['enterprise-maintenance']}))
        setup = {('enterprise-maintenance', 'enterprise304.spec.ts', 'setup'): 'enterprise304.spec.ts'}
        ordinary = setup | {('chromium', 'sample.ts', 'test'): 'payroll226.spec.ts'}
        payroll = setup | {('chromium', 'shared.ts', str(i)): browser.PAYROLL_ENTRY for i in range(4)}
        for filters, selected, groups in [
            ([], ordinary | payroll, ['ordinary', 'payroll045']),
            (['payroll', '-g', '目录'], ordinary | payroll, ['ordinary', 'payroll045']),
            ([browser.PAYROLL_ENTRY], payroll, ['payroll045']),
            (['payroll226.spec.ts'], ordinary, ['ordinary']),
        ]:
            def discover(args, *, suite=''):
                self.assertEqual(args, filters)
                return {'': selected, 'ordinary': ordinary, 'payroll045': payroll}[suite]
            args = argparse.Namespace(profile=None, playwright_args=['--', *filters])
            with (self.subTest(filters=filters), patch.object(browser, 'discover', side_effect=discover),
                  patch.object(bu, 'smoke_profile') as smoke):
                bu.smoke(args)
                self.assertEqual([c.args[1:] for c in smoke.call_args_list],
                                 [(filters, group == 'payroll045', group) for group in groups])
                if groups == ['payroll045']:
                    args.profile = 'old'
                    with self.assertRaisesRegex(RuntimeError, 'cannot use --profile'):
                        bu.smoke(args)
                if groups[0] == 'ordinary':
                    args.payroll045 = True
                    with self.assertRaises(RuntimeError):
                        bu.smoke(args)
                if len(groups) == 2:
                    args.payroll045 = False
                    smoke.reset_mock()
                    smoke.side_effect = subprocess.CalledProcessError(42, 'ordinary')
                    with self.assertRaises(subprocess.CalledProcessError):
                        bu.smoke(args)
                    self.assertEqual(smoke.call_count, 1)

    def test_payroll045_cleanup_on_success_failure_and_cancellation(self):
        args = argparse.Namespace(profile='ci-browser')
        for failure in ['none', 'configure', 'up', 'fixture', 'browser', 'cancel']:
            calls = []
            def run(command, env):
                calls.append((command[2], env['CHNHCM_LOCAL_PROFILE'], env.get('CHNHCM_SMOKE_RUN')))
                if command[2] == failure:
                    raise KeyboardInterrupt
            def install(command, env):
                if failure == 'fixture':
                    raise KeyboardInterrupt
            with (self.subTest(failure=failure), patch.object(bu, 'run', side_effect=run),
                  patch.object(bu, 'install_smoke_policy_fixture', side_effect=install),
                  patch.object(bu.os, 'killpg') as stop, patch.object(bu.subprocess, 'Popen') as process):
                child = process.return_value
                child.wait.side_effect = [KeyboardInterrupt(), 130] if failure == 'cancel' else [19 if failure == 'browser' else 0]
                child.poll.return_value = None if failure == 'cancel' else 0
                if failure == 'none':
                    bu.smoke_profile(args, [], True, 'payroll045')
                else:
                    with self.assertRaises(subprocess.CalledProcessError if failure == 'browser' else KeyboardInterrupt):
                        bu.smoke_profile(args, [], True, 'payroll045')
                self.assertEqual(calls[-1][0], 'destroy')
                self.assertEqual(len({c[1:] for c in calls}), 1)
                self.assertTrue(calls[0][1].startswith('smoke-045-') and calls[0][2])
                if failure == 'cancel':
                    stop.assert_called_once_with(child.pid, bu.signal.SIGTERM)

    def test_payroll045_cleanup_only_owns_this_run(self):
        args = argparse.Namespace(command='destroy')
        with (patch.dict(os.environ, {'CHNHCM_SMOKE_RUN': 'own', 'CHNHCM_SMOKE_045': runtime.PROFILE}),
              patch.object(bu, 'destroy_temporary') as destroy):
            for suffix in ['other', 'own']:
                with patch.object(runtime, 'registered_profile', return_value={'purpose': bu.PAYROLL045_PURPOSE + ' ' + suffix}):
                    bu.execute(args)
                self.assertEqual(destroy.call_count, int(suffix == 'own'))

    def test_smoke_refuses_registered_profiles_before_writing(self):
        with patch.dict(os.environ, {'CHNHCM_SMOKE_RUN': 'new'}):
            args = argparse.Namespace(command='configure', temporary=True, purpose=bu.smoke_purpose(False, os.environ))
            for temporary in (True, False):
                runtime.write_private(runtime.PROFILE_INFO, {'temporary': temporary, 'purpose': 'original'})
                with self.assertRaisesRegex(RuntimeError, 'new temporary profile'):
                    bu.execute(args)
                self.assertEqual(runtime.read_private(runtime.PROFILE_INFO), {'temporary': temporary, 'purpose': 'original'})

    def test_defer_cancel_during_registration_browser_start_and_destroy(self):
        import signal
        def interrupt(*args, **kwargs):
            signal.raise_signal(signal.SIGTERM)
            return child
        child = Mock(pid=23456)
        child.poll.return_value = None
        with (patch.object(bu, 'LOG', self.root), patch.object(bu, 'start_stamp', return_value=123),
              patch.object(bu.subprocess, 'Popen', side_effect=interrupt), self.assertRaises(KeyboardInterrupt)):
            bu.start('web', ['example'], {}, {})
        self.assertEqual(runtime.processes(), {'web': {'pid': child.pid, 'start': 123}})
        for stage in ['browser', 'destroy']:
            calls = []
            def run(command, env):
                if stage == 'destroy' and command[2] == 'destroy':
                    interrupt()
                calls.append(command[2])
            child.wait.return_value = 0
            child.poll.return_value = None if stage == 'browser' else 0
            with (self.subTest(stage=stage), patch.object(bu, 'run', side_effect=run),
                  patch.object(bu, 'install_smoke_policy_fixture'), patch.object(bu.os, 'killpg') as stop,
                  patch.object(bu.subprocess, 'Popen', side_effect=interrupt if stage == 'browser' else None, return_value=child)):
                with self.assertRaises(KeyboardInterrupt):
                    bu.smoke_profile(argparse.Namespace(profile=None), [], True, 'payroll045')
                self.assertEqual(calls, ['configure', 'up', 'destroy'])
                if stage == 'browser':
                    stop.assert_called_once_with(child.pid, signal.SIGTERM)


    def test_smoke_preserves_existing_build_and_dangling_link(self):
        args = argparse.Namespace(command='configure', temporary=True)
        self.bin.mkdir(parents=True)
        marker = self.bin / "prior"
        marker.write_text("retained")
        with patch.dict(os.environ, {"CHNHCM_SMOKE_RUN": "new"}):
            with self.assertRaisesRegex(RuntimeError, "unused build"):
                bu.execute(args)
            self.assertEqual(marker.read_text(), "retained")
            link = self.bin.parent / "unused"
            link.symlink_to(self.bin.parent / "absent")
            with patch.object(bu, 'BIN', link), self.assertRaisesRegex(RuntimeError, "unused build"):
                bu.execute(args)
            with patch.object(runtime, 'PROFILE', 'web'), patch.object(bu, 'BIN', self.bin.parent / 'web'), self.assertRaisesRegex(RuntimeError, "unused build"):
                bu.execute(args)
            self.assertFalse(runtime.PROFILE_INFO.exists())

    def test_smoke_failed_registration_does_not_release_service(self):
        from unittest.mock import MagicMock
        child = MagicMock(pid=123)
        info = dict(group=123, session=123, start=42)
        with (patch.dict(os.environ, {"CHNHCM_SMOKE_RUN": "new"}), patch.object(bu, 'LOG', self.root),
              patch.object(runtime, 'process_info', return_value=info),
              patch.object(bu.subprocess, 'Popen', return_value=child),
              patch.object(runtime, 'write_private', side_effect=OSError("full disk"))):
            with self.assertRaises(OSError):
                bu.start('api', ['example'], {}, {})
        child.stdin.__enter__.return_value.write.assert_not_called()
        child.stdin.__exit__.assert_called_once()

    def test_payroll045_verify_rejects_persistent_or_different_run_before_login(self):
        with (patch.dict(os.environ, {"CHNHCM_BROWSER_SUITE": "payroll045", "CHNHCM_SMOKE_RUN": "new"}),
              patch.object(runtime, 'PROFILE', 'smoke-045-123'), patch.object(runtime, 'verify_target') as verify):
            for temporary, purpose in [(False, bu.smoke_purpose(True, os.environ)), (True, "old")]:
                with (patch.object(runtime, 'temporary_profile', return_value=temporary),
                      patch.object(runtime, 'registered_profile', return_value={'purpose': purpose}),
                      self.assertRaisesRegex(RuntimeError, 'own disposable profile')):
                    bu.execute(argparse.Namespace(command='verify'))
                verify.assert_not_called()


if __name__ == "__main__":
    unittest.main()
