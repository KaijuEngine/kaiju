"""Offline adversarial checks for point-shadow versus GI timing evidence."""

from contextlib import redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import unittest
import zipfile

import box_timing


# Keep the expected order independent of the collector. Each half has the
# same time offset across arms, so matching by trial, half and tick removes it.
ARMS = ("r8", "plain", "off", "lookup", "shared")
MODE = dict(zip(ARMS, ("off", "off", "off", "lookup", "shared"), strict=True))


def fixture(route, arm, bias=0):
    mode = MODE[arm]
    point = arm in ("off", "lookup", "shared")
    gi = mode != "off"
    move = route == "tour"
    refresh = move and mode == "shared"
    lines = ["temporal16 directions=168"] if gi else []
    for tick in (10, 60):
        shadow = ""
        if arm != "r8":
            count = (tick-1 if move else 1) if point else 0
            shadow = (
                f"PointUpdates:{count} PointFaces:{276 if point else 0} "
                f"PointCPUBytes:{20256 if point else 0} PointGPUBytes:{6912 if point else 0} "
                f"PointRingBytes:{(24576 if move else 8192) if point else 0} "
                f"PointUploadedBytes:{6912 if point and move else 0} "
                f"PointRasterNS:{count*2000} PointActive:{str(point).lower()} "
            )
        cpu = {"off": 0, "lookup": 7923774, "shared": 7967990}[mode]
        lines.append(
            f"Afterlight tick={tick} mode={mode} route={route} receiver=adaptive GI={{{shadow}"
            f"Faces:{276 if gi else 0} Sites:{6228 if gi else 0} Lights:{int(gi)} CPUBytes:{cpu} "
            f"GPUBytes:{320304 if gi else 0} UploadedBytes:{74736 if refresh else 0} "
            f"Skipped:0 Updates:{tick-1 if refresh else int(gi)} Fallback: Donors:{10048 if gi else 0} "
            f"RelativeError:0 Orders:{16 if gi else 0} FeedbackAge:{tick-2 if refresh else 0} "
            "Restored:false Applied:{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}"
        )
    rows = []
    elapsed = 0
    for seq in range(33, 153):
        if arm != "r8":
            count = (seq if move else 1) if point else 0
            lines.append(f"AFTERLIGHT_POINT {seq} {count}")
        host = 500000 + 10000*ARMS.index(arm) + bias + seq
        # Exactly six high samples per block, just above the P95 rank.
        if arm == "shared" and seq >= 147:
            host += 100000
        elapsed += host
        rows.append(f"{seq+1},{host},{seq},{200000+1000*ARMS.index(arm)},0,100000,50000,0,120000")
    lines.append("AFTERLIGHT_SCENES frames=120 selection_free=120")
    header = (f"# mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns={elapsed} "
              "timestamp_ns=1 bits=64 gpu=NVIDIA GeForce RTX 4080 SUPER\n"
              "tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns\n")
    return "\n".join(lines)+"\n", header+"\n".join(rows)+"\n"


