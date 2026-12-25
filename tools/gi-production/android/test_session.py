"""Host-only runner tests. These never connect to a device."""
import base64
import io
import json
from pathlib import Path
import queue
import subprocess
import tempfile
import threading
import zlib
import unittest
from unittest.mock import Mock
import zipfile

import long
import passes
import receiver_pixels
import session

TOKEN = "a"*16
SPEC = session.request("short", "shared", "tour", "adaptive", "6", TOKEN)
VIEW = "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"
READY = f"AFTERLIGHT_SESSION {SPEC}"
STATE = "Afterlight tick=60 mode=shared route=tour receiver=adaptive GI={Faces:276 Sites:6228 Skipped:0 Updates:60 Fallback: Donors:12}"
HEADER = "AFTERLIGHT # mode=shared route=tour size=1280x720 raster=1280x720 elapsed_ns=120 timestamp_ns=1"
COLUMNS = "AFTERLIGHT tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns"
PASSES = 'AFTERLIGHT_PASSES {"Frames":120,"GPU":120,"PassNS":120,"Passes":{"opaque":{"Count":120,"NS":120}}}'
DONE = f"AFTERLIGHT_DONE {TOKEN}"
LOG = "\n".join([READY, VIEW, STATE, HEADER, COLUMNS,
                 *(f"AFTERLIGHT {i+34},1,{i+33},1,0,0,0,0,1" for i in range(120)), PASSES, DONE])


