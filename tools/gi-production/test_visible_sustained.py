"""Offline, synthetic sustained Gallery controls. No process or device."""
import base64
from pathlib import Path
from tempfile import TemporaryDirectory
from types import SimpleNamespace
import unittest
from unittest.mock import patch
import zipfile
import zlib

import visible_sustained as trial


def manifest(mobile, demand=False):
    transfer = "demand" if demand else "pages" if mobile else "queue"
    config = trial.android.CONFIG if mobile else trial.desktop.CONFIG
    m = trial.desktop.transfer_config(config, transfer)
    m.update(scene="gallery", trials=1, stationary="reuse", archive="a"*64, material_texels=mobile)
    if mobile:
        m.update(opaque="depth", package=trial.session.PACKAGE, version="session-visible-"+"c"*32,
                 apk_sha256="b"*64, os="12")
    else:
        m.update(prepared=dict(sha256="d"*64, bytes=345), exe_sha256="b"*64, os="Windows-11")
    return dict(format=trial.FORMAT, warm=360, minimum_ns=1_800_000_000_000, route="tour",
                control=m, resources=[35668, 861000, 14139636, 16380])


def state(mode, updates, *, warm=False):
    on = int(mode == "live")
    return (f"{{Faces:{276*on} Sites:{35668*on} Lights:{int(warm)*on} CPUBytes:{861000*on} "
            f"GPUBytes:{14139636*on} UploadedBytes:{524288*on*warm} Skipped:0 Updates:{updates*on} "
            f"Fallback: Donors:{16380*on} RelativeError:0 Orders:{on} FeedbackAge:0 Restored:false "
            f"Applied:{{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}} "
            f"SiteCount:{35668*on} SiteFailure:0 CacheRejected:0 CacheDrawBytes:0}}")


def fixture(folder, data, mode):
    m = data["control"]
    mobile = m["transfer"] in ("pages", "demand")
    token = "1"*16 if mode == "live" else "0"*16
    if mobile:
        lines = [f"AFTERLIGHT_SESSION long:{mode}:tour:visible:6:{token}",
                 f"AFTERLIGHT_DIAGNOSTIC visible {token}", f"AFTERLIGHT_BUILD {m['version']} {token}",
                 trial.visible.VIEW,
                 f"Afterlight tick=60 mode={mode} route=tour receiver=charts GI="+state(mode, 60, warm=True)]
    else:
        lines = [f"AFTERLIGHT_WINDOWS {token} {m['exe_sha256']} {m['archive']}"]
        if mode == "live":
            lines.append("KAIJU_GI_PREPARED loaded sha256="+"d"*64+" bytes=345")
        for tick in (10, 60, 180):
            lines.append(f"AFTERLIGHT_POINT_SHADOWS tick={tick} "
                         "{Published:1 Faces:6 Overflow:0 Invalid:0 Bytes:3145728 Fallback:}")
            probe = state(mode, tick-1, warm=True).replace("UploadedBytes:524288 ", "UploadedBytes:128 ")
            lines.append(f"Afterlight tick={tick} mode={mode} route=tour receiver=charts GI="+probe)
    prepared = "d"*64 if mode == "live" else "none"
    selector = trial.visible.TRANSFER_REQUESTS[m["transfer"]]
    marker = (f"id={token} mode={mode} route=tour size=1280x720 raster=1280x720 transfer={selector} "
              f"stationary=reuse texels={int(mobile)} opaque={m.get('opaque', 'none')} archive={m['archive']} "
              f"prepared={prepared} pixels=false ")
    lines.append("AFTERLIGHT_LONG start "+marker+"checked=0 lit=0 dark=0 invalid=0 GI="+state(mode, 325))
    raw = b"".join(trial.analysis.ROW.pack(i+361, i*500_000_000, i+352, 12_000_000, 0) for i in range(3601))
    if mobile:
        for i in range(0, 3601, 45):
            batch = raw[i*40:(i+45)*40]
            lines.append(f"AFTERLIGHT_LONG rows {i} {zlib.crc32(batch):08x} "+base64.b64encode(batch).decode())
    if m["transfer"] == "demand":
        for w in range(6):
            for i, length in enumerate((324, 1, 35)):
                n = length*(1+(w < 4))
                lines.append(f"AFTERLIGHT_LONG phase {token} {w} {i} {n} {n*12000000} {n*8000000} "
                             f"{n*1500000 if i == 0 else 0} {n*1800000} {n*500000}")
    lines.append("AFTERLIGHT_LONG done rows=3601 ns=1800000000000 "+marker+
                 "checked=3600 lit=3240 dark=360 invalid=0 GI="+state(mode, 3575))
    (folder/(mode+".log")).write_text("\n".join(lines)+"\n")
    (folder/(mode+".bin")).write_bytes(raw)
    columns = trial.long.CONTEXT if mobile else trial.WINDOWS_COLUMNS
    (folder/(mode+".csv")).write_text(",".join(columns)+"\n"+"".join(
        str(t)+",15"*(len(columns)-1)+"\n" for t in range(0, 1800, 60)))


