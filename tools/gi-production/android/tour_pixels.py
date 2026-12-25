"""Capture or replay the isolated temporal16 Gallery tour pixel check."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import queue
import re
import time

import session

TICKS = range(10, 373)
ARMS = ("off", "shared", "shared", "off")
VIEW = "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"
SAMPLE = re.compile(r"AFTERLIGHT_TOUR ([0-9a-f]{16}) tick=(\d+) mode=(off|shared) "
                    r"rgb=([0-9a-f]{64}) view=([0-9a-f]{64}) projection=([0-9a-f]{64}) "
                    r"eye=(\S+) lamp=(\S+) sum=(\d+) GI=(\{.*\})")


def validate_state(tick, mode, eye, lamp, state):
    # Independent of the in-game component and tick labels. The first
    # submitted camera and lamp positions are the authored starting pose.
    angle = math.tau * ((tick-1) % 360) / 360
    lit = not 325 <= tick <= 360
    expected = (.8*math.sin(angle), 1.55, 2.7+.8*math.cos(angle),
                -3, 2.35, 2.10+1.25*math.sin(2*angle), 12 if lit else 0)
    if (len(eye.split(",")) != 3 or len(lamp.split(",")) != 4 or
            any(not math.isclose(float(a), b, abs_tol=1e-5)
                for a, b in zip((eye+","+lamp).split(","), expected))):
        raise ValueError(f"Unexpected Gallery pose at tick {tick}")
    # Applied is the nested artist profile. Read only the outer solve state.
    fields = state.partition(" Applied:")[0]
    shared = mode == "shared"
    revision = tick - max(0, min(tick, 360)-325)
    required = dict(Faces=276, Sites=6228, Lights=int(lit), Skipped=0, Updates=revision, Orders=16)
    for field, value in required.items():
        if re.findall(r"(?:\{| )"+field+r":(\d+)(?= |}|$)", fields) != [str(value if shared else 0)]:
            raise ValueError(f"Invalid {field} at tick {tick}")
    donors = re.findall(r" Fallback: Donors:(\d+)(?= |}|$)", fields)
    if fields.count("Fallback:") != 1 or len(donors) != 1 or (int(donors[0]) > 0) != shared:
        raise ValueError(f"Invalid donors or fallback at tick {tick}")


def read_launch(lines, mode, version):
    if not lines or not lines[0].startswith("AFTERLIGHT_SESSION "):
        raise ValueError("Missing tour launch")
    token = lines[0].split(":")[-1]
    spec = session.request("pixels", mode, "tour", "temporal16", "6", token)
    if (lines[0] != "AFTERLIGHT_SESSION "+spec or lines.count(VIEW) != 1 or
            any(s.startswith("AFTERLIGHT_INVALID") for s in lines)):
        raise ValueError("Interrupted or mismatched tour launch")
    session.diagnostic_markers(lines, "temporal16", token, version)
    frames = [s for s in lines if s.startswith("AFTERLIGHT_TOUR ")]
    if len(frames) != len(TICKS) or len(lines) != len(TICKS)+5:
        raise ValueError("Incomplete tour or unexpected markers")
    digest = hashlib.sha256(("\n".join(frames)+"\n").encode()).hexdigest()
    if lines[-1] != f"AFTERLIGHT_TOUR_END {token} {digest}":
        raise ValueError("Missing or corrupt tour end")
    poses, images = {}, {}
    for tick, line in zip(TICKS, frames):
        m = SAMPLE.fullmatch(line)
        if not m or (m[1], m[2], m[3]) != (token, str(tick), mode):
            raise ValueError(f"Invalid tour sample at tick {tick}")
        validate_state(tick, mode, m[7], m[8], m[10])
        if int(m[9]) > 1280*720*3*255:
            raise ValueError(f"Invalid RGB sum at tick {tick}")
        poses[tick] = m[5], m[6], m[7], m[8]
        images[tick] = m[4], int(m[9])
    return token, poses, images


def verify(data):
    if (data.get("format") != "afterlight-tour-v1" or data.get("model") != "Surface Duo 2"
            or data.get("package") not in (session.BASE_PACKAGE, session.BASE_PACKAGE+".research")
            or any(not re.fullmatch("[0-9a-f]{64}", data.get(key, "")) for key in ("apk_sha256", "archive"))
            or len(data["launches"]) != len(ARMS)):
        raise ValueError("Invalid tour manifest")
    tokens, images = set(), {}
    reference = None
    for mode, lines in zip(ARMS, data["launches"]):
        token, poses, rgb = read_launch(lines, mode, data["version"])
        if token in tokens:
            raise ValueError("Reused tour launch token")
        tokens.add(token)
        if reference is None:
            reference = poses
            if len({p[0] for p in poses.values()}) != 360 or len({p[1] for p in poses.values()}) != 1:
                raise ValueError("Unexpected camera motion or projection")
        for tick in TICKS:
            original = tick if tick < 370 else tick-360
            if poses[tick] != reference[original]:
                raise ValueError(f"Pose mismatch {mode} tick {tick}")
            if rgb[tick] != rgb[original] or (mode in images and rgb[tick] != images[mode][tick]):
                raise ValueError(f"Nonrepeatable {mode} image at tick {tick}")
        if len({digest for digest, _ in rgb.values()}) != 360:
            raise ValueError(f"Missing distinct images in {mode}")
        images[mode] = rgb
    gains = {}
    for tick in TICKS:
        off, shared = images["off"][tick], images["shared"][tick]
        if 325 <= tick <= 360:
            if shared != off:
                raise ValueError(f"Unexpected blackout difference at tick {tick}")
        else:
            if shared[0] == off[0] or shared[1] <= off[1]:
                raise ValueError(f"Missing positive GI response at tick {tick}")
            gains[tick] = shared[1]-off[1]
    streams = {mode: hashlib.sha256(b"".join(bytes.fromhex(rgb[t][0]) for t in TICKS)).hexdigest()
               for mode, rgb in images.items()}
    weakest = min(gains, key=gains.get)
    return dict(stream_sha256=streams, launches=len(tokens), samples_per_launch=len(TICKS),
                blackout_equal=len(TICKS)-len(gains), lit_positive=len(gains),
                min_rgb_sum_increase=gains[weakest], min_increase_tick=weakest)


def capture(device, mode, lines, validate=read_launch, *, timeout=120, route="tour"):
    with device.launch_stream("pixels", mode, route) as (pid, spec, messages):
        deadline = time.monotonic()+timeout
        check_at = 0
        while time.monotonic() < deadline:
            if time.monotonic() >= check_at:
                device.check(foreground=True)
                if device.pid() != pid:
                    raise RuntimeError("Afterlight process changed")
                check_at = time.monotonic()+2
            try:
                line = messages.get(timeout=.5)
            except queue.Empty:
                continue
            if isinstance(line, Exception):
                raise RuntimeError("Tour log reader failed") from line
            if line is None:
                raise RuntimeError("Tour log ended early")
            lines.append(line)
            if line.startswith("AFTERLIGHT_INVALID"):
                raise RuntimeError("Invalid tour launch or readback")
            if line.startswith("AFTERLIGHT_TOUR_END "):
                device.check(foreground=True)
                if device.pid() != pid:
                    raise RuntimeError("Afterlight process changed")
                validate(lines, mode, device.version)
                return
        raise TimeoutError("Tour incomplete. Check the installed --verify-pixels build.")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--replay", type=Path, help="Verify a saved JSON report without a device")
    action.add_argument("--output", type=Path, help="Record a fresh four-launch tour to a new file")
    parser.add_argument("--serial")
    parser.add_argument("--apk", type=Path)
    parser.add_argument("--sdk", type=Path)
    parser.set_defaults(model="Surface Duo 2", receiver="temporal16", subdivisions="6", size="720p")
    args = parser.parse_args(argv)
    if args.replay:
        data = json.loads(args.replay.read_text(encoding="utf8"))
    else:
        if not args.serial or not args.apk:
            parser.error("--output requires --serial and --apk")
        args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk"
        device = session.Device(args)
        if not device.installed():
            raise RuntimeError("Expected the installed temporal16 APK")
        data = dict(format="afterlight-tour-v1", package=session.PACKAGE, model=args.model, version=device.version,
                    archive=device.archive, apk_sha256=device.digest, launches=[])
        with args.output.open("x", encoding="utf8") as out:
            try:
                for mode in ARMS:
                    data["launches"].append([])
                    capture(device, mode, data["launches"][-1])
            finally:
                json.dump(data, out, indent=2)
    print(json.dumps(dict(apk_sha256=data["apk_sha256"], archive=data["archive"], **verify(data)), indent=2))


if __name__ == "__main__":
    main()
