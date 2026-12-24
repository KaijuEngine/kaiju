"""Offline startup and loss tests for the two bounded Android log streams."""
from contextlib import redirect_stderr
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import MagicMock, Mock, patch

import session
import receiver_pixels
import retention_phone
import test_session as short
import test_tour_pixels as pixels
import tour_pixels


def tagged(text, pid="30257", tag="KaijuEngineLog"):
    return "".join(f"12-23 18:07:32.534 {pid} 30285 I {tag}: {s}\n" for s in text.splitlines())


def retained():
    token = short.TOKEN
    spec = session.request("short", "off", "idle", "temporal16", "6", token)
    passes = {k: {"Count": 120, "NS": 120} for k in ("retained-inputs", "combine", "blit")}
    report = dict(Frames=120, GPU=480, PassNS=360, Passes=passes)
    lines = ["AFTERLIGHT_SESSION "+spec, f"AFTERLIGHT_DIAGNOSTIC temporal16 {token}",
             f"AFTERLIGHT_BUILD {pixels.VERSION} {token}", short.VIEW,
             "Afterlight tick=60 mode=off route=idle receiver=temporal16 GI={Faces:0 Sites:0 "
             "Skipped:0 Updates:0 Fallback: Donors:0}",
             "AFTERLIGHT # mode=off route=idle size=1280x720 raster=1280x720 elapsed_ns=120 "
             "timestamp_ns=1 bits=64 gpu=fixture", short.COLUMNS,
             *(f"AFTERLIGHT {i+34},1,{i+33},4,0,0,0,0,0" for i in range(120)),
             "AFTERLIGHT_SCENES frames=120 selection_free=120",
             *(f"AFTERLIGHT_REUSE idle off sequence {i+33} hit 16224 1 true 4 0 1 "
               "retained-inputs=1 combine=1 blit=1" for i in range(120)),
             "AFTERLIGHT_PASSES "+json.dumps(report), short.DONE]
    return spec, "\n".join(lines)


class StreamTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.path = Path(self.tmp.name)/"run.csv"
        self.device = object.__new__(session.Device)
        self.device.adb = ["fake-adb", "-s", "serial"]
        self.device.version = pixels.VERSION
        self.device.args = Mock(size="720p", model="Surface Duo 2")
        self.device.pid = Mock(return_value="30257")
        self.device.check = Mock()
        self.device.focused = Mock(return_value=True)
        listener = patch.object(session.subprocess, "Popen")
        self.popen = listener.start()
        self.addCleanup(listener.stop)
        self.proc = self.popen.return_value.__enter__.return_value
        self.proc.poll.return_value = None

    def stream(self, text, spec=short.SPEC):
        self.proc.stdout = io.StringIO(text)

        def launch(*parts):
            self.assertEqual(list(parts), spec.split(":")[:3])
            self.assertEqual(self.popen.call_args.args[0], [*self.device.adb, "logcat", "-T", "1",
                                                           "-v", "threadtime", "-s", "KaijuEngineLog:I"])
            return "30257", spec
        self.device.launch = launch

    def test_idle_session_survives_rotation_and_rejects_late_pause(self):
        token = short.TOKEN
        spec = session.request("play", "off", "idle", "filtered", "6", token)
        self.device.args.receiver = "filtered"
        state = "GI={Faces:0 Sites:0 Lights:0 Skipped:0 Updates:0 Fallback: Donors:0}"
        digest = "b"*64
        log = "\n".join([f"AFTERLIGHT_SESSION {spec}", f"AFTERLIGHT_DIAGNOSTIC filtered {token}", short.VIEW,
                         *(f"AFTERLIGHT_PIXELS {token} tick={t} rgb={digest} mode=off {state}" for t in (60, 90, 120))])
        with patch.object(receiver_pixels, "window"), patch.object(receiver_pixels, "display", return_value=b"rgb"):
            self.stream(tagged(log, "3025")+tagged(log), spec)
            self.assertEqual(receiver_pixels.capture(self.device, "off", True),
                             ([b"rgb"]*3, dict.fromkeys(("60", "90", "120"), digest)))
            for bad in (log+"\nAFTERLIGHT_INVALID paused", log+"\nAFTERLIGHT_SESSION "+spec,
                        log.replace("tick=60", "tick=61"), log.replace(token, "c"*16)):
                self.stream(tagged(bad), spec)
                with self.assertRaises((RuntimeError, ValueError)):
                    receiver_pixels.capture(self.device, "off", True)

    def test_short_pid_tag_and_nonce_before_recording(self):
        self.stream(tagged(short.LOG, "3025") + tagged(short.LOG, tag="Other") +
                    tagged(short.LOG.replace(short.TOKEN, "b"*16)) + tagged(short.LOG))
        self.device.short(self.path, "shared", "tour")
        self.assertEqual(self.path.with_suffix(".log").read_text(), short.LOG)
        self.assertTrue(self.path.exists())
        self.proc.terminate.assert_called_once()
        self.proc.wait.assert_called_once()

    def test_reject_missing_identity_rows_completion_and_pause(self):
        for log in (short.LOG.replace(short.READY, short.READY+"0"),
                    short.LOG.replace(short.VIEW, "AFTERLIGHT_INVALID paused"),
                    short.LOG.replace(short.READY, short.READY+"\n"+short.READY),
                    short.LOG.replace(short.COLUMNS, ""), short.LOG.replace(short.DONE, ""),
                    short.LOG+"\n"+short.DONE, short.LOG+"\nAFTERLIGHT_INVALID paused",
                    short.LOG.replace(short.DONE, "AFTERLIGHT_DONE "+"c"*16)):
            self.stream(tagged(log))
            with self.assertRaises((RuntimeError, ValueError)):
                self.device.short(self.path, "shared", "tour")
            self.assertFalse(self.path.exists())

    def test_reader_failure_and_disconnect(self):
        self.stream(tagged(short.LOG))
        broken = MagicMock()
        broken.__iter__.side_effect = OSError("lost pipe")
        self.proc.stdout = broken
        with self.assertRaisesRegex(RuntimeError, "reader failed"):
            self.device.short(self.path, "shared", "tour")
        self.stream(tagged(short.LOG))
        self.proc.poll.return_value = 1
        with self.assertRaisesRegex(RuntimeError, "interrupted"):
            self.device.short(self.path, "shared", "tour")
        self.assertFalse(self.path.exists())

    def test_launch_failure_stops_listener(self):
        self.device.launch = Mock(side_effect=session.ReviewRequired("locked"))
        with self.assertRaises(session.ReviewRequired):
            self.device.short(self.path, "shared", "tour")
        self.proc.terminate.assert_called_once()
        self.proc.wait.assert_called_once()

    def test_process_change_or_unconfirmed_focus(self):
        self.stream(tagged(short.LOG))
        self.device.pid.return_value = "3025"
        with self.assertRaisesRegex(RuntimeError, "process changed"):
            self.device.short(self.path, "shared", "tour")
        self.stream(tagged(short.LOG))
        self.device.pid.return_value = "30257"
        self.device.focused.return_value = False
        with self.assertRaisesRegex(RuntimeError, "Unconfirmed foreground"):
            self.device.short(self.path, "shared", "tour")
        self.assertFalse(self.path.exists())

    def test_pixels_exact_launch_and_lost_sample(self):
        frames = pixels.fixture()["launches"][0]
        spec = frames[0].split()[1]
        self.stream(tagged("\n".join(frames)), spec)
        saved = []
        tour_pixels.capture(self.device, "off", saved)
        self.assertEqual(saved, frames)
        self.assertGreaterEqual(self.device.check.call_count, 2)
        self.stream(tagged("\n".join(frames[:20]+frames[21:])), spec)
        with self.assertRaises(ValueError):
            tour_pixels.capture(self.device, "off", [])
        self.stream(tagged("\n".join(frames[:-1])), spec)
        with self.assertRaisesRegex(RuntimeError, "ended early"):
            tour_pixels.capture(self.device, "off", [])

    def test_retention_entry_preserves_proof_requirement(self):
        spec, log = retained()

        def collect(args):
            self.assertEqual((args.model, args.size, args.receiver), ("Surface Duo 2", "720p", "temporal16"))
            self.stream(tagged(log), spec)
            self.device.short(self.path, "off", "idle")
            # The ordinary CSV check alone cannot validate omitted work.
            self.path.with_suffix(".log").write_text(log.replace("hit 16224 1", "cold 16224 1"))
            with self.assertRaises(ValueError):
                session.measure.read(self.path)

        with patch.dict(os.environ, LOCALAPPDATA=self.tmp.name), \
                patch.object(session.measure, "read", session.measure.read), \
                patch.object(session, "validate_passes", session.validate_passes), \
                patch.object(session, "run", side_effect=collect) as run:
            argv = ["short", "--serial", "serial", "--apk", "fake.apk", "--output", self.tmp.name]
            with redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                retention_phone.main([*argv, "--routes", "lamp"])
            run.assert_not_called()
            retention_phone.main(argv)
            run.assert_called_once()
        with self.assertRaises(ValueError):
            session.measure.read(self.path)


if __name__ == "__main__":
    unittest.main()
