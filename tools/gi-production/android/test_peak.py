"""In-memory Android peak runner tests. No build, ADB or live timings."""
import hashlib
import io
import json
from pathlib import Path
import queue
import unittest
from unittest.mock import patch

import peak
import session

VERSION = "session-temporal16-"+"a"*32


def launch(route, token):
    actual = "tour" if route == "tour" else "door"
    spec = f"peak:shared:{route}:temporal16:6:{token}"
    lines = ["AFTERLIGHT_SESSION "+spec, "AFTERLIGHT_DIAGNOSTIC temporal16 "+token,
             f"AFTERLIGHT_BUILD {VERSION} {token}", peak.VIEW]
    for tick in (10, 60):
        lines.append(f"Afterlight tick={tick} mode=shared route={actual} receiver=temporal16 "
                     f"GI={{Faces:276 Sites:6228 Lights:1 Skipped:0 Updates:{tick if actual=='tour' else 1} "
                     "Fallback: Donors:12 Orders:16}")
    # A minimal synthetic ledger with one active allocation, deferred release
    # per replacement, an actual pressure drain and immediate teardown.
    row = dict.fromkeys(peak.TOTALS, 0)
    row.update(Invalid=False)

    def emit(event, n, sample=None):
        row["Seq"] += 1
        row.update(Event=event, Prepare=n)
        data = row.copy()
        if sample is not None:
            data["Sample"] = sample
        lines.append("GI_PEAK "+json.dumps(data))

    changes = {"tour": (1,), "door": (1, 41, 81, 121, 161),
               "pressure": (1, 41, 42, 43, 44, 45, 101, 102)}[route]
    for n in sorted((*changes, 60, 120)):
        old = row["CPU"]
        if n in changes and old:
            row.update(CPU=0, Retiring=10)
            emit("release", n)
        live = n != 101
        if live and n in changes:
            row["CPU"] = 40
            row["GPU"] += 10
            row["Allocations"] += 1
            row["PeakGPU"] = max(row["PeakGPU"], row["GPU"])
        s = dict.fromkeys(peak.SAMPLE, 0)
        s.update(Mode=int(live), Ready=live, Rebuild=n in changes and live,
                 Restored=n in (42, 81, 121, 161), StartCPU=old,
                 GrossAlloc=55, IntervalGPU=row["GPU"], Estimate=old+55+row["GPU"],
                 Sites=6228 if live else 0, Donors=n if live else 0,
                 Updates=n if actual == "tour" else int(live))
        row["PeakEstimate"] = max(row["PeakEstimate"], s["Estimate"])
        emit("prepare", n, s)
        if row["Retiring"]:
            row.update(GPU=row["GPU"]-10, Frees=row["Frees"]+1, Retiring=0)
            emit("free", n)
    lines.append("AFTERLIGHT_DONE "+token)
    end = 149 if route == "pressure" else 168
    row["CPU"] = 0
    emit("release", end)
    row.update(GPU=0, Frees=row["Frees"]+1)
    emit("free", end)
    return lines+["AFTERLIGHT_PEAK_END "+spec]


