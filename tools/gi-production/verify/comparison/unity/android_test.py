"""Offline tests for the Android project settings conversion and evidence checks."""
import csv
from contextlib import redirect_stdout
import io
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch
from xml.etree import ElementTree

import numpy as np

import android


def gallery():
    return dict(objects=[dict(name="Partition", position=[0, 1, 0])],
                frames=[dict(position=[0, 1, i/360], rotation=[-8, 155 if i == 220 else 0, 0],
                             lamp=[-3, 2, 1+i/360], power=12 if i < 324 else 0) for i in range(360)])


def header(route, mode, action, token):
    return dict(player=android.PACKAGE, version="6000.7.1f1", route=route, mode=mode, token=token,
                action=action, graphics="Vulkan", quality="Medium", pipeline="PC_RPAsset",
                width=1280, height=720, device="Microsoft Surface Duo 2", gpu="mock", driver="sample",
                backend="compute", format="R8G8B8A8_SRGB", firstFrame=7, windowWidth=1892, windowHeight=1344,
                frequency=1000000, targetRate=90, multi=True, patches=True, build="offline",
                presented=169 if action == "measure" else android.TICKS[route][-1], observer=action != "measure")


def write_start(session, run):
    intent = ":".join(run[k] for k in ("action", "route", "mode", "token"))
    (session/"started.txt").write_text(f"16 AFTERLIGHT_ANDROID {run['token']} start {intent} "
                                       f"Vulkan mock backend=compute build=offline")


