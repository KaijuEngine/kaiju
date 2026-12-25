"""Synthetic session and replay checks. These fixtures contain no device results."""
import contextlib
import io
import json
from pathlib import Path
import re
import subprocess
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import build
import chart_pixels
import session
import test_chart_pixels as frozen
import visible_door as door
import visible_pixels as visible


def fixture(scene="gallery", *, android=False, texels=False, zero=False, cache=None, counters=False):
    prior = frozen.fixture(scene)
    data = dict(format=visible.FORMAT, scene=scene, rays=32, platform="android" if android else "windows",
                executable="d"*64, archive=prior["archive"], material_texels=texels, launches=[])
    if android:
        data.update(package=prior["package"], model=prior["model"], version="session-visible-"+"a"*32)
    faces = visible.FACES[scene]
    if cache:
        data.update(format=visible.CACHE_FORMAT, cache=cache)
        zero = True
    elif zero:
        data["format"] = visible.ZERO_FORMAT
    for i, mode in enumerate(visible.ZERO_MODES if zero else visible.MODES):
        token = str(i+1)*16
        lines = []
        if android:
            lines.extend([f"AFTERLIGHT_SESSION pixels:{mode}:tour:visible:6:{token}",
                          "AFTERLIGHT_DIAGNOSTIC visible "+token, f"AFTERLIGHT_BUILD {data['version']} {token}"])
        for src in prior["launches"][0 if zero else i]:
            if src == visible.VIEW and android:
                lines.append(src)
            m = chart_pixels.SAMPLE.fullmatch(src)
            if not m:
                continue
            tick, lit = int(m[2]), int(m[11][0])
            gain = i if cache == "frozen" else int(mode == "live")*lit
            total, rgb = int(m[9])+gain*10, f"{int(m[4], 16)+gain*1000:064x}"
            size, upload, images, headers, groups, slots, reads = map(int, m[12].split(","))
            if not texels:
                size, upload, images, headers, groups, slots, reads = 64, 0, 0, 0, 0, 0, tick*40
            flag = str(texels).lower()
            proof = (f"tick={tick} mode={mode} route=tour rays=32 faces={faces} raster=1280x720 geometry=Original "
                     f"shadows=true texels={flag} view={m[5]} projection={m[6]} eye={m[7]} lamp={m[8]} "
                     f"cube={{Published:{lit} Faces:{lit*6} Overflow:0 Invalid:0 Bytes:3145728 Fallback:}} "
                     f"mirror={{Enabled:{flag} GPUBytes:{size} Images:{images} CapturedBytes:{upload} Headers:{headers} "
                     f"ActiveGroups:{groups} ActiveSlots:{slots} ImageSlots:{reads} Invalidations:0 Rejected:0}} "
                     f"GI={{Faces:{i*faces} Sites:{i*32768} Lights:{i*lit} CPUBytes:{i*10} GPUBytes:{i*15} "
                     f"UploadedBytes:{i*4} Skipped:0 Updates:{i*tick} Fallback: Donors:0 RelativeError:0 "
                     f"Orders:{int(mode == 'live')} FeedbackAge:0 Restored:false Applied:{{Version:0 Orders:0 Temporal:false "
                     f"GuideOpenings:false IndirectOnly:false}} SiteCount:{i*(tick-10+zero)} SiteFailure:0}}")
            if counters:
                active = i if cache else 0
                proof = proof[:-1]+f" CacheRejected:{tick*active} CacheDrawBytes:{4*tick*active}}}"
            if cache:
                proof += " cache="+cache
            if android:
                lines.append(f"AFTERLIGHT_TOUR {token} rgb={rgb} sum={total} archive={prior['archive']} {proof}")
            else:
                lines.append("AFTERLIGHT_VISIBLE "+proof)
                lines.append(f"AFTERLIGHT_RGB tour {mode} {tick} 1280x720 1280x720 {rgb} {total}")
        if android:
            lines.append("")
            frozen.seal(lines)
        data["launches"].append(lines)
    return data


def depth(data, offsets=(0, 0)):
    data["opaque"] = "depth"
    for lines, offset in zip(data["launches"], offsets, strict=True):
        for i, line in enumerate(lines):
            if line.startswith(("AFTERLIGHT_TOUR ", "AFTERLIGHT_VISIBLE ")):
                tick = int(re.search(r"tick=(\d+)", line)[1])
                lines[i] += f" opaque=depth:{tick+offset}:0:0:{data['archive']}"
        if data["platform"] == "android":
            frozen.seal(lines)
    return data


