"""Replay actual retired-slot evidence without a player or GPU."""
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
import zipfile

import desktop_door_cost as door


class DoorReplay(unittest.TestCase):
    def setUp(self):
        temp = TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        archive = Path(__file__).resolve().parents[2]/"docs/research/gi/p1/transfer.zip"
        with zipfile.ZipFile(archive) as z:
            for item in z.namelist():
                if item.startswith("gi-transfer-pool-gallery-edit/"):
                    (self.root/Path(item).name).write_bytes(z.read(item))

    def test_paired_windows(self):
        results = door.run(self.root)
        self.assertEqual([(x["change"], x["live"]) for x in results],
                         [(t, i) for t in (41, 81, 121) for i in (1, 2)])
        self.assertAlmostEqual(results[0]["ns"]["total_delta_ms"], 116.065801)
        self.assertEqual(results[0]["ns"]["sequence"], 42)
        self.assertEqual(results[0]["gpu_ns"]["sequence"], 41)

    def test_reject_changed_boundary_and_timing(self):
        log = self.root/"1-live.log"
        original = log.read_text()
        for old, new in (("selection_free=1", "selection_free=0"),
                         ("32 opaque=0,0,0", "32 opaque=0,1,0"),
                         ("tick=160", "tick=159"), ("texels=0", "texels=1"),
                         ("Donors:6144", "Donors:6143"), (" 33 rays=", " 34 rays="),
                         ('"Duration":', '"Duration":-'), ('"point_shadow"', '"blit"')):
            with self.subTest(old=old):
                self.assertIn(old, original)
                log.write_text(original.replace(old, new, 1))
                with self.assertRaises(ValueError):
                    door.run(self.root)
        log.write_text(original)
        manifest = self.root/"manifest.json"
        manifest.write_text(manifest.read_text().replace("fea85c1e", "........"))
        with self.assertRaises(ValueError):
            door.run(self.root)
