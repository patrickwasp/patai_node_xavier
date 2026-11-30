#!/usr/bin/env python3
"""Tests for overlay/usr/local/sbin/patai-uefi-vars, on stores built here in UEFI's format. It has to pass on a
unit's Python 3.8:

    python3 tests/patai-uefi-vars.py
    scripts/ssh python3 - < tests/patai-uefi-vars.py    (with the script in /usr/local/sbin)
"""
import importlib.machinery
import importlib.util
import os
import struct
import tempfile
import unittest
import uuid

HERE = os.path.dirname(os.path.abspath(__file__)) if "__file__" in globals() else "/nonexistent"
SCRIPT = os.path.join(HERE, "..", "overlay/usr/local/sbin/patai-uefi-vars")
if not os.path.exists(SCRIPT):
    SCRIPT = "/usr/local/sbin/patai-uefi-vars"

loader = importlib.machinery.SourceFileLoader("patai_uefi_vars", SCRIPT)
spec = importlib.util.spec_from_loader(loader.name, loader)
uv = importlib.util.module_from_spec(spec)
loader.exec_module(uv)

SIZE = 0x20000
NVIDIA = uuid.UUID("781e084c-a330-417c-b678-38e696380cb9")
MTC = uuid.UUID("eb704011-1402-11d3-8e77-00a0c969723b")