class Tests(unittest.TestCase):
    def test_disabled_only_requires_two_complete_stable_launches(self):
        modes = {name: dict(renderer=dict.fromkeys(map(str, receiver_pixels.ticks("temporal16")), "a"),
                            display=["b"] * 3) for name in ("off", "repeat_off")}
        check = lambda: receiver_pixels.paired_errors(modes, "temporal16", off_only=True)
        self.assertEqual(check(), [])
        modes["repeat_off"]["display"] = ["c"] * 3
        self.assertEqual(check(), ["display repeat_off differs from off"])
        modes["repeat_off"]["renderer"]["61"] = "d"
        self.assertIn("renderer unstable within repeat_off", check())
        del modes["off"]["renderer"]["120"]
        self.assertIn("renderer unstable within off", check())
        del modes["repeat_off"]
        with self.assertRaises(ValueError):
            check()

    def test_renderer_samples(self):
        spec = session.request("play", "off", "idle", "filtered", "6", TOKEN)
        state = "GI={Faces:0 Sites:0 Lights:0 Skipped:0 Updates:0 Fallback: Donors:0}"
        digest = "b" * 64
        lines = [f"AFTERLIGHT_SESSION {spec}", f"AFTERLIGHT_DIAGNOSTIC filtered {TOKEN}", VIEW]
        for tick in (60, 90, 120):
            lines.append(f"AFTERLIGHT_PIXELS {TOKEN} tick={tick} rgb={digest} mode=off {state}")
        log = "\n".join(lines)
        self.assertEqual(receiver_pixels.renderer_samples(log, spec), dict.fromkeys(("60", "90", "120"), digest))
        for bad in (log + "\n" + lines[-1], "\n".join(lines[:-1]), log + "\nAFTERLIGHT_INVALID paused",
                    log.replace("PIXELS a", "PIXELS b"), log.replace("mode=off", "mode=live"),
                    log.replace("Fallback:", "Fallback:error"), log.replace("Updates:0", "Updates:1"),
                    log.replace("tick=90", "tick=91"), log.replace(digest, "b")):
            with self.assertRaises(ValueError):
                receiver_pixels.renderer_samples(bad, spec)

    def test_paired_images(self):
        modes = {}
        for arm in ("off", "live", "shared", "lookup", "repeat_off"):
            val = "light" if arm == "lookup" else "black"
            modes[arm] = dict(renderer=dict.fromkeys(("60", "90", "120"), val), display=[val] * 3)
        self.assertEqual(receiver_pixels.paired_errors(modes), [])
        modes["off"]["display"][2] = "tear"
        self.assertEqual(receiver_pixels.paired_errors(modes), ["display unstable within off"])
        modes["off"]["display"][2] = "black"
        modes["repeat_off"]["renderer"] = dict.fromkeys(("60", "90", "120"), "changed")
        self.assertEqual(receiver_pixels.paired_errors(modes), ["renderer repeat_off differs from off"])

    def test_receiver_bounds(self):
        device = Mock()
        focus = f"  Window #22 Window{{abc u0 {session.PACKAGE}/{session.PACKAGE}.MainActivity}}:\n"
        frame = "    mFrame=[306,312][1586,1032] last=[0,0][0,0]\n"
        other = "  Window #23 Window{abc u0 other}:\n    mFrame=[0,0][1892,2754]\n"
        device.call.return_value = other + focus + frame + other
        self.assertEqual(receiver_pixels.window(device), (306, 312))
        for invalid in (other, focus + other, (focus + frame)*2,
                        focus + frame.replace("1586", "1585")):
            device.call.return_value = invalid
            with self.assertRaises(ValueError):
                receiver_pixels.window(device)

    def test_fields(self):
        for position, invalid in enumerate(("shell", "original", "random", "../spatial", "13", "z"*16)):
            parts = SPEC.split(":")
            parts[position] = invalid
            with self.assertRaises(ValueError):
                session.request(*parts)
        with self.assertRaises(ValueError):
            session.request("long", "shared", "vault", "adaptive", "6", TOKEN)

    def test_block(self):
        rows, passes = session.validate_short(LOG, SPEC, "720p", "Surface Duo 2")
        self.assertEqual(len(rows), 122)
        self.assertEqual(passes["Passes"]["opaque"]["Count"], 120)
        for bad in [LOG.replace(READY, ""), LOG.replace(DONE, ""), LOG.replace(STATE, ""),
                    LOG.replace("Fallback:", "Fallback:error"), LOG.replace("Skipped:0", "Skipped:1"),
                    LOG.replace("Sites:6228", "Sites:7728"),
                    LOG.replace("Updates:60", "Updates:1"),
                    LOG.replace(VIEW, VIEW.replace("720p", "native")), LOG.replace("1280x720", "1892x1344"),
                    LOG.replace("1280x720", "720x1280"), LOG.replace("AFTERLIGHT 34", "broken"),
                    LOG.replace(PASSES, "AFTERLIGHT_INVALID paused\n"+PASSES)]:
            with self.assertRaises(ValueError):
                session.validate_short(bad, SPEC, "720p", "Surface Duo 2")

    def test_native_duo(self):
        native = LOG.replace("720p", "native").replace("1280x720", "1892x1344")
        session.validate_short(native, SPEC, "native", "Surface Duo 2")
        for bad in [native.replace("1892x1344", "1920x1080"), native.replace("raster=1892x1344", "raster=1280x720")]:
            with self.assertRaises(ValueError):
                session.validate_short(bad, SPEC, "native", "Surface Duo 2")

    def test_uniform_sites(self):
        for receiver in ("spatial", "lattice"):
            for subdivision, count in [("6", "7728"), ("13", "28980")]:
                spec = session.request("short", "shared", "tour", receiver, subdivision, TOKEN)
                log = LOG.replace(SPEC, spec).replace("adaptive", receiver).replace("6228", count)
                session.validate_short(log, spec, "720p", "Surface Duo 2")

    def test_filtered(self):
        for mode in ("live", "lookup", "shared"):
            spec = session.request("short", mode, "tour", "filtered", "6", TOKEN)
            log = LOG.replace(SPEC, spec).replace("adaptive", "filtered").replace("mode=shared", "mode="+mode)
            log = log.replace("Sites:6228", "Sites:828").replace("Updates:60", "Updates:1")
            marker = "AFTERLIGHT_DIAGNOSTIC filtered " + TOKEN
            marked = log.replace(VIEW, marker+"\n"+VIEW)
            session.validate_short(marked, spec, "720p", "Surface Duo 2")
            for invalid in (log, marked.replace("Updates:1", "Updates:2"), marked.replace("828", "6228")):
                with self.assertRaises(ValueError):
                    session.validate_short(invalid, spec, "720p", "Surface Duo 2")
        for action, mode in [("long", "shared"), ("short", "indirect")]:
            with self.assertRaises(ValueError):
                session.request(action, mode, "tour", "filtered", "6", TOKEN)

    def test_published_modes(self):
        version = "session-published-" + "b" * 32
        diagnostic = f"AFTERLIGHT_DIAGNOSTIC published {TOKEN}"
        build = f"AFTERLIGHT_BUILD {version} {TOKEN}"
        for mode, updates in (("off", 0), ("lookup", 1), ("shared", 60)):
            spec = session.request("short", mode, "tour", "published", "6", TOKEN)
            log = LOG.replace(SPEC, spec).replace("adaptive", "published").replace("mode=shared", "mode="+mode)
            log = log.replace(VIEW, "\n".join((diagnostic, build, VIEW))).replace("Updates:60", f"Updates:{updates}")
            if mode == "off":
                log = log.replace("Faces:276 Sites:6228", "Faces:0 Sites:0")
            else:
                log = log.replace("Sites:6228 ", "Sites:6228 Lights:1 ")
                for bad in (log.replace("Lights:1", "Lights:0"), log.replace("Donors:12", "Donors:0"),
                            log.replace("Lights:1", "Lights:11"), log.replace("Donors:12", "")):
                    with self.assertRaises(ValueError):
                        session.validate_short(bad, spec, "720p", "Surface Duo 2", version)
            session.validate_short(log, spec, "720p", "Surface Duo 2", version)
            for bad in (log.replace(diagnostic, ""), log.replace(build, ""), log.replace(version, version + "0"),
                        log.replace(diagnostic, "AFTERLIGHT_DIAGNOSTIC filtered " + TOKEN),
                        log.replace("Sites:", "Sites:828"), log.replace("Updates:", "Updates:2")):
                with self.assertRaises(ValueError):
                    session.validate_short(bad, spec, "720p", "Surface Duo 2", version)
        for action, mode, n in (("long", "lookup", "6"), ("short", "live", "6"), ("play", "lookup", "13")):
            with self.assertRaises(ValueError):
                session.request(action, mode, "tour", "published", n, TOKEN)

    def test_published_manifest(self):
        version = "session-published-" + "b" * 32
        info = f"package: name='{session.PACKAGE}' versionName='{version}'"
        self.assertEqual(session.apk_version(info, "published"), version)
        for bad in (info.replace("published-", ""), info.replace("published-", "filtered-"),
                    info.replace("published-", "published-0"), info.replace(session.PACKAGE, "other")):
            with self.assertRaises(ValueError):
                session.apk_version(bad, "published")
        with self.assertRaises(ValueError):
            session.apk_version(info, "adaptive")
        manifest = dict(session.PUBLISHED_CONFIG, receiver="published", version=version,
                        action="short", subdivisions="6", modes=["off", "shared"], routes=["tour"],
                        apk_sha256="1"*64, archive="2"*64)
        session.validate_published_manifest(manifest, "shared", "tour")
        for key in manifest:
            bad = manifest.copy()
            del bad[key]
            with self.assertRaises(ValueError):
                session.validate_published_manifest(bad, "shared", "tour")

    def test_published_pixels(self):
        version = "session-published-" + "c"*32
        spec = session.request("play", "shared", "idle", "published", "6", TOKEN)
        lines = [f"AFTERLIGHT_SESSION {spec}", f"AFTERLIGHT_DIAGNOSTIC published {TOKEN}",
                 f"AFTERLIGHT_BUILD {version} {TOKEN}", VIEW]
        state = "GI={Faces:276 Sites:6228 Lights:1 Skipped:0 Updates:1 Fallback: Donors:12}"
        for tick in (60, 90, 120):
            lines.append(f"AFTERLIGHT_PIXELS {TOKEN} tick={tick} rgb={'b'*64} mode=shared {state}")
        log = "\n".join(lines)
        self.assertEqual(len(receiver_pixels.renderer_samples(log, spec, version)), 3)
        for bad in (log.replace("6228", "828"), log.replace("Updates:1", "Updates:60"),
                    log.replace(version, "other"), log.replace("Lights:1", "Lights:0"),
                    log.replace("Donors:12", "Donors:0")):
            with self.assertRaises(ValueError):
                receiver_pixels.renderer_samples(bad, spec, version)
        modes = {}
        for arm in ("off", "shared", "lookup", "repeat_off"):
            value = "lit" if arm in ("shared", "lookup") else "off"
            modes[arm] = dict(renderer=dict.fromkeys(("60", "90", "120"), value), display=[value]*3)
        self.assertEqual(receiver_pixels.paired_errors(modes, "published"), [])
        modes["shared"]["display"] = ["off"]*3
        self.assertEqual(receiver_pixels.paired_errors(modes, "published"), ["display shared differs from lookup"])

    def test_temporal_manifest(self):
        version = "session-temporal16-" + "b"*32
        info = f"package: name='{session.PACKAGE}' versionName='{version}'"
        self.assertEqual(session.apk_version(info, "temporal16"), version)
        for receiver in ("adaptive", "filtered", "published"):
            with self.assertRaises(ValueError):
                session.apk_version(info, receiver)
        manifest = dict(session.TEMPORAL_CONFIG, receiver="temporal16", version=version,
                        action="short", subdivisions="6", modes=["off", "lookup", "shared"],
                        routes=["tour", "idle"], archive="1"*64, apk_sha256="2"*64,
                        package=session.BASE_PACKAGE + ".research")

        def validate(m):
            session.validate_locked_manifest(m, "shared", "tour", "temporal16")

        validate(manifest)
        validate(dict(manifest, package=session.BASE_PACKAGE))
        for key in manifest:
            with self.subTest(missing=key), self.assertRaises(ValueError):
                validate({k: v for k, v in manifest.items() if k != key})
        for change in [dict(modes=["shared"]), dict(modes=["off", "shared", "shared"]),
                       dict(modes=["off", "live", "shared"]), dict(routes=["tour", "tour"]),
                       dict(routes=["idle"]), dict(routes=["tour", "unknown"]),
                       dict(orders=1), dict(directions=32), dict(package="other"),
                       dict(version=version.replace("temporal16", "published")),
                       dict(published_diagnostic=session.PUBLISHED), dict(archive="invalid")]:
            with self.subTest(change=change), self.assertRaises(ValueError):
                validate(dict(manifest, **change))

    def test_temporal_depth_and_motion(self):
        version = "session-temporal16-" + "b"*32
        spec = session.request("short", "shared", "tour", "temporal16", "6", TOKEN)
        state = STATE.replace("adaptive", "temporal16").replace("Sites:6228 ", "Sites:6228 Lights:1 ")
        state = state[:-1] + " Orders:16 FeedbackAge:59 Applied:{Version:1 Orders:16 Temporal:true}}"
        lines = [f"AFTERLIGHT_DIAGNOSTIC temporal16 {TOKEN}", f"AFTERLIGHT_BUILD {version} {TOKEN}", VIEW]
        session.validate_launch(lines + [state], spec, "720p", "Surface Duo 2", version)
        for bad in [state.replace("Orders:16", "Orders:1", 1), state.replace("Updates:60", "Updates:2"),
                    state.replace("Lights:1", "Lights:0"), state.replace("Donors:12", "Donors:0")]:
            with self.assertRaises(ValueError):
                session.validate_launch(lines + [bad], spec, "720p", "Surface Duo 2", version)
        for action, mode, n in [("long", "lookup", "6"), ("play", "live", "6"), ("short", "shared", "13")]:
            with self.assertRaises(ValueError):
                session.request(action, mode, "tour", "temporal16", n, TOKEN)

    def test_temporal_consecutive_pixels(self):
        version = "session-temporal16-" + "c"*32
        spec = session.request("play", "shared", "idle", "temporal16", "6", TOKEN)
        lines = [f"AFTERLIGHT_SESSION {spec}", f"AFTERLIGHT_DIAGNOSTIC temporal16 {TOKEN}",
                 f"AFTERLIGHT_BUILD {version} {TOKEN}", VIEW]
        state = "GI={Faces:276 Sites:6228 Lights:1 Skipped:0 Updates:2 Fallback: Donors:12 Orders:16}"
        ticks = [*range(60, 70), 90, 120]
        for tick in ticks:
            lines.append(f"AFTERLIGHT_PIXELS {TOKEN} tick={tick} rgb={'b'*64} mode=shared {state}")
        log = "\n".join(lines)
        self.assertEqual(list(receiver_pixels.renderer_samples(log, spec, version)), list(map(str, ticks)))
        for bad in [log.replace("tick=64", "tick=63"), log.replace("Updates:2", "Updates:3"),
                    log.replace("Orders:16", "Orders:1 Applied:{Version:1 Orders:16 Temporal:true}"),
                    log.replace(version, "other"), log.replace("shared", "lookup")]:
            with self.assertRaises(ValueError):
                receiver_pixels.renderer_samples(bad, spec, version)

        modes = {}
        for arm in ("off", "shared", "lookup", "repeat_off"):
            value = "lit" if arm in ("shared", "lookup") else "off"
            modes[arm] = dict(renderer=dict.fromkeys(map(str, ticks), value), display=[value]*3)
        self.assertEqual(receiver_pixels.paired_errors(modes, "temporal16"), [])
        # The R1 lookup was stable at 60, 90 and 120 but failed at 64.
        modes["lookup"]["renderer"]["64"] = "glitch"
        modes["repeat_off"]["display"][2] = "glitch"
        self.assertEqual(receiver_pixels.paired_errors(modes, "temporal16"), [
            "renderer unstable within lookup", "renderer shared differs from lookup",
            "display unstable within repeat_off", "display repeat_off differs from off"])

    def test_temporal_rejected_phone_trials(self):
        path = Path(__file__).resolve().parents[3] / "docs/research/gi/p1/resume-diagnostics.zip"
        with zipfile.ZipFile(path) as z:
            for case, divergent in (("r1", 9), ("grad", 4)):
                data = json.loads(z.read(f"mobile/gi-{case}-phone-pixels.json"))
                modes = data["modes"]
                shared, lookup = (modes[m]["renderer"] for m in ("shared", "lookup"))
                self.assertEqual(sum(shared[t] != lookup[t] for t in shared), divergent)
                errors = receiver_pixels.paired_errors(modes, data["receiver"])
                self.assertIn("renderer shared differs from lookup", errors)
                for mode in modes:
                    self.assertIn("renderer unstable within " + mode, errors)

    def test_exited_process(self):
        device = Mock()
        device.call.side_effect = subprocess.CalledProcessError(1, "pidof")
        self.assertEqual(session.Device.pid(device), "")
        device.call.side_effect = subprocess.CalledProcessError(2, "pidof")
        with self.assertRaises(subprocess.CalledProcessError):
            session.Device.pid(device)

    def test_pass_report(self):
        report = json.loads(PASSES.removeprefix("AFTERLIGHT_PASSES "))
        rows = [dict(tick=34+i, sequence=33+i, gpu_ns=1, opaque_ns=1) for i in range(120)]
        session.validate_passes(rows, report)
        report.update(ShadowPagesUpdated=8, ShadowDispatches=1, FullCascades=2, Cached=0, Deferred=0)
        totals = passes.aggregate([report]*2)
        self.assertEqual(totals["calls"]["opaque"], 240)
        self.assertEqual(totals["mean_frame_ms"]["outside_opaque"], 0)
        self.assertEqual(totals["shadow_totals"]["ShadowPagesUpdated"], 16)
        report["Passes"]["opaque"]["NS"] = 119
        with self.assertRaises(ValueError):
            session.validate_passes(rows, report)

    def test_long_reused_pid(self):
        spec = session.request("long", "shared", "tour", "adaptive", "6", TOKEN)
        stream = io.StringIO(f"AFTERLIGHT_LONG done rows=0\nAFTERLIGHT_SESSION {spec}\n"
                             f"{VIEW}\nAFTERLIGHT_LONG start mode=shared\nAFTERLIGHT_INVALID paused\n")
        messages = queue.Queue()
        finished = threading.Event()
        long.pump(stream, messages, finished, spec)
        self.assertFalse(finished.is_set())
        self.assertEqual(messages.get_nowait(), "meta "+VIEW)
        self.assertEqual(messages.get_nowait(), "start mode=shared")
        self.assertEqual(messages.get_nowait(), "invalid AFTERLIGHT_INVALID paused")
        self.assertIsNone(messages.get_nowait())

    def test_review_stops_runner(self):
        device = object.__new__(session.Device)
        device.call = Mock(return_value="mCurrentFocus=Window{launcher/PlayProtectDialogsActivity}")
        with self.assertRaises(session.ReviewRequired):
            device.focused()

    def test_existing_binary(self):
        device = object.__new__(session.Device)
        device.digest = "a"*64
        path = "/data/app/~~Z=_-/org.kaiju.afterlight-xz==/base.apk"
        device.call = Mock(side_effect=[f"package:{session.PACKAGE}", "package:"+path,
                                        device.digest+"  "+path])
        self.assertTrue(device.installed())

    def test_long_published_identity(self):
        version = "session-published-" + "1"*32
        spec = session.request("long", "shared", "tour", "published", "6", TOKEN)
        state = STATE.replace("adaptive", "published").replace("Sites:6228 ", "Sites:6228 Lights:1 ")
        stream = io.StringIO(f"AFTERLIGHT_SESSION {spec}\nAFTERLIGHT_DIAGNOSTIC published {TOKEN}\n"
                             f"AFTERLIGHT_BUILD {version} {TOKEN}\n{VIEW}\n{state}\n")
        messages = queue.Queue()
        long.pump(stream, messages, threading.Event(), spec)
        metadata = [messages.get_nowait().removeprefix("meta ") for _ in range(4)]
        session.validate_launch(metadata, spec, "720p", "Surface Duo 2", version)
        for i in range(4):
            with self.assertRaises(ValueError):
                session.validate_launch(metadata[:i]+metadata[i+1:], spec, "720p", "Surface Duo 2", version)
        with self.assertRaises(ValueError):
            session.validate_launch(metadata, spec, "720p", "Surface Duo 2", version+"0")

    def test_long_launch(self):
        spec = session.request("long", "shared", "tour", "adaptive", "6", TOKEN)
        stream = io.StringIO(f"AFTERLIGHT_SESSION {spec}\n{VIEW}\n{STATE}\n"
                             "AFTERLIGHT_LONG start mode=shared route=tour size=1280x720 raster=1280x720 faces=276 updates=360\n")
        messages = queue.Queue()
        long.pump(stream, messages, threading.Event(), spec)
        metadata = [messages.get_nowait().removeprefix("meta ") for _ in range(2)]
        dims = session.validate_launch(metadata, spec, "720p", "Surface Duo 2")
        tour = long.Tour("shared", io.BytesIO())
        self.assertFalse(tour.accept(messages.get_nowait()))
        self.assertEqual(tour.dims, tuple("x".join(pair) for pair in dims))


