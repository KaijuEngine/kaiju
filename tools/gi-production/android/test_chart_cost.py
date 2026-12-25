"""Synthetic short blocks, no APK builds or phone interaction."""
import contextlib
import io
import json
import math
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import build
import chart_cost as cost
import session


def manifest(scene="gallery", mirror=False):
    return dict(cost.CONFIG, version="session-chartcost-"+"a"*32, package=session.BASE_PACKAGE,
                scene=scene, material_texels=mirror, apk_sha256="b"*64, archive="c"*64, os="12")


def block(m, mode="lookup", route="tour", index=0):
    token = f"{index:016x}"
    spec = session.request("short", mode, route, "chartcost", "6", token)
    lines = ["AFTERLIGHT_SESSION "+spec, "AFTERLIGHT_DIAGNOSTIC chartcost "+token,
             f"AFTERLIGHT_BUILD {m['version']} {token}", "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"]
    scene = m["scene"]
    faces, sites, images, headers = {"gallery": (276, 19132, 3, 2), "textured": (916, 19360, 4, 4),
                                    "nocturne": (36308, 112172, 3, 1)}[scene]
    on, mirror = int(mode == "lookup"), m["material_texels"]
    state = (f"GI={{Faces:{faces*on} Sites:{sites*on} Lights:0 CPUBytes:{on*28} GPUBytes:{on*36} UploadedBytes:0 "
             f"Skipped:0 Updates:{on} Fallback: Donors:0 RelativeError:0 Orders:0 FeedbackAge:0 Restored:false "
             "Applied:{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}")
    for tick in (20, 160):
        phase = tick-1 if route == "tour" else 0
        angle = math.radians(phase)
        x, z, stroke = .8*math.sin(angle), .8*math.cos(angle), 1.25*math.sin(angle*2)
        if scene == "nocturne":
            eye, lamp, filtered = f"{x},1.65,{4.1+z}", f"-.8,2.3,{1.1+stroke},16", 0
        else:
            eye, lamp, filtered = f"{x},1.55,{2.7+z}", f"-3,2.35,{2.1+stroke},12", tick*2
        groups = tick*10
        texels = (f"Enabled:true GPUBytes:2097152 Images:{images} CapturedBytes:{images*16384} Headers:{headers} "
                  f"ActiveGroups:{groups} ActiveSlots:{4*groups-filtered} ImageSlots:{filtered}" if mirror else
                  f"Enabled:false GPUBytes:256 Images:0 CapturedBytes:0 Headers:0 ActiveGroups:0 ActiveSlots:0 ImageSlots:{4*groups}")
        lines.append(f"AFTERLIGHT_COST {token} tick={tick} mode={mode} route={route} archive={m['archive']} "
                     f"faces={faces} driver=12345 raster=1280x720 geometry=Original shadows=1 texels={int(mirror)} "
                     f"pixels=false view={phase:064x} projection={'e'*64} eye={eye} lamp={lamp} "
                     f"cube={{Published:1 Faces:6 Overflow:0 Invalid:0 Bytes:3145728 Fallback:}} "
                     f"mirror={{{texels} Invalidations:0 Rejected:0}} {state}")
    lines.extend(f"Afterlight tick={t} mode={mode} route={route} receiver=charts {state}" for t in (10,60))
    ns = 30000000 + 500000*on
    rows = [f"# mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns={120*ns} "
            "timestamp_ns=52.083332 bits=48 gpu=Adreno (TM) 660", cost.COLUMNS]
    rows.extend(f"{i+34},{ns},{i+33},25000000,0,2000000,17000000,0,10000000" for i in range(120))
    lines.extend("AFTERLIGHT "+r for r in rows)
    passes = {name: dict(Count=n, NS=1200000000 if name == "opaque" else 200000000)
              for name, n in [("opaque",120), ("blit",120), ("point_shadow",720), ("combine",120)]}
    report = dict(Frames=120, ShadowPagesUpdated=0, ShadowDispatches=0, FullCascades=0,
                  Cached=0, Deferred=0, GPU=3000000000, PassNS=1800000000, Passes=passes)
    trace = ("0" * 120 if route == "idle" else "0"*90+"1"*30) if scene == "textured" else "1"*120
    sky = [0]*120
    if scene == "nocturne" and route == "tour":
        sky[29:32] = [51000, 52000, 53000]
        report["Passes"]["sky_visibility"] = dict(Count=3, NS=sum(sky))
        report["PassNS"] += sum(sky)
    lines.extend([f"AFTERLIGHT_COST_FRAMES {token} submitted=120 valid=120 selection_free={trace} "
                  "sky_visibility_ns="+",".join(map(str, sky)),
                  "AFTERLIGHT_PASSES "+json.dumps(report), "AFTERLIGHT_DONE "+token])
    return "\n".join(lines), spec, rows, report


