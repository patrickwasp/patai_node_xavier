#!/usr/bin/env python3
"""Tests for overlay/usr/local/sbin/patai-rollback-report, with stand-ins for rauc and the slots. It has to pass on
a unit's Python 3.8:

    python3 tests/patai-rollback-report.py
"""
import fcntl
import importlib.machinery
import importlib.util
import json
import os
import shutil
import subprocess
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "..", "overlay/usr/local/sbin/patai-rollback-report")
# Shared with the console's withoutAddresses, so the two can't drift.
ADDRESS_CASES = os.path.join(HERE, "..", "console/internal/api/testdata/addresses.json")


def load_script():
    loader = importlib.machinery.SourceFileLoader("patai_rollback_report", SCRIPT)
    spec = importlib.util.spec_from_loader("patai_rollback_report", loader)
    module = importlib.util.module_from_spec(spec)
    loader.exec_module(module)
    return module


class DroppedSwitch(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.report = load_script()
        self.report.RESULTS = os.path.join(self.dir.name, "report")
        self.report.HISTORY = os.path.join(self.dir.name, "update-history.json")
        self.report.SWITCHED = os.path.join(self.dir.name, "switch-queued")
        self.report.UPDATE_LOCK = os.path.join(self.dir.name, "update.lock")
        self.booted, self.b_status, self.free = "A", "good", 4
        self.report.run = self.run_stand_in
        self.report.slot_version = lambda device: {"/dev/b": "2026.11.30-2", "/dev/a": "2026.11.29-1"}[device]
        self.report.read_slot = lambda device: ("2026.11.30-2", "failed units: patai-api.service", "log")

    def tearDown(self):
        self.dir.cleanup()

    def run_stand_in(self, *cmd):
        if cmd[0] == "rauc":
            out = json.dumps({"booted": self.booted, "slots": [
                {"rootfs.0": {"bootname": "A", "device": "/dev/a", "boot_status": "good"}},
                {"rootfs.1": {"bootname": "B", "device": "/dev/b", "boot_status": self.b_status}}]})
        elif cmd[0].endswith("patai-uefi-vars"):
            out = json.dumps({"readable": True, "free": self.free})
        else:
            raise AssertionError(cmd)
        return subprocess.CompletedProcess(cmd, 0, out, "")

    def queue(self, slot):
        with open(self.report.SWITCHED, "w") as f:
            f.write(slot + "\n")

    def reports(self):
        found = {}
        for name in sorted(os.listdir(self.report.RESULTS)) if os.path.isdir(self.report.RESULTS) else []:
            if name.endswith(".json"):
                with open(os.path.join(self.report.RESULTS, name)) as f:
                    found[name] = json.load(f)
        return found

    def test_a_switch_the_firmware_never_made_is_reported_once(self):
        self.queue("B")
        self.report.main([])
        reports = self.reports()
        self.assertEqual(list(reports), ["rollback-2026.11.30-2.json"])
        entry = reports["rollback-2026.11.30-2.json"]
        self.assertEqual(entry["slot"], "B")
        self.assertEqual(entry["reason"], "the firmware didn't switch to it, as its variable store is full")
        self.assertFalse(os.path.exists(self.report.SWITCHED))
        self.report.main([])
        self.assertEqual(len(self.reports()), 1)

    def test_the_store_is_named_only_when_it_is_full(self):
        self.queue("B")
        self.free = 100000
        self.report.main([])
        self.assertEqual(self.reports()["rollback-2026.11.30-2.json"]["reason"], "the firmware didn't switch to it")

    def test_a_switch_that_happened_is_not_reported(self):
        self.queue("B")
        self.booted = "B"
        self.report.main([])
        self.assertEqual(self.reports(), {})
        self.assertFalse(os.path.exists(self.report.SWITCHED))

    def test_a_slot_that_failed_is_reported_as_a_rollback(self):
        self.queue("B")
        self.b_status = "bad"
        self.report.main([])
        self.assertEqual(self.reports()["rollback-2026.11.30-2.json"]["reason"], "failed units: patai-api.service")

    def installed(self, *entries):
        with open(self.report.HISTORY, "w") as f:
            json.dump([{"time": time, "version": version, "state": state} for time, version, state in entries], f)

    def test_each_install_of_a_release_has_its_own_report(self):
        self.b_status = "bad"
        first, second = "2026-11-30T09:00:00Z", "2026-11-30T12:00:00Z"
        self.installed((first, "2026.11.30-2", "ok"), ("2026-11-29T09:00:00Z", "2026.11.29-1", "ok"))
        self.report.main([])
        self.report.main([])
        self.assertEqual([(r["version"], r["installed"]) for r in self.reports().values()], [("2026.11.30-2", first)])
        self.report.read_slot = lambda device: ("2026.11.30-2", "no unit reported a failure", "log")
        self.installed((second, "2026.11.30-2", "ok"), (first, "2026.11.30-2", "ok"))
        self.report.main([])
        self.assertEqual({r["installed"]: r["reason"] for r in self.reports().values()},
                         {first: "failed units: patai-api.service", second: "no unit reported a failure"})

    def test_a_slot_that_cannot_be_read_has_the_last_installs_release(self):
        self.b_status = "bad"
        self.report.read_slot = lambda device: ("unknown", "the slot's filesystem can't be read", "")
        self.installed(("2026-11-30T09:00:00Z", "2026.11.30-2", "ok"))
        self.report.main([])
        self.assertEqual([r["version"] for r in self.reports().values()], ["2026.11.30-2"])

    def test_a_slot_an_install_left_half_written_is_not_the_release_before_it(self):
        self.b_status = "bad"
        self.report.read_slot = lambda device: ("unknown", "the slot's filesystem can't be read", "")
        self.installed(("2026-11-30T09:00:00Z", "2026.11.30-2", "failed"), ("2026-11-29T09:00:00Z", "2026.11.29-1", "ok"))
        self.report.main([])
        self.assertEqual([(r["version"], r["installed"]) for r in self.reports().values()], [("unknown", None)])

    def test_an_install_that_did_not_finish_is_not_the_one_before_it(self):
        self.b_status = "bad"
        self.installed(("2026-11-30T12:00:00Z", "2026.11.30-2", "running"), ("2026-11-29T09:00:00Z", "2026.11.29-1", "ok"),
                       ("2026-11-28T09:00:00Z", "2026.11.30-2", "ok"))
        self.report.main([])
        self.assertEqual([(r["version"], r["installed"]) for r in self.reports().values()], [("2026.11.30-2", None)])

    def test_nothing_queued_reports_nothing(self):
        self.report.main([])
        self.assertEqual(self.reports(), {})


class Addresses(unittest.TestCase):
    def test_the_same_cases_as_the_console(self):
        report = load_script()
        with open(ADDRESS_CASES) as f:
            for given, want in json.load(f):
                self.assertEqual(report.without_addresses(given), want, given)


SLOT_LOG = """Dec 11 10:05:01 patai-0001 systemd[1]: Starting patai console...
Dec 11 10:05:02 patai-0001 tailscaled[812]: magicsock: disco: node [AbCdE] d:5e1e3f now using 198.51.100.23:41641 mtu=1360
Dec 11 10:05:03 patai-0001 sshd[99]: Connection closed by authenticating user admin 2001:db8::7 port 51234 [preauth]
Dec 11 10:05:04 patai-0001 systemd[1]: patai-api.service: Failed with result 'exit-code'.
Dec 11 10:05:04 patai-0001 systemd[1]: Failed to start patai console.
"""


class OtherSlot(unittest.TestCase):
    """The other slot as a folder: mount copies it in, umount after a writable mount copies it back."""

    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.report = load_script()
        self.report.RESULTS = os.path.join(self.dir.name, "report")
        self.report.SWITCHED = os.path.join(self.dir.name, "switch-queued")
        self.report.UPDATE_LOCK = os.path.join(self.dir.name, "update.lock")
        self.report.VALIDATED = os.path.join(self.dir.name, "validated")
        self.report.run = self.run_stand_in
        self.slot = os.path.join(self.dir.name, "slot-b")
        self.journal = os.path.join(self.slot, "var/log/journal/0053fc2d31bcc96ca3a2d1766b1c14d0")
        os.makedirs(self.journal)
        os.makedirs(os.path.join(self.slot, "etc"))
        with open(os.path.join(self.slot, "etc/patai-version"), "w") as f:
            f.write("2026.12.11-1\n")
        for name in ("system.journal", "system@0123-0001-0002.journal", "user-1000.journal~"):
            with open(os.path.join(self.journal, name), "w") as f:
                f.write("journal")
        self.b_status, self.primary = "bad", "rootfs.0"
        self.mounts, self.mounted = [], {}

    def tearDown(self):
        self.dir.cleanup()

    def run_stand_in(self, *cmd):
        out = ""
        if cmd[0] == "rauc":
            out = json.dumps({"booted": "A", "boot_primary": self.primary, "slots": [
                {"rootfs.0": {"bootname": "A", "device": "/dev/a", "boot_status": "good"}},
                {"rootfs.1": {"bootname": "B", "device": "/dev/b", "boot_status": self.b_status}}]})
        elif cmd[0] == "mount":
            options, device, mount = cmd[2], cmd[3], cmd[4]
            self.assertEqual(device, "/dev/b")
            self.mounts.append(options)
            shutil.copytree(self.slot, mount, symlinks=True, dirs_exist_ok=True)
            self.mounted[mount] = "ro" not in options.split(",")
        elif cmd[0] == "umount":
            mount = cmd[1]
            if self.mounted.pop(mount):
                shutil.rmtree(self.slot)
                shutil.copytree(mount, self.slot, symlinks=True)
            for name in os.listdir(mount):
                path = os.path.join(mount, name)
                shutil.rmtree(path) if os.path.isdir(path) else os.remove(path)
        elif cmd[0] == "journalctl":
            out = "patai-api.service: Failed with result 'exit-code'.\n" if "--grep" in cmd else SLOT_LOG
        elif cmd[0] != "sync":
            raise AssertionError(cmd)
        return subprocess.CompletedProcess(cmd, 0, out, "")

    def journal_left(self):
        return sorted(os.listdir(self.journal))

    def saved(self):
        with open(os.path.join(self.report.RESULTS, "rollback-2026.12.11-1.log")) as f:
            return f.read()

    def boot(self):
        """A boot: the report early on, then, if the health check passes, empty-other."""
        self.report.main([])

    def marked_good(self):
        with open(self.report.VALIDATED, "w"):
            pass
        self.report.main(["empty-other"])

    def test_a_failed_slot_keeps_its_lines_without_addresses(self):
        self.boot()
        with open(os.path.join(self.report.RESULTS, "rollback-2026.12.11-1.json")) as f:
            self.assertEqual(json.load(f)["reason"], "failed units: patai-api.service")
        log = self.saved()
        for line in ("tailscaled[812]: magicsock: disco: node [AbCdE] d:5e1e3f now using <address> mtu=1360",
                     "Connection closed by authenticating user admin <address> port 51234 [preauth]",
                     "Dec 11 10:05:04 patai-0001 systemd[1]: Failed to start patai console."):
            self.assertIn(line, log)
        self.assertNotIn("198.51.100.23", log)
        self.assertNotIn("2001:db8", log)
        # The report only reads: nothing is replayed and nothing written.
        self.assertEqual(self.mounts, ["ro,noload"])
        self.assertEqual(len(self.journal_left()), 3)

    def test_a_trial_boot_leaves_the_other_slot_alone(self):
        # This boot is a new release on trial: the other slot, which it would roll back to, keeps its history.
        self.b_status = "good"
        self.boot()
        self.report.main(["empty-other"])
        self.assertEqual(self.mounts, [])
        self.assertEqual(len(self.journal_left()), 3)

    def test_after_a_rollback_the_good_slot_empties_the_failed_ones(self):
        self.boot()
        self.mounts = []
        self.marked_good()
        # Looked at, then emptied: nothing else on the slot changes.
        self.assertEqual(self.mounts, ["ro,noload", "noatime,nosuid,nodev,noexec"])
        self.assertEqual(self.journal_left(), [])
        with open(os.path.join(self.slot, "etc/patai-version")) as f:
            self.assertEqual(f.read(), "2026.12.11-1\n")
        # The report was kept first, and the next good boot has nothing to do.
        self.assertIn("now using <address>", self.saved())
        self.mounts = []
        self.marked_good()
        self.assertEqual(self.mounts, ["ro,noload"])

    def test_after_an_update_the_new_slot_empties_the_old_ones(self):
        self.b_status = "good"
        self.boot()
        self.marked_good()
        self.assertFalse(os.path.exists(self.report.RESULTS))
        self.assertEqual(self.journal_left(), [])

    def test_the_slot_that_boots_next_is_left_alone(self):
        self.b_status, self.primary = "good", "rootfs.1"
        self.marked_good()
        self.assertEqual(self.mounts, [])
        self.assertEqual(len(self.journal_left()), 3)

    def test_nothing_is_mounted_while_an_update_runs(self):
        with open(self.report.UPDATE_LOCK, "w") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            self.boot()
            self.marked_good()
        self.assertEqual(self.mounts, [])
        self.assertEqual(len(self.journal_left()), 3)
        self.assertFalse(os.path.exists(self.report.RESULTS))

    def test_a_journal_folder_that_links_off_the_slot_is_left(self):
        self.b_status = "good"
        here = os.path.join(self.dir.name, "this-slot-journal")
        os.makedirs(here)
        with open(os.path.join(here, "system.journal"), "w") as f:
            f.write("this slot's")
        shutil.rmtree(os.path.join(self.slot, "var/log/journal"))
        os.symlink(here, os.path.join(self.slot, "var/log/journal"))
        self.marked_good()
        self.assertEqual(os.listdir(here), ["system.journal"])
        self.assertEqual(self.mounts, ["ro,noload"])

    def test_a_link_in_the_journal_isnt_followed(self):
        self.b_status = "good"
        outside = os.path.join(self.dir.name, "outside.journal")
        with open(outside, "w") as f:
            f.write("keep")
        os.symlink(outside, os.path.join(self.journal, "link.journal"))
        self.marked_good()
        self.assertEqual(self.journal_left(), ["link.journal"])
        with open(outside) as f:
            self.assertEqual(f.read(), "keep")


if __name__ == "__main__":
    unittest.main()
