"""Synthetic Duo 2 live timing sessions. No ADB, builds or device work."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import visible_cost as cost
import test_desktop_visible_cost as windows


def manifest(scene="gallery", mirror=False, trials=1):
    return dict(cost.CONFIG, scene=scene, os="12", material_texels=mirror, trials=trials, rays=32,
                package=cost.session.PACKAGE, version="session-visible-"+"d"*32,
                apk_sha256="b"*64, archive="c"*64)


def block(path, m, mode="live", route="tour", i=0):
    desktop = windows.manifest(m["scene"], m["material_texels"])
    if "cache" in m:
        desktop = cost.shared.zero_config(desktop, m["cache"])
    if "transfer" in m:
        desktop = cost.shared.transfer_config(desktop, m["transfer"])
    if "opaque" in m:
        desktop["opaque"] = m["opaque"]
    if "stationary" in m:
        desktop["stationary"] = m["stationary"]
    windows.block(path, desktop, mode, route, i)
    token, _, ticks, report, _ = cost.shared.read_block(path, desktop, mode, route)
    spec = cost.session.request("short", mode, route, "visible", "6", token)
    rows = path.read_text().replace(desktop["model"], "Adreno (TM) 660")
    path.write_text(rows)
    log = path.with_suffix(".log")
    markers = log.read_text().splitlines()
    if m.get("demand_timing") and mode == "lookup":
        # Keep the original opaque and aggregate durations. The new
        # scope is contained in opaque and only appears in frame records.
        for j, line in enumerate(markers):
            if line.startswith("AFTERLIGHT_FRAME "):
                prefix, _, raw = line.partition("[")
                passes = json.loads("["+raw)
                seq = int(prefix.split()[2])
                passes.insert(-2, dict(Name="surface-demand", Duration=1000*seq))
                markers[j] = prefix+json.dumps(passes)
    sky = ",".join(str(t["sky_visibility_ns"]) for t in ticks)
    lines = ["AFTERLIGHT_SESSION "+spec, "AFTERLIGHT_DIAGNOSTIC visible "+token,
             f"AFTERLIGHT_BUILD {m['version']} {token}", cost.chart_cost.chart_pixels.VIEW,
             *markers[1:5], *["AFTERLIGHT "+line for line in rows.splitlines()], *markers[5:-1],
             f"AFTERLIGHT_COST_FRAMES {token} submitted=120 valid=120 selection_free={'1'*120} sky_visibility_ns={sky}",
             "AFTERLIGHT_PASSES "+json.dumps(report), "AFTERLIGHT_DONE "+token]
    path.with_suffix(".passes.json").write_text(json.dumps(report))
    log.write_text("\n".join(lines))


class VisibleTimingTests(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.path = self.root/"trial.csv"
        self.log = self.path.with_suffix(".log")

    def test_transfer_stationary(self):
        m = dict(cost.shared.transfer_config(manifest(), "live"), stationary="reuse")
        (self.root/"manifest.json").write_text(json.dumps(m))
        for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, m)):
            block(path, m, mode, route, i)
        results = cost.replay(self.root)["results"]
        for mode in m["modes"]:
            self.assertEqual(results["idle"][mode]["stationary_decisions"], ["reused"]*121)
            self.assertEqual(results["idle"][mode]["passes"]["calls"]["stationary-inputs"], 240)
            block(self.path, m, mode, "idle")
            raw = self.log.read_text()
            self.log.write_text(raw.replace("33 rays=32 transfer=7 stationary=reuse:reused", "33 rays=32 transfer=7"))
            with self.assertRaises(ValueError):
                cost.read_block(self.path, m, mode, "idle")

    def test_transfer_depth_and_reuse(self):
        m = dict(cost.shared.transfer_config(manifest("nocturne", True), "live"), stationary="reuse", opaque="depth")
        (self.root/"manifest.json").write_text(json.dumps(m))
        for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, m)):
            block(path, m, mode, route, i)
        result = cost.replay(self.root)
        for route in m["routes"]:
            self.assertEqual(result["controls"][route]["opaque_depth"], dict(boundary=31, first=32, last=151))
            for mode in m["modes"]:
                calls = result["results"][route][mode]["passes"]["calls"]
                self.assertEqual(calls.get("opaque", 0), 240 if route == "tour" else 0)
                self.assertEqual(calls.get("stationary-inputs", 0), 240 if route == "idle" else 0)
                block(self.path, m, mode, route)
                raw = self.log.read_text()
                for old, new in (("opaque=32,0,0", "opaque=31,0,0"), ("opaque=151,0,0", "opaque=151,0,1"),
                                 ("stationary=reuse:", "stationary=proof:")):
                    self.assertIn(old, raw)
                    self.log.write_text(raw.replace(old, new, 1))
                    with self.assertRaises(ValueError):
                        cost.read_block(self.path, m, mode, route)

    def test_transfer(self):
        for name in ("device", "pieces", "pieces-zero", "exposed", "packets", "compressed"):
            with self.assertRaises(ValueError):
                cost.check_manifest(cost.shared.transfer_config(manifest(), name))
        for name in ("live", "zero", "frozen", "variable", "quadrature", "shared", "exposed-zero", "bins-zero", "relay-zero"):
            m = cost.shared.transfer_config(dict(manifest("nocturne", True), opaque="depth"), name)
            if name in ("exposed-zero", "bins-zero", "relay-zero"):
                m["stationary"] = "reuse"
                self.assertEqual(m["modes"], ["off", "lookup"])
                with self.assertRaises(ValueError):
                    cost.check_manifest(dict(m, modes=["off", "live"]))
            with self.assertRaises(ValueError):
                cost.check_manifest(dict(m, demand_timing=True))
            (self.root/"manifest.json").write_text(json.dumps(m))
            for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, m)):
                block(path, m, mode, route, i)
            result = cost.replay(self.root)["results"]
            self.assertEqual(result["idle"][m["modes"][1]]["updates"], [1, 1])
            self.assertEqual(result["tour"][m["modes"][1]]["uploaded_bytes"], 0 if m["modes"][1] == "lookup" else 128)

    def test_matched_replay(self):
        for scene, mirror, trials in (("gallery", False, 1), ("textured", True, 1), ("nocturne", True, 3)):
            m = manifest(scene, mirror, trials)
            (self.root/"manifest.json").write_text(json.dumps(m))
            for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, m)):
                block(path, m, mode, route, i)
            with patch.object(cost.session, "Device", side_effect=AssertionError("offline only")):
                results = cost.replay(self.root)["results"]
            for route in m["routes"]:
                summary = results[route]
                self.assertEqual(summary["trial_mean_ms"], [.5]*trials)
                self.assertEqual(summary["live"]["passes"]["frames"], trials*240)
                self.assertEqual(summary["off"]["passes"]["calls"]["point_shadow"], trials*1440)
                self.assertEqual(summary["live"]["updates"], [32, 151])
                self.assertEqual(summary["off"]["site_range"], [0, 0])
                self.assertEqual(len(summary["live"]["site_counts"]), 120)
            if scene == "nocturne":
                self.assertEqual(results["tour"]["live"]["passes"]["calls"]["sky_visibility"], 6*trials)

    def test_depth_and_zero(self):
        m = dict(manifest("nocturne"), opaque="depth")
        for changed in (dict(m, opaque="replacement"), dict(m, opaque=None), dict(m, stationary="reuse")):
            with self.assertRaises(ValueError):
                cost.check_manifest(changed)
        for pair in (m, cost.shared.zero_config(m)):
            (self.root/"manifest.json").write_text(json.dumps(pair))
            for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, pair)):
                block(path, pair, mode, route, i)
            result = cost.replay(self.root)
            for route in pair["routes"]:
                self.assertEqual(result["controls"][route]["opaque_depth"], dict(boundary=31, first=32, last=151))
        block(self.path, m, "off")
        raw = self.log.read_text()
        for old, new in (("opaque=31,0,0", "opaque=30,0,0"), ("opaque=32,0,0", "opaque=31,0,0"),
                         ("opaque=75,0,0", "opaque=75,1,0"), ("opaque=151,0,0", "opaque=151,0,1"),
                         ("AFTERLIGHT_BASE", "AFTERLIGHT_OFRAME injected\nAFTERLIGHT_BASE")):
            self.log.write_text(raw.replace(old, new, 1))
            with self.subTest(old=old), self.assertRaises(ValueError):
                cost.read_block(self.path, m, "off", "tour")

    def test_launch_and_timing_integrity(self):
        m = manifest("nocturne")
        block(self.path, m)
        for bad in (dict(m, version="session-charts-"+"d"*32), dict(m, package="other"),
                    dict(m, readback=True), dict(m, model="other"), dict(m, receiver="chartcost")):
            with self.assertRaises(ValueError):
                cost.check_manifest(bad)
        raw = self.log.read_text()
        for old, new in [
            ("short:live:tour", "short:live:idle"), ("session-visible-", "session-charts-"),
            ("pixels=false", "pixels=true"), ("Adreno (TM) 660", "Adreno (TM) 640"), ("lamp=", "lamp=1"),
            ("SiteCount:7092", "SiteCount:0"), ("Updates:91 ", "Updates:90 "), ("SiteFailure:0", "SiteFailure:2"),
            ("rays=32", "rays=16"), ("sequence", "sequence2"), ("AFTERLIGHT_SITES ", "AFTERLIGHT_RGB "),
            ("submitted=120 valid=120", "submitted=120 valid=119"), ("selection_free=1", "selection_free=0"),
            ("51000,52000", "52000,51000"), ("point_shadow", "other"), ("opaque=0,0,0", "opaque=1,0,0"),
            ("AFTERLIGHT_DONE", "AFTERLIGHT_INVALID paused\nAFTERLIGHT_DONE"),
            ('"FullCascades": 0', '"FullCascades": 1'), ('"Count": 720', '"Count": 719')]:
            self.assertIn(old, raw)
            self.log.write_text(raw.replace(old, new, 1))
            with self.subTest(old=old), self.assertRaises(ValueError):
                cost.read_block(self.path, m, "live", "tour")
        self.log.write_text(raw)
        self.path.write_text(self.path.read_text().replace(",33,", ",34,"))
        with self.assertRaisesRegex(ValueError, "CSV"):
            cost.read_block(self.path, m, "live", "tour")
        block(self.path, m)
        self.path.with_suffix(".passes.json").write_text("{}")
        with self.assertRaisesRegex(ValueError, "pass report"):
            cost.read_block(self.path, m, "live", "tour")

    def test_zero_pair(self):
        m = cost.shared.zero_config(manifest())
        (self.root/"manifest.json").write_text(json.dumps(m))
        for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, m)):
            block(path, m, mode, route, i)
        result = cost.replay(self.root)
        self.assertEqual(result["results"]["tour"]["lookup"]["site_range"], [7033, 7152])
        self.assertEqual(result["results"]["idle"]["lookup"]["updates"], [32, 151])

    def test_cache_pair(self):
        for cache in ("zero", "frozen"):
            m = cost.shared.zero_config(dict(manifest("nocturne"), opaque="depth"), cache)
            (self.root/"manifest.json").write_text(json.dumps(m))
            for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, m)):
                block(path, m, mode, route, i)
            result = cost.replay(self.root)
            self.assertEqual(result["manifest"]["cache"], cache)
            self.assertEqual(result["results"]["tour"]["lookup"]["site_range"], [7033, 7152])
            log = self.root/"tour-0-0-off.log"
            log.write_text(log.read_text().replace(" cache="+cache, "", 1))
            with self.assertRaisesRegex(ValueError, "Unmatched site record"):
                cost.replay(self.root)

    def test_nested_demand(self):
        plain = cost.shared.zero_config(dict(manifest("nocturne"), opaque="depth"), "zero")
        m = dict(plain, demand_timing=True)
        for invalid in (dict(manifest(), demand_timing=True), dict(m, demand_timing=1), dict(m, demand_timing=False)):
            with self.assertRaises(ValueError):
                cost.check_manifest(invalid)
        (self.root/"manifest.json").write_text(json.dumps(m))
        for i, (route, mode, path) in enumerate(cost.shared.blocks(self.root, m)):
            block(path, m, mode, route, i)
        result = cost.replay(self.root)
        for route in m["routes"]:
            summary = result["results"][route]
            self.assertNotIn("surface_demand", summary["off"])
            self.assertEqual(summary["lookup"]["surface_demand"]["samples_ns"], [1000*i for i in range(33, 153)]*2)
            self.assertEqual(summary["lookup"]["surface_demand"]["stats_ms"]["mean"], .0925)
            self.assertNotIn("surface-demand", summary["lookup"]["passes"]["calls"])
            self.assertEqual(summary["lookup"]["passes"]["calls"]["opaque"], 240)
        path = self.root/"tour-0-1-lookup.csv"
        log = path.with_suffix(".log")
        with self.assertRaises(ValueError):
            cost.read_block(path, plain, "lookup", "tour")
        raw = log.read_text()
        for seq in (33, 62, 152):
            marker = json.dumps(dict(Name="surface-demand", Duration=1000*seq))+", "
            self.assertEqual(raw.count(marker), 1)
            for bad in ("", marker*2, marker.replace("surface-demand", "unknown"),
                        *(json.dumps(dict(Name="surface-demand", Duration=n))+", " for n in (0, True, 10000001))):
                log.write_text(raw.replace(marker, bad))
                with self.subTest(seq=seq, bad=bad), self.assertRaises(ValueError):
                    cost.read_block(path, m, "lookup", "tour")
        off = self.root/"tour-0-0-off.csv"
        log = off.with_suffix(".log")
        log.write_text(log.read_text().replace('{"Name": "combine"', marker+'{"Name": "combine"', 1))
        with self.assertRaises(ValueError):
            cost.read_block(off, m, "off", "tour")

    def test_frame_log_size(self):
        names = ["sky_visibility"]+["point_shadow"]*6+["opaque", "surface-demand", "combine", "blit"]
        raw = json.dumps([dict(Name=name, Duration=2**63-1) for name in names], separators=(",", ":"))
        line = "AFTERLIGHT_FRAME "+"a"*16+" "+((str(2**64-1)+" ")*5)+"opaque="+",".join([str(2**64-1)]*3)+" "+raw
        self.assertLessEqual(len(line.encode()), 1024)

    def test_package_identity_before_every_launch(self):
        with patch.object(cost.session, "Device") as device:
            device.installed.return_value = False
            with self.assertRaisesRegex(RuntimeError, "installed"):
                cost.read_block(self.path, manifest(), "off", "tour", device=device)
            device.short.assert_not_called()
