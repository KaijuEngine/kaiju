"""Check that the selected receiver actually changes the Duo 2 display."""
import argparse
import hashlib
import json
from pathlib import Path
import os
import queue
import re
import sys
import struct
import subprocess
import time

import session

CHART_FACES = {"gallery": 276, "textured": 916, "nocturne": 36308}
CHART_MODES = ("off", "live", "lookup", "repeat_off")


def ticks(receiver):
    return [*range(60, 70), 90, 120] if receiver in ("temporal16", "charts") else [60, 90, 120]


def chart_sites(state, mode, scene):
    # Read actual renderer state independently of the APK's own check.
    match = re.fullmatch(
        r"\{Faces:(\d+) Sites:(\d+) Lights:0 CPUBytes:(\d+) GPUBytes:(\d+) UploadedBytes:(\d+) "
        r"Skipped:0 Updates:(\d+) Fallback: Donors:0 RelativeError:0 Orders:0 FeedbackAge:0 Restored:false "
        r"Applied:\{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false\}"
        r"(?: SiteCount:0 SiteFailure:0(?: CacheRejected:0 CacheDrawBytes:0)?)?\}", state)
    if not match:
        raise ValueError(f"Unexpected chart state {state}")
    faces, sites, cpu, gpu, uploaded, updates = map(int, match.groups())
    if mode == "off":
        if any((faces, sites, cpu, gpu, uploaded, updates)):
            raise ValueError("Disabled view has nonzero chart statistics")
    elif faces != CHART_FACES[scene] or sites == 0 or updates != 1:
        raise ValueError(f"Unexpected chart coverage {state}")
    return sites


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


def renderer_samples(log, spec, version=None, scene=None):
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
    if receiver == "charts" and scene not in CHART_FACES:
        raise ValueError("Missing chart scene")
    chart_counts = set()
    samples = []
    for line in lines:
        if not line.startswith("AFTERLIGHT_PIXELS "):
            continue
        match = re.fullmatch(r"AFTERLIGHT_PIXELS (\w+) tick=(\d+) rgb=([0-9a-f]{64}) mode=(\w+) GI=(\{.*\})", line)
        if not match or match[1] != token or match[4] != mode:
            raise ValueError("Incorrect pixel sample identity")
        state = match[5]
        if receiver == "charts":
            chart_counts.add(chart_sites(state, mode, scene))
            if len(chart_counts) != 1:
                raise ValueError("Chart coverage changed within a frozen arm")
            samples.append((int(match[2]), match[3]))
            continue
        faces, sites, updates = (0, 0, 0) if mode == "off" else (276, 6228 if receiver in session.LOCKED else 828, 1)
        if receiver == "temporal16" and mode != "off":
            session.validate_temporal_light(state)
            if mode == "shared" and "Updates:2 " in state:
                updates = 2
        if (f"Faces:{faces} Sites:{sites} " not in state or "Skipped:0 " not in state
                or f"Updates:{updates} Fallback: Donors:" not in state):
            raise ValueError(f"Unexpected GI state {state}")
        if receiver == "published" and mode != "off":
            session.validate_published_light(state)
        samples.append((int(match[2]), match[3]))
    if [tick for tick, _ in samples] != ticks(receiver):
        raise ValueError("Missing or repeated pixel capture tick")
    return {str(tick): digest for tick, digest in samples}


class MissingHeader(RuntimeError):
    """No PID-bound launch identity arrived. Never infer it from a pixel."""


def verify_texels(lines, token, scene):
    markers = [line for line in lines if line.startswith("AFTERLIGHT_TEXELS ")]
    if not scene:
        if markers:
            raise ValueError("Unexpected material storage control")
        return
    # Source uploads include stock defaults loaded before material overrides.
    # The slot counters below separately prove which paths draws selected.
    expected = {"gallery": 3, "textured": 4, "nocturne": 3}.get(scene)
    prev_slots = prev_filtered = 0
    samples = []
    for line in markers:
        match = re.fullmatch(r"AFTERLIGHT_TEXELS (\w+) tick=(\d+) bytes=(\d+) uploaded=(\d+) images=(\d+) slots=(\d+) sampled=(\d+)", line)
        if not match or match[1] != token:
            raise ValueError("Wrong material storage identity")
        tick, size, upload, images, slots, filtered = map(int, match.groups()[1:])
        if (images != expected or upload != images * 64 * 64 * 4
                or not 0 < upload <= size <= 2**21 or slots <= prev_slots
                or (filtered != 0 if scene == "nocturne" else filtered <= prev_filtered)):
            raise ValueError("Inactive or incomplete material storage")
        prev_slots, prev_filtered = slots, filtered
        samples.append((tick, size, upload, images))
    if [r[0] for r in samples] != ticks("charts") or len({r[1:] for r in samples}) != 1:
        raise ValueError("Incomplete or changing material storage")