def store():
    """An empty store as the eMMC FvbDxe makes one: a 0x48-byte firmware volume header, then the store's."""
    image = bytearray(b"\xff" * SIZE)
    header = bytearray(0x48)
    header[0x10:0x20] = uv.SYSTEM_NV_DATA_FV.bytes_le
    struct.pack_into("<Q", header, 0x20, SIZE)
    header[0x28:0x2C] = uv.FV_SIGNATURE
    struct.pack_into("<IHHHBB", header, 0x2C, 0x4FEFF, 0x48, 0, 0, 0, 2)
    struct.pack_into("<IIII", header, 0x38, SIZE // 512, 512, 0, 0)
    struct.pack_into("<H", header, 0x32, (-sum(struct.unpack("<36H", header))) & 0xFFFF)
    image[:0x48] = header
    image[0x48:0x64] = uv.AUTHENTICATED_VARIABLE.bytes_le + struct.pack("<IBBHI", SIZE - 0x48, 0x5A, 0xFE, 0, 0)
    return image


def record(name, data, state=uv.ADDED, guid=NVIDIA, attributes=7):
    encoded = (name + "\0").encode("utf-16-le")
    body = uv.HEADER.pack(uv.START_ID, state, 0, attributes, 0, b"\0" * 16, 0, len(encoded), len(data),
                          guid.bytes_le) + encoded + data
    return body + b"\xff" * (uv.align(len(body)) - len(body))


def fill(image, records):
    at = 0x64
    for r in records:
        image[at:at + len(r)] = r
        at += len(r)
    return at


def names(image):
    layout = uv.parse(image)
    out = []
    for offset, _, state, (_, name) in layout["records"]:
        out.append((name.decode("utf-16-le").rstrip("\0"), state))
    return out


class Compact(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.device = os.path.join(self.dir.name, "uefi_variables")
        self.backups = os.path.join(self.dir.name, "backups")

    def tearDown(self):
        self.dir.cleanup()

    def put(self, image):
        with open(self.device, "wb") as f:
            f.write(image)

    def get(self):
        with open(self.device, "rb") as f:
            return bytearray(f.read())

    def full(self):
        """Live variables among deleted ones, as a unit's store looks after many boots and switches, ending with
        MTC caught mid-update: its new copy didn't fit."""
        image = store()
        records = [record("RootfsStatusSlotA", b"\0\0\0\0"), record("BootOrder", b"\1\0", uv.IN_DELETED_TRANSITION)]
        records.append(record("BootOrder", b"\1\0\2\0"))
        for count in range(700):
            records.append(record("MTC", struct.pack("<I", count), 0x3C, MTC))
            records.append(record("BootChainFwStatus", b"\0\0\0\0", 0x3D))
        records.append(record("BootChainFwNext", b"\1\0\0\0", 0x3D))
        records.append(record("MTC", struct.pack("<I", 700), uv.IN_DELETED_TRANSITION, MTC))
        fill(image, records)
        return image

    def test_compacts_as_reclaim_would(self):
        image = self.full()
        self.put(image)
        before = uv.summary(image)
        self.assertEqual(uv.compact(self.device, self.backups, uv.BELOW), 0)
        after = self.get()
        # The added records in order, then MTC promoted; BootOrder's old copy goes, as its new one is there.
        self.assertEqual(names(after), [("RootfsStatusSlotA", 0x3F), ("BootOrder", 0x3F), ("MTC", 0x3F)])
        self.assertEqual(uv.live(after, uv.parse(after)), uv.live(image, uv.parse(image)))
        state = uv.summary(after)
        self.assertTrue(state["clean"])
        self.assertEqual(state["variables"], before["variables"])
        self.assertEqual(state["free"], state["size"] - state["live"])
        self.assertEqual(after[:0x64], image[:0x64])
        saved = os.listdir(self.backups)
        self.assertEqual(len(saved), 1)
        with open(os.path.join(self.backups, saved[0]), "rb") as f:
            self.assertEqual(f.read(), image)

    def test_leaves_a_store_with_room_alone(self):
        image = store()
        fill(image, [record("RootfsStatusSlotA", b"\0\0\0\0"), record("MTC", b"\1\0\0\0", 0x3C, MTC)])
        self.put(image)
        self.assertEqual(uv.compact(self.device, self.backups, uv.BELOW), 0)
        self.assertEqual(self.get(), image)
        self.assertFalse(os.path.exists(self.backups))

    def test_force_compacts_a_store_with_room(self):
        image = store()
        fill(image, [record("MTC", b"\1\0\0\0", 0x3C, MTC), record("RootfsStatusSlotA", b"\0\0\0\0")])
        self.put(image)
        self.assertEqual(uv.compact(self.device, self.backups, uv.BELOW, force=True), 0)
        self.assertEqual(names(self.get()), [("RootfsStatusSlotA", 0x3F)])

    def test_drops_what_follows_the_last_record(self):
        image = store()
        end = fill(image, [record("RootfsStatusSlotA", b"\0\0\0\0")])
        image[end + 100:end + 200] = b"\0" * 100
        self.put(image)
        self.assertFalse(uv.summary(image)["clean"])
        self.assertEqual(uv.compact(self.device, self.backups, 0), 0)
        after = self.get()
        self.assertTrue(uv.summary(after)["clean"])
        self.assertEqual(names(after), [("RootfsStatusSlotA", 0x3F)])

    def test_a_power_cut_after_the_records_loses_nothing(self):
        """The first write holds every record and erases the sector after them, so a store cut off before the rest
        is erased still has every variable, and the next compaction finishes the job."""
        image = self.full()
        layout = uv.parse(image)
        new = uv.compacted(image, layout)
        end = uv.parse(new)["last"]
        first = next(i for i in range(SIZE) if image[i] != new[i]) // 512 * 512
        middle = (end + 511) // 512 * 512 + 512
        torn = bytearray(image)
        torn[first:middle] = new[first:middle]
        torn_layout = uv.parse(torn)
        self.assertEqual(torn_layout["last"], end)
        self.assertEqual(uv.live(torn, torn_layout), uv.live(image, layout))
        self.put(torn)
        self.assertEqual(uv.compact(self.device, self.backups, 0), 0)
        self.assertEqual(self.get(), new)

    def test_refuses_a_store_it_doesnt_know(self):
        image = self.full()
        image[0x40] ^= 1
        self.put(image)
        self.assertEqual(uv.compact(self.device, self.backups, uv.BELOW), 1)
        self.assertEqual(self.get(), image)
        self.assertFalse(uv.summary(image)["readable"])

    def test_refuses_a_record_that_runs_past_the_store(self):
        image = store()
        end = fill(image, [record("RootfsStatusSlotA", b"\0\0\0\0")])
        image[end:end + 60] = uv.HEADER.pack(uv.START_ID, 0x3F, 0, 7, 0, b"\0" * 16, 0, 8, SIZE, NVIDIA.bytes_le)
        self.put(image)
        self.assertEqual(uv.compact(self.device, self.backups, uv.BELOW, force=True), 1)
        self.assertEqual(self.get(), image)

    def test_room(self):
        image = self.full()
        self.put(image)
        os.environ["PATAI_UEFI_VARS_DEVICE"] = self.device
        try:
            self.assertEqual(uv.main(["patai-uefi-vars", "room"]), 0)
            self.assertEqual(uv.main(["patai-uefi-vars", "room", str(SIZE)]), 1)
            image[0x40] ^= 1
            self.put(image)
            self.assertEqual(uv.main(["patai-uefi-vars", "room", str(SIZE)]), 0)
        finally:
            del os.environ["PATAI_UEFI_VARS_DEVICE"]


if __name__ == "__main__":
    unittest.main()
