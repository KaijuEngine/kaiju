"""Cross-build comparisons must hold the simulation and device fixed."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

import direct_cost
import test_desktop_visible_cost as fixture


class DirectCostTests(unittest.TestCase):
    def setUp(self):
        root = TemporaryDirectory()
        self.addCleanup(root.cleanup)
        self.folder = Path(root.name)
        a = fixture.manifest()
        self.builds = [a, dict(a, exe_sha256="b"*64, archive="d"*64)]
        self.config = self.folder/"builds.json"
        self.config.write_text(json.dumps(self.builds))
        for i, mode in enumerate(a["modes"]):
            for slot, arm in enumerate((0, 1, 1, 0)):
                path = self.folder/f"tour-{mode}-{slot}-{arm}.csv"
                fixture.block(path, a, mode, i=i*4+slot)
                if arm:
                    log = path.with_suffix(".log")
                    log.write_text(log.read_text().replace(a["exe_sha256"], "b"*64).replace(a["archive"], "d"*64))

    def test_mirrored(self):
        result = direct_cost.compare(self.folder)
        self.assertEqual(set(result), {"off", "live"})
        for mode in result:
            self.assertEqual(result[mode]["opaque_ns"]["mean"], 0)

    def test_duplicate(self):
        source = self.folder/"tour-live-1-1.log"
        (self.folder/"tour-live-2-1.log").write_bytes(source.read_bytes())
        with self.assertRaisesRegex(ValueError, "Token"):
            direct_cost.compare(self.folder)

    def test_mismatched_project(self):
        self.builds[1]["scene"] = "textured"
        self.config.write_text(json.dumps(self.builds))
        with self.assertRaisesRegex(ValueError, "identical"):
            direct_cost.compare(self.folder)