class EarlyListenerTests(unittest.TestCase):
    def test_only_whole_valid_off_session_can_be_reused(self):
        spec = session.request("long", "off", "tour", "adaptive", "6", TOKEN)
        manifest = dict(size="720p", model="Surface Duo 2", receiver="adaptive", subdivisions="6")
        lines = ["AFTERLIGHT_SESSION " + spec, VIEW,
                 "Afterlight tick=60 mode=off route=tour receiver=adaptive "
                 "GI={Faces:0 Sites:0 Lights:0 Skipped:0 Updates:0 Fallback: Donors:0}",
                 "AFTERLIGHT_LONG start mode=off route=tour size=1280x720 raster=1280x720 faces=0 updates=0"]
        raw = b"".join(long.analysis.ROW.pack(i+362, i*500000000, i+1, 5, 0) for i in range(3601))
        for i in range(0, 3601, 45):
            data = raw[i*40:(i+45)*40]
            lines.append(f"AFTERLIGHT_LONG rows {i} {zlib.crc32(data):08x} {base64.b64encode(data).decode()}")
        lines.append("AFTERLIGHT_LONG done rows=3601 ns=1800000000000 faces=0 updates=0")
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp)
            (source/"manifest.json").write_text(json.dumps(manifest))
            (source/"off.bin").write_bytes(raw)
            (source/"off.csv").write_text("seconds,T\n0,42\n")
            _, stats = long.analysis.read(source, "off")
            (source/"off-summary.json").write_text(json.dumps(stats))
            contents = "\n".join(lines)
            (source/"off.log").write_text(contents)
            dest = source/"accepted"
            dest.mkdir()
            self.assertEqual(session.completed_off(source, dest, manifest), ("1280x720", "1280x720"))
            for file in dest.iterdir():
                self.assertEqual(file.read_bytes(), (source/file.name).read_bytes())
            reject = source/"reject"
            reject.mkdir()
            for bad in [contents.replace(spec, spec+" extra"), contents.replace("rows 0 ", "rows 45 "),
                        contents.replace(lines[5], lines[4]), "\n".join(lines[:-1]), contents+"\n"+lines[-1]]:
                (source/"off.log").write_text(bad)
                with self.assertRaises(ValueError):
                    session.completed_off(source, reject, manifest)
                self.assertFalse(list(reject.iterdir()))
            (source/"off.log").write_text(contents)
            for file, broken in [("off-summary.json", b"{}"), ("off.bin", raw[:-40]), ("manifest.json", b"{}")]:
                path = source/file
                previous = path.read_bytes()
                path.write_bytes(broken)
                with self.assertRaises(ValueError):
                    session.completed_off(source, reject, manifest)
                self.assertFalse(list(reject.iterdir()))
                path.write_bytes(previous)

    def test_pid_and_tag(self):
        lines = ["12-23 18:07:32.534 30257 30285 I KaijuEngineLog: " + READY + "\n",
                 "12-23 18:07:32.534 30257 30285 I AnotherTag: " + VIEW,
                 "12-23 18:07:32.534 3025 30257 I KaijuEngineLog: " + READY,
                 "12-23 18:07:32.534 30257 30285 I KaijuEngineLog: " + VIEW]
        self.assertEqual(list(long.from_pid(lines, "30257")), [READY+"\n", VIEW+"\n"])
        with self.assertRaises(ValueError):
            list(long.from_pid(lines, ""))


if __name__ == "__main__":
    unittest.main()
