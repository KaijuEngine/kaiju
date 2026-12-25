"""Synthetic Android stationary records. No device, APK build or timing jobs."""
import contextlib
import copy
import io
import json
from pathlib import Path
import queue
import tempfile
import unittest
from unittest.mock import Mock, patch

import build
import chart_cost as cost
import chart_pixels as pixels
import session
import test_chart_cost as timing
import test_chart_pixels as images


def pixel_set(scene, option):
    data = images.fixture(scene)
    start = 20 if option == "reuse" else 10
    data.update(stationary=option, idle=[], version=f"session-charts-{start:032x}",
                apk_sha256=f"{start:064x}")
    for i, lines in enumerate(data["launches"]):
        src = {int(s.split("tick=")[1].split()[0]): s for s in lines if s.startswith("AFTERLIGHT_TOUR ")}
        original = lines[0].split(":")[-1]
        for idle in (True, False):
            token = f"{start+i+4*idle:016x}"
            out = [s.replace(original, token).replace(images.VERSION, data["version"]) for s in lines[:3]]
            if idle:
                out[0] = out[0].replace("pixels:", "play:").replace(":tour:", ":idle:")
                out.append(pixels.VIEW)
            for tick in pixels.receiver_pixels.ticks("charts") if idle else pixels.TICKS:
                if tick == 11:
                    out.append(pixels.VIEW)
                s = src[tick]
                if idle:
                    s = src[361].replace("tick=361", f"tick={tick}").split(" mirror=")[0]+" mirror="+s.split(" mirror=")[1]
                s = s.replace(original, token, 1)
                reason = pixels.decision_for(scene, option, idle, tick)
                out.append(s+f" stationary={option}:{reason}:{data['archive']}")
            out.append("")
            images.seal(out)
            if idle:
                data["idle"].append(out)
            else:
                lines[:] = out
    return data


def block(m, route, mode="off", index=0):
    raw, spec, rows, report = timing.block(m, mode, route, index)
    log, token, option = raw.splitlines(), spec.split(":")[-1], m["stationary"]
    idle = route == "idle"
    replace = idle and option == "reuse"
    witnesses, sky = [], []
    report.update(Passes={}, PassNS=0)
    for i in range(120):
        seq = 33+i
        result = pixels.decision_for(m["scene"], option, idle, seq)
        sky.append(52000 if result == "reject_batch" else 0)
        passes = [("sky_visibility", sky[-1])] if sky[-1] else []
        passes += [("point_shadow", 10000)]*6
        passes.append(("stationary-inputs", 500) if replace else ("opaque", 10000000))
        passes.extend([("combine", 1000000), ("blit", 80000)])
        for name, ns in passes:
            total = report["Passes"].setdefault(name, dict(Count=0, NS=0))
            total["Count"] += 1
            total["NS"] += ns
            report["PassNS"] += ns
        if replace:
            rows[i+2] = rows[i+2].removesuffix("10000000")+"0"
        trace = ",".join(f"{name}={ns}" for name, ns in passes)
        witnesses.append(f"AFTERLIGHT_SFRAME {token} {option} {seq} {result} "+trace)
    log[8:-3] = ["AFTERLIGHT "+r for r in rows]+witnesses
    log[-3] = (f"AFTERLIGHT_COST_FRAMES {token} submitted=120 valid=120 selection_free="+"1"*120+
               " sky_visibility_ns="+",".join(map(str, sky)))
    log[-2] = "AFTERLIGHT_PASSES "+json.dumps(report)
    return "\n".join(log), spec, rows, report