def verify_cubes(lines, token, expected):
    markers = [line for line in lines if line.startswith("AFTERLIGHT_CUBE ")]
    if not expected:
        if markers:
            raise ValueError("Unexpected point-shadow control")
        return
    seen = []
    for row in markers:
        match = re.fullmatch(r"AFTERLIGHT_CUBE (\w+) tick=(\d+) faces=6 bytes=(\d+)", row)
        if not match or match[1] != token or int(match[3]) < 6*512*512*2:
            raise ValueError("Incomplete point shadow")
        seen.append((int(match[2]), int(match[3])))
    if [tick for tick, _ in seen] != ticks("charts") or len({size for _, size in seen}) != 1:
        raise ValueError("Missing or inconsistent point-shadow evidence")


def verified_capture(device, mode, paired):
    for attempt in range(3):
        try:
            return capture(device, mode, paired)
        except MissingHeader:
            print("Rejected", mode, "missing launch identity", file=sys.stderr, flush=True)
            if attempt == 2 or not device.installed():
                raise
            device.check(foreground=True)


def capture(device, mode, paired):
    device.check()
    if device.args.receiver == "charts" and not device.installed():
        raise RuntimeError("Chart APK changed between launches")
    # Keep the header and early samples even if Android rotates its log
    # before the last display capture. Accept only the launch PID and nonce.
    lines = []
    with device.launch_stream("play", mode, "idle") as (pid, spec, messages):
        token = spec.split(":")[-1]
        deadline = time.monotonic()+30
        marker = f"AFTERLIGHT_PIXELS {token} tick=120 " if paired else "AFTERLIGHT_VIEW "
        while time.monotonic() < deadline:
            if device.pid() != pid:
                raise RuntimeError(f"Afterlight exited during {mode} before image checks")
            try:
                line = messages.get(timeout=.3)
            except queue.Empty:
                continue
            if isinstance(line, str) and line.startswith("AFTERLIGHT_INVALID"):
                raise RuntimeError(f"Rejected {mode} frame: {line}")
            if line is None or isinstance(line, Exception):
                raise RuntimeError("Invalid or interrupted pixel stream")
            lines.append(line)
            if line.startswith(marker):
                break
        else:
            if not lines:
                raise MissingHeader("Missing idle session header")
            raise RuntimeError("No matching game view or pixel markers. Check --verify-pixels on paired builds.")
        session.view_dimensions(lines, "720p", device.args.model)
        session.diagnostic_markers(lines, device.args.receiver, token, device.version)
        if not paired:
            time.sleep(2)
        device.check(foreground=True)
        origin = window(device)
        frames = [display(device, pid, origin) for _ in range(3 if paired else 1)]
    # The log reader has joined. Include late interruptions and extra rows.
    for line in iter(messages.get_nowait, None):
        if isinstance(line, Exception) or line.startswith(("AFTERLIGHT_INVALID", "AFTERLIGHT_SESSION ")):
            raise RuntimeError("Interrupted pixel capture")
        lines.append(line)
    log = "\n".join(lines)
    verify_texels(lines, token, device.args.scene if device.args.receiver == "charts" and device.args.material_texels else None)
    verify_cubes(lines, token, device.args.receiver == "charts" and device.args.point_shadows)
    internal = renderer_samples(log, spec, device.version, getattr(device.args, "scene", None)) if paired else {}
    if paired:
        for line in log.splitlines():
            if line.startswith(("AFTERLIGHT_DELTA ", "AFTERLIGHT_CUBE ", "AFTERLIGHT_TEXELS ")):
                print(mode, line, file=sys.stderr, flush=True)
    return frames, internal


def display(device, pid, origin):
    device.check(foreground=True)
    x, y = origin
    # Retain only the centered application window, never the panel margins.
    png = subprocess.check_output([*device.adb, "exec-out", "screencap", "-p"], timeout=45)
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


