"""Exercise stationary log and CSV joins without a game or device."""
import json
from pathlib import Path
import tempfile
import unittest

import stationary
import test_desktop_chart_cost as fixture


def build(root, scene="gallery", reuse=False):
    project = root / ("diagnostic-" + scene)
    (project / "build").mkdir(parents=True)
    exe, data = project/"build/game.exe", project/"build/game.dat"
    exe.write_bytes(b"synthetic executable")
    data.write_bytes(b"synthetic archive")
    m = fixture.manifest(scene)
    for index, arm in enumerate(("idle-off", "idle-lookup", "tour-off", "tour-lookup")):
        route, mode = arm.split("-")
        path = project / (arm + ".csv")
        fixture.block(path, m, mode, route, index)
        rows = path.read_text().replace("timestamp_ns=52.083332 bits=48", "timestamp_ns=1 bits=64")
        marker = "globals"
        if route == "idle":
            marker = "reused" if reuse else "hit"
        log = path.with_suffix(".log")
        text = log.read_text().replace(m["archive"], stationary.win.digest(data))
        text = text.replace(m["exe_sha256"], stationary.win.digest(exe))
        if marker == "reused":
            text = text.replace('"Name": "opaque"', '"Name": "stationary-inputs"')
            rows = rows.replace(",10000000\n", ",0\n")
        lines = text.splitlines()
        lines[5:5] = [f"AFTERLIGHT_STATIONARY {i+33} {marker}" for i in range(120)]
        if scene == "nocturne" and route == "tour" and reuse:
            for seq in (62, 63, 64, 65):
                lines[5+seq-33] = lines[5+seq-33].replace("globals", "cold" if seq == 65 else "reject_batch")
        lines[-1] = lines[-1].split("selection_free=")[0] + "selection_free=" + "1"*120
        log.write_text("\n".join(lines)+"\n")
        path.write_text(rows)
    return project


class StationaryTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)

    def test_three_scenes(self):
        for reuse in (False, True):
            for scene in ("gallery", "textured", "nocturne"):
                with self.subTest(reuse=reuse, scene=scene):
                    p = build(self.root / str(reuse), scene, reuse)
                    report = stationary.audit(p, reuse)
                    self.assertFalse(report["late_rejections_flagged"])
                    for arm, data in report["arms"].items():
                        passes = data["passes"]
                        replaced = reuse and arm.startswith("idle")
                        self.assertEqual(passes["point_shadow"], 720)
                        self.assertEqual(passes["opaque"], 0 if replaced else 120)
                        self.assertEqual(passes["stationary-inputs"], 120 if replaced else 0)
                        self.assertEqual(passes["sky_visibility"],
                                         3 if scene == "nocturne" and arm.startswith("tour") else 0)
                    with self.assertRaises(ValueError):
                        stationary.audit(p, not reuse)

    def test_late_rejection(self):
        p = build(self.root, reuse=True)
        path = p/"tour-off.log"
        text = path.read_text().replace(" 33 globals", " 33 reject_batch", 1)
        path.write_text(text)
        with self.assertRaises(ValueError):
            stationary.audit(p, True)
        lines = text.splitlines()
        prefix, raw = lines[125].split("[", 1)
        passes = json.loads("["+raw)
        passes.insert(7, dict(Name="stationary-inputs", Duration=4096))
        lines[125] = prefix+json.dumps(passes)
        path.write_text("\n".join(lines))
        report = stationary.audit(p, True)
        self.assertTrue(report["late_rejections_flagged"])
        self.assertEqual(report["arms"]["tour-off"]["late_rejections"],
                         [dict(sequence=33, reason="reject_batch")])
        for stale in ("hit", "reused", "globals", "reject_texture"):
            path.write_text("\n".join(lines).replace("reject_batch", stale))
            with self.assertRaises(ValueError):
                stationary.audit(p, True)

    def test_mutable_chart_invalidation(self):
        p = build(self.root, "nocturne", reuse=True)
        path = p/"tour-lookup.log"
        raw = path.read_text().replace(" 146 globals", " 146 reject_mutable_chart")
        path.write_text(raw.replace(" 147 globals", " 147 cold"))
        report = stationary.audit(p, True)
        self.assertEqual(report["arms"]["tour-lookup"]["mutable_chart_redraws"], [146])
        path.write_text(raw.replace(" 148 globals", " 148 cold"))
        with self.assertRaises(ValueError):
            stationary.audit(p, True)

    def test_bad_evidence(self):
        p = build(self.root, reuse=True)
        for file, attempts in {
            "build/game.exe": [("executable", "changed")],
            "build/game.dat": [("archive", "different")],
            "idle-off.log": [(" 33 reused", " 33 globals"), (" 34 reused", " 33 reused"),
                             ("stationary-inputs", "opaque"), ("blit", "combine"),
                             ("point_shadow", "stationary-inputs"), ("submitted=120", "submitted=119"),
                             ("selection_free=1", "selection_free=0"), ("pixels=false", "pixels=true"),
                             (" 33 25000000", " 33 25000001"), ('"Duration": 1000', '"Duration": true')],
            "tour-lookup.log": [(" 33 globals", " 33 hit"), (" 33 globals", " 33 reused"),
                                (" 33 globals", " 33 incomplete"), ("opaque", "stationary-inputs"),
                                (" 33 globals\n", " 33 globals\nAFTERLIGHT_DONE\n"),
                                ("Sites:19132", "Sites:0"), ("lamp=-3", "lamp=-2"),
                                ("0000000000000003", "0000000000000002")],
            "idle-off.csv": [("34,", "35,"), ("1280x720", "720x720"), ("bits=64", "bits=0"),
                             (",0,2000000", ",1,2000000"), ("17000000,0,0", "17000000,0,1000"),
                             ("elapsed_ns=3600000000", "elapsed_ns=3599999999")],
            "tour-off.csv": [(",10000000\n", ",0\n"), (",33,", ",34,")],
        }.items():
            path = p/file
            raw = path.read_text()
            for old, new in attempts:
                with self.subTest(arm=file, change=(old, new)):
                    self.assertIn(old, raw)
                    path.write_text(raw.replace(old, new, 1))
                    with self.assertRaises(ValueError):
                        stationary.audit(p, True)
            path.write_text(raw)


if __name__ == "__main__":
    unittest.main()