class Tests(unittest.TestCase):
    def test_proof_vs_reuse(self):
        for scene in pixels.SCENES:
            baseline = pixel_set(scene, "proof")
            self.assertEqual(pixels.verify(baseline)["idle_per_launch"], 12)
            candidate = dict(pixel_set(scene, "reuse"), redraw=baseline)
            self.assertEqual(pixels.verify(candidate)["redraw_equal"], 1500)

    def test_bad_images(self):
        data = dict(pixel_set("gallery", "reuse"), redraw=pixel_set("gallery", "proof"))
        for key, old, new in [("idle", "reuse:reused", "reuse:globals"),
                             ("launches", "reuse:globals", "reuse:reused"),
                             ("launches", "reuse:globals", "proof:globals"),
                             ("idle", "reuse:reused:", "reuse:reused:0"),
                             ("idle", "sum=", "sum=1")]:
            bad = copy.deepcopy(data)
            lines = bad[key][0]
            j = 4 if key == "idle" else 3
            self.assertIn(old, lines[j])
            lines[j] = lines[j].replace(old, new)
            images.seal(lines)
            with self.assertRaises(ValueError):
                pixels.verify(bad)
        # Every placement digest is stable within reuse, yet differs from
        # the independent redraw. A self-consistency check alone would pass.
        lines = data["idle"][2]
        for i in range(4, len(lines)-1):
            lines[i] = lines[i].replace("rgb=0", "rgb=1")
        images.seal(lines)
        with self.assertRaisesRegex(ValueError, "forced redraw"):
            pixels.verify(data)

    def test_capture_idle(self):
        data = pixel_set("gallery", "proof")
        raw = data["idle"][0]
        spec = raw[0].split()[1]
        q = queue.Queue()
        session.pump(io.StringIO("\n".join(raw)), spec, q)
        device = Mock(version=data["version"])
        device.launch_stream.return_value = contextlib.nullcontext(("123", spec, q))
        device.pid.return_value = "123"
        lines = []
        pixels.capture_idle(device, "off", lines, lambda *a, **k: pixels.read_launch(
            *a, scene="gallery", archive=data["archive"], stationary="proof", **k))
        self.assertEqual(raw, lines)

    def test_mutable_chart_scope(self):
        for scene, mode, route in [("gallery", "lookup", "tour"), ("nocturne", "off", "tour"),
                                   ("nocturne", "lookup", "idle"), ("nocturne", "lookup", "tour")]:
            m = dict(timing.manifest(scene), stationary="reuse")
            raw, spec, _, _ = block(m, route, mode)
            marked = "reused" if route == "idle" else "globals"
            changed = raw.replace(" 146 "+marked+" ", " 146 reject_mutable_chart ", 1)
            self.assertIn(" 146 reject_mutable_chart ", changed)
            with self.assertRaises(ValueError):
                cost.validate(changed, spec, "720p", "Surface Duo 2", m["version"], manifest=m)
            changed = changed.replace(" 147 "+marked+" ", " 147 cold ", 1)
            if scene == "nocturne" and mode == "lookup" and route == "tour":
                cost.validate(changed, spec, "720p", "Surface Duo 2", m["version"], manifest=m)
                with self.assertRaises(ValueError):
                    cost.validate(changed.replace(" 147 cold ", " 147 reused "), spec, "720p", "Surface Duo 2",
                                  m["version"], manifest=m)
            else:
                with self.assertRaises(ValueError):
                    cost.validate(changed, spec, "720p", "Surface Duo 2", m["version"], manifest=m)

    def test_paired_timing(self):
        for scene in pixels.SCENES:
            for option in ("proof", "reuse"):
                m = dict(timing.manifest(scene, True), stationary=option)
                if scene == "textured":
                    m["stock_selection"] = True
                with tempfile.TemporaryDirectory() as root:
                    folder = Path(root)
                    (folder/"manifest.json").write_text(json.dumps(m))
                    for i, (route, mode, path) in enumerate(cost.blocks(folder)):
                        log, _, rows, report = block(m, route, mode, i)
                        path.write_text("\n".join(rows)+"\n")
                        path.with_suffix(".log").write_text(log)
                        path.with_suffix(".passes.json").write_text(json.dumps(report))
                    result = cost.replay(folder)
                    for route in ("idle", "tour"):
                        replace = route == "idle" and option == "reuse"
                        calls = result["results"][route]["off"]["passes"]["calls"]
                        self.assertEqual(calls.get("opaque", 0), 0 if replace else 720)
                        self.assertEqual(calls.get("stationary-inputs", 0), 720 if replace else 0)
                        self.assertEqual(calls["point_shadow"], 4320)

    def test_bad_timing(self):
        m = dict(timing.manifest(), stationary="reuse")
        for route, old, new in [
            ("idle", " 33 reused", " 33 hit"), ("idle", " 33 reused", " 34 reused"),
            ("idle", "stationary-inputs=500", "opaque=500"),
            ("idle", "stationary-inputs=500", "stationary-inputs=0"),
            ("idle", "stationary-inputs=500", "stationary-inputs=501"),
            ("idle", "17000000,0,0", "17000000,0,500"),
            ("tour", " 33 globals", " 33 reused"), ("tour", "opaque=10000000", "opaque=0"),
            ("tour", "opaque=10000000", "stationary-inputs=10000000"),
            ("tour", "point_shadow=10000", "combine=10000"), ("tour", "submitted=120", "submitted=119")]:
            log, spec, _, _ = block(m, route)
            self.assertIn(old, log)
            with self.assertRaises(ValueError):
                cost.validate(log.replace(old, new, 1), spec, "720p", "Surface Duo 2", m["version"], manifest=m)
        with self.assertRaises(ValueError):
            cost.validate(log, spec, "720p", "Surface Duo 2", m["version"], manifest=timing.manifest())
        log, spec, _, _ = timing.block(timing.manifest())
        with self.assertRaises(ValueError):
            cost.validate(log, spec, "720p", "Surface Duo 2", m["version"], manifest=m)

    def test_invalid_build_switches(self):
        for args in [[], ["--charts"], ["--charts", "--point-shadows", "--chart-compute"], ["--temporal16"]]:
            with patch("sys.argv", ["build.py", "session", "--stationary", "reuse", *args]), \
                    contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                build.main()


if __name__ == "__main__":
    unittest.main()
