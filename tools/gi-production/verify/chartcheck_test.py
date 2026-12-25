"""Run directly with python -B. No editor, generated project or device needed."""
import json
from pathlib import Path
import tempfile
import unittest

import chartcheck as check


class ChartInputs(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.meshes = check.load_glb(check.KIT.read_bytes())

    def test_painted_kit(self):
        total = 0
        for key, placements in check.NOCTURNE.items():
            mesh = self.meshes[key]
            check.validate_mesh(key, mesh)
            total += len(placements) * len(mesh["indices"]) // 3
            self.assertGreater(len(set(mesh["colors"])), 1)
        self.assertEqual(total, 36308)
        self.assertEqual(len(self.meshes["gallery"]["indices"]), 10496*3)
        self.assertNotIn("uv", self.meshes["gallery"])
        self.assertEqual(max(c[3] for c in self.meshes["plinth"]["colors"]), 1)

    def test_bad_faces_and_attributes(self):
        mesh = self.meshes["opal"]
        indices = mesh["indices"]
        for message, change in (
            ("indices", dict(indices=indices[:-1])),
            ("indices", dict(indices=[-1]+indices[1:])),
            ("duplicate face", dict(indices=indices+indices[:3])),
            ("reversed normals", dict(indices=indices[2::-1]+indices[3:])),
            ("normal length", dict(normals=[(0, 0, 0)]+mesh["normals"][1:])),
            ("color range", dict(colors=[(2, 1, 1, 1)]+mesh["colors"][1:])),
            ("positions", dict(positions=[(float("nan"), 0, 0)]+mesh["positions"][1:])),
        ):
            with self.subTest(message=message), self.assertRaisesRegex(ValueError, message):
                check.validate_mesh("opal", mesh | change)

    def test_placement_and_export_checks(self):
        with tempfile.TemporaryDirectory() as folder:
            out = Path(folder)
            pair = [dict(name=str(x), translation=[x, 0, 0], **self.meshes["plinth"])
                    for x in (-2.5, 2.5)]
            low, high = (-3.191, .03, -.691), (3.191, .58, .691)
            check.export(out, "pair", pair, 2, 360, low, high)
            left, right = json.loads((out / "pair.json").read_bytes())["objects"]
            self.assertEqual(left["indices"], right["indices"])
            self.assertEqual(left["positions"], right["positions"])
            self.assertNotEqual(left["translation"], right["translation"])
            with self.assertRaisesRegex(ValueError, "count"):
                check.export(out, "bad", pair[:1], 2, 360, low, high)
            with self.assertRaisesRegex(ValueError, "count"):
                check.export(out, "bad", pair, 2, 359, low, high)
            with self.assertRaisesRegex(ValueError, "bounds"):
                check.export(out, "bad", pair, 2, 360, low, (5, 1, 1))

    def test_duplicate_placement(self):
        with tempfile.TemporaryDirectory() as folder:
            content = Path(folder) / "Content"
            content.mkdir()
            (content / "Nocturne.glb").write_bytes(check.KIT.read_bytes())
            (content / ".kaiju.json").write_text(json.dumps({"files": {"Nocturne.glb": {"id": "a"}}}))
            entity = dict(Id="same", Name="01 Gallery", Mesh=0, P=[0]*3, R=[0]*3, S=[1]*3)
            stage = dict(Entities=[entity, entity], Meshes=["a#mesh=gallery"])
            (content / "Nocturne.stage").write_text(json.dumps(stage))
            with self.assertRaisesRegex(ValueError, "duplicate identity"):
                check.objects(Path(folder), "Nocturne")


if __name__ == "__main__":
    unittest.main()
