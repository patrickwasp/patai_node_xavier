#!/usr/bin/env python3
"""Tests for overlay/usr/local/sbin/patai-rollback-report, with stand-ins for rauc and the slots. It has to pass on
a unit's Python 3.8:

    python3 tests/patai-rollback-report.py
"""
import importlib.machinery
import importlib.util
import json
import os
import subprocess
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "..", "overlay/usr/local/sbin/patai-rollback-report")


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
        self.report.SWITCHED = os.path.join(self.dir.name, "switch-queued")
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
        self.report.main()
        reports = self.reports()
        self.assertEqual(list(reports), ["rollback-2026.11.30-2.json"])
        entry = reports["rollback-2026.11.30-2.json"]
        self.assertEqual(entry["slot"], "B")
        self.assertEqual(entry["reason"], "the firmware didn't switch to it, as its variable store is full")
        self.assertFalse(os.path.exists(self.report.SWITCHED))
        self.report.main()
        self.assertEqual(len(self.reports()), 1)

    def test_the_store_is_named_only_when_it_is_full(self):
        self.queue("B")
        self.free = 100000
        self.report.main()
        self.assertEqual(self.reports()["rollback-2026.11.30-2.json"]["reason"], "the firmware didn't switch to it")

    def test_a_switch_that_happened_is_not_reported(self):
        self.queue("B")
        self.booted = "B"
        self.report.main()
        self.assertEqual(self.reports(), {})
        self.assertFalse(os.path.exists(self.report.SWITCHED))

    def test_a_slot_that_failed_is_reported_as_a_rollback(self):
        self.queue("B")
        self.b_status = "bad"
        self.report.main()
        self.assertEqual(self.reports()["rollback-2026.11.30-2.json"]["reason"], "failed units: patai-api.service")

    def test_nothing_queued_reports_nothing(self):
        self.report.main()
        self.assertEqual(self.reports(), {})


if __name__ == "__main__":
    unittest.main()
