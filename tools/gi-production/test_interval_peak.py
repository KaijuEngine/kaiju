"""Synthetic generation handoffs for the untimed interval memory replay."""
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

import interval_peak as peak
import interval_peak_run as runner


def launch(selector, *, mirror=True, tour=False):
    device = selector in (23, 25)
    live, held, rows = {}, {}, []
    retired = set()
    counters = dict.fromkeys(peak.TOTALS.split(), 0)
    counters.update(Selector=selector, Invalid=False, Prepare=1)

    def emit(event, generation, block=0, kind="", size=0, extra=0, **fields):
        counters["Seq"] += 1
        counters["GPU"] = sum(length for _, _, length in live.values())
        counters["PeakGPU"] = max(counters["PeakGPU"], counters["GPU"])
        counters["Retiring"] = sum(n for gen, _, n in live.values() if gen in retired)
        rows.append(dict(counters, Event=event, Generation=generation, Block=block, Bytes=size, Kind=kind,
                         Core=counters["GPU"]+sum(held.values())+extra, **fields))

    def alloc(gen, kind, size):
        counters["Allocations"] += 1
        key = counters["Allocations"]
        live[key] = gen, kind, size
        emit("alloc", gen, key, kind, size)
        return key

    def release(gen):
        counters["CPU"] = 0
        retired.add(gen)
        del held[gen]
        emit("release", gen)

    def free(key):
        gen, kind, size = live.pop(key)
        counters["Frees"] += 1
        emit("free", gen, key, kind, size)

    if mirror:
        alloc(0, "mirror", 64)
    alloc(0, "cube", 30)
    for gen in ((1,) if tour else (1, 2)):
        counters["Prepare"] = gen
        start = counters["CPU"]
        alloc(gen, "address", 10)
        alloc(gen, "mesh", 11)
        if device:
            alloc(gen, "transfer", 4096)
        pages = int(selector == 24)
        reserve = 12 if pages or gen == 1 else 24_000_000 if selector == 25 else 21_000_000
        field = 0 if device else 100+reserve
        held[gen] = field+3+(0 if device else 12)
        emit("operator", gen, extra=reserve+16 if device else 0,
             Build=dict(Terms=3, Loaded=gen == 1, Reserved=reserve, Pages=pages, Directory=16+pages*24,
                        Field=field, Guard=3, Taps=0 if device else 12))
        alloc(gen, "atlas", 20)
        upload = alloc(gen, "upload", 5)
        if gen == 2:
            release(1)
        if not device:
            alloc(gen, "staging", 5)
        counters["CPU"] = held[gen]+32
        cost = start+reserve+200+counters["GPU"]
        counters["PeakEstimate"] = max(counters["PeakEstimate"], cost)
        emit("prepare", gen, Sample=dict(Mode=1, Sites=3, Donors=1, Updates=1, Rebuild=True,
             Restored=False, Ready=True, StartCPU=start, Incoming=0, GrossAlloc=reserve+200,
             IntervalGPU=counters["GPU"], Estimate=cost, HeapBefore=1, HeapAfter=1,
             StackBefore=1, StackAfter=1, Collections=1))
        free(upload)
    if tour:
        for n in range(2, 169):
            counters["Prepare"] = n
            emit("prepare", 1, Sample=dict(Mode=1, Sites=3, Donors=1, Updates=n, Rebuild=False,
                 Restored=False, Ready=True, StartCPU=counters["CPU"], Incoming=0, GrossAlloc=0,
                 IntervalGPU=counters["GPU"], Estimate=counters["CPU"]+counters["GPU"], HeapBefore=1,
                 HeapAfter=1, StackBefore=1, StackAfter=1, Collections=0))
    release(1 if tour else 2)
    for key in list(live):
        free(key)
    return rows


