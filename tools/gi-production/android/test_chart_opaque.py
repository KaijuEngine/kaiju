"""Synthetic moving and timed opaque controls, including the pre-interval submission."""
import contextlib
import copy
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import build
import chart_cost as cost
import chart_pixels as pixels
import test_chart_cost as timing
import test_chart_pixels as images
import test_chart_stationary as stationary


def totals(scene, option, n):
    count = {"gallery": 4, "textured": 5, "nocturne": 2}[scene]
    return f"{n} 0 0" if option == "depth" else f"0 {count} {n}"


def candidate(scene, option):
    data = images.fixture(scene)
    data.update(opaque=option, version="session-charts-"+"b"*32, apk_sha256="a"*64)
    for i, lines in enumerate(data["launches"]):
        old = lines[0].split(":")[-1]
        new = f"{50+i:016x}"
        for j, line in enumerate(lines):
            if line.startswith("AFTERLIGHT_TOUR "):
                tick = int(line.split("tick=")[1].split()[0])
                counters = totals(scene, option, tick-9).replace(" ", ":")
                line += f" opaque={option}:{counters}:{data['archive']}"
            lines[j] = line.replace(old, new, 1).replace(images.VERSION, data["version"])
        images.seal(lines)
    return data


def block(m, route, mode="off", index=0):
    log, spec, rows, report = stationary.block(dict(m, stationary="proof"), route, mode, index)
    option = m["opaque"]
    token = spec.split(":")[-1]
    prefix = f"AFTERLIGHT_OFRAME {token} {option}"
    lines = []
    for line in log.splitlines():
        if line.startswith("AFTERLIGHT_SFRAME "):
            seq = int(line.split()[3])
            if seq == 33:
                lines.append(f"{prefix} 32 "+totals(m["scene"], option, 30))
            line = f"{prefix} {seq} "+totals(m["scene"], option, seq-2)+" "+line.split()[-1]
        lines.append(line)
    return "\n".join(lines), spec, rows, report


class Tests(unittest.TestCase):
    def test_both_paths_and_baseline(self):
        for scene in pixels.SCENES:
            for option in ("depth", "replacement"):
                data = candidate(scene, option)
                result = pixels.verify(dict(data, baseline=images.fixture(scene)))
                self.assertEqual(result["baseline_equal"], 1452)
                self.assertEqual(len(result["witnesses"]), 4)
                for witness in result["witnesses"].values():
                    self.assertEqual((witness["first"], witness["last"]), (1, 363))

    def test_invalid_images(self):
        for option, old, new in (
                ("depth", "depth:1:0:0:", "depth:0:0:0:"),
                ("depth", "depth:363:0:0:", "depth:362:0:0:"),
                ("depth", "depth:300:0:0:", "depth:300:4:1:"),
                ("replacement", "replacement:0:4:1:", "replacement:0:3:1:"),
                ("replacement", "replacement:0:4:2:", "replacement:0:4:4:"),
                ("replacement", "replacement:0:4:3:", "replacement:0:4:3:b"),
                ("replacement", "replacement:0:4:7:", "replacement:1:4:7:")):
            data = candidate("gallery", option)
            lines = data["launches"][0]
            i = next(i for i, s in enumerate(lines) if old in s)
            lines[i] = lines[i].replace(old, new)
            images.seal(lines)
            with self.assertRaises(ValueError):
                pixels.verify(data)
        data = candidate("gallery", "depth")
        for bad in (dict(data, stationary="proof"), dict(data, chart_compute=True), dict(data, opaque=None), dict(data, opaque="replacement"),
                    dict(images.fixture(), opaque="depth"), dict(data, baseline=copy.deepcopy(data))):
            with self.assertRaises(ValueError):
                pixels.verify(bad)
        # A stable, brighter placement still fails if it differs from ordinary.
        lines = data["launches"][2]
        lines[80] = lines[80].replace("rgb=0", "rgb=1")
        images.seal(lines)
        pixels.verify(data)
        with self.assertRaisesRegex(ValueError, "baseline mismatch"):
            pixels.verify(dict(data, baseline=images.fixture()))

    def test_paired_timing(self):
        for scene in pixels.SCENES:
            for option in ("depth", "replacement"):
                m = dict(timing.manifest(scene, True), opaque=option)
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
                        witness = result["controls"][route]["opaque"]
                        self.assertEqual((witness["boundary"], witness["last"], witness["frames"]), (30, 150, 120))
                        calls = result["results"][route]["lookup"]["passes"]["calls"]
                        self.assertEqual((calls["opaque"], calls["point_shadow"]), (720, 4320))

    def test_bad_timing(self):
        for option, old, new in (
                ("depth", "depth 32 30 0 0", "depth 32 31 0 0"),
                ("depth", "depth 32 30 0 0", "depth 33 30 0 0"),
                ("depth", "depth 33 31 0 0", "depth 33 30 0 0"),
                ("depth", "depth 152 150 0 0", "depth 152 151 0 0"),
                ("depth", "depth 98 96 0 0", "depth 98 96 4 0"),
                ("depth", "opaque=10000000", "opaque=0"),
                ("replacement", "replacement 110 0 4 108", "replacement 110 0 4 107"),
                ("replacement", "replacement 91 0 4 89", "replacement 91 0 0 89"),
                ("replacement", "replacement 34 0 4 32", "depth 34 0 4 32"),
                ("replacement", "point_shadow=10000", "combine=10000"),
                ("replacement", "selection_free=1", "selection_free=0")):
            m = dict(timing.manifest(), opaque=option)
            log, spec, _, _ = block(m, "tour")
            self.assertIn(old, log)
            with self.assertRaises(ValueError):
                cost.validate(log.replace(old, new, 1), spec, "720p", "Surface Duo 2", m["version"], manifest=m)
        for bad in (dict(m, stationary="proof"), dict(m, chart_compute=True), dict(m, opaque=None), timing.manifest()):
            with self.assertRaises(ValueError):
                cost.validate(log, spec, "720p", "Surface Duo 2", m["version"], manifest=bad)
        log, spec, _, _ = timing.block(m)
        with self.assertRaises(ValueError):
            cost.validate(log, spec, "720p", "Surface Duo 2", m["version"], manifest=m)

    def test_invalid_switches(self):
        for args in (["--opaque-depth", "--opaque-replacement"], ["--opaque-depth", "--stationary", "proof"],
                     ["--opaque-replacement", "--stationary", "reuse"]):
            for main in (pixels.main, cost.main):
                with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                    main(["--replay", "unused", *args])
        for args in (["--opaque-depth", "--opaque-replacement"], ["--opaque-depth", "--stationary", "reuse"],
                     ["--opaque-depth", "--chart-compute"], ["--opaque-replacement", "--chart-compute"]):
            with patch("sys.argv", ["build.py", "session", "--charts", "--point-shadows", *args]), \
                    contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                build.main()


if __name__ == "__main__":
    unittest.main()
