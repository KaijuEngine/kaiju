"""Saved controls and negative tests for the desktop evidence reader."""
import hashlib
import json
import unittest
import zipfile
from unittest.mock import MagicMock

import gallery_replay as replay


class GalleryReplay(unittest.TestCase):
    def test_control_archives(self):
        ledger = (replay.P1 / "door-final-digests.txt").read_text()
        for name in ("door-final.zip", "final-desktop.zip"):
            digest = hashlib.sha256((replay.P1 / name).read_bytes()).hexdigest()
            self.assertIn(f"{name} {digest}", ledger)
        with zipfile.ZipFile(replay.P1 / "door-final.zip") as archive:
            result = replay.timings(zipfile.Path(archive), "door")
            self.assertEqual(result["door_event_ms"]["43"]["mean"], 203.425533)
            self.assertEqual(result["shared-adaptive"]["increment_ms"]["ns"]["p95"], .802)
        expected = json.loads((replay.P1 / "final-desktop.json").read_text())
        with zipfile.ZipFile(replay.P1 / "final-desktop.zip") as archive:
            for route in ("idle", "tour"):
                result = replay.timings(zipfile.Path(archive), route)
                for key, values in expected[route].items():
                    self.assertEqual(result[key], values)

    def test_corrupt_timing(self):
        stem = "tour-0-2-shared-adaptive"
        with zipfile.ZipFile(replay.P1 / "final-desktop.zip") as archive:
            csv = archive.read(stem + ".csv")
            log = archive.read(stem + ".log")
        root = MagicMock()
        root.__truediv__.return_value.read_bytes.side_effect = [
            log, csv.replace(b"route=tour", b"route=idle"),
            log, csv.replace(b"elapsed_ns=", b"elapsed_ns=99"),
            log, csv.replace(b"\n34,", b"\n35,", 1),
            log, csv.replace(b",33,", b",31,", 1),
            log, csv.replace(b",0,", b",1,", 1),
        ]
        for _ in range(5):
            with self.assertRaises(ValueError):
                replay.block(root, stem, "tour", "shared")

    def test_diagnostic_preserves_composites_and_clears_blackout(self):
        with zipfile.ZipFile(replay.P1 / "resume-desktop.zip") as r1, \
                zipfile.ZipFile(replay.P1 / "resume-diagnostics.zip") as r2:
            for archive in (r1, r2):
                expected = json.loads(archive.read("verified.json"))
                actual = {route + "_timing": replay.timings(zipfile.Path(archive), route)
                          for route in ("door", "idle", "tour")}
                self.assertEqual(json.loads(json.dumps(actual)), expected)
            for route in ("door", "tour"):
                counts = f"images/{route}/counts.json"
                before, after = (json.loads(z.read(counts))[route] for z in (r1, r2))
                for mode in ("off", "shared"):
                    self.assertEqual(before["rgba_sha256"][mode], after["rgba_sha256"][mode])
                self.assertEqual(after["issues"], {})
                if route == "tour":
                    self.assertEqual(before["blackout"]["indirect_nonzero"]["total"], 8_367_935)
                    self.assertEqual(after["blackout"]["indirect_nonzero"]["total"], 0)

    def test_reject_fallback_or_frozen_motion(self):
        with zipfile.ZipFile(replay.P1 / "final-desktop.zip") as archive:
            log = archive.read("tour-0-2-shared-adaptive.log")
        for original, changed in [(b"Fallback:", b"Fallback:unknown"),
                                  (b"Updates:59", b"Updates:1"),
                                  (b"Skipped:0", b"Skipped:1"), (b"tick=60", b"tick=10")]:
            with self.assertRaises(ValueError):
                replay.check_log(log.replace(original, changed), "bad", "tour", "shared")

    def test_pose_and_mode_specific_digests(self):
        known = replay.door_hashes()
        self.assertEqual(known["off", "sealed"], known["shared", "sealed"])
        self.assertTrue(known["off", "open"].isdisjoint(known["shared", "open"]))
        self.assertEqual([len(known[m, "open"]) for m in replay.MODES], [3, 2, 1])
        self.assertEqual(sum(replay.door_pose(t) == "sealed" for t in range(10, 161)), 71)


if __name__ == "__main__":
    unittest.main()
