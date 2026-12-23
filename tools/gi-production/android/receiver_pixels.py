"""Check that the selected receiver actually changes the Duo 2 display."""
import argparse
import hashlib
import json
from pathlib import Path
import os
import re
import struct
import subprocess
import time

import session


def window(device):
    # The Duo can present one panel to the app and both panels to screencap.
    windows = device.call("shell", "dumpsys", "window", "windows")
    activity = session.PACKAGE + "/" + session.PACKAGE + ".MainActivity}"
    frames = [match.groups() for block in re.split(r"(?m)^\s*Window #\d+ Window\{", windows)
              if activity in block.partition("\n")[0]
              for match in re.finditer(r"mFrame=\[(\d+),(\d+)\]\[(\d+),(\d+)\]", block)]
    if len(frames) != 1:
        raise ValueError("Expected one Afterlight window")
    x, y, right, bottom = map(int, frames[0])
    if (right-x, bottom-y) != (1280, 720):
        raise ValueError("Expected 720p application window")
    return x, y


def renderer_samples(log, spec, version=None):
    """Reject missing ticks, a different launch or a fallback masquerading as off."""
    marker = "AFTERLIGHT_SESSION " + spec
    if log.count(marker) != 1:
        raise ValueError("Missing or repeated launch identity")
    lines = log.partition(marker)[2].splitlines()
    if any(line.startswith(("AFTERLIGHT_INVALID", "AFTERLIGHT_SESSION ")) for line in lines):
        raise ValueError("Interrupted diagnostic")
    action, mode, route, receiver, subdivisions, token = spec.split(":")
    if (receiver not in session.DIAGNOSTICS or action != "play" or route != "idle"
            or session.request(action, mode, route, receiver, subdivisions, token) != spec):
        raise ValueError("Unexpected pixel request")
    session.diagnostic_markers(lines, receiver, token, version)
    session.view_dimensions(lines, "720p", "Surface Duo 2")
    samples = []
    for line in lines:
        if not line.startswith("AFTERLIGHT_PIXELS "):
            continue
        match = re.fullmatch(r"AFTERLIGHT_PIXELS (\w+) tick=(\d+) rgb=([0-9a-f]{64}) mode=(\w+) GI=(\{.*\})", line)
        if not match or match[1] != token or match[4] != mode:
            raise ValueError("Incorrect pixel sample identity")
        state = match[5]
        faces, sites, updates = (0, 0, 0) if mode == "off" else (276, 6228 if receiver == "published" else 828, 1)
        if (f"Faces:{faces} Sites:{sites} " not in state or "Skipped:0 " not in state
                or f"Updates:{updates} Fallback: Donors:" not in state):
            raise ValueError(f"Unexpected GI state {state}")
        if receiver == "published" and mode != "off":
            session.validate_published_light(state)
        samples.append((int(match[2]), match[3]))
    if [tick for tick, _ in samples] != [60, 90, 120]:
        raise ValueError("Missing or repeated pixel capture tick")
    return {str(tick): digest for tick, digest in samples}


def capture(device, mode, paired):
    device.check()
    pid, spec = device.launch("play", mode, "idle")
    for _ in range(80):
        if device.pid() != pid:
            raise RuntimeError(f"Afterlight exited during {mode} before image checks")
        if device.focused():
            _, marker, log = device.log(pid).partition("AFTERLIGHT_SESSION " + spec)
            if "AFTERLIGHT_INVALID" in log:
                raise RuntimeError("Invalid session")
            if marker and "AFTERLIGHT_VIEW " in log:
                session.view_dimensions(log.splitlines(), "720p", device.args.model)
                session.diagnostic_markers(log.splitlines(), device.args.receiver, spec.split(":")[-1], device.version)
                if paired and "AFTERLIGHT_PIXELS " + spec.split(":")[-1] + " tick=120 " not in log:
                    time.sleep(.25)
                    continue
                break
        time.sleep(.25)
    else:
        raise RuntimeError("No matching game view or pixel markers. Check --verify-pixels on paired builds.")
    if not paired:
        time.sleep(2)
    device.check(foreground=True)
    origin = window(device)
    frames = [display(device, pid, origin) for _ in range(3 if paired else 1)]
    log = device.log(pid) if paired else ""
    internal = renderer_samples(log, spec, device.version) if paired else {}
    if paired:
        import sys
        for line in log.splitlines():
            if line.startswith("AFTERLIGHT_DELTA "):
                print(mode, line, file=sys.stderr, flush=True)
    return frames, internal