class Tests(unittest.TestCase):
    def test_stock_selection(self):
        m = manifest("textured")
        candidate = dict(m, stock_selection=True)
        for scene, flag in [("textured", 1), ("gallery", True), ("nocturne", True)]:
            with self.assertRaises(ValueError):
                cost.check_manifest(dict(m, scene=scene, stock_selection=flag))
        for route in ("tour", "idle"):
            log, spec, _, _ = block(m, route=route)
            expected = log.split("selection_free=")[1][:120]
            proof = log.replace("selection_free="+expected, "selection_free="+"1"*120)
            args = (spec, "720p", "Surface Duo 2", m["version"])
            cost.validate(proof, *args, manifest=candidate)
            with self.assertRaises(ValueError):
                cost.validate(proof, *args, manifest=m)
            with self.assertRaises(ValueError):
                cost.validate(log, *args, manifest=candidate)
            with self.assertRaises(ValueError):
                cost.validate(proof.replace("selection_free=1", "selection_free=0"), *args, manifest=candidate)

    def test_sky(self):
        m = manifest("nocturne")
        log, spec, _, _ = block(m)
        for old, new in [("51000,52000,53000", "51000,52000,53001"),
                         ("51000,52000,53000,0", "51000,52000,0,53000"),
                         ('"Count": 3', '"Count": 2'), ("sky_visibility_ns=", "bad="),
                         ("sky_visibility\"", "extra_pass\"")]:
            with self.subTest(old=old):
                self.assertIn(old, log)
                with self.assertRaises(ValueError):
                    cost.validate(log.replace(old, new, 1), spec, "720p", "Surface Duo 2", m["version"], manifest=m)
        with tempfile.TemporaryDirectory() as root:
            folder = Path(root)
            (folder/"manifest.json").write_text(json.dumps(m))
            for i, (route, mode, path) in enumerate(cost.blocks(folder)):
                text, _, rows, report = block(m, mode, route, i)
                path.with_suffix(".log").write_text(text)
                path.write_text("\n".join(rows)+"\n")
                path.with_suffix(".passes.json").write_text(json.dumps(report))
            result = cost.replay(folder)
            self.assertEqual(result["controls"]["tour"]["sky_sequences"], (62, 63, 64))
            self.assertEqual(result["results"]["tour"]["off"]["absolute_ms"]["sky_visibility_ns"]["mean"], .0013)
            moving = folder/"tour-0-1-lookup.log"
            moving.write_text(moving.read_text().replace("51000,52000,53000,0", "0,51000,52000,53000"))
            with self.assertRaisesRegex(ValueError, "unmatched chart controls"):
                cost.replay(folder)

    def test_selection(self):
        marker = "AFTERLIGHT_COST_FRAMES test submitted=120 valid=120"
        full = marker+" selection_free="
        self.assertEqual(cost.check_selection(marker, marker, "gallery", "tour"), "1"*120)
        for scene, route, line in [
                ("textured", "tour", marker), ("nocturne", "idle", marker),
                ("gallery", "tour", full+"1"*119), ("nocturne", "tour", full+"0"+"1"*119),
                ("gallery", "idle", full+"2"*120), ("textured", "tour", full+"1"*120),
                ("textured", "idle", full+"0"*119+"1")]:
            with self.assertRaises(ValueError):
                cost.check_selection(line, marker, scene, route)

    def test_protocol(self):
        token = "a"*16
        info = f"package: name='{session.PACKAGE}' versionName='{manifest()['version']}'"
        self.assertEqual(session.apk_version(info, "chartcost"), manifest()["version"])
        for receiver in ("charts", "spatial", "temporal16"):
            with self.assertRaises(ValueError):
                session.apk_version(info, receiver)
        for action, mode, route, n in [("play","off","idle","6"), ("pixels","off","tour","6"),
                                       ("short","off","lamp","6"), ("short","lookup","tour","13"),
                                       ("short","live","tour","6"), ("long","off","tour","6")]:
            with self.assertRaises(ValueError):
                session.request(action, mode, route, "chartcost", n, token)
        with contextlib.redirect_stderr(io.StringIO()):
            for invalid in [[], ["--point-shadows","--verify-pixels"], ["--point-shadows","--uniform-maps"]]:
                with patch("sys.argv", ["build.py","session","--chart-cost",*invalid]), self.assertRaises(SystemExit):
                    build.main()
            with self.assertRaises(SystemExit):
                session.parse_args(["short", "--receiver","chartcost","--serial","test","--model","Surface Duo 2",
                                    "--apk","test.apk","--output","unused"])

    def test_fixtures(self):
        for scene in ("gallery", "textured", "nocturne"):
            for enabled in (True, False):
                m = manifest(scene, enabled)
                for mode in ("lookup", "off"):
                    for route in ("tour", "idle"):
                        log, spec, rows, report = block(m, mode, route)
                        self.assertEqual(cost.validate(log, spec, "720p", "Surface Duo 2", m["version"], manifest=m),
                                         (rows, report))

    def test_wrong_control(self):
        m = manifest()
        log, spec, _, _ = block(m)
        for bad in [dict(m, scene="textured"), dict(m, readback=True), dict(m, material_texels=True),
                    dict(m, archive="f"*64), dict(m, point_shadows=False), dict(m, version=m["version"]+"1")]:
            with self.assertRaises(ValueError):
                cost.validate(log, spec, "720p", "Surface Duo 2", m["version"], manifest=bad)
        for old, new in [("pixels=false","pixels=true"), ("geometry=Original","geometry=Shaded"),
                         ("driver=12345","driver=9999"), ("texels=0","texels=1"), ("lamp=-3","lamp=-2"),
                         ("eye=0","eye=9"), ("shadows=1","shadows=0"), ("Faces:6","Faces:5"),
                         ("ImageSlots:800","ImageSlots:0"), ("Enabled:false","Enabled:true"),
                         ("Updates:1","Updates:2"), ("Sites:19132","Sites:19131"), ("GPUBytes:36","GPUBytes:0"),
                         ("raster=1280x720","raster=640x360"), ("valid=120","valid=119"), ("point_shadow","light_offscreen"),
                         ('"Count": 720','"Count": 719'), ("Adreno (TM) 660","Other"), ("tick=10","tick=11"),
                         ("AFTERLIGHT_VIEW","AFTERLIGHT_PIXELS invalid\nAFTERLIGHT_VIEW")]:
            with self.subTest(old=old):
                self.assertIn(old, log)
                with self.assertRaises(ValueError):
                    cost.validate(log.replace(old, new, 1), spec, "720p", "Surface Duo 2", m["version"], manifest=m)

    def test_paired_replay(self):
        m = manifest("textured", True)
        with tempfile.TemporaryDirectory() as root:
            folder = Path(root)
            (folder/"manifest.json").write_text(json.dumps(m))
            for i, (route, mode, path) in enumerate(cost.blocks(folder)):
                log, _, rows, report = block(m, mode, route, i)
                path.with_suffix(".log").write_text(log)
                path.write_text("\n".join(rows)+"\n")
                path.with_suffix(".passes.json").write_text(json.dumps(report))
            self.assertEqual(i+1, 24)
            summary = cost.replay(folder)["results"]
            for route in ("tour","idle"):
                self.assertEqual(summary[route]["increment_ms"]["ns"]["p95"], .5)
                self.assertEqual(summary[route]["trial_mean_ms"], [.5,.5,.5])
                self.assertEqual(summary[route]["lookup"]["passes"]["calls"]["point_shadow"], 4320)
            moving = folder/"tour-0-1-lookup.log"
            saved = moving.read_text()
            moving.write_text(saved.replace("0"*90+"1"*30, "0"*89+"1"*30+"0"))
            with self.assertRaisesRegex(ValueError, "unmatched chart controls"):
                cost.replay(folder)
            moving.write_text(saved)
            path.with_suffix(".log").write_text(log.replace(f"{i:016x}", "0"*16))
            with self.assertRaisesRegex(ValueError,"Repeated launch"):
                cost.replay(folder)
            path.with_suffix(".log").write_text(log)
            path.write_text(path.read_text().replace("34,", "35,",1))
            with self.assertRaisesRegex(ValueError,"CSV"):
                cost.replay(folder)
