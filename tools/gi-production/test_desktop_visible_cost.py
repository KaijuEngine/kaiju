"""Synthetic Windows replay and failure checks. No executable or GPU."""
import io
import json
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import desktop_visible_cost as bench
import test_desktop_chart_cost as frozen


def manifest(scene="gallery", mirror=False, trials=1):
    return dict(bench.CONFIG, os="Windows-11", scene=scene, material_texels=mirror,
                trials=trials, rays=32, exe_sha256="a"*64, archive="c"*64)


def block(path, m, mode="live", route="tour", i=0):
    # Preserve the old probe, sky, shadow and CSV fixtures. Replace their
    # frozen diagnostic GI snapshots with per-submission visible counters.
    on = int(mode != "off")
    source = dict(frozen.manifest(m["scene"], m["material_texels"]),
                  format=bench.win.WITNESSED, stock_selection=m["scene"] == "textured")
    if "opaque" in m:
        source["opaque"] = m["opaque"]
    frozen.block(path, source, "lookup" if on else "off", route, i)
    path.write_text(path.read_text().replace("lookup", mode))
    log = path.with_suffix(".log")
    lines = log.read_text().replace("lookup", mode).splitlines()

    def state(t):
        count = 7000 + (t if route == "tour" else 0)
        return (f"GI={{Faces:{on*bench.visible.FACES[m['scene']]} Sites:{32768*on} Lights:{on} CPUBytes:{on*64} "
                f"GPUBytes:{on*8192} UploadedBytes:{on*128} Skipped:0 Updates:{on*(t-1)} Fallback: Donors:0 "
                f"RelativeError:0 Orders:{int(mode == 'live')} FeedbackAge:0 Restored:false Applied:{{Version:0 Orders:0 "
                f"Temporal:false GuideOpenings:false IndirectOnly:false}} SiteCount:{on*count} SiteFailure:0}}")
    for j, tick in enumerate((20, 160, 10, 60), 1):
        lines[j] = lines[j].partition("GI=")[0]+state(tick)
    out = lines[:5]
    for seq, row in enumerate(lines[5:-1], 32):
        marker = " cache="+m["cache"] if "cache" in m else ""
        out.extend([row, f"AFTERLIGHT_SITES {i:016x} {seq} rays={m['rays']}{marker} "+state(seq)])
    log.write_text("\n".join([*out, lines[-1]])+"\n")