def display(device, pid, origin):
    device.check(foreground=True)
    x, y = origin
    # Retain only the centered application window, never the panel margins.
    png = subprocess.check_output([*device.adb, "exec-out", "screencap", "-p"], timeout=20)
    device.check(foreground=True)
    if device.pid() != pid:
        raise RuntimeError("Game process changed")
    if png[:8] != b"\x89PNG\r\n\x1a\n" or window(device) != (x, y):
        raise ValueError("Unexpected display layout")
    w, h = struct.unpack(">II", png[16:24])
    if (w, h) not in ((1892, 1344), (1892, 2754)) or x+1280 > w or y+720 > h:
        raise ValueError(f"Unexpected display extent {w}x{h}")
    pixels = subprocess.check_output(["ffmpeg", "-v", "error", "-i", "pipe:0", "-vf",
                                      f"crop=1280:720:{x}:{y}", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1"],
                                     input=png, timeout=15)
    if len(pixels) != 1280*720*3:
        raise ValueError("Missing game image")
    return pixels


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--serial", required=True)
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument("--paired", action="store_true", help="Compare three fixed renderer ticks and three display samples from a --verify-pixels build")
    parser.add_argument("--sdk", type=Path, default=Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk")
    parser.add_argument("--receiver", choices=session.DIAGNOSTICS, default="filtered")
    parser.set_defaults(model="Surface Duo 2", subdivisions="6", size="720p")
    device = session.Device(parser.parse_args())
    if not device.installed():
        raise RuntimeError("Expected the installed diagnostic APK")
    receiver = device.args.receiver
    result = dict(apk=device.digest, archive=device.archive, version=device.version, receiver=receiver, modes={})
    modes = ("off", "shared", "lookup", "repeat_off") if receiver == "published" else ("off", "live", "shared", "lookup", "repeat_off")
    for mode in modes:
        frames, internal = capture(device, "off" if mode == "repeat_off" else mode, device.args.paired)
        rgb = frames[0]
        if mode == "off":
            baseline = rgb
        counts = [0] * 256
        bounds = [1280, 720, -1, -1]
        for i in range(0, len(rgb), 3):
            diff = max(abs(rgb[j]-baseline[j]) for j in range(i, i+3))
            counts[diff] += 1
            if diff > 1:
                y, x = divmod(i//3, 1280)
                bounds = [min(x, bounds[0]), min(y, bounds[1]),
                          max(x, bounds[2]), max(y, bounds[3])]
        result["modes"][mode] = dict(sha256=hashlib.sha256(rgb).hexdigest(),
                                    changed=sum(counts[1:]), above_one=sum(counts[2:]),
                                    bounds_above_one=bounds if bounds[2] >= 0 else None,
                                    max_delta=max(i for i, n in enumerate(counts) if n))
        if internal:
            result["modes"][mode].update(renderer=internal,
                                         display=[hashlib.sha256(frame).hexdigest() for frame in frames])
    print(json.dumps(result, indent=2))
    if device.args.paired:
        errors = paired_errors(result["modes"], receiver)
        if errors:
            raise SystemExit("\n".join(errors))
    if result["modes"]["repeat_off"]["changed"]:
        raise SystemExit("Unstable displayed off baseline")
    if receiver == "published":
        if result["modes"]["shared"]["sha256"] != result["modes"]["lookup"]["sha256"]:
            raise SystemExit("Published shared and frozen idle images differ")
    elif any(result["modes"][m]["changed"] for m in ("live", "shared")):
        raise SystemExit("Remapping or black texture changed the displayed frame")
    if not result["modes"]["lookup"]["above_one"]:
        raise SystemExit("Inactive lookup")


def paired_errors(modes, receiver="filtered"):
    errors = []
    for source in ("renderer", "display"):
        hashes = {}
        for mode, entry in modes.items():
            samples = list(entry[source].values()) if source == "renderer" else entry[source]
            if len(samples) != 3 or len(set(samples)) != 1:
                errors.append(f"{source} unstable within {mode}")
            hashes[mode] = samples[0]
        if receiver == "published" and hashes["shared"] != hashes["lookup"]:
            errors.append(f"{source} shared differs from lookup")
        for mode in (("repeat_off",) if receiver == "published" else ("repeat_off", "live", "shared")):
            if hashes[mode] != hashes["off"]:
                errors.append(f"{source} {mode} differs from off")
        if hashes["lookup"] == hashes["off"]:
            errors.append(f"{source} inactive lookup")
    return errors


if __name__ == "__main__":
    main()
