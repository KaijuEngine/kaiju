"""Synthetic wire records for the chart tour. No device or timing results."""
import contextlib
import hashlib
import io
import json
import math
from pathlib import Path
import queue
import tempfile
import unittest
from unittest.mock import Mock, patch

import chart_pixels as chart
import session

VERSION = "session-charts-"+"a"*32


def seal(lines):
    data = "".join(s+"\n" for s in lines if s.startswith("AFTERLIGHT_TOUR "))
    lines[-1] = f"AFTERLIGHT_TOUR_END {lines[0].split(':')[-1]} {hashlib.sha256(data.encode()).hexdigest()}"


def fixture(scene="gallery"):
    faces, sites, images, headers = {"gallery": (276, 19132, 3, 2), "textured": (916, 19360, 4, 4),
                                    "nocturne": (36308, 112172, 3, 1)}[scene]
    launches = []
    for i, mode in enumerate(("off", "live", "lookup", "off"), 1):
        token = str(i)*16
        lines = [f"AFTERLIGHT_SESSION pixels:{mode}:tour:charts:6:{token}",
                 f"AFTERLIGHT_DIAGNOSTIC charts {token}", f"AFTERLIGHT_BUILD {VERSION} {token}"]
        on = int(mode != "off")
        state = (f"GI={{Faces:{on*faces} Sites:{on*sites} Lights:0 CPUBytes:{on*10} GPUBytes:{on*14} UploadedBytes:0 "
                 f"Skipped:0 Updates:{on} Fallback: Donors:0 RelativeError:0 Orders:0 FeedbackAge:0 Restored:false "
                 "Applied:{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}")
        for tick in range(10, 373):
            if tick == 11:
                lines.append("AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720")
            phase = (tick-1) % 360
            angle = math.radians(phase)
            lit = int(phase < 324)
            x, z, stroke = .8*math.sin(angle), .8*math.cos(angle), 1.25*math.sin(angle*2)
            if scene == "nocturne":
                eye, lamp, sampled = f"{x},1.65,{4.1+z}", f"-0.8,2.3,{1.1+stroke},{lit*16}", 0
            else:
                eye, lamp, sampled = f"{x},1.55,{2.7+z}", f"-3,2.35,{2.1+stroke},{lit*12}", tick*2
            groups = tick*10
            marker = int(mode == "lookup")*1000
            lines.append(f"AFTERLIGHT_TOUR {token} tick={tick} mode={mode} rgb={phase+marker:064x} "
                         f"view={phase:064x} projection={'f'*64} eye={eye} lamp={lamp} sum={120000+phase+marker} {state} "
                         f"cube={lit},{lit*6},3145728 mirror=2097152,{images*16384},{images},{headers},"
                         f"{groups},{groups*4-sampled},{sampled}")
        lines.append("")
        seal(lines)
        launches.append(lines)
    return dict(format="afterlight-chart-tour-v1", scene=scene, model="Surface Duo 2", package=session.BASE_PACKAGE,
                apk_sha256="b"*64, archive="c"*64, version=VERSION, launches=launches)


