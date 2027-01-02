#!/usr/bin/env python3
"""Tests for the install stick's installer (targets/x86/overlay/usr/local/sbin/patai-install), without a disk.

  tests/patai-install.py
"""
import hashlib
import importlib.machinery
import importlib.util
import io
import json
import os
import pathlib
import re
import tempfile
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
loader = importlib.machinery.SourceFileLoader("patai_install", f"{HERE}/../targets/x86/overlay/usr/local/sbin/patai-install")
spec = importlib.util.spec_from_loader("patai_install", loader)
install = importlib.util.module_from_spec(spec)
loader.exec_module(install)

GB = 10**9


def disk(name, size=500 * GB, **more):
    return {"name": name, "type": "disk", "size": size, "ro": False, "model": None, "fstype": None, "pttype": None,
            "partlabel": None, **more}


def part(name, label):
    return {"name": name, "type": "part", "size": GB, "ro": False, "partlabel": label}


NODE = disk("nvme0n1", model="Samsung  SSD 990 ", pttype="gpt", children=[
    part(f"nvme0n1p{n}", label) for n, label in enumerate(["patai-bios", "patai-esp", "APP", "APP_b", "UDA", "data"], 1)])


def found(*disks, stick="sdb"):
    return install.disks(json.dumps({"blockdevices": list(disks)}), stick)


class Disks(unittest.TestCase):
    def test_what_it_offers(self):
        names = [d["name"] for d in found(disk("sda"), disk("sdb", 16 * GB), disk("sr0", type="rom"), disk("zram0"),
                                          disk("nbd0"), disk("sdc", 8 * GB), disk("sdd", ro=True))]
        self.assertEqual(names, ["sda"])

    def test_what_it_says_of_them(self):
        blank, node, windows = found(disk("sda"), NODE, disk("sdc", pttype="gpt", children=[part("sdc1", "Basic data partition")]))
        self.assertTrue(blank["blank"])
        self.assertTrue(node["patai"])
        self.assertEqual(node["data"], ["nvme0n1p6"])
        self.assertFalse(windows["blank"] or windows["patai"])
        self.assertIn("500 GB  Samsung SSD 990  (nvme0n1, has a patai node on it)", install.describe(node))

    def test_a_filesystem_with_no_partitions_isnt_blank(self):
        self.assertFalse(found(disk("sda", fstype="ext4"))[0]["blank"])

    def test_partition_names(self):
        self.assertEqual(install.path("sda", 3), "/dev/sda3")
        self.assertEqual(install.path("nvme0n1", 3), "/dev/nvme0n1p3")


class Alone(unittest.TestCase):
    def test_only_on_the_one_empty_disk(self):
        blank, node, windows = found(disk("sda"), NODE, disk("sdc", pttype="gpt"))
        self.assertEqual(install.unattended([blank, windows]), (blank, None, False))
        for disks in ([node], [blank, dict(blank, name="sdz")], [blank, node]):
            with self.assertRaises(install.Stop):
                install.unattended(disks)


