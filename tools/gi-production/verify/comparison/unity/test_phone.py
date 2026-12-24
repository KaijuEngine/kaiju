"""Offline Unity collector tests. Both subprocess entry points are mocked."""
from contextlib import redirect_stdout
import io
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import threading
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

import android
import phone


TOKEN = "ab0123456789cdef"
PID = "30257"
APP = android.PACKAGE+"/com.unity3d.player.UnityPlayerActivity"
FOCUS = "mCurrentFocus=Window{b905 u0 "+APP+"}"
INTENT = "capture:tour:off:"+TOKEN
PREFIX = "AFTERLIGHT_ANDROID "+TOKEN+" "
START = PREFIX+"start "+INTENT+" Vulkan Adreno (TM) 660 backend=compute build=a12b"
DONE = PREFIX+"complete capture tour off size=1280x720 pipeline=PC_RPAsset frames=372"
FAIL = PREFIX+"failed Lost focus"
NAME = "capture-tour-off"


def tagged(event, pid=PID, tag="Unity", level=None):
    level = level or ("E" if event == FAIL else "I")
    return f"12-23 18:12:34.567 {pid} 30258 {level} {tag}   : {event}\n"


class Tests(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(TemporaryDirectory()))
        self.out = self.root/"evidence"
        apk = self.root/"Android/Afterlight.apk"
        apk.parent.mkdir()
        apk.write_bytes(b"fixture")
        self.installed = android.digest(apk)
        scene = self.root/"Assets/Inputs/Gallery.json"
        scene.parent.mkdir(parents=True)
        scene.write_text("{}")
        (scene.parent/"manifest.json").write_text(json.dumps({"outputs": {"Gallery.json": android.digest(scene)}}))
        self.enterContext(redirect_stdout(io.StringIO()))
        self.enterContext(patch.object(android.secrets, "token_hex", side_effect=[TOKEN, "1"*16]))
        self.enterContext(patch.object(android, "sessions", return_value=[
            (NAME, "capture", "tour", "off"), ("tour-0-0-off", "measure", "tour", "off")]))
        self.replay = self.enterContext(patch.object(android, "replay", return_value={"verified": True}))
        self.popen = self.enterContext(patch.object(phone.subprocess, "Popen"))
        self.run = self.enterContext(patch.object(phone.subprocess, "run", side_effect=self.respond))
        self.proc = self.popen.return_value
        self.proc.poll.return_value = None
        self.proc.stdout = io.StringIO(tagged(START)+tagged(DONE))
        self.record = PID+" "+START
        self.screen = "mCurrentFocus=null"
        self.focuses = iter([FOCUS, FOCUS])
        self.started = False
        self.pulled = False
        self.pid = PID
        self.status = "Starting: Intent\nStatus: ok\nActivity: "+APP
        self.done = dict(graphics="Vulkan", gpu="Adreno (TM) 660", backend="compute", build="a12b",
                         pipeline="PC_RPAsset", presented=372)

    def respond(self, cmd, **kwargs):
        self.assertEqual(cmd[:3], ["fixture", "-s", "test"])
        args = tuple(cmd[3:])
        responses = {
            ("shell", "getprop", "ro.product.model"): "Surface Duo 2",
            ("shell", "pm", "path", android.PACKAGE): "package:/data/app/example/base.apk",
            ("shell", "sha256sum", "/data/app/example/base.apk"): self.installed+"  base.apk",
            ("shell", "dumpsys", "window", "policy"): "showing=false",
            ("shell", "dumpsys", "thermalservice"): "Thermal Status: 0",
            ("shell", "dumpsys", "battery"): "level: 76\ntemperature: 301",
            ("shell", "pidof", android.PACKAGE): self.pid,
        }
        if args == ("shell", "dumpsys", "window"):
            text = next(self.focuses) if self.started else self.screen
        elif args == ("shell", "am", "start", "-W", "-S", "-n", APP, "--es", "gallery", INTENT):
            self.assertFalse(self.started)
            self.popen.assert_called_once()
            self.assertEqual(self.popen.call_args.args[0], ["fixture", "-s", "test", "logcat", "-T", "1",
                                                          "-v", "threadtime", "-s", "Unity:I"])
            self.started = True
            text = self.status
        elif args == ("pull", android.REMOTE+"/"+TOKEN, self.out/NAME):
            self.assertFalse(self.pulled)
            self.proc.terminate.assert_called_once()
            self.proc.wait.assert_called_once()
            self.pulled = True
            (self.out/NAME).mkdir()
            (self.out/NAME/"done.json").write_text(json.dumps(self.done))
            if self.record:
                (self.out/NAME/"started.txt").write_text(self.record)
            text = "pulled"
        else:
            text = responses[args]  # Any extra call is a test failure.
        return SimpleNamespace(returncode=0, stdout=text)

    def collect(self, captures_only=True):
        phone.collect("fixture", "test", self.root, self.out, False, captures_only)

    def reject(self, message):
        with self.assertRaisesRegex((ValueError, RuntimeError), message):
            self.collect()
        self.assertFalse(self.pulled)
        self.assertFalse((self.out/"results.json").exists())
        self.assertFalse((self.out/"host.jsonl").exists())

    def test_file_start_and_terminal(self):
        self.proc.stdout = io.StringIO(tagged(DONE))
        self.collect()
        self.assertTrue(self.pulled)

    def test_missing_checkpoint(self):
        self.record = None
        with self.assertRaisesRegex(ValueError, "Missing start"):
            self.collect()

    def test_wrong_pid_checkpoint(self):
        self.record = "1 "+START
        with self.assertRaisesRegex(ValueError, "launch PID"):
            self.collect()

    def test_changed_checkpoint(self):
        self.record += " unexpected"
        with self.assertRaisesRegex(ValueError, "metadata differ"):
            self.collect()

    def test_focused_launch_exact_pid_tag_and_token(self):
        self.proc.stdout = io.StringIO(tagged("private", pid="3025", level="E") +
                                      tagged(FAIL.replace(TOKEN, "b"*16), level="E") +
                                      tagged(START.replace(TOKEN, "f"*16)) + tagged(FAIL, tag="UnityOther") +
                                      tagged(DONE.replace(TOKEN, TOKEN+"1")) + tagged(START) + tagged(DONE))
        self.collect()
        proof = json.loads((self.out/"host.jsonl").read_text())
        self.assertEqual(proof["events"], [START, DONE])
        self.assertEqual(proof["pid"], PID)
        self.assertEqual(proof["before"], dict(temperature_tenths_C=301, level=76, thermal=0))
        self.assertTrue(self.pulled)
        self.assertFalse((self.out/"failure.json").exists())
        self.replay.assert_called_with(self.out, captures_only=True)

    def test_quit_after_queued_completion(self):
        # Force delivery of both records before the simulated exit probe.
        self.focuses = iter([FOCUS, "mCurrentFocus=null"])
        self.enterContext(patch.object(phone, "threading", Event=threading.Event, Thread=lambda target, daemon:
                                       Mock(start=target, is_alive=Mock(return_value=False))))
        self.collect()
        self.assertTrue(self.pulled)

    def test_security_dialog(self):
        self.screen = "mFocusedApp=ActivityRecord{launcher/PlayProtectDialogsActivity}"
        self.reject("security review")
        self.popen.assert_not_called()

    def test_foreground_required(self):
        self.focuses = iter([FOCUS.replace("org.", "foreign.org."), "mFocusedApp="+APP])
        self.reject("Unverified presentation")

    def test_lost_focus_before_completion(self):
        self.focuses = iter([FOCUS, "mCurrentFocus=null"])
        closed = threading.Event()

        def stream():
            yield tagged(START)
            closed.wait(timeout=5)

        self.proc.stdout = stream()
        self.proc.terminate.side_effect = closed.set
        self.reject("lost focus")
        self.assertTrue(closed.is_set())

    def test_wrong_player(self):
        self.installed = "1"*64
        self.reject("Wrong player")
        self.popen.assert_not_called()

    def test_launch_failure(self):
        self.status = "Status: ok-ish"
        self.reject("Launch failed")
        self.proc.terminate.assert_called_once()

    def test_multiple_processes(self):
        self.pid += " 30258"
        self.reject("Missing Unity process")

    def test_wrong_pid(self):
        self.proc.stdout = io.StringIO(tagged(START)+tagged(DONE, pid=PID+"0"))
        self.reject("Unexpected Unity PID")

    def test_wrong_token_only(self):
        self.proc.stdout = io.StringIO((tagged(START)+tagged(DONE)).replace(TOKEN, "f"*16))
        self.reject("ADB log stream ended")

    def test_wrong_pid_error_is_not_recorded(self):
        self.proc.stdout = io.StringIO(tagged(FAIL, pid=PID+"0")+tagged(START)+tagged(DONE))
        self.reject("Unexpected Unity PID")
        self.assertFalse((self.out/"failure.json").exists())

    def test_fail_marker(self):
        self.proc.stdout = io.StringIO(tagged(START)+tagged(FAIL))
        self.reject("failed Lost focus")

    def test_duplicate_start(self):
        self.proc.stdout = io.StringIO(tagged(START)*2+tagged(DONE))
        self.reject("Unexpected session event")

    def test_duplicate_completion(self):
        self.proc.stdout = io.StringIO(tagged(START)+tagged(DONE)*2)
        self.reject("Additional Unity session marker")

    def test_late_failure(self):
        self.proc.stdout = io.StringIO(tagged(START)+tagged(DONE)+tagged(FAIL))
        self.reject("failed Lost focus")

    def test_prelaunch_shader_error_for_player_only(self):
        detail = "Shader error in Surface Cache GI "+"x"*900
        self.proc.stdout = io.StringIO(tagged("foreign", pid="3025", level="E") +
                                      tagged("other", tag="UnityOther", level="F") +
                                      tagged(detail, level="E") + tagged(START) + tagged(DONE))
        self.reject("Unity E in PID 30257: Shader error")
        saved = json.loads((self.out/"failure.json").read_text())
        self.assertEqual(saved, dict(token=TOKEN, pid=PID, level="E", message=detail[:512]))

    def test_fatal_after_start(self):
        self.proc.stdout = io.StringIO(tagged(START)+tagged("driver failure", level="F")+tagged(DONE))
        self.reject("Unity F in PID 30257: driver failure")

    def test_incomplete_stream(self):
        self.proc.stdout = io.StringIO(tagged(START))
        self.reject("ADB log stream ended")

    def test_listener_disconnect(self):
        self.proc.poll.return_value = 1
        self.reject("logcat interrupted")

    def test_reader_exception(self):
        self.proc.stdout = Mock(__iter__=Mock(side_effect=OSError("broken pipe")))
        self.reject("reader failed")

    def test_late_completion(self):
        self.enterContext(patch.object(phone, "time", monotonic=Mock(side_effect=[0, 1, 241])))
        self.reject("incomplete")

    def test_exact_backend_witness(self):
        self.done["backend"] = "hardware"
        with self.assertRaisesRegex(ValueError, "metadata differ"):
            self.collect()
        self.assertFalse((self.out/"host.jsonl").exists())

    def test_cross_arm_failure_prevents_measurement(self):
        self.replay.side_effect = [{}, ValueError("No positive GI response")]
        with self.assertRaisesRegex(ValueError, "No positive GI response"):
            self.collect(captures_only=False)
        self.replay.assert_called_with(self.out, captures_only=True)
        self.popen.assert_called_once()
        self.assertFalse((self.out/"results.json").exists())


if __name__ == "__main__":
    unittest.main()