class Tests(unittest.TestCase):
    def test_restricted_request(self):
        for mode, route, receiver, size in (("off", "tour", "temporal16", "6"),
                                           ("shared", "idle", "temporal16", "6"),
                                           ("shared", "tour", "published", "6"),
                                           ("shared", "door", "temporal16", "13")):
            with self.assertRaises(ValueError):
                session.request("peak", mode, route, receiver, size, "a"*16)
        for action in ("play", "short", "long", "pixels"):
            for route in ("pressure", "door"):
                with self.assertRaises(ValueError):
                    session.request(action, "shared", route, "temporal16", "6", "a"*16)

    def test_teardown_and_filter(self):
        lines = launch("pressure", "c"*16)
        spec = lines[0].split()[1]
        raw = ["AFTERLIGHT_SESSION stale", "GI_PEAK bad", *lines[:-3],
               "AFTERLIGHT 34,1,1,1", "app path /private", *lines[-3:]]
        messages = queue.Queue()
        peak.pump(io.StringIO("\n".join(raw)), spec, VERSION, messages)
        saved = list(iter(messages.get_nowait, None))
        self.assertEqual(saved, lines)
        self.assertEqual(peak.analyze(saved, "pressure", VERSION)[1]["prepares"], 149)
        for entry in ("AFTERLIGHT_INVALID paused", "GI_PEAK bad", "AFTERLIGHT_SESSION other",
                      'GI_PEAK {"Event":"free","path":"/private"}'):
            peak.pump(io.StringIO(lines[0]+"\n"+entry), spec, VERSION, messages)
            self.assertEqual(messages.get_nowait(), lines[0])
            self.assertIsInstance(messages.get_nowait(), ValueError)
            self.assertIsNone(messages.get_nowait())

    def test_incomplete_launch(self):
        lines = launch("tour", "b"*16)
        for bad in (lines[1:], lines[:-1], lines[:-2]+lines[-1:], lines[:-4]+lines[-3:],
                    lines[:3]+[peak.VIEW]+lines[3:], lines[:3]+lines[4:],
                    [s.replace("Orders:16", "Orders:1") for s in lines],
                    [s.replace("Fallback:", "Fallback:oops") for s in lines],
                    [s.replace("tick=60", "tick=61") for s in lines],
                    [s.replace("AFTERLIGHT_DONE b", "AFTERLIGHT_DONE c") for s in lines]):
            with self.assertRaises(ValueError):
                peak.analyze(bad, "tour", VERSION)
        with self.assertRaises(ValueError):
            peak.analyze(lines, "tour", VERSION+"b")

    def test_invalid_events(self):
        for change in (dict(Invalid=True), dict(CPU=-1), dict(CPU=True), dict(Seq=8),
                       dict(Prepare=2), dict(GPU=0), dict(PeakGPU=99), dict(Frees=1),
                       dict(PeakEstimate=0), dict(Allocations=0), dict(Retiring=22),
                       dict(Reuses=1), dict(Event="fake")):
            lines = launch("door", "1"*16)
            row = peak.record(lines[6])
            row.update(change)
            lines[6] = "GI_PEAK "+json.dumps(row)
            with self.assertRaises(ValueError):
                peak.analyze(lines, "door", VERSION)
        for before, after in (('"Ready": true', '"Ready": false'), ('"Estimate": 65', '"Estimate": 0'),
                              ('"Mode": 0', '"Mode": 1'), ('"Restored": true', '"Restored": false'),
                              ('"Seq": 1,', '"Seq": 1, "Seq": 1,')):
            lines = launch("pressure", "1"*16)
            with self.assertRaises(ValueError):
                peak.analyze([s.replace(before, after) for s in lines], "pressure", VERSION)

    def test_saved_replay(self):
        manifest = dict(peak.CONFIG, version=VERSION, package=session.BASE_PACKAGE,
                        archive="d"*64, apk_sha256="e"*64, logs={})
        logs = {}

        def add(route, token):
            data = "\n".join(launch(route, token)).encode()
            logs[route] = data
            manifest["logs"][route] = hashlib.sha256(data).hexdigest()

        for i, route in enumerate(peak.ROUTES):
            add(route, str(i)*16)
        with patch.object(Path, "read_text", lambda p: json.dumps(manifest)), \
                patch.object(Path, "read_bytes", lambda p: logs[p.stem]), \
                patch.object(session, "Device", side_effect=AssertionError("No live connections")):
            result = peak.replay(Path("saved"))
            self.assertEqual(result["door"]["restored"], [81, 121, 161])
            self.assertEqual(result["tour"]["peak_estimate_bytes"], 105)
            self.assertEqual(result["pressure"]["peak_gpu_bytes"], 20)
            logs["tour"] += b"\n"
            with self.assertRaisesRegex(ValueError, "Changed peak log"):
                peak.replay(Path("saved"))
            add("tour", "1"*16)
            with self.assertRaisesRegex(ValueError, "Reused"):
                peak.replay(Path("saved"))


if __name__ == "__main__":
    unittest.main()