class AndroidTests(unittest.TestCase):
    def setUp(self):
        folder = TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.out = Path(folder.name)

    def test_quality(self):
        guid = "4b83569d67af61e458304325a23e5dfd"
        quality = ("  m_CurrentQuality: 1\n    name: Mobile\n    excludedTargetPlatforms:\n    - Standalone\n"
                   "    name: PC\n    customRenderPipeline: {fileID: 11400000, guid: " + guid + ", type: 2}\n"
                   "    excludedTargetPlatforms:\n    - Android\n    - iPhone\n    Android: 0\n    AndroidXR: 0\n")
        converted = android.pc_quality(quality, guid)
        self.assertIn("    Android: 1\n    AndroidXR: 0", converted)
        self.assertIn("    - Android\n    - Standalone", converted)
        with self.assertRaises(ValueError):
            android.pc_quality(converted, guid)
        with self.assertRaises(ValueError):
            android.pc_quality(quality, "a"*32)
        roots = ElementTree.fromstring(android.LINK)
        self.assertEqual(len(roots.findall("assembly/type")), 3)
        self.assertEqual(len(list(android.sessions(False))), 30)
        self.assertEqual(len(list(android.sessions(True))), 34)

    def test_frame_witnesses(self):
        run = header("tour", "on", "capture", "a"*16)
        scene = gallery()
        self.assertGreater(android.expected_pose(scene, "tour", 221, False)[4], 0)
        self.assertEqual(android.expected_pose(scene, "tour", 325, False)[9], 0)
        self.assertEqual(android.expected_pose(scene, "tour", 361, False)[9], 12)
        self.assertEqual([android.expected_pose(scene, "door", i, False)[10] for i in (40, 41, 80, 81, 121)],
                         [1, 11, 11, 1, 11])
        rows = [[i, 6+i, i*1000, 6+i, True, *android.expected_pose(scene, "tour", i, False)]
                for i in range(1, 373)]

        def write():
            with (self.out / "frames.csv").open("w", encoding="utf8", newline="") as f:
                writer = csv.writer(f)
                writer.writerow("tick,frame,host_ticks,graph,active,x,y,z,fx,fy,fz,lx,ly,lz,power,partition".split(","))
                writer.writerows(rows)

        write()
        android.check_frames(self.out, run, scene)
        for column, value in [(0, 9), (1, 154), (2, 10), (3, 0), (4, False), (5, 12), (14, 0)]:
            old = rows[9][column]
            rows[9][column] = value
            write()
            with self.assertRaises(ValueError):
                android.check_frames(self.out, run, scene)
            rows[9][column] = old

    def test_readback(self):
        for suffix, dtype in [(".rgba8", "u1"), (".rgba16", "<f2")]:
            path = self.out / ("sample" + suffix)
            data = np.zeros((720, 1280, 4), dtype=dtype)
            data[0, 0] = [2, 3, 4, 5]
            data.tofile(path)
            rgb = android.read_image(path)
            self.assertEqual(rgb[-1, 0].tolist(), [2, 3, 4])
            if suffix == ".rgba16":
                data[0, 0, 0] = np.nan
                data.tofile(path)
                with self.assertRaises(ValueError):
                    android.read_image(path)

    def test_timing(self):
        for route, trial, slot, mode in android.player.blocks():
            session = self.out / f"{route}-{trial}-{slot}-{mode}"
            session.mkdir()
            run = header(route, mode, "measure", "a"*16)
            write_start(session, run)
            (session / "done.json").write_text(json.dumps(run), encoding="utf8")
            with (session / "timing.csv").open("w", encoding="utf8") as f:
                f.write(f"# route={route} shared={mode == 'on'} graphics=Vulkan size=1280x720 "
                        "version=6000.7.1f1 frequency=1000000 timings=True\n"
                        "tick,host_ticks,latest_start,latest_cpu_ms,latest_gpu_ms\n")
                for i in range(34, 154):
                    f.write(f"{i},{2000 if mode == 'on' else 1000},1,1,0\n")
            intent = f"measure:{route}:{mode}:" + "a"*16
            _, result = android.check_session(session, gallery(), intent)
            self.assertEqual(result["zero_gpu"], 120)
            self.assertEqual(result["repeated_polls"], 119)
        for summary in android.summarize(self.out).values():
            self.assertEqual(summary["pairs"], 720)
            self.assertEqual(summary["trial_means"], [1, 1, 1])
            self.assertEqual(summary["p95"], 1)
        with self.assertRaises(ValueError):
            android.check_session(session, gallery(), intent[:-1] + "b")
        (session / "extra.rgba8").touch()
        with self.assertRaises(ValueError):
            android.check_session(session, gallery(), intent)

    def test_paired_capture_replay(self):
        scene = gallery()
        inputs = self.out / "Assets/Inputs"
        inputs.mkdir(parents=True)
        (inputs / "Gallery.json").write_text(json.dumps(scene))
        (inputs / "manifest.json").write_text(json.dumps(
            {"outputs": {"Gallery.json": android.digest(inputs / "Gallery.json")}}))
        (self.out / "Android").mkdir()
        (self.out / "Android/Afterlight.apk").write_bytes(b"fixture")
        out = self.out / "observations"
        with redirect_stdout(io.StringIO()):
            android.plan(self.out, out, False)
        plan = json.loads((out / "plan.json").read_bytes())
        for spec in plan["sessions"][:6]:
            action, route, mode, token = spec["intent"].split(":")
            session = out / spec["name"]
            session.mkdir()
            run = header(route, mode, action, token)
            write_start(session, run)
            (session / "done.json").write_text(json.dumps(run))
            with (session / "frames.csv").open("w", newline="") as f:
                writer = csv.writer(f)
                writer.writerow("tick,frame,host_ticks,graph,active,x,y,z,fx,fy,fz,lx,ly,lz,power,partition".split(","))
                for i in range(1, run["presented"]+1):
                    writer.writerow([i, i+6, 1000*i, i+6, mode == "on",
                                     *android.expected_pose(scene, route, i, False)])
            for i in android.TICKS[route]:
                if route == "tour":
                    value = 0 if 325 <= i < 361 else ((i-1) % 360)+1
                elif route == "door":
                    value = 2 if 41 <= i <= 80 or i >= 121 else 1
                else:
                    value = 100
                if mode == "on" and not (route == "door" and i <= 40):
                    value += 30
                (session / f"{i:03}.rgba8").write_text(str(value))

        # Actual full-size decoding is covered separately. Keep this fixture small.
        def sample(path):
            return np.array([0, float(path.read_text())], dtype=np.float32)

        with patch.object(android, "read_image", sample):
            result = android.replay(out, captures_only=True)
            self.assertEqual(result["capture-door-added"][10], 0)
            self.assertEqual(result["capture-tour-added"][325], 15)
            (out / "capture-tour-on/160.rgba8").write_text("160")
            with self.assertRaisesRegex(ValueError, "positive GI"):
                android.replay(out, captures_only=True)


if __name__ == "__main__":
    unittest.main()
