"""Offline tests. Build representative wire records from three saved controls."""
import csv
import hashlib
import io
import math
from pathlib import Path
import queue
import re
import unittest
import zipfile

import session
import tour_pixels as tour

EVIDENCE = Path(__file__).resolve().parents[3] / "docs/research/gi/p1"
VERSION = "session-temporal16-"+"1"*32


def seal(lines):
    stream = "".join(line+"\n" for line in lines if line.startswith("AFTERLIGHT_TOUR "))
    lines[-1] = "AFTERLIGHT_TOUR_END "+lines[0].split(":")[-1]+" "+hashlib.sha256(stream.encode()).hexdigest()


def fixture():
    # PNG digests and synthetic RGB totals exercise the comparison logic.
    # These are not phone captures.
    with zipfile.ZipFile(EVIDENCE / "resume-r3.zip") as z:
        images = {path: sha for sha, path in
                  (s.split() for s in z.read("images/tour/sha256.txt").decode().splitlines())}
    with zipfile.ZipFile(EVIDENCE / "resume-mobile.zip") as z:
        state = {}
        for mode in ("off", "shared"):
            path = next(p for p in z.namelist() if p.startswith("short/tour-") and p.endswith("-"+mode+".log"))
            state[mode] = next(s.split(" GI=")[1] for s in z.read(path).decode().splitlines()
                               if s.startswith("Afterlight tick=60 "))
    with (EVIDENCE / "donor-audit.csv").open() as f:
        audit = {int(row["tick"]): row for row in csv.DictReader(f)}
    launches = []
    for i, mode in enumerate(("off", "shared", "shared", "off"), 1):
        token = str(i)*16
        spec = f"pixels:{mode}:tour:temporal16:6:{token}"
        lines = [f"AFTERLIGHT_SESSION {spec}", f"AFTERLIGHT_DIAGNOSTIC temporal16 {token}",
                 f"AFTERLIGHT_BUILD {VERSION} {token}"]
        for tick in range(10, 373):
            if tick == 11:
                lines.append("AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720")
            rgb = images[f"{mode}/{tick:03d}.png"]
            phase = math.radians((tick-1) % 360)
            eye = f"{.8*math.sin(phase):g},1.55,{3.5-.8*(1-math.cos(phase)):.7g}"
            lamp = f"-3,2.35,{2.1+1.25*math.sin(2*phase):.7g},{int(audit[tick]['lights'])*12}"
            view = hashlib.sha256(eye.encode()).hexdigest()
            gi = state[mode]
            total = 130000000
            if mode == "shared":
                total += int(audit[tick]["lights"])*2000000
                gi = re.sub(r"Updates:\d+", "Updates:"+audit[tick]["updates"], gi)
                gi = gi.replace("Lights:1", "Lights:"+audit[tick]["lights"])
            lines.append(f"AFTERLIGHT_TOUR {token} tick={tick} mode={mode} rgb={rgb} "
                         f"view={view} projection={'f'*64} eye={eye} lamp={lamp} sum={total} GI={gi}")
        lines.append("")
        seal(lines)
        launches.append(lines)
    return dict(format="afterlight-tour-v1", model="Surface Duo 2", package=session.BASE_PACKAGE,
                apk_sha256="a"*64, archive="b"*64, version=VERSION, launches=launches)