def records():
    inputs = {"r8": {"game.exe": "1"*64, "game.dat": "2"*64},
              "trial": {"game.exe": "3"*64, "game.dat": "4"*64}}
    files = {"inputs.json": json.dumps(inputs)}
    for route in ("idle", "tour"):
        for trial in range(3):
            order = ARMS if trial != 1 else ARMS[::-1]
            for slot, arm in enumerate(order + order[::-1]):
                base = f"{route}-{trial}-{slot}-{arm}"
                log, csv = fixture(route, arm, trial*20000+(slot//5)*100000)
                files[base+".log"] = log
                files[base+".csv"] = csv
    return files


def replay(files, raw_dir=None):
    raw = io.BytesIO()
    with zipfile.ZipFile(raw, "w") as z:
        for name, body in files.items():
            z.writestr(name, body)
    raw.seek(0)
    output = io.StringIO()
    with redirect_stdout(output):
        box_timing.replay(raw, raw_dir)
    return [json.loads(line) for line in output.getvalue().splitlines()]


class TestBoxTiming(unittest.TestCase):
    def test_complete(self):
        ids, *rows = replay(records())
        self.assertEqual(set(ids), {"r8", "trial"})
        self.assertEqual(len(rows), 12)
        for route in ("idle", "tour"):
            groups = {(x["arm"], x["ref"]): x for x in rows if x["route"] == route}
            self.assertEqual(set(groups), {("r8", None), ("plain", "r8"), ("off", "r8"),
                                           ("off", "plain"), ("lookup", "off"), ("shared", "off")})
            paired = groups["shared", "off"]
            self.assertAlmostEqual(paired["ns"]["mean"], .025)
            self.assertAlmostEqual(paired["ns"]["p95"], .020)
            self.assertAlmostEqual(paired["gpu_ns"]["mean"], .002)
            self.assertEqual(len(paired["ns"]["trials"]), 3)
            for trial in paired["ns"]["trials"]:
                self.assertAlmostEqual(trial, .025)
            self.assertAlmostEqual(groups["off", "plain"]["ns"]["mean"], .01)
            self.assertAlmostEqual(groups["off", "r8"]["ns"]["mean"], .02)

    def test_shadow_records(self):
        log, csv = fixture("tour", "shared")
        marker = "AFTERLIGHT_POINT 70 70\n"
        for label, old, new in [
            ("missing", marker, ""),
            ("duplicate", marker, marker*2),
            ("late", marker, "AFTERLIGHT_POINT 70 69\n"),
            ("early", marker, "AFTERLIGHT_POINT 70 71\n"),
            ("wrong sequence", marker, "AFTERLIGHT_POINT 71 70\n"),
            ("wrong face count", "PointFaces:276", "PointFaces:275"),
            ("inactive", "PointActive:true", "PointActive:false"),
            ("missing upload", "PointUploadedBytes:6912", "PointUploadedBytes:0"),
            ("single slot", "PointRingBytes:24576", "PointRingBytes:8192"),
            ("fallback", "Fallback: Donors:", "Fallback:missing Donors:"),
            ("dropped solve", "Skipped:0", "Skipped:1"),
            ("selection", "selection_free=120", "selection_free=119"),
        ]:
            with self.subTest(label=label):
                self.assertIn(old, log)
                with self.assertRaises(ValueError):
                    box_timing.inspect(log.replace(old, new).splitlines(), csv, "tour", "shared")

    def test_false_controls(self):
        for arm, route, old, new in [
            ("r8", "idle", "AFTERLIGHT_SCENES", "AFTERLIGHT_POINT 33 0\nAFTERLIGHT_SCENES"),
            ("plain", "tour", "AFTERLIGHT_POINT 33 0", "AFTERLIGHT_POINT 33 1"),
            ("off", "idle", "AFTERLIGHT_POINT 152 1", "AFTERLIGHT_POINT 152 2"),
            ("lookup", "idle", "PointUploadedBytes:0 ", "PointUploadedBytes:6912 "),
            ("shared", "idle", "PointRingBytes:8192 ", "PointRingBytes:24576 "),
        ]:
            with self.subTest(arm=arm):
                log, csv = fixture(route, arm)
                self.assertIn(old, log)
                with self.assertRaises(ValueError):
                    box_timing.inspect(log.replace(old, new).splitlines(), csv, route, arm)

    def test_broken_block(self):
        log, csv = fixture("tour", "off")
        for old, new in [
            ("mode=off", "mode=shared"),
            ("raster=1280x720", "raster=640x360"),
            (",33,202000,", ",34,202000,"),
            (",33,202000,0,", ",33,202000,1,"),
            ("34,520033,", "34,520034,"),
            ("timestamp_ns=1", "timestamp_ns=0"),
            (",50000,0,120000", ",50000,1,120000"),
            (",50000,0,120000", ",50000,0,202001"),
            (",50000,0,120000", ",50000,0,0"),
            (",50000,0,120000", ",50000,0,120000,0"),
        ]:
            with self.subTest(mutation=old):
                self.assertIn(old, csv)
                with self.assertRaises(ValueError):
                    box_timing.inspect(log.splitlines(), csv.replace(old, new), "tour", "off")

    def test_state_and_publication(self):
        log, csv = fixture("tour", "shared")
        # The host may sample the current point publication while the
        # diffuse publication for the same tick is still in progress.
        box_timing.inspect(log.replace("PointUpdates:9 ", "PointUpdates:10 ").splitlines(),
                           csv, "tour", "shared")
        for old, new in [
            ("tick=10 ", "tick=11 "),
            ("tick=60 ", "tick=10 "),
            ("PointUpdates:59 ", "PointUpdates:58 "),
            ("PointUpdates:9 ", "PointUpdates:11 "),
            (" PointCPUBytes:20256 ", " PointCPUBytes:0 "),
            ("PointRasterNS:118000 ", "PointRasterNS:12 "),
            ("PointActive:true ", "PointActive:true PointActive:true "),
            (" Updates:59 ", " Updates:1 "),
            (" FeedbackAge:58 ", " FeedbackAge:57 "),
            (" Sites:6228 ", " Sites:0 "),
            (" Orders:16 ", " Orders:1 "),
            (" UploadedBytes:74736 ", " UploadedBytes:0 "),
            (" Donors:10048 ", " Donors:0 "),
        ]:
            with self.subTest(mutation=old):
                self.assertIn(old, log)
                with self.assertRaises(ValueError):
                    box_timing.inspect(log.replace(old, new, 1).splitlines(), csv, "tour", "shared")
        lines = log.splitlines()
        # A uniformly shifted series used to pass the monotonicity check.
        for i, entry in enumerate(lines):
            if entry.startswith("AFTERLIGHT_POINT "):
                _, seq, count = entry.split()
                lines[i] = f"AFTERLIGHT_POINT {seq} {int(count)+1}"
        with self.assertRaises(ValueError):
            box_timing.inspect(lines, csv, "tour", "shared")

    def test_identity(self):
        files = records()
        ids = files["inputs.json"]
        for bad in [
            "{}",
            ids.replace("r8", "unexpected"),
            ids.replace("1"*64, "invalid"),
            ids.replace("1"*64, "3"*64),
            ids.replace("4"*64, "2"*64),
            '{"trial": {}, ' + ids[1:],
        ]:
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                replay({**files, "inputs.json": bad})

    def test_unfiltered_and_legacy(self):
        files = records()
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for name, text in files.items():
                if name != "inputs.json":
                    (root/name).write_bytes(text.encode())
            # Original ZIP logs omitted the sampler. Its declaration is
            # mandatory when the underlying unfiltered log is supplied.
            name = "idle-0-4-shared.log"
            files[name] = files[name].removeprefix("temporal16 directions=168\n")
            self.assertEqual(len(replay(files, root)), 13)
            for prefix in ("", "orders16 directions=168\n", "error: upload failed\n"):
                (root/name).write_bytes((prefix+files[name]).encode())
                with self.subTest(prefix=prefix), self.assertRaises(ValueError):
                    replay(files, root)
            (root/name).write_bytes(("temporal16 directions=168\n"+files[name]).encode())
            (root/"idle-0-0-r8.csv").write_bytes(b"altered")
            with self.assertRaisesRegex(ValueError, "CSV mismatch"):
                replay(files, root)

    def test_incomplete_or_mixed(self):
        files = records()
        name = "tour-2-9-r8.csv"
        with self.assertRaises(ValueError):
            replay({k:v for k,v in files.items() if k != name})
        with self.assertRaises(ValueError):
            replay({**files, name: files[name].replace("4080", "4090")})


if __name__ == "__main__":
    unittest.main()
