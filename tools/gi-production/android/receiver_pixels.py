"""Check that the filtered diagnostic actually changes the Duo 2 display."""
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


def capture(device, mode):
    device.check()
    pid, spec = device.launch("play", mode, "idle")
    for _ in range(40):
        if device.focused():
            _, marker, log = device.log(pid).partition("AFTERLIGHT_SESSION " + spec)
            if "AFTERLIGHT_INVALID" in log:
                raise RuntimeError("Invalid session")
            if marker and "AFTERLIGHT_VIEW " in log:
                session.view_dimensions(log.splitlines(), "720p", device.args.model)
                if "AFTERLIGHT_DIAGNOSTIC filtered " + spec.split(":")[-1] not in log:
                    raise RuntimeError("Missing diagnostic marker")
                break
        time.sleep(.25)
    else:
        raise RuntimeError("No matching game view")
    time.sleep(2)
    device.check(foreground=True)
    x, y = window(device)
    # Retain only the centered application window, never the panel margins.
    png = subprocess.check_output([*device.adb, "exec-out", "screencap", "-p"], timeout=20)
    device.check(foreground=True)
    if device.call("shell", "pidof", session.PACKAGE) != pid:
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
    parser.add_argument("--sdk", type=Path, default=Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk")
    parser.set_defaults(model="Surface Duo 2", receiver="filtered", subdivisions="6", size="720p")
    device = session.Device(parser.parse_args())
    if not device.installed():
        raise RuntimeError("Expected the installed diagnostic APK")
    result = dict(apk=device.digest, archive=device.archive, modes={})
    for mode in ("off", "live", "shared", "lookup", "repeat_off"):
        rgb = capture(device, "off" if mode == "repeat_off" else mode)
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
    print(json.dumps(result, indent=2))
    if result["modes"]["repeat_off"]["changed"]:
        raise SystemExit("Unstable displayed off baseline")
    if any(result["modes"][m]["changed"] for m in ("live", "shared")):
        raise SystemExit("Remapping or black texture changed the displayed frame")
    if not result["modes"]["lookup"]["above_one"]:
        raise SystemExit("Inactive lookup")


if __name__ == "__main__":
    main()
