"""Collect a fresh Unity Gallery run from the authorized Duo 2. No installation."""
import argparse
from contextlib import contextmanager
import json
from pathlib import Path
import queue
import re
import subprocess
import threading
import time

import android
from android import PACKAGE, require


@contextmanager
def markers(adb, serial, token, failure_path=None):
    """Listen before am start. Keep nonce markers and one same-process error."""
    require(re.fullmatch("[0-9a-f]{16}", token), "Invalid Unity token")
    stream = subprocess.Popen([adb, "-s", serial, "logcat", "-T", "1", "-v", "threadtime", "-s", "Unity:I"],
                              stdout=subprocess.PIPE, text=True, encoding="utf8")
    records = queue.SimpleQueue()
    pattern = re.compile(r"^\S+\s+\S+\s+(\d+)\s+\d+\s+([IWEF])\s+Unity\s*:\s*(.*)$")
    prefix = "AFTERLIGHT_ANDROID "+token+" "
    identified = threading.Event()
    player_pid = None

    def receive():
        try:
            for line in stream.stdout:
                match = pattern.match(line)
                if not match:
                    continue
                pid, level, text = match.groups()
                # A reused PID may still have a previous Gallery launch in
                # the one-line backlog. Never attribute that nonce to this run.
                if re.match(r"AFTERLIGHT_ANDROID [0-9a-f]{16} ", text) and not text.startswith(prefix):
                    continue
                if level in ("E", "F"):
                    # Native shader or startup failures can precede the C#
                    # log callback. Never queue another process's diagnostics.
                    identified.wait()
                    if pid == player_pid:
                        records.put((pid, level, text[:512]))
                        return
                    if text.startswith(prefix):
                        records.put((pid, level, ""))
                        return
                elif text.startswith(prefix):
                    records.put((pid, level, text))
        except Exception as exc:
            records.put(exc)
        finally:
            records.put(None)

    def event(record):
        if isinstance(record, Exception):
            raise RuntimeError("Unity log reader failed") from record
        pid, level, text = record
        require(pid == player_pid, "Unexpected Unity PID")
        if level in ("E", "F"):
            if failure_path is not None:
                with failure_path.open("x", encoding="utf8") as f:
                    json.dump(dict(token=token, pid=pid, level=level, message=text), f)
            raise RuntimeError(f"Unity {level} in PID {pid}: {text}")
        return text

    def read(pid, timeout):
        nonlocal player_pid
        require(pid.isdecimal() and player_pid in (None, pid), "Unexpected Unity PID")
        player_pid = pid
        identified.set()
        try:
            record = records.get(timeout=timeout)
        except queue.Empty:
            return None
        require(record is not None, "ADB log stream ended")
        return event(record)

    thread = threading.Thread(target=receive, daemon=True)
    thread.start()
    try:
        yield read
        require(stream.poll() is None, "Unity logcat interrupted")
    finally:
        identified.set()
        if stream.poll() is None:
            stream.terminate()
        stream.wait(timeout=5)
        thread.join(timeout=5)
        require(not thread.is_alive(), "Unity log reader did not stop")
        stream.stdout.close()
    # The reader is joined, so nothing can arrive behind its sentinel. Never
    # silently drop a second completion or a failure queued behind the first.
    tail = records.get_nowait()
    if tail is not None:
        event(tail)
        raise ValueError("Additional Unity session marker")