def parse_args(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--serial", required=True)
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument("--paired", action="store_true", help="Compare fixed renderer ticks and three display samples from a --verify-pixels build")
    parser.add_argument("--off-only", action="store_true",
                        help="Test disabled repeatability on two independent launches. Requires --verify-pixels. Does not test GI.")
    parser.add_argument("--sdk", type=Path, default=Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk")
    parser.add_argument("--receiver", choices=session.DIAGNOSTICS, default="filtered")
    parser.add_argument("--material-texels", action="store_true", help="Require real sampled texel buffers at each chart sample")
    parser.add_argument("--point-shadows", action="store_true", help="Require a complete point shadow on every chart sample")
    parser.add_argument("--scene", type=str.lower, choices=CHART_FACES, help="Required authored scene for --receiver charts")
    parser.set_defaults(model="Surface Duo 2", subdivisions="6", size="720p")
    args = parser.parse_args(argv)
    if args.material_texels and args.receiver != "charts":
        parser.error("--material-texels requires --receiver charts")
    if args.point_shadows and args.receiver != "charts":
        parser.error("--point-shadows requires --receiver charts")
    if (args.receiver == "charts") != bool(args.scene):
        parser.error("Use --receiver charts and --scene together")
    if args.receiver == "charts" and args.off_only:
        parser.error("Chart scene coverage requires the two active controls")
    if args.off_only or args.receiver == "charts":
        args.paired = True
    return args


def main():
    device = session.Device(parse_args())
    if not device.installed():
        raise RuntimeError("Expected the installed diagnostic APK")
    receiver = device.args.receiver
    result = dict(apk=device.digest, archive=device.archive, version=device.version, receiver=receiver, modes={})
    modes = ("off", "shared", "lookup", "repeat_off") if receiver in session.LOCKED else ("off", "live", "shared", "lookup", "repeat_off")
    if receiver == "charts":
        modes = CHART_MODES
        result.update(scene=device.args.scene, point_shadows=device.args.point_shadows, material_texels=device.args.material_texels, faces=CHART_FACES[device.args.scene],
                      scope="stationary chart diagnostic", controls=session.CHARTS)
    if device.args.off_only:
        modes = ("off", "repeat_off")
        result["scope"] = "disabled-only"
    for mode in modes:
        frames, internal = verified_capture(device, "off" if mode == "repeat_off" else mode, device.args.paired)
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
        errors = paired_errors(result["modes"], receiver, off_only=device.args.off_only)
        if errors:
            raise SystemExit("\n".join(errors))
    if result["modes"]["repeat_off"]["changed"]:
        raise SystemExit("Unstable displayed off baseline")
    if device.args.off_only:
        return
    if receiver == "charts":
        if result["modes"]["live"]["changed"] or not result["modes"]["lookup"]["changed"]:
            raise SystemExit("Expected identical zero and distinct placement images")
        return
    if receiver in session.LOCKED:
        if result["modes"]["shared"]["sha256"] != result["modes"]["lookup"]["sha256"]:
            raise SystemExit("Shared and frozen idle images differ")
    elif any(result["modes"][m]["changed"] for m in ("live", "shared")):
        raise SystemExit("Remapping or black texture changed the displayed frame")
    if not result["modes"]["lookup"]["above_one"]:
        raise SystemExit("Inactive lookup")


def paired_errors(modes, receiver="filtered", *, off_only=False):
    if off_only and set(modes) != {"off", "repeat_off"}:
        raise ValueError("Expected two disabled launches")
    if receiver == "charts" and not off_only and set(modes) != set(CHART_MODES):
        raise ValueError("Expected disabled, zero, placement and repeated disabled launches")
    errors = []
    expected_ticks = {str(t) for t in ticks(receiver)}
    for source in ("renderer", "display"):
        hashes = {}
        for mode, entry in modes.items():
            samples = list(entry[source].values()) if source == "renderer" else entry[source]
            complete = set(entry[source]) == expected_ticks if source == "renderer" else len(samples) == 3
            if not complete or len(set(samples)) != 1:
                errors.append(f"{source} unstable within {mode}")
            # For paired diagnostic arms a matching first frame can mask
            # intermittent mismatches. Compare every tick and display sample.
            if receiver in session.BUILD_LOCKED:
                hashes[mode] = entry[source]
            else:
                hashes[mode] = samples[0] if samples else None
        if off_only:
            if hashes["repeat_off"] != hashes["off"]:
                errors.append(f"{source} repeat_off differs from off")
            continue
        if receiver in session.LOCKED and hashes["shared"] != hashes["lookup"]:
            errors.append(f"{source} shared differs from lookup")
        same = ("repeat_off",) if receiver in session.LOCKED else ("repeat_off", "live", "shared")
        if receiver == "charts":
            same = ("repeat_off", "live")
        for mode in same:
            if hashes[mode] != hashes["off"]:
                errors.append(f"{source} {mode} differs from off")
        if hashes["lookup"] == hashes["off"]:
            errors.append(f"{source} inactive lookup")
    return errors


if __name__ == "__main__":
    main()
