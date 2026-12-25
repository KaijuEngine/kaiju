"""Exercise offline Windows timing validation without a renderer or device."""
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import desktop_chart_cost as win
from android import test_chart_cost as synthetic


def manifest(scene="gallery", mirror=False):
    return dict(win.CONFIG, os="Windows-11", scene=scene, material_texels=mirror,
                exe_sha256="a"*64, archive="c"*64)


def block(path, m, mode="lookup", route="tour", index=0):
    # The two platforms are required to agree about controls and pairing,
    # regardless of the different native pass and timing log formats.
    raw, _, rows, _ = synthetic.block(synthetic.manifest(m["scene"], m["material_texels"]),
                                      mode, route, index)
    rows[0] = rows[0].replace("Adreno (TM) 660", win.CONFIG["model"])
    token = f"{index:016x}"
    lines = [f"AFTERLIGHT_WINDOWS {token} {m['exe_sha256']} {m['archive']}", *raw.splitlines()[4:8]]
    witnessed = m["format"] == win.WITNESSED
    depth = m.get("opaque") == "depth"
    replacement = m.get("opaque") == "replacement"
    count = win.REPLACEMENTS[m["scene"]] if replacement else 0
    if replacement:
        lines.insert(1, f"AFTERLIGHT_REPLACEMENTS {count}")
    if witnessed:
        lines.append(f"AFTERLIGHT_BASE {token} 32 opaque={depth*31},{count},{replacement*31}")
    passes = [dict(Name="point_shadow", Duration=1000)]*6 + [
        dict(Name="opaque", Duration=10000000), dict(Name="combine", Duration=3000000),
        dict(Name="blit", Duration=100000)]
    trace, times = raw.splitlines()[-3].split("selection_free=")[1].split(" sky_visibility_ns=")
    if m.get("stock_selection"):
        trace = "1"*120
    for i, ns in enumerate(map(int, times.split(","))):
        measured = ([dict(Name="sky_visibility", Duration=ns)] if ns else []) + passes
        proof = f"opaque={depth*(32+i)},{count},{replacement*(32+i)} " if witnessed else ""
        lines.append(f"AFTERLIGHT_FRAME {token} {33+i} 25000000 2000000 17000000 0 "+proof+json.dumps(measured))
    lines.append(f"AFTERLIGHT_DONE {token} submitted=120 selection_free={trace}")
    path.write_text("\n".join(rows)+"\n")
    path.with_suffix(".log").write_text("\n".join(lines)+"\n")


class WindowsCostTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.path = self.folder/"sample.csv"

    def test_all_controls(self):
        for scene in ("gallery", "textured", "nocturne"):
            for mirror in (False, True):
                m = manifest(scene, mirror)
                win.check_manifest(m)
                for mode in ("off", "lookup"):
                    for route in ("tour", "idle"):
                        block(self.path, m, mode, route)
                        _, _, ticks, report = win.read_block(self.path, m, mode, route)
                        self.assertEqual(report["Passes"]["point_shadow"], dict(NS=720000, Count=720))
                        self.assertEqual(ticks[-1]["combine_ns"], 3000000)

    def test_failed_controls(self):
        m = manifest()
        block(self.path, m)
        for bad in [dict(m, point_shadows=False), dict(m, readback=True),
                    dict(m, model="other"), dict(m, material_texels=1), dict(m, archive="")]:
            with self.assertRaises(ValueError):
                win.check_manifest(bad)
        for bad in [dict(m, scene="nocturne"), dict(m, material_texels=True),
                    dict(m, archive="d"*64), dict(m, exe_sha256="e"*64)]:
            with self.assertRaises(ValueError):
                win.read_block(self.path, bad, "lookup", "tour")
        for path, replacements in [
            (self.path, [("34,", "35,"), (",33,", ",34,"), (",0,2000000", ",1,2000000"),
                         ("1280x720", "640x360"), ("4080", "4090"), ("30500000", "30600000"),
                         (",10000000", ",10000001")]),
            (self.path.with_suffix(".log"),
             [("pixels=false", "pixels=true"), ("point_shadow", "light_offscreen"),
              ("point_shadow", "opaque"), ("Faces:6", "Faces:5"), ("Sites:19132", "Sites:19131"),
              ("lamp=-3", "lamp=-2"), ("Skipped:0", "Skipped:1"), ("Updates:1", "Updates:2"),
              ("submitted=120", "submitted=119"), (" 33 25000000", " 33 25000001"),
              ('"Duration": 1000', '"Duration": 0'), ("AFTERLIGHT_DONE", "AFTERLIGHT_PIXELS\nAFTERLIGHT_DONE")])]:
            raw = path.read_text()
            for old, new in replacements:
                with self.subTest(old=old):
                    self.assertIn(old, raw)
                    path.write_text(raw.replace(old, new, 1))
                    with self.assertRaises(ValueError):
                        win.read_block(self.path, m, "lookup", "tour")
            path.write_text(raw)

    def test_stock_selection(self):
        m = manifest("textured")
        candidate = dict(m, stock_selection=True)
        win.check_manifest(candidate)
        with self.assertRaises(ValueError):
            win.check_manifest(dict(m, scene="gallery", stock_selection=True))
        block(self.path, m)
        log = self.path.with_suffix(".log")
        raw = log.read_text()
        with self.assertRaises(ValueError):
            win.read_block(self.path, candidate, "lookup", "tour")
        proof = raw.replace("0"*90+"1"*30, "1"*120)
        log.write_text(proof)
        win.read_block(self.path, candidate, "lookup", "tour")
        with self.assertRaises(ValueError):
            win.read_block(self.path, m, "lookup", "tour")
        log.write_text(proof.replace("selection_free=1", "selection_free=0"))
        with self.assertRaises(ValueError):
            win.read_block(self.path, candidate, "lookup", "tour")

    def test_each_frame_must_have_six_faces(self):
        m = manifest()
        block(self.path, m)
        log = self.path.with_suffix(".log")
        lines = log.read_text().splitlines()
        first, second = (json.loads(s[s.index("["):]) for s in lines[5:7])
        second.append(first.pop(0))
        for i, passes in enumerate((first, second), 5):
            lines[i] = lines[i][:lines[i].index("[")]+json.dumps(passes)
        log.write_text("\n".join(lines))
        with self.assertRaisesRegex(ValueError, "pass count"):
            win.read_block(self.path, m, "lookup", "tour")

    def test_opaque_options(self):
        for scene in win.REPLACEMENTS:
            for option in (None, "depth", "replacement"):
                m = dict(manifest(scene), format=win.WITNESSED)
                if scene == "textured":
                    m["stock_selection"] = True
                if option:
                    m["opaque"] = option
                win.check_manifest(m)
                for route in ("tour", "idle"):
                    for mode in ("off", "lookup"):
                        block(self.path, m, mode, route)
                        _, state, _, _ = win.read_block(self.path, m, mode, route)
                        self.assertEqual(state["opaque"], dict(mechanism=option or "control",
                            pipelines=win.REPLACEMENTS[scene] if option == "replacement" else 0,
                            verified_submissions=120))
        for bad in [dict(manifest(), opaque="depth"), dict(manifest(), format=win.WITNESSED, opaque=False),
                    dict(manifest("textured"), format=win.WITNESSED, opaque="depth"),
                    dict(manifest(), format=win.WITNESSED, opaque="both")]:
            with self.assertRaises(ValueError):
                win.check_manifest(bad)

    def test_opaque_counter_failures(self):
        control = dict(manifest(), format=win.WITNESSED)
        depth = dict(control, opaque="depth")
        replacement = dict(control, opaque="replacement")
        log = self.path.with_suffix(".log")
        for m, replacements in [
            (control, [("opaque=0,0,0 ", "opaque=1,0,0 "), ("opaque=0,0,0 ", "opaque=0,4,1 "),
                       ("opaque=0,0,0 ", ""), (" selection_free="+"1"*120, "")]),
            (depth, [("32 opaque=31,0,0", "32 opaque=30,0,0"), ("opaque=32,0,0 ", "opaque=31,0,0 "),
                     ("opaque=90,0,0 ", "opaque=91,0,0 "), ("opaque=151,0,0 ", "opaque=151,4,1 ")]),
            (replacement, [("AFTERLIGHT_REPLACEMENTS 4", "AFTERLIGHT_REPLACEMENTS 3"),
                           ("AFTERLIGHT_REPLACEMENTS 4\n", ""), ("AFTERLIGHT_REPLACEMENTS 4",
                            "AFTERLIGHT_REPLACEMENTS 4\nAFTERLIGHT_REPLACEMENTS 4"),
                           ("opaque=0,4,31", "opaque=0,5,31"), ("opaque=0,4,32 ", "opaque=0,4,31 "),
                           ("opaque=0,4,99 ", "opaque=0,4,100 "), ("opaque=0,4,151 ", "opaque=0,3,151 ")])]:
            block(self.path, m)
            saved = log.read_text()
            for other in [manifest(), control, depth, replacement]:
                if other != m:
                    with self.assertRaises(ValueError):
                        win.read_block(self.path, other, "lookup", "tour")
            for old, new in [*replacements, ("AFTERLIGHT_BASE", "AFTERLIGHT_MISSING")]:
                with self.subTest(old=old, new=new):
                    self.assertIn(old, saved)
                    log.write_text(saved.replace(old, new, 1))
                    with self.assertRaises(ValueError):
                        win.read_block(self.path, m, "lookup", "tour")
        block(self.path, manifest())
        with self.assertRaises(ValueError):
            win.read_block(self.path, control, "lookup", "tour")

    def test_opaque_launch(self):
        marker = "AFTERLIGHT_OPAQUE_REPLACEMENT"
        prepass = "KAIJU_OPAQUE_DEPTH"
        for option in (None, "depth", "replacement"):
            m = dict(manifest(), format=win.WITNESSED)
            if option:
                m["opaque"] = option
            with patch.dict(os.environ, {marker: "1", prepass: "1", "KAIJU_GPU_STATS": "1"}), \
                    patch.object(win, "digest", side_effect=[m["exe_sha256"], m["archive"]]), \
                    patch.object(win.subprocess, "run") as launch:
                win.launch(self.folder/f"{option}.csv", self.folder, m, "off", "tour")
                env = launch.call_args.kwargs["env"]
                self.assertEqual(env.get(marker), "1" if option == "replacement" else None)
                self.assertEqual(env.get(prepass), "1" if option == "depth" else None)
                self.assertNotIn("KAIJU_GPU_STATS", env)
        for args in [["--output", "x", "--opaque-depth", "--opaque-replacement"],
                     ["--replay", "x", "--opaque-replacement"]]:
            with patch("sys.stderr", io.StringIO()), self.assertRaises(SystemExit):
                win.main(args)

    def test_opaque_archive(self):
        m = dict(manifest("nocturne"), format=win.WITNESSED, opaque="depth")
        (self.folder/"manifest.json").write_text(json.dumps(m))
        for i, (route, mode, path) in enumerate(win.cost.blocks(self.folder)):
            block(path, m, mode, route, i)
        result = win.replay(self.folder)
        self.assertEqual(result["controls"]["idle"]["opaque"]["mechanism"], "depth")
        log = path.with_suffix(".log")
        raw = log.read_text()
        # The same set of timings in a different order is not the same work.
        line = next(s for s in raw.splitlines() if s.startswith("AFTERLIGHT_FRAME "))
        passes = json.loads(line[line.index("["):])
        passes[-1], passes[-2] = passes[-2], passes[-1]
        log.write_text(raw.replace(line, line[:line.index("[")]+json.dumps(passes), 1))
        with self.assertRaisesRegex(ValueError, "pass order"):
            win.replay(self.folder)
        block(path, dict(manifest("nocturne"), format=win.WITNESSED), mode, route, i)
        with self.assertRaisesRegex(ValueError, "Missing or duplicate"):
            win.replay(self.folder)

    def test_sky_cost(self):
        m = manifest("nocturne")
        block(self.path, m)
        _, state, rows, report = win.read_block(self.path, m, "lookup", "tour")
        self.assertEqual(state["sky_sequences"], (62, 63, 64))
        self.assertEqual(report["Passes"]["sky_visibility"], dict(Count=3, NS=156000))
        self.assertEqual(rows[29]["sky_visibility_ns"], 51000)
        log = self.path.with_suffix(".log")
        saved = log.read_text()
        for new in ["other", "point_shadow", "opaque"]:
            log.write_text(saved.replace("sky_visibility", new, 1))
            with self.assertRaises(ValueError):
                win.read_block(self.path, m, "lookup", "tour")

    def test_offline_replay(self):
        m = manifest("textured", True)
        (self.folder/"manifest.json").write_text(json.dumps(m))
        for i, (route, mode, path) in enumerate(win.cost.blocks(self.folder)):
            block(path, m, mode, route, i)
        self.assertEqual(i, 23)
        with patch.object(win.subprocess, "run", side_effect=AssertionError("offline only")):
            result = win.replay(self.folder)
        for route in ("tour", "idle"):
            data = result["results"][route]
            self.assertEqual(data["trial_mean_ms"], [.5, .5, .5])
            self.assertEqual(data["increment_ms"]["ns"]["p95"], .5)
            self.assertEqual(data["increment_ms"]["point_shadow_ns"]["p95"], 0)
            self.assertEqual(data["lookup"]["passes"]["calls"]["point_shadow"], 4320)
        # Moving the full combine to another tick must fail even if its total is identical.
        log = self.folder/"tour-0-1-lookup.log"
        saved = log.read_text()
        log.write_text(saved.replace("0"*90+"1"*30, "0"*89+"1"*30+"0"))
        with self.assertRaisesRegex(ValueError, "unmatched chart controls"):
            win.replay(self.folder)
        log.write_text(saved)
        block(path, m, mode, route, 0)
        with self.assertRaisesRegex(ValueError, "Repeated launch"):
            win.replay(self.folder)
        path.unlink()
        with self.assertRaises(FileNotFoundError):
            win.replay(self.folder)