def collect(adb, serial, project, out, linear, captures_only):
    apk = project / "Android/Afterlight.apk"
    app = PACKAGE + "/com.unity3d.player.UnityPlayerActivity"
    window = re.compile(r"(?:\s|=)"+re.escape(app)+r"(?=[\s}]|$)")

    def call(*args, timeout=30):
        result = subprocess.run([adb, "-s", serial, *args], capture_output=True,
                                text=True, errors="replace", timeout=timeout)
        if result.returncode:
            raise RuntimeError(f"ADB {args[0]} failed with exit {result.returncode}")
        return result.stdout.strip()

    def identity():
        require(call("shell", "getprop", "ro.product.model") == "Surface Duo 2", "Wrong device")
        loc = call("shell", "pm", "path", PACKAGE)
        require(re.fullmatch(r"package:/data/app/[A-Za-z0-9_./+=~-]+/base\.apk", loc), "Missing single APK")
        installed = call("shell", "sha256sum", loc[8:]).split()
        require(installed and installed[0] == android.digest(apk), "Wrong player")
        return installed[0]

    def focus():
        state = call("shell", "dumpsys", "window")
        lines = [s for s in state.splitlines() if "mCurrentFocus=" in s or "mFocusedApp=" in s]
        require(not any("PlayProtectDialogsActivity" in s for s in lines), "Phone security review pending")
        return any("mCurrentFocus=" in s and window.search(s) for s in lines)

    def thermal():
        battery = call("shell", "dumpsys", "battery")
        state = call("shell", "dumpsys", "thermalservice")
        return {"temperature_tenths_C": int(re.search(r"temperature: (-?\d+)", battery)[1]),
                "level": int(re.search(r"level: (\d+)", battery)[1]),
                "thermal": int(re.search(r"Thermal Status: (\d+)", state)[1])}

    expected_apk = identity()
    android.plan(project, out, linear)
    plan = json.loads((out/"plan.json").read_bytes())
    require(plan["apk_sha256"] == expected_apk, "Player changed during planning")
    checked_captures = False
    for spec in plan["sessions"]:
        name, token = spec["name"], spec["token"]
        action, route, mode, _ = spec["intent"].split(":")
        if action == "measure":
            if captures_only:
                break
            if not checked_captures:
                # Single-session replays cannot establish an on/off response.
                android.replay(out, captures_only=True)
                checked_captures = True
        require("showing=false" in call("shell", "dumpsys", "window", "policy"), "Device locked")
        focus()
        before = thermal()
        print(name, "begin", before, flush=True)
        marker = f"AFTERLIGHT_ANDROID {token} "
        events = []
        with markers(adb, serial, token, out/"failure.json") as read:
            result = call("shell", "am", "start", "-W", "-S", "-n", app, "--es", "gallery", spec["intent"])
            require("Status: ok" in result.splitlines(), "Launch failed")
            pid = call("shell", "pidof", PACKAGE)
            require(pid.isdecimal(), "Missing Unity process")
            deadline = time.monotonic() + 240
            foreground = False
            while True:
                focused = focus()
                foreground |= focused
                # Application.Quit follows the completion marker immediately.
                # A probe may return after exit. Accept only a completion that
                # has already arrived if foreground was lost during that probe.
                lost = foreground and not focused
                event = read(pid, 0 if lost else .5 if focused else 1)
                if time.monotonic() > deadline:
                    raise RuntimeError(f"{name} incomplete {events}")
                if event:
                    events.append(event)
                    print(event, flush=True)
                    if event.startswith(marker+"complete "):
                        break
                    require(len(events) == 1 and event.startswith(marker+"start "+spec["intent"]+" Vulkan "),
                            f"Unexpected session event {event}")
                if lost:
                    raise RuntimeError(f"{name} lost focus")
            require(foreground and len(events) in (1, 2) and
                    events[-1].startswith(marker+f"complete {action} {route} {mode} size=1280x720 "),
                    f"Unverified presentation {name}, foreground={foreground}, markers={len(events)}")
            after = thermal()
        require(not (out/name).exists(), "Existing evidence")
        call("pull", spec["remote"], out/name, timeout=120)
        android.replay(out, name)
        run = json.loads((out/name/"done.json").read_bytes())
        checkpoint = android.start_record(out/name, run, spec["intent"], pid)
        if len(events) == 1:
            events.insert(0, checkpoint)
        expected = [
            marker+f"start {spec['intent']} {run['graphics']} {run['gpu']} backend={run['backend']} build={run['build']}",
            marker+f"complete {action} {route} {mode} size=1280x720 pipeline={run['pipeline']} frames={run['presented']}"
        ]
        require(events == expected, "Launch and session metadata differ")
        with (out/"host.jsonl").open("a", encoding="utf8") as log:
            log.write(json.dumps(dict(name=name, pid=pid, events=events, before=before, after=after))+"\n")
        print(name, "verified", after, flush=True)
    require(identity() == expected_apk, "Player changed during the run")
    result = android.replay(out, captures_only=captures_only)
    (out/"results.json").write_text(json.dumps(result, indent=2), encoding="utf8")
    print(result.get("host_ms", "Capture checks passed"))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("project", type=Path)
    cli.add_argument("out", type=Path)
    cli.add_argument("--adb", type=Path, required=True)
    cli.add_argument("--serial", required=True)
    cli.add_argument("--linear", action="store_true")
    cli.add_argument("--captures-only", action="store_true")
    args = cli.parse_args()
    collect(args.adb, args.serial, args.project.resolve(), args.out.resolve(),
            args.linear, args.captures_only)
