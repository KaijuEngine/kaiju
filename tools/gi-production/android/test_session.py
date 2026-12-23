"""Host-only runner tests. These never connect to a device."""
import io
import json
import queue
import threading
import unittest
from unittest.mock import Mock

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


if __name__ == "__main__":
    unittest.main()