class SustainedTests(unittest.TestCase):
    def setUp(self):
        temp = TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)

    def test_demand_phase_totals(self):
        data = manifest(True, demand=True)
        for mode in ("off", "live"):
            fixture(self.folder, data, mode)
        result = trial.summarize(self.folder, data)
        self.assertEqual(result["off"]["retired_by_phase"][-1]["count"], 35)
        self.assertEqual(result["live"]["retired_by_phase"][0]["count"], 648)
        path = self.folder/"live.log"
        raw = path.read_text()
        for old, new in [("5 2 35 ", "5 2 34 "), ("phase "+"1"*16, "phase "+"0"*16),
                         ("5 1 1 12000000 8000000 0", "5 1 1 12000000 8000000 1")]:
            self.assertIn(old, raw)
            path.write_text(raw.replace(old, new))
            with self.assertRaises(ValueError):
                trial.read(self.folder, data, "live")

    def test_windows_pair_and_replay(self):
        data = manifest(False)
        trial.save(self.folder/"manifest.json", data)
        for mode in ("off", "live"):
            fixture(self.folder, data, mode)
        result = trial.summarize(self.folder, data)
        for mode in ("off", "live"):
            trial.save(self.folder/(mode+"-summary.json"), result[mode])
        trial.save(self.folder/"summary.json", result)
        self.assertEqual(result, trial.replay(self.folder))
        self.assertEqual(result["paired_frames"], 3600)
        self.assertEqual(result["paired_ms"]["p95"], 0)
        path = self.folder/"off.bin"
        path.write_bytes(path.read_bytes()[:-40])
        with self.assertRaises(ValueError):
            trial.replay(self.folder)

    def test_windows_warmup(self):
        data = manifest(False)
        fixture(self.folder, data, "live")
        path = self.folder/"live.log"
        raw = path.read_text()
        for old, new in [("Faces:6 ", "Faces:5 "), ("tick=10 ", "tick=11 "),
                         ("UploadedBytes:128 ", "UploadedBytes:0 "), ("Overflow:0", "Overflow:1")]:
            path.write_text(raw.replace(old, new, 1))
            with self.subTest(old=old), self.assertRaises(ValueError):
                trial.read(self.folder, data, "live")

    def test_android_stream_validation(self):
        data = manifest(True)
        for mode in ("off", "live"):
            fixture(self.folder, data, mode)
        result = trial.summarize(self.folder, data)
        self.assertEqual(result["live"]["seconds"], 1800)
        self.assertEqual(result["live"]["telemetry"]["battery_C"]["samples"], 29)
        path = self.folder/"live.log"
        original = path.read_text()
        for old, new in [("rows 45 ", "rows 44 "), ("transfer=24", "transfer=22"),
                         ("lit=3240", "lit=3239"), ("Updates:3575", "Updates:3576"),
                         ("checked=3600", "checked=0"), ("dark=360 ", "dark=0 "),
                         ("invalid=0", "invalid=1"), ("texels=1", "texels=0"),
                         ("AFTERLIGHT_BUILD", "AFTERLIGHT_INVALID"), ("Faces:276", "Faces:0"),
                         ("prepared="+"d"*64, "prepared=none")]:
            path.write_text(original.replace(old, new))
            self.assertNotEqual(path.read_text(), original)
            with self.subTest(old=old), self.assertRaises(ValueError):
                trial.read(self.folder, data, "live")
        path.write_text(original)
        rows = self.folder/"live.bin"
        raw = rows.read_bytes()
        rows.write_bytes(raw[:24]+(21000).to_bytes(8, "little")+raw[32:])
        with self.assertRaisesRegex(ValueError, "Log and binary"):
            trial.read(self.folder, data, "live")

    def test_locked_control(self):
        for mobile in (True, False):
            data = manifest(mobile)
            trial.check_manifest(data)
            m = data["control"]
            m["trials"] = 3
            trial.check_manifest(data)
            for k, v in (("rays", 2), ("scene", "nocturne"), ("transfer", "intervals"),
                         ("material_texels", not mobile), ("stationary", "none")):
                with self.subTest(key=k), patch.dict(m, {k: v}), self.assertRaises(ValueError):
                    trial.check_manifest(data)

    def test_preflight_rejects_tracing_and_wrong_mirror_before_adb(self):
        data = manifest(True)
        m = data["control"]
        device = SimpleNamespace(apk=self.folder/"fixture.apk", version=m["version"], archive=m["archive"],
                                 digest=m["apk_sha256"])
        for selector, mirror in (("1", "1"), ("22", "1"), ("24", "0"), ("24", "1"), ("26", "1")):
            flags = dict(Mode="off", sessionBuild=device.version, sessionDiagnostic="visible", Visible="1",
                         VisibleRays="32", PrimitiveRequests=selector, chartCostArchive=device.archive,
                         PointShadows="1", MaterialTexels=mirror, Stationary="reuse", sessionOpaque="depth")
            linked = " ".join(f"-X game/gameplay.{k}={v}" for k, v in flags.items())
            linked += " -X kaijuengine.com/rendering.opaqueDepthOption=1 -X kaijuengine.com/rendering.opaqueTileOption=1"
            with zipfile.ZipFile(device.apk, "w") as z:
                z.writestr("lib/arm64-v8a/libkaiju_android.so",
                           'build\t-ldflags="'+linked+'"\ninvalid sustained Gallery session')
            if (selector, mirror) == ("24", "1"):
                trial.visible.check_transfer_apk(device, "pages", "reuse", opaque_depth=True, sustained=True)
            else:
                with patch.object(trial.session, "Device", return_value=device), self.assertRaises(ValueError):
                    trial.phone_arm(None, data, "off")
            if selector == "26":
                trial.visible.check_transfer_apk(device, "demand", "reuse", opaque_depth=True, sustained=True)
            else:
                with self.assertRaises(ValueError):
                    trial.visible.check_transfer_apk(device, "demand", "reuse", opaque_depth=True, sustained=True)

    def test_generic_runner_cannot_start_pages(self):
        args = ("long", "live", "tour", "visible", "6", "1"*16)
        with self.assertRaises(ValueError):
            trial.session.request(*args)
        self.assertEqual(trial.session.request(*args, pages=True), ":".join(args))
        with self.assertRaises(ValueError):
            trial.session.request("long", "lookup", *args[2:], pages=True)


if __name__ == "__main__":
    unittest.main()