class Tests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.saved = fixture()

    def test_replay(self):
        result = tour.verify(self.saved)
        self.assertEqual(result["lit_positive"], 327)
        self.assertEqual(result["blackout_equal"], 36)
        self.assertEqual(result["min_rgb_sum_increase"], 2000000)
        self.assertNotEqual(result["stream_sha256"]["off"], result["stream_sha256"]["shared"])

    def test_restrict_launch(self):
        for mode, route, receiver, n in (("off", "tour", "published", "6"), ("off", "idle", "temporal16", "6"),
                                         ("lookup", "tour", "temporal16", "6"), ("shared", "tour", "temporal16", "13"),
                                         ("shared", "tour", "filtered", "6")):
            with self.assertRaises(ValueError):
                session.request("pixels", mode, route, receiver, n, "1"*16)

    def test_interruptions(self):
        lines = self.saved["launches"][0]
        for bad in (lines[1:], lines[:-1], lines[:-2]+lines[-1:], lines[:20]+lines[19:],
                    lines[:30]+["AFTERLIGHT_INVALID paused"]+lines[30:],
                    lines[:-1]+[lines[-1][:-1]], [lines[0].replace("pixels:", "play:")]+lines[1:]):
            with self.assertRaises(ValueError):
                tour.read_launch(bad, "off", VERSION)
        with self.assertRaises(ValueError):
            tour.read_launch(lines, "off", VERSION+"1")
        with self.assertRaisesRegex(ValueError, "Reused"):
            tour.verify(dict(self.saved, launches=[lines, *self.saved["launches"][1:3], lines]))

    def test_stream(self):
        lines = self.saved["launches"][0]
        spec = lines[0].split()[1]
        for end in (lines[-1], "AFTERLIGHT_INVALID paused", None):
            chunks = lines[:-1] + ([end] if end else [])
            stream = io.StringIO("AFTERLIGHT_SESSION old\nAFTERLIGHT_TOUR_END old\n"+
                                 "\nother\n".join(chunks)+"\n")
            messages = queue.Queue()
            session.pump(stream, spec, messages)
            self.assertEqual(list(iter(messages.get_nowait, None)), chunks)
            if not end:
                with self.assertRaises(ValueError):
                    tour.read_launch(chunks, "off", VERSION)

    def test_resealed_changes(self):
        for arms, tick, old, new in (
            ([1], 90, "tick=90", "tick=91"), ([1], 60, "Updates:60", "Updates:59"),
            ([1], 360, "Lights:0", "Lights:1"), ([1], 12, "Orders:16", "Orders:1"),
            ([1], 11, "Fallback:", "Fallback:failed"), ([1], 123, "Skipped:0", "Skipped:1"),
            ([0], 175, "mode=off", "mode=shared"), ([0], 252, "lamp=-3,", "lamp=3,"),
            ([1], 13, "eye=", "eye=0,"), ([1], 110, "2222222222222222", "aaaaaaaaaaaaaaaa"),
            ([0, 1, 2, 3], 372, "view=", "view="), ([0, 1, 2, 3], 220, "projection=", "projection="),
            ([0], 150, "rgb=", "rgb="), ([2], 301, "rgb=", "rgb="), ([1, 2], 370, "rgb=", "rgb="),
            ([1, 2], 325, "rgb=", "rgb="), ([0, 3], 360, "rgb=", "rgb="),
            ([1, 2], 361, "rgb=", "off"),
            ([1, 2], 325, "sum=130", "sum=131"), ([1, 2], 324, "sum=132", "sum=130"),
            ([1, 2], 361, "sum=132", "sum=129"), ([1, 2], 313, "sum=132", "sum=900"),
        ):
            with self.subTest(arms=arms, tick=tick, old=old):
                launches = [a.copy() for a in self.saved["launches"]]
                for arm in arms:
                    lines = launches[arm]
                    k = next(i for i, s in enumerate(lines) if f"tick={tick} " in s)
                    if new == "off":
                        digest = self.saved["launches"][0][k].split("rgb=")[1].split()[0]
                        changed = re.sub("rgb=[a-f0-9]{64}", "rgb="+digest, lines[k])
                    elif old == new:
                        changed = re.sub(old+"[a-f0-9]{64}", old+"e"*64, lines[k])
                    else:
                        changed = lines[k].replace(old, new)
                    self.assertNotEqual(lines[k], changed)
                    lines[k] = changed
                    seal(lines)
                with self.assertRaises(ValueError):
                    tour.verify(dict(self.saved, launches=launches))


if __name__ == "__main__":
    unittest.main()