class Tests(unittest.TestCase):
    def test_ordinary(self):
        for scene in ("gallery", "textured", "nocturne"):
            data = fixture(scene)
            with self.assertRaises(ValueError):
                chart.verify(dict(data, format=chart.FORMAT+"-ordinary"))
            for lines in data["launches"]:
                for i, line in enumerate(lines):
                    if line.startswith("AFTERLIGHT_TOUR "):
                        prefix, counters = line.rsplit("mirror=", 1)
                        reads = int(counters.split(",")[4])*4
                        lines[i] = prefix + f"mirror=64,0,0,0,0,0,{reads}"
                seal(lines)
            with self.assertRaises(ValueError):
                chart.verify(data)
            data["format"] += "-ordinary"
            result = chart.verify(data)
            self.assertEqual(result["mirrored_slots"], 0)
            self.assertEqual(result["filtered_slots"], 372*40)
            for counts in [(64,0,0,0,0,0,4), (64,0,0,0,0,0,11), (64,0,0,0,0,1,8),
                           (2097152,0,0,0,0,0,8), (0,0,0,0,0,0,8)]:
                with self.assertRaises(ValueError):
                    chart.check_mirror(scene, 11, counts, (0,0,4), True)

    def test_requests(self):
        token = "f"*16
        for mode in ("live", "lookup", "off"):
            self.assertEqual(session.request("pixels", mode, "tour", "charts", "6", token),
                             f"pixels:{mode}:tour:charts:6:{token}")
        for action, mode, route, n in [("play", "off", "tour", "6"), ("long", "off", "tour", "6"),
                                       ("short", "live", "tour", "6"), ("pixels", "live", "idle", "6"),
                                       ("pixels", "shared", "tour", "6"), ("pixels", "off", "tour", "13")]:
            with self.assertRaises(ValueError):
                session.request(action, mode, route, "charts", n, token)

    def test_scenes(self):
        for scene in ("gallery", "textured", "nocturne"):
            result = chart.verify(fixture(scene))
            self.assertEqual(result["samples_per_launch"], 363)
            self.assertEqual((result["powered"], result["blackout"]), (327, 36))
            self.assertEqual(result["placement_positive"], 363)
            self.assertEqual(result["min_rgb_sum_increase"], 1000)
            self.assertEqual(result["filtered_slots"] == 0, scene == "nocturne")
            hashes = result["stream_sha256"]
            self.assertEqual(hashes["off"], hashes["live"])
            self.assertEqual(hashes["off"], hashes["repeat_off"])
            self.assertNotEqual(hashes["off"], hashes["lookup"])

    def test_identity(self):
        d = fixture()
        launches = d["launches"]
        for mistake in [dict(scene="textured"), dict(version="session-temporal16-"+"a"*32),
                        dict(apk_sha256="a"*63), dict(archive="g"*64), dict(model="unknown"),
                        dict(launches=launches[:3]), dict(launches=launches[:3]+[launches[0]]),
                        dict(capture_error="RuntimeError")]:
            with self.assertRaises(ValueError):
                chart.verify(dict(d, **mistake))
        lines = launches[0]
        for bad in [lines[1:], lines[:-1], lines[:-1]+[lines[-1][:-1]],
                    lines[:6]+["AFTERLIGHT_INVALID paused"]+lines[7:],
                    [lines[0].replace("pixels", "play")]+lines[1:]]:
            with self.assertRaises(ValueError):
                chart.read_launch(bad, "off", VERSION, "gallery")

    def test_bad_samples_even_with_matching_stream_hash(self):
        d = fixture("nocturne")
        for i, tick, old, new in [
            (0, 15, "CPUBytes:0", "CPUBytes:8"), (1, 20, "Sites:112172", "Sites:112171"),
            (1, 35, "Faces:36308", "Faces:36307"), (1, 45, "UploadedBytes:0", "UploadedBytes:9"),
            (1, 50, "Updates:1", "Updates:2"), (1, 52, "Fallback: ", "Fallback:failed "),
            (2, 80, "lamp=-0.8", "lamp=-3"), (2, 80, "1.65,", "1.55,"),
            (0, 90, "tick=90", "tick=91"), (0, 150, "mirror=2097152", "mirror=2097153"),
            (0, 160, "49152,3,1", "49152,3,2"), (0, 200, ",2000,8000,0", ",2000,7999,1"),
            (0, 210, ",2100,8400,0", ",2090,8360,0"), (0, 324, "cube=1,6", "cube=1,5"),
            (0, 325, "cube=0,0", "cube=1,6"), (0, 350, "3145728", "0"),
            (0, 360, ",0 sum=", ",16 sum="), (0, 361, ",16 sum=", ",0 sum="),
            (0, 370, "projection=f", "projection=e"), (0, 371, "view=0", "view=1"),
        ]:
            with self.subTest(tick=tick, old=old):
                lines = d["launches"][i].copy()
                index = tick-10+4
                self.assertIn(old, lines[index])
                lines[index] = lines[index].replace(old, new)
                seal(lines)
                with self.assertRaises(ValueError):
                    chart.read_launch(lines, chart.ARMS[i], VERSION, "nocturne")

    def test_all_mismatches(self):
        d = fixture()
        for i, tick, old, new in [(1, 90, "rgb=0", "rgb=1"), (2, 325, "sum=121324", "sum=120324"),
                                  (3, 372, "rgb=0", "rgb=2")]:
            lines = d["launches"][i]
            j = tick-10+4
            self.assertIn(old, lines[j])
            lines[j] = lines[j].replace(old, new)
            seal(lines)
        with self.assertRaisesRegex(ValueError, r'zero": \[90\].*repeat_off": \[372\].*placement": \[325\].*wrap": \[\[3, 372\]\]'):
            chart.verify(d)

    def test_capture_and_replay(self):
        d = fixture("textured")
        launches = iter(d["launches"])

        @contextlib.contextmanager
        def stream(action, mode, route):
            lines = next(launches)
            messages = queue.Queue()
            session.pump(io.StringIO("\n".join(lines)), lines[0].split()[1], messages)
            yield "123", lines[0].split()[1], messages

        device = Mock(version=VERSION, archive=d["archive"], digest=d["apk_sha256"], launch_stream=stream)
        device.pid.return_value = "123"
        with tempfile.TemporaryDirectory() as root, patch.object(session, "Device", return_value=device) as mock:
            path = Path(root)/"stream.json"
            with contextlib.redirect_stdout(io.StringIO()) as capture:
                chart.main(["--output", str(path), "--scene", "Textured", "--serial", "test",
                            "--sdk", root, "--apk", "test.apk"])
            self.assertEqual(json.loads(path.read_text())["launches"], d["launches"])
            self.assertEqual(device.installed.call_count, 4)
            with contextlib.redirect_stdout(io.StringIO()) as replay:
                chart.main(["--replay", str(path)])
            self.assertEqual(capture.getvalue(), replay.getvalue())
            mock.assert_called_once()