class Visible(unittest.TestCase):
    def test_partial_read_is_not_mapped_zero(self):
        for name in ("vertex", "direct"):
            control = fixture(cache=name, counters=True)
            evidence = visible.verify(control)
            self.assertEqual(evidence["cache"], name)
            self.assertEqual(evidence["equal_rgb"], 363)
            with self.assertRaises(ValueError):
                visible.compare_cache(control, fixture(cache="frozen", counters=True))

    def test_cache_counters(self):
        for android in (False, True):
            zero = fixture(android=android, cache="zero", counters=True)
            markers = fixture(android=android, cache="frozen", counters=True)
            summary = visible.compare_cache(zero, markers)
            for control in ("zero", "frozen"):
                on = summary[control]["lookup"]
                self.assertEqual(summary[control]["off"]["total_uploaded_bytes"]["sum"], 0)
                self.assertEqual(on["cache_rejected"]["range"], [10, 372])
                self.assertEqual(on["cache_draw_bytes"]["sum"], 4*sum(visible.TICKS))
                self.assertEqual(on["total_uploaded_bytes"]["sum"], 4*(363+sum(visible.TICKS)))
                self.assertEqual(on["uploaded_bytes"], 4)
            lines = markers["launches"][1]
            k = next(i for i, s in enumerate(lines) if " tick=325 " in s)
            original = lines[k]
            for change in ("CacheRejected:324 CacheDrawBytes:1300", "CacheRejected:325 CacheDrawBytes:1304"):
                lines[k] = original.replace("CacheRejected:325 CacheDrawBytes:1300", change)
                if android:
                    frozen.seal(lines)
                with self.assertRaisesRegex(ValueError, "Unmatched cache lookup controls at tick 325"):
                    visible.compare_cache(zero, markers)
        visible.verify(fixture(counters=True))
        data = fixture(cache="zero", counters=True)
        for i, previous in enumerate((" CacheRejected:0 CacheDrawBytes:0", " CacheRejected:10 CacheDrawBytes:40")):
            arm = data["launches"][i]
            first = arm[0]
            for invalid in ("", " CacheRejected:0", " CacheDrawBytes:4", " CacheRejected:57601 CacheDrawBytes:4",
                            " CacheRejected:1 CacheDrawBytes:0", " CacheRejected:1 CacheDrawBytes:5",
                            " CacheRejected:0 CacheDrawBytes:4294967296",
                            " CacheRejected:0 CacheDrawBytes:"+("4" if i == 0 else "0")):
                arm[0] = first.replace(previous, invalid)
                with self.subTest(invalid=invalid, arm=i), self.assertRaises(ValueError):
                    visible.verify(data)
            arm[0] = first

    def test_matched_cache_replay(self):
        for android in (True, False):
            zero = fixture(android=android, cache="zero")
            markers = fixture(android=android, cache="frozen")
            if android:
                markers["executable"] = "e"*64
            self.assertEqual(visible.compare_cache(zero, markers)["matched_ticks"], 363)
            with self.assertRaises(ValueError):
                visible.compare_cache(zero, dict(markers, archive="1"*64))
            with self.assertRaises(ValueError):
                visible.compare_cache(markers, zero)
            lookup = markers["launches"][1]
            k = next(i for i, s in enumerate(lookup) if " tick=36 " in s)
            lookup[k] = lookup[k].replace("SiteCount:27 ", "SiteCount:28 ")
            if android:
                frozen.seal(lookup)
            with self.assertRaisesRegex(ValueError, "Unmatched cache lookup controls at tick 36"):
                visible.compare_cache(zero, markers)

    def test_cache_identity_and_dark_frames(self):
        for android in (False, True):
            for cache in ("zero", "frozen"):
                data = depth(fixture("nocturne", android=android, cache=cache))
                result = visible.verify(data)
                self.assertEqual(result["cache"], cache)
                self.assertEqual(result["frozen_positive" if cache == "frozen" else "equal_rgb"], 363)
                if cache == "frozen":
                    self.assertEqual(result["blackout_positive"], 36)
                other = "zero" if cache == "frozen" else "frozen"
                with self.assertRaises(ValueError):
                    visible.verify(dict(data, cache=other))
                for lines in data["launches"]:
                    index = next(i for i, line in enumerate(lines) if " tick=325 " in line)
                    original = lines[index]
                    lines[index] = original.replace(" cache="+cache, "")
                    if android:
                        frozen.seal(lines)
                    with self.assertRaisesRegex(ValueError, "Incorrect cache"):
                        visible.verify(data)
                    lines[index] = original
                    if android:
                        frozen.seal(lines)
        data = fixture(cache="frozen")
        off, lookup = data["launches"]
        k = 2*(325-10)+1
        lookup[k] = off[k].replace("tour off", "tour lookup")
        with self.assertRaisesRegex(ValueError, "mismatches"):
            visible.verify(data)

    def test_ordinary_windows_rejects_extra_diagnostics(self):
        data = fixture()
        lines = data["launches"][0]
        for marker in ("PREPASS", "REUSE", "STATIONARY", "REPLACEMENTS", "OFRAME", "SFRAME"):
            lines.append(f"AFTERLIGHT_{marker} 10 1")
            with self.subTest(marker=marker), self.assertRaises(ValueError):
                visible.verify(data)
            lines.pop()

    def test_depth_tours(self):
        for android in (True, False):
            for zero in (True, False):
                data = depth(fixture("nocturne", android=android, zero=zero))
                result = visible.verify(data)
                self.assertEqual(result["opaque"], "depth")
                for mode in visible.ZERO_MODES if zero else visible.MODES:
                    self.assertEqual(result[mode]["opaque_depth"], dict(first=10, last=372))
                del data["opaque"]
                with self.assertRaises(ValueError):
                    visible.verify(data)
            with self.assertRaisesRegex(ValueError, "Unmatched"):
                visible.verify(depth(fixture(android=android), (1, 2)))
            data = depth(fixture(android=android))
            for change in (dict(opaque="replacement"), dict(opaque=True), dict(stationary="proof")):
                with self.assertRaises(ValueError):
                    visible.verify(dict(data, **change))
            lines = data["launches"][1]
            for i, original in enumerate(lines):
                if " tick=142 " not in original:
                    continue
                prefix = original.partition(" opaque=")[0]
                for suffix in ("", " opaque=depth:142:0:0:"+"a"*64, " stationary=proof:x",
                               *(f" opaque={marker}:{data['archive']}" for marker in
                                 ("depth:141:0:0", "depth:143:0:0", "depth:142:1:0", "depth:142:0:1",
                                  "depth:0142:0:0", "replacement:142:0:0"))):
                    lines[i] = prefix+suffix
                    if android:
                        frozen.seal(lines)
                    with self.subTest(android=android, suffix=suffix), self.assertRaises(ValueError):
                        visible.verify(data)
                break
            else:
                self.fail("missing sample")

    def test_mapped_zero(self):
        for android in (True, False):
            data = fixture(android=android, zero=True)
            result = visible.verify(data)
            self.assertEqual(result["equal_rgb"], 363)
            self.assertEqual(result["lookup"]["nonempty_retired_slots"], 363)
            self.assertEqual(result["lookup"]["rgb_sha256"], result["off"]["rgb_sha256"])
            with self.assertRaises(ValueError):
                visible.verify(dict(data, format=visible.FORMAT))
        lines = data["launches"][1]
        for i, old, new in [(0, "Orders:0", "Orders:1"), (0, "SiteCount:1", "SiteCount:0"),
                            (0, "SiteFailure:0", "SiteFailure:1"), (2, "Updates:11", "Updates:10"),
                            (1, lines[1].split()[-2], "f"*64), (631, lines[631].split()[-1], "42")]:
            saved = lines[i]
            lines[i] = saved.replace(old, new, 1)
            with self.subTest(old=old), self.assertRaises(ValueError):
                visible.verify(data)
            lines[i] = saved

    def test_partition(self):
        off, live = fixture()["launches"]
        for i, lines in enumerate((off, live)):
            del lines[2*len(door.TICKS):]
            for index, tick in enumerate(door.TICKS):
                j = 2*index
                raw = lines[j]
                m = re.search(r"view=\S+ projection=\S+ eye=\S+ lamp=\S+", raw)
                pose = f"view={'a'*64} projection={'b'*64} eye=5.7,1.55,2.6 lamp=-3,2.35,2.1,12"
                age = 1+(tick-1)%40
                sites = (2 if 41 <= tick <= 80 or tick >= 121 else 1) if age > 3 else 0
                lines[j] = (raw.replace("route=tour", "route=door").replace(m[0], pose)
                            .replace(f"Updates:{i*tick} ", f"Updates:{i*age} ")
                            .replace(f"SiteCount:{i*index} ", f"SiteCount:{i*sites} ")
                            .replace("UploadedBytes:4 ", "UploadedBytes:8 " if age == 1 else "UploadedBytes:4 "))
                gain = 10*(i+1) if 41 <= tick <= 80 or tick >= 121 else 0
                lines[j+1] = (f"AFTERLIGHT_RGB door {visible.MODES[i]} {tick} 1280x720 1280x720 "
                              f"{gain:064x} {120000+gain}")
        data = fixture(android=True)
        data["format"] = "afterlight-visible-door-v1"
        for arm, raw in zip(data["launches"], (off, live)):
            token = arm[0].split(":")[-1]
            arm[0] = arm[0].replace(":tour:", ":door:")
            stream = []
            for proof, code in zip(raw[::2], raw[1::2]):
                rgb, total = code.split()[-2:]
                stream.append(f"AFTERLIGHT_TOUR {token} rgb={rgb} sum={total} archive={data['archive']} "
                              +proof.removeprefix("AFTERLIGHT_VISIBLE "))
            arm[3:] = [stream[0], visible.VIEW, *stream[1:], ""]
            frozen.seal(arm)
        self.assertEqual(visible.verify(data)["open_positive"], 80)
        self.assertEqual(visible.verify(depth(data))["opaque_depth"], dict(first=10, last=160))
        with self.assertRaises(ValueError):
            visible.verify(dict(data, format=visible.FORMAT))
        result = door.verify(off, live)
        self.assertEqual((result["sealed_equal"], result["open_positive"], result["feedback_delay_ticks"]), (71, 80, 3))
        for tick, marker, bad in ((40, "SiteCount:1", "SiteCount:0"), (41, "Updates:1 ", "Updates:41 "),
                                  (81, "UploadedBytes:8", "UploadedBytes:4"), (121, "SiteFailure:0", "SiteFailure:1"),
                                  (41, "120020", "120010"), (81, "120000", "120001"), (121, "120020", "120021")):
            j = 2*(tick-10) + int(marker.isnumeric())
            original = live[j]
            live[j] = original.replace(marker, bad)
            self.assertNotEqual(original, live[j])
            with self.subTest(tick=tick, marker=marker), self.assertRaises(ValueError):
                door.verify(off, live)
            live[j] = original

    def test_controls(self):
        for scene in visible.FACES:
            for android in (True, False):
                result = visible.verify(fixture(scene, android=android, texels=android))
                self.assertEqual(result["blackout_equal"], 36)
                self.assertEqual(result["powered_positive"], 327)
                self.assertEqual(result["live"]["retired_site_range"], [0, 362])
                self.assertEqual(result["live"]["updates"], [10, 372])
                self.assertEqual(result["first_restored_gain"], 10)

    def test_publication_and_motion(self):
        data = fixture()
        lines = data["launches"][1]
        original = lines[2]
        for old, new in (("rays=32", "rays=31"), ("SiteCount:1 ", "SiteCount:32769 "),
                         ("SiteFailure:0", "SiteFailure:1"), ("SiteCount:1 SiteFailure:0", ""),
                         ("Updates:11", "Updates:10"), ("Fallback: Donors", "Fallback:invalid Donors"),
                         ("Lights:1", "Lights:0"), ("Sites:32768", "Sites:19132"), ("Orders:1", "Orders:0"),
                         ("Faces:276", "Faces:916"), ("Faces:6 ", "Faces:5 "), ("lamp=", "lamp=10"),
                         ("geometry=Original", "geometry=Reduced"), ("raster=1280x720", "raster=640x360"),
                         ("Enabled:false", "Enabled:true"), ("UploadedBytes:4", "UploadedBytes:0")):
            lines[2] = original.replace(old, new)
            self.assertNotEqual(lines[2], original)
            with self.subTest(field=old), self.assertRaises(ValueError):
                visible.verify(data)
        lines[2] = original
        for i, text in enumerate(lines):
            if i % 2 == 0:
                lines[i] = text.replace(f"SiteCount:{i//2} ", "SiteCount:0 ")
        with self.assertRaisesRegex(ValueError, "no retired"):
            visible.verify(data)

    def test_image_failure(self):
        data = fixture()
        off, live = data["launches"]
        for t in (324, 325, 360, 361, 372):
            i = 2*(t-10)+1
            saved = live[i]
            if 325 <= t <= 360:
                live[i] = saved[:-1]+"9" if not saved.endswith("9") else saved[:-1]+"8"
            else:
                live[i] = off[i].replace("tour off", "tour live")
            with self.subTest(tick=t), self.assertRaisesRegex(ValueError, "mismatches"):
                visible.verify(data)
            live[i] = saved

    def test_android_identity(self):
        data = fixture(android=True)
        for changes in (dict(executable=""), dict(capture_error="focus"), dict(package="other"),
                        dict(version="session-charts-"+"a"*32), dict(archive="b"*64), dict(material_texels=True)):
            with self.assertRaises(ValueError):
                visible.verify(dict(data, **changes))
        lines = data["launches"][0]
        lines[3] = lines[3].replace("SiteCount:0 ", "SiteCount:1 ")
        with self.assertRaisesRegex(ValueError, "digest"):
            visible.verify(data)
        frozen.seal(lines)
        with self.assertRaisesRegex(ValueError, "chart state"):
            visible.verify(data)

    def test_session(self):
        version = "session-visible-"+"b"*32
        info = f"package: name='{session.PACKAGE}' versionName='{version}'"
        self.assertEqual(session.apk_version(info, "visible"), version)
        with self.assertRaises(ValueError):
            session.apk_version(info, "charts")
        for action in ("play", "pixels", "short", "long", "peak"):
            for route in (*session.ROUTES, "door"):
                for mode in session.MODES:
                    args = (action, mode, route, "visible", "6", "a"*16)
                    if (mode == "lookup" and (action, route) in (("pixels", "tour"), ("short", "tour"), ("short", "idle"))
                            or mode in visible.MODES and (action, route) in
                            (("play", "tour"), ("play", "idle"), ("pixels", "tour"), ("pixels", "door"),
                             ("short", "tour"), ("short", "idle"))):
                        self.assertEqual(session.request(*args), ":".join(args))
                    else:
                        with self.assertRaises(ValueError):
                            session.request(*args)
        for flags in ("--visible", "--visible-rays 16", "--visible --point-shadows --visible-rays 0",
                      "--visible --point-shadows --visible-requests 2 --demand-timing",
                      "--visible --point-shadows --demand-timing",
                      "--visible --point-shadows --visible-rays 65", "--visible --point-shadows --opaque-replacement",
                      "--visible --point-shadows --stationary reuse", "--visible --point-shadows --chart-compute",
                      "--visible --point-shadows --charts", "--visible --point-shadows --measure"):
            with patch("sys.argv", ["build.py", "session", *flags.split()]), contextlib.redirect_stderr(io.StringIO()):
                with self.assertRaises(SystemExit):
                    build.main()

    def test_replay_and_failure_retention(self):
        data = fixture()
        with TemporaryDirectory() as root, contextlib.redirect_stdout(io.StringIO()):
            directory = Path(root)
            game = directory/"build/game.exe"
            game.parent.mkdir()
            game.write_bytes(b"mock")
            (game.parent/"game.dat").write_bytes(b"archive")
            out = directory/"report.json"
            args = ["--project", root, "--scene", "gallery", "--output", str(out)]
            def fake(cmd, *, env, **kw):
                self.assertEqual(env["KAIJU_GI_VISIBLE"], "1")
                if "opaque" in data:
                    self.assertEqual(env["KAIJU_OPAQUE_DEPTH"], "1")
                    self.assertEqual(env["AFTERLIGHT_COST_ARCHIVE"], data["archive"])
                else:
                    self.assertNotIn("KAIJU_OPAQUE_DEPTH", env)
                    self.assertNotIn("AFTERLIGHT_COST_ARCHIVE", env)
                mode = visible.MODES.index(env["AFTERLIGHT_MODE"])
                return subprocess.CompletedProcess(cmd, 0, "\n".join(data["launches"][mode]).encode())
            with patch("subprocess.run", side_effect=fake):
                visible.main(args)
                with self.assertRaises(FileExistsError):
                    visible.main(args)
            visible.main(["--replay", str(out)])
            data["archive"] = visible.sha(game.parent/"game.dat")
            depth(data)
            args[-1] = str(directory/"depth.json")
            with patch("subprocess.run", side_effect=fake):
                visible.main([*args, "--opaque-depth"])
            visible.main(["--replay", args[-1]])
            args[-1] = str(directory/"failed.json")
            with patch("subprocess.run", side_effect=subprocess.TimeoutExpired("test", 2, output=b"first line")):
                with self.assertRaises(subprocess.TimeoutExpired):
                    visible.main(args)
            report = json.loads(Path(args[-1]).read_bytes())
            self.assertEqual(report["launches"], [["first line"]])
            with self.assertRaises(ValueError):
                visible.verify(report)
