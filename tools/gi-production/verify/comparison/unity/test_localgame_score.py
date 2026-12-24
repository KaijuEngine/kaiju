"""CPU-only negative controls for the committed U5 diagnostic archives."""
import json
import unittest
import zipfile

import localgame_score as score


def read(name):
    with zipfile.ZipFile(score.w.P1 / name) as z:
        return {entry: z.read(entry) for entry in z.namelist()}


class LocalGameReplay(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.source = zipfile.ZipFile(score.w.INPUT)
        cls.addClassCleanup(cls.source.close)
        cls.original = read("local-flip-linear.zip")

    def setUp(self):
        self.files = dict(self.original)
        self.manifest = json.loads(self.files["manifest.json"])
        self.frames = self.manifest["frames"]

    def verify(self):
        self.files["manifest.json"] = json.dumps(self.manifest).encode()
        score.verify(self.files, self.source, score.FLIP)

    def test_control(self):
        self.verify()

    def test_missing_plane(self):
        del self.files["tour/off/010.rgba16"]
        with self.assertRaisesRegex(ValueError, "Wrong file set"):
            self.verify()

    def test_changed_direct_digest(self):
        self.frames["tour/off/010.rgba16"]["full"] = "0" * 64
        with self.assertRaisesRegex(ValueError, "Direct control changed"):
            self.verify()

    def test_substituted_direct_grid_with_updated_digest(self):
        name = "tour/off/010.rgba16"
        self.files[name] = self.files["tour/off/040.rgba16"]
        self.frames[name].update(grid=score.w.digest(self.files[name]), peak=65504)
        with self.assertRaisesRegex(ValueError, "Direct control changed"):
            self.verify()

    def test_dark_leak(self):
        for route, tick in (("tour", 325), ("door", 81)):
            with self.subTest(route=route):
                a, b = (f"{route}/shared/{i:03}.rgba16" for i in (tick, 44))
                self.files[a] = self.files[b]
                self.frames[a] = self.frames[b]
                with self.assertRaisesRegex(ValueError, "Dark response"):
                    self.verify()
                self.files[a] = self.original[a]
                self.frames[a] = json.loads(self.original["manifest.json"])["frames"][a]

    def test_lit_frame_substitution(self):
        a, b = "tour/shared/010.rgba16", "tour/shared/040.rgba16"
        self.files[a] = self.files[b]
        self.frames[a] = self.frames[b]
        self.verify()
        with self.assertRaisesRegex(ValueError, "Prediction mismatch tour/010"):
            score.score(self.files, score.FLIP)

    def test_timing_exclusion(self):
        self.manifest["timing"] = True
        with self.assertRaisesRegex(ValueError, "Wrong readback"):
            self.verify()
        self.manifest["timing"] = False
        self.files["tour/shared.log"] += b"AFTERLIGHT_PASSES {}\n"
        with self.assertRaisesRegex(ValueError, "timed readback"):
            self.verify()

    def test_launch_controls(self):
        name = "tour/shared.log"
        for before, after, message in ((b"tick=60 ", b"tick=61 ", "Missing GI state"),
                                       (b"shared 60 ", b"shared 61 ", "Invalid display proof"),
                                       (b"temporal16", b"orders16", "Wrong capture sampler"),
                                       (b"Skipped:0", b"Skipped:1", "Invalid state")):
            with self.subTest(before=before):
                self.files[name] = self.original[name].replace(before, after)
                with self.assertRaisesRegex(ValueError, message):
                    self.verify()

    def test_previous_mesh_and_relabeling(self):
        files = read("local-snap-linear.zip")
        with self.assertRaisesRegex(ValueError, "Wrong readback"):
            score.verify(files, self.source, score.FLIP)
        meta = json.loads(files["manifest.json"])
        meta["format"] = score.FORMATS[score.FLIP]
        files["manifest.json"] = json.dumps(meta).encode()
        with self.assertRaisesRegex(ValueError, "Prediction mismatch tour/010"):
            score.score(files, score.FLIP)

    def test_same_geometry_wrong_origin_rule(self):
        self.assertEqual(score.CHARTS[score.FLIP], score.CHARTS[score.FINITE])
        self.manifest["format"] = score.FORMATS[score.FINITE]
        self.files["manifest.json"] = json.dumps(self.manifest).encode()
        with self.assertRaisesRegex(ValueError, "Unexpected Gallery field"):
            score.verify(self.files, self.source, score.FINITE)

    def test_finite_seam_substitution(self):
        files = read("local-finite-linear.zip")
        manifest = json.loads(files["manifest.json"])
        # Both extra samples are outside the walk grid. A successful grid
        # comparison cannot detect an exchanged Lintel and EastPier.
        manifest["frames"]["tour/shared/010.rgba16"]["details"].reverse()
        files["manifest.json"] = json.dumps(manifest).encode()
        with self.assertRaisesRegex(ValueError, "Seam prediction mismatch"):
            score.score(files, score.FINITE)

    def test_display_joint_does_not_accept_mutated_transport(self):
        import localfield
        fields = score.inputs(score.DISPLAY)
        scene = json.loads(self.source.read("Gallery.json"))
        charts = [score.geometry(scene, fields, opened, score.DISPLAY)[3] for opened in (False, True)]
        localfield.check_display(charts, fields, report=False)
        dst, src, *_ = charts[0].rows[0]
        for slot in (src, dst):
            with self.subTest(slot=slot):
                sample = fields[10]["Light"][slot]
                old = sample[0]
                sample[0] += .05
                with self.assertRaisesRegex(ValueError, "unexpected display changes"):
                    localfield.check_display(charts, fields, report=False)
                sample[0] = old

    def test_rewritten_donor_counts_do_not_replace_the_field(self):
        # Even with matching chart IDs, markers and seam metadata, the new
        # field should disagree with the previous mesh's actual readback.
        self.manifest["format"] = score.FORMATS[score.FINITE]
        for route in score.TICKS:
            name = f"{route}/shared.log"
            self.files[name] = self.files[name].replace(b"Donors:9284 ", b"Donors:9290 ").replace(
                b"Donors:9832 ", b"Donors:9838 ")
        for arm in score.ARMS:
            self.frames[f"tour/{arm}/010.rgba16"]["details"] = [[0, 0, 0], [0, 0, 0]]
        self.files["manifest.json"] = json.dumps(self.manifest).encode()
        score.verify(self.files, self.source, score.FINITE)
        with self.assertRaisesRegex(ValueError, "Prediction mismatch tour/010"):
            score.score(self.files, score.FINITE)


if __name__ == "__main__":
    unittest.main()