class Layout(unittest.TestCase):
    def table(self, **change):
        start, parts = 2048, []
        for name, size, _ in install.SYSTEM:
            parts.append({"name": name, "start": start, "size": size // 512})
            start += size // 512
        parts.append({"name": "data", "start": start, "size": 10**9})
        parts[2].update(change)
        return {"partitiontable": {"sectorsize": 512, "partitions": parts}}

    def test_keeps_data_only_where_the_layout_is_its_own(self):
        self.assertTrue(install.same_start(self.table()))
        self.assertFalse(install.same_start(self.table(size=1)))
        self.assertFalse(install.same_start(self.table(name="root")))
        self.assertFalse(install.same_start({"partitiontable": {"partitions": []}}))

    def test_the_numbers_grub_goes_by(self):
        lines = install.layout(True).splitlines()[1:]
        self.assertIn("name=APP", lines[2])   # gpt3, in targets/x86/boot/grub.cfg
        self.assertIn("name=APP_b", lines[3])  # gpt4
        self.assertIn("name=patai-esp", lines[1])
        self.assertIn("name=data", lines[5])
        self.assertEqual(len(install.layout(False).splitlines()), 6)
        with open(f"{HERE}/../targets/x86/boot/grub.cfg") as f:
            grub = f.read()
        self.assertIn("set part=gpt3", grub)
        self.assertIn("set part=gpt4", grub)


class Asking(unittest.TestCase):
    def choose(self, disks, *typed, table=None):
        with mock.patch("sys.stdin", io.StringIO("".join(f"{line}\n" for line in typed))), \
                mock.patch.object(install, "say"), mock.patch("builtins.print"), \
                mock.patch.object(install, "table", return_value=table or {"partitiontable": {"partitions": []}}):
            return install.choose(disks)

    def test_it_takes_the_word_erase(self):
        sda, = found(disk("sda"))
        self.assertEqual(self.choose([sda], "1", "yes", "", "erase"), (sda, None, False))
        # A port with nothing on it reads as closed, and never as yes.
        with self.assertRaises(SystemExit):
            self.choose([sda], "1", "yes")

    def test_a_second_disk_for_data(self):
        sda, sdc = found(disk("sda"), disk("sdc"))
        self.assertEqual(self.choose([sda, sdc], "1", "1", "erase"), (sda, sdc, False))
        self.assertEqual(self.choose([sda, sdc], "2", "0", "erase"), (sdc, None, False))

    def test_no_other_disk_it_could_take_for_its_own(self):
        sda, sdc, node, other = found(disk("sda"), disk("sdc"), NODE, disk("sdd", pttype="gpt", children=[part("sdd1", "data")]))
        with self.assertRaisesRegex(install.Stop, "nvme0n1 has another node on it"):
            self.choose([sda, node], "1", "0", "erase")
        # As the data's disk it's named and erased, so it's no longer another's.
        self.assertEqual(self.choose([sda, node], "1", "1", "erase", "erase"), (sda, node, False))
        # Its name matters only when this node's data is on a second disk too: its own disk's names go first.
        self.assertEqual(self.choose([sda, other], "1", "0", "erase"), (sda, None, False))
        with self.assertRaisesRegex(install.Stop, "sdd has a partition called data"):
            self.choose([sda, sdc, other], "1", "1", "erase")

    def test_a_node_may_keep_its_data(self):
        node, = found(NODE)
        table = Layout().table()
        self.assertEqual(self.choose([node], "1", "keep", "erase", table=table), (node, None, True))
        self.assertEqual(self.choose([node], "1", "erase", "erase", table=table), (node, None, False))
        # Another layout has nowhere to keep it.
        self.assertEqual(self.choose([node], "1", "erase"), (node, None, False))


class Copying(unittest.TestCase):
    def copy(self, built, stick):
        """What both slots hold after, from a stick holding those bytes."""
        # In the repo, since a tmpfs may not do O_DIRECT.
        with tempfile.TemporaryDirectory(dir=HERE) as folder, mock.patch.object(install, "say"), \
                mock.patch.object(install, "run"), mock.patch("subprocess.run", return_value=mock.Mock(returncode=0)):
            with open(f"{folder}/stick", "wb") as f:
                f.write(stick)
            slots = [f"{folder}/a", f"{folder}/b"]
            for slot in slots:
                pathlib.Path(slot).touch()
            install.copy_system(f"{folder}/stick", slots, {"bytes": len(built), "sha256": hashlib.sha256(built).hexdigest()})
            return [pathlib.Path(slot).read_bytes() for slot in slots]

    def test_both_slots_get_what_was_built(self):
        built = os.urandom(5 * 1024 * 1024)
        # A partition may be bigger than what's in it.
        self.assertEqual(self.copy(built, built + b"x" * 1024 * 1024), [built, built])

    def test_a_damaged_or_short_stick_is_refused(self):
        built = os.urandom(1024 * 1024)
        for stick in (b"\0" * 4096 + built[4096:], built[:-4096]):
            with self.assertRaises(install.Stop):
                self.copy(built, stick)


class Claim(unittest.TestCase):
    def test_code_and_name(self):
        self.assertRegex(install.claim_code(), r"^([A-Z2-7]{5}-){3}[A-Z2-7]{5}$")
        self.assertRegex(install.new_name(), r"^patai-[b-df-hj-np-tv-z]{4}$")
        with open(f"{HERE}/../overlay/usr/local/sbin/patai-identity") as f:
            letters = re.search(r"tr -dc '([a-z]+)'", f.read()).group(1)
        self.assertEqual(letters, "bcdfghjkmnpqrstvwxz")


class Image(unittest.TestCase):
    def test_it_holds_nothing_of_one_nodes_own(self):
        with tempfile.TemporaryDirectory() as folder, mock.patch.object(install, "STICK", folder), \
                mock.patch.object(install, "STAGE", f"{folder}/persist"), mock.patch.object(install, "run") as run, \
                mock.patch.object(install, "copy_system") as copied, mock.patch.object(install, "start_files") as start, \
                mock.patch.object(install, "path", lambda disk, number: f"{folder}/{disk}p{number}"):
            pathlib.Path(f"{folder}/loop2p6").touch()
            os.mkdir(f"{folder}/patai")
            pathlib.Path(f"{folder}/patai/system.json").write_text("{}")
            install.make_image("loop1", "loop2")
            held = sorted(str(path.relative_to(install.STAGE)) for path in pathlib.Path(install.STAGE).rglob("*"))
        self.assertEqual(held, ["provision", "provision/first-start", "provision/format-nvme"])
        self.assertEqual(copied.call_args.args[:2], (f"{folder}/loop1p3", [f"{folder}/loop2p3", f"{folder}/loop2p4"]))
        start.assert_called_once_with("loop1", "loop2", listed=False)
        self.assertEqual(run.call_args.args[-1], f"{folder}/loop2p5")


if __name__ == "__main__":
    unittest.main()
