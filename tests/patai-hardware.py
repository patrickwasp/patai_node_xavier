#!/usr/bin/env python3
"""Tests for the x86 node's graphics card finder (targets/x86/overlay/usr/local/sbin/patai-hardware), with its tools faked.

  tests/patai-hardware.py
"""
import importlib.machinery
import importlib.util
import json
import os
import subprocess
import tempfile
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
loader = importlib.machinery.SourceFileLoader("patai_hardware", f"{HERE}/../targets/x86/overlay/usr/local/sbin/patai-hardware")
spec = importlib.util.spec_from_loader("patai_hardware", loader)
hardware = importlib.util.module_from_spec(spec)
loader.exec_module(hardware)


class Found(unittest.TestCase):
    def found(self, out="", code=0):
        """What's written when nvidia-smi answers so."""
        def run(*cmd):
            return subprocess.CompletedProcess(cmd, code if cmd[0] == "nvidia-smi" else 0, out, "" if out else "No devices")
        with tempfile.TemporaryDirectory() as folder, mock.patch.object(hardware, "OUT", f"{folder}/patai/hardware.json"), \
                mock.patch.object(hardware, "run", run), mock.patch("sys.stderr"):
            hardware.main()
            with open(hardware.OUT) as f:
                return json.load(f)["gpu"]

    def test_a_card(self):
        self.assertEqual(self.found("NVIDIA GeForce RTX 3090, 24576, 620.70.10\n"),
                         {"name": "NVIDIA GeForce RTX 3090", "memory_mib": 24576, "driver": "620.70.10"})

    def test_the_first_of_two(self):
        self.assertEqual(self.found("A, 8192, 1\nB, 24576, 1\n")["name"], "A")

    def test_none_is_an_answer_too(self):
        self.assertIsNone(self.found(code=9))
        self.assertIsNone(self.found("No devices were found\n"))
        # A card whose memory can't be read, as one that fell off the bus gives.
        self.assertIsNone(self.found("NVIDIA GeForce RTX 3090, [GPU is lost], 620.70.10\n"))

    def test_no_driver_at_all(self):
        with mock.patch("subprocess.run", side_effect=FileNotFoundError("nvidia-smi")):
            self.assertEqual(hardware.run("nvidia-smi").returncode, 1)


if __name__ == "__main__":
    unittest.main()
