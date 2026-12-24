"""Offline Gallery checks, including the published Surface Duo 2 camera records."""
import hashlib
import json
import math
from pathlib import Path
import struct
import tempfile
import unittest
import zipfile

import inputs


def digest(data):
    return hashlib.sha256(data).hexdigest()


class GalleryInputs(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        cls.out = Path(tmp.name)/"first"
        cls.manifest = inputs.export(cls.out)
        cls.scene = json.loads((cls.out/"Gallery.json").read_bytes())
        with zipfile.ZipFile(inputs.EVIDENCE) as archive:
            cls.ledger = json.loads(archive.read(inputs.LEDGER))

    def test_sources_and_repeat(self):
        self.assertEqual({f.name for f in self.out.iterdir()}, {"Stone.png", "Gallery.json", "manifest.json"})
        for name, expected in self.manifest["sources"].items():
            self.assertEqual(digest((inputs.ROOT/name).read_bytes()), expected)
        for name, expected in self.manifest["outputs"].items():
            self.assertEqual(digest((self.out/name).read_bytes()), expected)
        self.assertEqual(self.manifest["outputs"]["Stone.png"],
                         "78f5b61552c78ec8cbfa8d4135de26280e9ca816592e294168dade6fb9ff52d6")
        other = self.out.with_name("again")
        inputs.export(other)
        with self.assertRaises(FileExistsError):
            inputs.export(self.out)
        for path in other.iterdir():
            self.assertEqual(path.read_bytes(), (self.out/path.name).read_bytes())

    def test_imported_geometry(self):
        # Independent packed POSITION, NORMAL, TEXCOORD_0 and index accessors,
        # in mesh order from the saved R8 GLB d4540cfe5980...944ba0b.
        geometry = hashlib.sha256()
        objects = self.scene["objects"]
        self.assertEqual(len({p["name"] for p in objects}), 23)
        self.assertEqual(self.manifest["sections"]["objects"],
                         "7c693961a29a545da585fceded9daf553baf5b023f81c22ffc0547b3ae072463")
        for part in objects:
            verts, idx = part["vertices"], part["indices"]
            self.assertEqual((len(verts), len(idx)), (24, 36))
            for key, size in (("p", 3), ("n", 3), ("uv", 2)):
                for v in verts:
                    geometry.update(struct.pack(f"<{size}f", *v[key]))
            geometry.update(struct.pack("<36I", *idx))
            for i in range(0, 36, 3):
                a, b, c = [verts[k] for k in idx[i:i+3]]
                u, v = [[y-x for x, y in zip(a["p"], other["p"])] for other in (b, c)]
                cross = [u[j]*v[k]-u[k]*v[j] for j, k in ((1, 2), (2, 0), (0, 1))]
                self.assertGreater(sum(x*y for x, y in zip(a["n"], cross)), 0)
        self.assertEqual(geometry.hexdigest(), "bc217bac839c32c4f4b2508016d76aa998c4d97accb8e5ebddd06bd1aa4a981f")
        self.assertEqual(self.manifest["sections"]["finishes"],
                         "cc4e8a355708de6c96fcce51a7af99e14b3d5e9c6b47c119b584b3268c587747")

    def test_tour_against_every_record(self):
        frames = self.scene["frames"]
        self.assertEqual([p["tick"] for p in frames], list(range(360)))
        self.assertEqual([p["power"] for p in frames], [12]*324 + [0]*36)
        self.assertEqual(self.manifest["settings"]["projection"], dict(FOV=60, NearPlane=.05, FarPlane=40))
        for launch in self.ledger["launches"]:
            rows = [s.split() for s in launch if s.startswith("AFTERLIGHT_TOUR ")]
            self.assertEqual(len(rows), 363)
            for tick, row in enumerate(rows, 10):
                self.assertEqual(row[2], f"tick={tick}")
                sample = frames[(tick-1) % 360]
                self.assertEqual(sample["position"], list(map(float, row[7][4:].split(","))))
                self.assertEqual(sample["lamp"] + [sample["power"]], list(map(float, row[8][5:].split(","))))
                self.assertNotEqual(sample["position"], frames[tick % 360]["position"])
        for k, sample in enumerate(frames):
            u = k/360
            expected = 155*math.sin((u-.34)*2*math.pi)**2 if .34 < u < .84 else 0
            pitch, yaw, roll = sample["rotation"]
            self.assertEqual((pitch, roll), (-8, 0))
            self.assertAlmostEqual(yaw, expected, delta=.0001)

    def test_direction_against_recorded_views(self):
        # Kaiju hashes fmt.Sprint(matrix.Mat4), including signed zeros. These
        # float32 LookAt witnesses cover straight, entering and deep turns.
        # Kaiju looks along -column Z of qx*qy. Reflecting world Z into Unity
        # gives (-sin(yaw), sin(pitch)*cos(yaw), cos(pitch)*cos(yaw)), world up.
        views = {
            0: "[0.99999994 0 0 0 0 0.99026805 0.13917314 0 0 -0.13917312 0.9902681 0 -0 -1.0478095 -3.6816568 1]",
            132: "[0.9971153 -0.0105335945 0.07516724 0 0 0.99032336 0.1387794 0 -0.07590172 -0.13837907 0.9874666 0 -0.42849675 -1.2291902 -2.3973606 1]",
            176: "[-0.17911455 0.024757998 0.9835167 0 0 0.9996833 -0.025164962 0 -0.9838282 -0.004507411 -0.17905784 0 1.8811862 -1.5423179 0.3246792 1]",
            220: "[-0.88341784 0.057734627 0.4650157 0 0 0.9923806 -0.12321031 0 -0.468586 -0.10884619 -0.8766868 0 0.523736 -1.2813212 2.2598906 1]",
        }
        projection = b"[0.9742786 0 0 0 0 -1.7320509 0 0 0 0 -1.0025032 -1 0 0 -0.10012516 0]"
        records = {(int(row[2][5:])-1) % 360: row for row in map(str.split, self.ledger["launches"][0])
                   if row[0] == "AFTERLIGHT_TOUR"}
        for k, text in views.items():
            self.assertEqual(records[k][5], "view="+digest(text.encode()))
            self.assertEqual(records[k][6], "projection="+digest(projection))
            mat = list(map(float, text[1:-1].split()))
            pitch, yaw, _ = map(math.radians, self.scene["frames"][k]["rotation"])
            unity = [-math.sin(yaw), math.sin(pitch)*math.cos(yaw), math.cos(pitch)*math.cos(yaw)]
            self.assertLess(math.dist(unity, [-mat[2], -mat[6], mat[10]]), 1e-6)

    def test_invalid_evidence(self):
        settings = self.manifest["settings"]
        with self.assertRaisesRegex(ValueError, "Recorded pose"):
            inputs.frames(dict(settings, travel=.81), self.ledger)
        damaged = json.loads(json.dumps(self.ledger))
        damaged["launches"][1].pop(12)
        with self.assertRaisesRegex(ValueError, "Incomplete"):
            inputs.frames(settings, damaged)


if __name__ == "__main__":
    unittest.main()