class Replay(unittest.TestCase):
    def test_research_only(self):
        with patch.object(sys, "path", [str(Path(__file__).resolve().parent/"android"), *sys.path]):
            import session
        version = "session-intervalpeak-"+"a"*32
        info = f"package: name='{runner.PACKAGE}' versionName='{version}'"
        token = "a"*16
        with patch.object(session, "PACKAGE", runner.PACKAGE):
            self.assertEqual(session.apk_version(info, "intervalpeak"), version)
            self.assertEqual(session.request("peak", "live", "tour", "intervalpeak", "6", token),
                             "peak:live:tour:visible:6:"+token)
            for action in ("play", "long", "short", "pixels"):
                with self.assertRaises(ValueError):
                    session.request(action, "live", "tour", "intervalpeak", "6", token)
            with self.assertRaises(ValueError):
                session.apk_version(info, "visible")
            with self.assertRaises(ValueError):
                session.apk_version(info.replace("intervalpeak", "visible"), "intervalpeak")
        with patch.object(session, "PACKAGE", session.BASE_PACKAGE):
            with self.assertRaises(ValueError):
                session.request("peak", "live", "door", "intervalpeak", "6", token)

    def test_marker_and_mobile_preflight(self):
        version = "session-intervalpeak-"+"a"*32
        archive = "b"*64
        args = ("Mode=off sessionDiagnostic=intervalpeak sessionBuild="+version+
                " Visible=1 VisibleRays=32 PrimitiveRequests=24 Stationary=reuse sessionOpaque=depth "+
                "chartCostArchive="+archive+" PointShadows=1 MaterialTexels=1")
        flags = " ".join("-X game/gameplay."+k for k in args.split())
        flags += " -X kaijuengine.com/rendering.opaqueDepthOption=1 -X kaijuengine.com/rendering.opaqueTileOption=1"
        lib = ('GI_INTERVAL_PEAK AFTERLIGHT_INTERVAL_PEAK build\t-ldflags="'+flags+'"').encode()
        runner.check_apk(lib, version, archive)
        for change in (b"23", b"0", b"24 -X game/gameplay.PrimitiveRequests=24"):
            with self.assertRaises(ValueError):
                runner.check_apk(lib.replace(b"=24", b"="+change), version, archive)
        for selector in (23, 24, 25):
            token = "d"*16
            player = "e"*64
            spec = "peak:live:tour:visible:6:"+token
            mobile = selector == 24
            with tempfile.TemporaryDirectory() as tmp:
                folder = Path(tmp)
                lines = ([f"AFTERLIGHT_SESSION {spec}", "AFTERLIGHT_DIAGNOSTIC intervalpeak "+token,
                          f"AFTERLIGHT_BUILD {version} {token}"] if mobile else
                         [f"AFTERLIGHT_WINDOWS_PEAK {token} {player} {archive}"])
                lines += [f"AFTERLIGHT_INTERVAL_PEAK {token} route=tour transfer={selector} faces=276 "
                          f"texels={str(mobile).lower()} archive={archive}"]
                if mobile:
                    lines += ["AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"]
                for row in launch(selector, mirror=mobile, tour=True):
                    if row["Event"] == "release":
                        lines.append(f"AFTERLIGHT_INTERVAL_DONE {token} raster=1280x720")
                    lines.append(peak.PREFIX+json.dumps(row))
                if mobile:
                    lines += ["AFTERLIGHT_PEAK_END "+spec]
                (folder/"peak.log").write_text("\n".join(lines))
                manifest = dict(log=runner.digest(folder/"peak.log"), player=player, archive=archive, selector=selector,
                                route="tour", version=version, token=token, faces=276, package=runner.PACKAGE)
                if not mobile:
                    manifest["prepared"] = "c"*64
                (folder/"manifest.json").write_text(json.dumps(manifest))
                self.assertEqual(runner.analyze(folder)["prepares"], 168)
                manifest["token"] = "f"*16
                (folder/"manifest.json").write_text(json.dumps(manifest))
                with self.assertRaises(ValueError):
                    runner.analyze(folder)

    def test_replay(self):
        for selector in range(21, 26):
            rows = launch(selector)
            stream = peak.records(["GI_PEAK {}", *[peak.PREFIX+json.dumps(r) for r in rows]])
            summary = peak.replay(stream, selector)
            self.assertEqual(summary["prepares"], 2)
            self.assertEqual(summary["peak_core"], max(r["Core"] for r in rows))
            if selector == 24:
                # Shared 94, two 127-byte fields and 46 bytes per generation,
                # one upload overlapping the older staging slot.
                self.assertEqual(summary["peak_core"], 440)
                self.assertEqual(summary["peak_retiring"], 92)
            if selector == 25:
                self.assertGreater(summary["peak_core"], 24_000_000)

    def test_reject_changes(self):
        for event, key in (("free", "Generation"), ("operator", "Core"), ("release", "Retiring"),
                           ("prepare", "CPU"), ("alloc", "Seq"), ("alloc", "Bytes")):
            rows = launch(24)
            next(row for row in rows if row["Event"] == event)[key] += 1
            with self.assertRaises(ValueError, msg=key):
                peak.replay(rows, 24)
        for key in ("Reserved", "Directory", "Pages", "Terms"):
            rows = launch(24)
            next(row for row in rows if row["Event"] == "operator")["Build"][key] += 1
            with self.assertRaises(ValueError, msg=key):
                peak.replay(rows, 24)
        with self.assertRaises(ValueError):
            peak.replay(launch(23)[:-1], 23)
        with self.assertRaises(ValueError):
            peak.replay(launch(24, mirror=False), 24)
        with self.assertRaises(ValueError):
            list(peak.records([peak.PREFIX+'{"Seq":1,"Seq":2}']))
        peak.replay(launch(23, mirror=False), 23, False)