class VisibleCostTests(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.path = self.root/"check.csv"
        self.log = self.path.with_suffix(".log")

    def test_depth_boundary_and_every_submission(self):
        m = dict(manifest(), opaque="depth")
        for changed in (dict(m, opaque="replacement"), dict(m, opaque=False), dict(m, stationary="proof")):
            with self.assertRaises(ValueError):
                bench.check_manifest(changed)
        for pair in (m, bench.zero_config(m)):
            for i, (route, mode, path) in enumerate(bench.blocks(self.root, pair)):
                block(path, pair, mode, route, i)
            result = bench.summarize(self.root, pair)
            for route in m["routes"]:
                self.assertEqual(result["controls"][route]["opaque_depth"], dict(boundary=31, first=32, last=151))
        block(self.path, m)
        with self.assertRaises(ValueError):
            bench.read_block(self.path, manifest(), "live", "tour")
        raw = self.log.read_text()
        for n in range(31, 152):
            marker = f"opaque={n},0,0"
            self.assertEqual(raw.count(marker), 1)
            self.log.write_text(raw.replace(marker, f"opaque={n-1},0,0"))
            with self.subTest(counter=n), self.assertRaises(ValueError):
                bench.read_block(self.path, m, "live", "tour")
        for bad in ("", "opaque=32,1,0", "opaque=32,0,1", "opaque=33,0,0", "opaque=032,0,0"):
            self.log.write_text(raw.replace("opaque=32,0,0", bad))
            with self.assertRaises(ValueError):
                bench.read_block(self.path, m, "live", "tour")
        block(self.path, manifest())
        with self.assertRaises(ValueError):
            bench.read_block(self.path, m, "live", "tour")

    def test_cache_boundary_and_submission(self):
        for cache, selector in (("zero", "3"), ("frozen", "4")):
            m = bench.zero_config(manifest("nocturne"), cache)
            bench.check_manifest(m)
            with patch.object(bench.win, "digest", side_effect=["a"*64, "c"*64]*2), \
                    patch.object(subprocess, "run") as run:
                bench.launch(self.root/(cache+".csv"), self.root, m, "off", "tour")
                self.assertEqual(run.call_args.kwargs["env"]["KAIJU_GI_REQUESTS"], selector)
            for invalid in (dict(m, cache=None), dict(m, cache="live"), dict(m, rays=1),
                            dict(m, modes=["off", "live"]), dict(m, format=bench.CONFIG["format"])):
                with self.assertRaises(ValueError):
                    bench.check_manifest(invalid)
            for mode in m["modes"]:
                block(self.path, m, mode)
                bench.read_block(self.path, m, mode, "tour")
                raw = self.log.read_text()
                for seq in (32, 33, 152):
                    marker = f" {seq} rays=32 cache={cache}"
                    self.assertIn(marker, raw)
                    self.log.write_text(raw.replace(marker, f" {seq} rays=32"))
                    with self.assertRaisesRegex(ValueError, "Unmatched site record"):
                        bench.read_block(self.path, m, mode, "tour")

    def test_cache_upload_and_rejection_counts(self):
        m = bench.zero_config(manifest(), "zero")
        for i, (route, mode, path) in enumerate(bench.blocks(self.root, m)):
            block(path, m, mode, route, i)
            active = mode == "lookup"
            log = path.with_suffix(".log")
            lines = log.read_text().splitlines()
            for j, line in enumerate(lines):
                if "SiteFailure:0}" in line:
                    n = int(line.split()[2]) if route == "tour" and line.startswith("AFTERLIGHT_SITES") else 1
                    lines[j] = line[:-1]+f" CacheRejected:{active*n} CacheDrawBytes:{active*n*4}}}"
            log.write_text("\n".join(lines))
        results = bench.summarize(self.root, m)["results"]
        self.assertEqual(results["idle"]["lookup"]["total_uploaded_bytes"]["sum"], 120*132)
        self.assertEqual(results["tour"]["off"]["cache_draw_bytes"]["sum"], 0)
        on = results["tour"]["lookup"]
        self.assertEqual(on["cache_rejected"]["samples"], list(range(33, 153)))
        self.assertEqual(on["total_uploaded_bytes"]["samples"], [128+4*n for n in range(33, 153)])
        log = self.root/"tour-0-1-lookup.log"
        original = log.read_text()
        for old, new in ((" CacheRejected:33 CacheDrawBytes:132", ""), ("CacheDrawBytes:4}", "CacheDrawBytes:0}"),
                         ("CacheRejected:32 ", "CacheRejected:57601 "), ("CacheDrawBytes:608}", "CacheDrawBytes:610}"),
                         ("CacheRejected:71 ", "CacheRejected:72 "), ("CacheDrawBytes:284}", "CacheDrawBytes:288}")):
            self.assertIn(old, original)
            log.write_text(original.replace(old, new, 1))
            with self.subTest(old=old), self.assertRaises(ValueError):
                bench.summarize(self.root, m)

    def test_scenes(self):
        for scene in bench.visible.FACES:
            for mirror in (True, False):
                m = manifest(scene, mirror)
                for mode in m["modes"]:
                    for route in m["routes"]:
                        block(self.path, m, mode, route)
                        _, controls, rows, report, proof = bench.read_block(self.path, m, mode, route)
                        self.assertEqual(report["Passes"]["point_shadow"]["Count"], 720)
                        self.assertEqual(len(rows), 120)
                        self.assertEqual(proof["updates"], [32, 151] if mode == "live" else [0, 0])
                        self.assertEqual(len(proof["site_counts"]), 120)
                        if scene == "nocturne" and route == "tour":
                            self.assertEqual(controls["sky_sequences"], (62, 63, 64))
                            self.assertEqual(report["Passes"]["sky_visibility"]["NS"], 156000)
                            self.assertEqual(rows[29]["sky_visibility_ns"], 51000)

    def test_zero_pair(self):
        m = bench.zero_config(manifest())
        for i, (route, mode, path) in enumerate(bench.blocks(self.root, m)):
            block(path, m, mode, route, i)
        result = bench.summarize(self.root, m)
        self.assertEqual(result["results"]["tour"]["lookup"]["updates"], [32, 151])
        self.assertEqual(result["results"]["idle"]["trial_mean_ms"], [.5])
        with self.assertRaises(ValueError):
            bench.check_manifest(dict(m, rays=31))
        log = self.root/"tour-0-1-lookup.log"
        log.write_text(log.read_text().replace("Orders:0", "Orders:1", 1))
        with self.assertRaises(ValueError):
            bench.summarize(self.root, m)

    def test_evidence_must_match(self):
        m = manifest()
        block(self.path, m)
        for changed in (dict(m, trials=2), dict(m, samples=119), dict(m, trials=True),
                        dict(m, rays=65), dict(m, readback=True), dict(m, point_shadows=False),
                        dict(m, modes=["off", "lookup"]), dict(m, receiver="chartcost")):
            with self.assertRaises(ValueError):
                bench.check_manifest(changed)
        for changed in (dict(m, rays=1), dict(m, material_texels=True), dict(m, scene="nocturne"),
                        dict(m, archive="a"*64), dict(m, exe_sha256="b"*64)):
            with self.assertRaises(ValueError):
                bench.read_block(self.path, changed, "live", "tour")
        for path, edits in [(self.path, [("1280x720", "640x360"), ("34,", "35,"), (",33,", ",34,"),
                                         (",0,2000000", ",1,2000000"), (",10000000", ",10000001")]),
                            (self.log, [("lamp=-3", "lamp=9"), ("Faces:6 ", "Faces:0 "),
                                        ("point_shadow", "opaque"), ("selection_free=1", "selection_free=0"),
                                        ("opaque=0,0,0", "opaque=1,0,0"), (" 33 25000000", " 33 25000001"),
                                        ("AFTERLIGHT_DONE", "AFTERLIGHT_RGB\nAFTERLIGHT_DONE"),
                                        (" 32 rays=32", " 32 rays=1"), (" 152 rays=32", " 151 rays=32")])]:
            raw = path.read_text()
            for old, new in edits:
                with self.subTest(old=old), self.assertRaises(ValueError):
                    self.assertIn(old, raw)
                    path.write_text(raw.replace(old, new, 1))
                    bench.read_block(self.path, m, "live", "tour")
            path.write_text(raw)

    def test_every_submission(self):
        m = manifest()
        for mode in ("off", "live"):
            block(self.path, m, mode)
            raw = self.log.read_text()
            sites = [line for line in raw.splitlines() if line.startswith("AFTERLIGHT_SITES")]
            self.assertEqual(len(sites), 121)
            for seq, line in enumerate(sites, 32):
                self.log.write_text(raw.replace(line, line.replace("SiteFailure:0", "SiteFailure:8")))
                with self.subTest(mode=mode, seq=seq), self.assertRaises(ValueError):
                    bench.read_block(self.path, m, mode, "tour")
            changes = ([("SiteCount:7092", "SiteCount:0"), ("SiteCount:7092", "SiteCount:32769"),
                        ("Updates:91", "Updates:90"), ("Faces:276", "Faces:0"), ("Orders:1", "Orders:0"),
                        ("Skipped:0", "Skipped:1"), ("Lights:1", "Lights:0"), ("GPUBytes:8192", "GPUBytes:4096"),
                        ("Fallback: ", "Fallback:failed ")] if mode == "live" else
                       [("SiteCount:0", "SiteCount:1"), ("Updates:0", "Updates:1"), ("Faces:0", "Faces:276")])
            for old, new in changes:
                line = sites[60]
                self.assertIn(old, line)
                self.log.write_text(raw.replace(line, line.replace(old, new)))
                with self.subTest(mode=mode, old=old), self.assertRaises(ValueError):
                    bench.read_block(self.path, m, mode, "tour")

    def test_pairing(self):
        for trials in (1, 3):
            m = manifest("nocturne", trials=trials)
            (self.root/"manifest.json").write_text(json.dumps(m))
            blocks = list(bench.blocks(self.root, m))
            self.assertEqual(len(blocks), trials*8)
            self.assertEqual([mode for _, mode, _ in blocks[:4]], ["off", "live", "live", "off"])
            if trials == 3:
                self.assertEqual([mode for _, mode, _ in blocks[4:8]], ["live", "off", "off", "live"])
            for i, (route, mode, path) in enumerate(blocks):
                block(path, m, mode, route, i)
            with patch.object(subprocess, "run", side_effect=AssertionError("offline only")):
                result = bench.replay(self.root)
            for route in ("tour", "idle"):
                summary = result["results"][route]
                self.assertEqual(summary["trial_mean_ms"], [.5]*trials)
                self.assertEqual(summary["increment_ms"]["ns"]["p95"], .5)
                self.assertEqual(summary["live"]["passes"]["frames"], trials*240)
                self.assertEqual(summary["off"]["passes"]["calls"]["point_shadow"], trials*1440)
            log = blocks[1][2].with_suffix(".log")
            raw = log.read_text()
            log.write_text(raw.replace("SiteCount:7092", "SiteCount:7093"))
            with self.assertRaisesRegex(ValueError, "Unmatched site"):
                bench.replay(self.root)
            log.write_text(raw.replace("0000000000000001 ", "0000000000000000 "))
            with self.assertRaisesRegex(ValueError, "Repeated"):
                bench.replay(self.root)

    def test_launch_isolation_and_failures(self):
        m = manifest("textured", True)
        with patch.dict(os.environ, dict(AFTERLIGHT_CAPTURE="bad", AFTERLIGHT_CHART_COST="bad",
                                        KAIJU_GPU_STATS="1", KAIJU_OPAQUE_DEPTH="1", KAIJU_GI_VISIBLE_RAYS="9")), \
                patch.object(bench.win, "digest", side_effect=["a"*64, "c"*64, "a"*64, "d"*64]), \
                patch.object(subprocess, "run") as run:
            with self.assertRaisesRegex(ValueError, "changed during"):
                bench.launch(self.path, self.root, m, "live", "tour")
            env = run.call_args.kwargs["env"]
            for key in ("AFTERLIGHT_CAPTURE", "AFTERLIGHT_CHART_COST", "KAIJU_GPU_STATS", "KAIJU_OPAQUE_DEPTH"):
                self.assertNotIn(key, env)
            self.assertEqual(env["KAIJU_GI_VISIBLE_RAYS"], "32")
            self.assertEqual(env["AFTERLIGHT_MATERIAL_TEXELS"], "1")
            self.assertEqual(env["KAIJU_GI_VISIBLE"], "1")
            self.assertEqual(len(env["AFTERLIGHT_VISIBLE_COST"]), 16)
        with patch.object(bench.win, "digest", side_effect=["a"*64, "c"*64]*2), \
                patch.object(subprocess, "run") as run:
            bench.launch(self.root/"depth.csv", self.root, dict(m, opaque="depth"), "off", "tour")
            self.assertEqual(run.call_args.kwargs["env"]["KAIJU_OPAQUE_DEPTH"], "1")
        out = self.root/"failed"
        with patch.object(bench.win, "digest", side_effect=["a"*64, "c"*64]*2), \
                patch.object(bench.platform, "platform", return_value="Windows-11"), \
                patch.object(subprocess, "run", side_effect=subprocess.TimeoutExpired("game", 300)), \
                patch("sys.stdout", io.StringIO()), self.assertRaises(subprocess.TimeoutExpired):
            bench.main(["--project", str(self.root), "--output", str(out), "--screen", "--scene", "gallery"])
        self.assertTrue((out/"tour-0-0-off.log").exists())
        self.assertIn("TimeoutExpired", (out/"failure.json").read_text())
        with self.assertRaisesRegex(ValueError, "Failed capture"):
            bench.replay(out)
