"""Copy a frozen U5 SDK, collect 4 Android linear probes, or verify their grids offline."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import queue
import re
import secrets
import shutil
import sys
import time
import zipfile
import zlib

import inputs
from inputs import require, sha
import linear
from linear import np

sys.path.append(str(Path(__file__).resolve().parents[3]))
from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
ANDROID = inputs.TOOLS / "android"
CONTROL = inputs.ROOT / "docs/research/gi/p1/unity-linear.zip"
CALIBRATION = "355842971d48248cf74ade128c640c14a8e23532fc425e3272c6951807a03160"
GAME = "b1c99cf6633852e79bf42db6f453be834dadf626688a7d5d5eafc97186cd6d6d"
SCENE = "566c9a5c0d0f8bde8f68a92c5b75d08f75460aa24a18d625b6eb599f227e345d"
TREE = {"src": "9c9747306ecf9fa169e88fa02c2980a0e2cfb27f205fd32fd6da10741df7756d",
        "kaiju": "29ec0d644bf2f0589ad64e8c22df5e2736a6174428a842b9276bfd5841f215b3"}
PACKAGE = "org.kaiju.afterlight.research"
ARMS = [(route, mode) for route in ("tour", "door") for mode in ("off", "shared")]
VIEW = "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"
GRID_BYTES = 160*90*8


def gallery():
    require(sha(CONTROL.read_bytes()) == CALIBRATION, "Unexpected U5 control")
    with zipfile.ZipFile(CONTROL) as z:
        data = z.read("Gallery.json")
    require(sha(data) == SCENE, "Unexpected U5 scene")
    return data


def prepare(src, target):
    """No recook. Only the app's diagnostic session, sampler selection and reader change."""
    scene = json.loads(gallery())
    settings = inputs.rig((inputs.TOOLS/"stage.lua").read_text())
    settings["light"].update(Constant=0, Linear=0, Quadratic=1)
    assets = inputs.verify_project(src, scene, settings, (src/"Content/Gallery.obj").read_bytes(),
                                   (src/"Content/Stone.png").read_bytes())
    require(assets["Content/Gallery.stage"] == "c43c5fbd0203257a992f7330ba20c3b6b7112ab797e89480fb473aa26e6de11c"
            and assets["Content/Stone.png"] == "78f5b61552c78ec8cbfa8d4135de26280e9ca816592e294168dade6fb9ff52d6"
            and sha((src/"build/game.dat").read_bytes()) == GAME, "Different calibration project")
    require((src/"kaiju/rendering/gallery_linear.go").read_bytes() == (HERE/"linear.go.txt").read_bytes()
            and (src/"kaiju/rendering/surface_gi_lattice.go").read_bytes() ==
            (inputs.TOOLS/"testdata/triangle_lattice.go.txt").read_bytes(), "Different readback or lattice")
    require(not target.resolve().is_relative_to(src.resolve()), "Use a separate SDK")
    target.mkdir(parents=True)
    for name in ("build/game.dat", "go.work", "engine.json"):
        (target/name).parent.mkdir(exist_ok=True)
        shutil.copyfile(src/name, target/name)
    for name in ("database", "Content", "Imports", ".kaiju"):
        shutil.copytree(src/name, target/name, ignore=shutil.ignore_patterns("authoring.lock"))
    for name, expected in TREE.items():
        shutil.copytree(src/name, target/name)
        manifest = "".join(f"{f.relative_to(target).as_posix()} {sha(f.read_bytes())}\n"
                           for f in sorted((target/name).rglob("*")) if f.is_file())
        require(sha(manifest.encode()) == expected, "Different U5 code in "+name)
    gameplay = target/"src/gameplay"
    session = gameplay/"session_android.go"
    original = session.read_text(encoding="utf8")
    prefix, found, _ = original.partition("\n\tif (action == \"peak\")")
    require(found, "Unknown session selector")
    session.write_text(prefix + """
	if action != "pixels" || verifyPixels == nil || sessionDiagnostic != "temporal16" ||
		receiver != sessionDiagnostic || !strings.HasPrefix(sessionBuild, "session-temporal16-") ||
		!slices.Contains([]string{"tour", "door"}, route) || (mode != "off" && mode != "shared") ||
		subdiv != "6" || len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" {
		return false
	}
	Mode, Route, Receiver, Subdivisions = mode, route, receiver, subdiv
	fixedStep, Measure, Sustain, sessionID = true, "", "", id
	return true
}
""", encoding="utf8", newline="\n")
    config = gameplay/"surface.go"
    original = config.read_text(encoding="utf8")
    # U5 uses rolling feedback on tour, independent orders16 on door.
    updated = original.replace('sampler = "temporal16"', '''sampler = "temporal16"
		if Route == "door" {
			sampler = "orders16"
		}''').replace("\n\tv.SetSurfaceGI(s)", "\n\tu5Settings = s\n\tv.SetSurfaceGI(s)")
    require(updated.count("u5Settings = s") == updated.count('sampler = "orders16"') == 1,
            "Unknown sampler control")
    config.write_text(updated, encoding="utf8", newline="\n")
    shutil.copyfile(HERE/"kaiju_phone.go.txt", gameplay/"pixels_android.go")
    print(json.dumps(dict(scene=SCENE, archive=GAME, trees=TREE, assets=assets,
                          patched={f.name: sha(f.read_bytes()) for f in
                                   (config, session, gameplay/"pixels_android.go")}), indent=2))


def ticks(route):
    return [t for t in linear.TICKS if route == "tour" or t <= 160]


def stem(route, mode):
    return "linear-"+route+"-"+("on" if mode == "shared" else "off")


def request(route, mode, token):
    require((route, mode) in ARMS and re.fullmatch("[0-9a-f]{16}", token), "Invalid U5 request")
    return f"pixels:{mode}:{route}:temporal16:6:{token}"


def unpack(lines, current, token, frame):
    """Return one specifically sized zlib stream. Refuse gaps, excess bytes and concatenation."""
    length = frame["compressed"]
    require(type(length) is int and 0 < length < 2*GRID_BYTES, "Invalid compressed size")
    count = 4*((length+2)//3)
    parts = []
    for i in range(0, count, 3000):
        expected = f'AFTERLIGHT_GRID {token} {frame["tick"]} {i} '
        require(current < len(lines) and lines[current].startswith(expected), f"Missing grid at {i}")
        data = lines[current][len(expected):]
        require(len(data) == min(3000, count-i), "Wrong chunk size")
        parts.append(data)
        current += 1
    data = base64.b64decode("".join(parts), validate=True)
    require(len(data) == length, "Truncated grid")
    decoder = zlib.decompressobj()
    raw = decoder.decompress(data, GRID_BYTES+1)
    require(len(raw) == GRID_BYTES and decoder.eof and not decoder.unused_data and not decoder.unconsumed_tail
            and sha(raw) == frame["grid"], "Corrupt grid")
    return raw, current


def stream(launch, version, route, mode, decode=False):
    """Keep the exact app lines, excluding only the payload once its hash is verified."""
    pid, spec, lines = launch["pid"], launch["request"], launch["lines"]
    token = spec.split(":")[-1]
    require(re.fullmatch("[1-9][0-9]*", pid) and spec == request(route, mode, token)
            and re.fullmatch("session-temporal16-[0-9a-f]{32}", version), "Wrong U5 identity")
    identity = f"{token} {pid} {version} {route} {mode}"
    head = ["AFTERLIGHT_SESSION "+spec, "AFTERLIGHT_DIAGNOSTIC temporal16 "+token,
            f"AFTERLIGHT_BUILD {version} {token}",
            f"AFTERLIGHT_U5_START {identity} opaque.color RGBA16F 1280x720 160x90"]
    require(lines[:4] == head, "Missing startup or PID/build/nonce mismatch")
    frames, grids = {}, {}
    digest = hashlib.sha256()
    current = 4
    for tick in ticks(route):
        if tick == 40:
            require(current < len(lines) and lines[current] == VIEW, "Unconfirmed 720p raster")
            current += 1
        prefix = f"AFTERLIGHT_U5 {token} "
        require(current < len(lines) and lines[current].startswith(prefix), f"Missing sample {tick}")
        line = lines[current]
        digest.update((line+"\n").encode())
        frame = json.loads(line[len(prefix):])
        require((frame["route"], frame["mode"], frame["tick"]) == (route, mode, tick), "Misordered samples")
        frames[tick] = frame
        current += 1
        if decode:
            grids[tick], current = unpack(lines, current, token, frame)
    end = f"AFTERLIGHT_U5_END {identity} {len(frames)} {digest.hexdigest()}"
    require(lines[current:] == [end], "Incomplete, interrupted or corrupt stream")
    return frames, grids


def collect(device, route, mode, launch):
    with device.launch_stream("pixels", mode, route) as (pid, spec, messages):
        launch.update(pid=pid, request=spec, lines=[])
        deadline = time.monotonic()+180
        check = 0
        while time.monotonic() < deadline:
            if time.monotonic() >= check:
                device.check(foreground=True)
                require(device.pid() == pid, "Afterlight process changed")
                check = time.monotonic()+2
            try:
                line = messages.get(timeout=.5)
            except queue.Empty:
                continue
            if isinstance(line, Exception):
                raise RuntimeError("U5 log reader failed") from line
            require(line is not None, "U5 log ended early")
            launch["lines"].append(line)
            if line.startswith("AFTERLIGHT_INVALID"):
                raise RuntimeError(line)
            if line.startswith("AFTERLIGHT_U5_END "):
                device.check(foreground=True)
                require(device.pid() == pid, "Wrong U5 completion PID")
                break
        else:
            raise TimeoutError("Missing U5 terminal marker")
    # launch_stream joins the pre-launch reader. Include any late invalidation.
    for extra in iter(messages.get_nowait, None):
        if isinstance(extra, Exception):
            raise RuntimeError("U5 log reader failed") from extra
        launch["lines"].append(extra)
    _, grids = stream(launch, device.version, route, mode, True)
    launch["lines"] = [s for s in launch["lines"] if not s.startswith("AFTERLIGHT_GRID ")]
    return grids


def capture(args):
    sys.path.insert(0, str(ANDROID))
    import session
    require(session.PACKAGE == PACKAGE, "Set AFTERLIGHT_SIDE_BY_SIDE=1 for the research APK")

    class Device(session.Device):
        # Ordinary session.request correctly refuses door pixels. The isolated
        # U5 APK accepts exactly this restricted set of four requests.
        def launch(self, action, mode, route):
            require(action == "pixels", "Only U5 diagnostics")
            self.check()
            spec = request(route, mode, secrets.token_hex(8))
            self.call("shell", "am", "force-stop", PACKAGE)
            text = self.call("shell", "am", "start", "-W", "-n", PACKAGE+"/.MainActivity",
                             "--es", "afterlight", spec, "--es", "size", "720p")
            pid = self.pid()
            if "Status: ok" not in text or not pid.isdecimal():
                self.focused()
                raise RuntimeError("U5 launch failed")
            return pid, spec

    args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"])/"Android/Sdk"
    device = Device(args)
    require(device.archive == GAME and device.installed(), "Expected the installed calibrated APK")
    info = dict(format="kaiju-u5-v1", package=PACKAGE, model=args.model, version=device.version,
                archive=GAME, apk_sha256=device.digest, scene=SCENE, calibration=CALIBRATION, launches=[])
    with zipfile.ZipFile(args.archive, "x", compression=zipfile.ZIP_DEFLATED) as out:
        out.writestr("Gallery.json", gallery())
        try:
            for route, mode in ARMS:
                print("Capturing", route, mode, device.version, flush=True)
                info["launches"].append({})
                grids = collect(device, route, mode, info["launches"][-1])
                for tick, raw in grids.items():
                    out.writestr(f"{stem(route, mode)}/{tick:03}.rgba16", raw)
                print(len(grids), "verified grids", flush=True)
            require(device.installed(), "APK changed during capture")
            info["complete"] = True
        finally:
            out.writestr("host.json", inputs.encode(info))


def reference_views():
    require(sha(inputs.EVIDENCE.read_bytes()) == inputs.R8_SHA, "Unexpected R8 capture")
    with zipfile.ZipFile(inputs.EVIDENCE) as z:
        rows = json.loads(z.read(inputs.LEDGER))["launches"][0]
    result = {}
    for line in rows:
        if line.startswith("AFTERLIGHT_TOUR "):
            values = dict(pair.split("=") for pair in line.split(" GI=")[0].split()[2:])
            result[int(values["tick"])] = values["view"], values["projection"]
    require(len(result) == 363, "Incomplete phone camera reference")
    return result


def validate(frame, scene, views):
    route, mode, tick = frame["route"], frame["mode"], frame["tick"]
    door, on = route == "door", mode == "shared"
    current = scene["frames"][0 if door else (tick-1) % 360]
    opened = door and (tick-1)//40 % 2 == 1
    expected = dict(eye=[5.7, 1.55, 2.6] if door else current["position"], rotation=current["rotation"],
                    partition=[4.1, 12 if opened else 2, 0], lamp=[*current["lamp"], current["power"]],
                    attenuation=[0, 0, 1])
    for key, value in expected.items():
        require(len(frame[key]) == len(value) and np.allclose(frame[key], value, atol=3e-5, rtol=0),
                f"{route} {mode} {tick} incorrect {key}")
    require(frame["size"] == [1280, 720]*2 and all(re.fullmatch("[0-9a-f]{64}", frame[k])
            for k in ("view", "projection", "grid", "hdr", "rgba")), "Invalid raster or frame hashes")
    require(frame["projection"] == views[tick][1] and (door or frame["view"] == views[tick][0]),
            f"Different phone matrices at {tick}")
    settings = dict(Mode=int(on), Subdivisions=6, Directions=168 if on else 32,
                    DonorCell=.35 if on else 0, AuditDonors=False, VertexLattice=on, Adaptive=on,
                    AreaSampling=on, RefinedSampling=on, CompactDonors=on, Orders=16 if on else 0,
                    GuideOpenings=on, TemporalPropagation=on and not door)
    require(frame["settings"] == settings, "Wrong U5 sampler")
    updates = 1 if door else tick-max(0, min(tick, 360)-325)
    age = 0 if door or 325 <= tick <= 360 else tick-(361 if tick > 360 else 1)
    for key, value in dict(Faces=276, Sites=6228, Lights=int(current["power"] > 0), Skipped=0,
                           Updates=updates, Orders=16, FeedbackAge=age).items():
        require(frame["gi"][key] == (value if on else 0), f"{route} {mode} {tick} wrong {key}")
    require(frame["gi"]["Fallback"] == "" and (frame["gi"]["Donors"] > 0) == on, "GI fallback or missing donors")
    require(0 <= frame["peak16"] < 0x7c00 and (frame["peak16"] > 0) == (current["power"] > 0),
            f"Invalid full-frame illumination at {tick}")


def replay(path):
    scene_data = gallery()
    scene, views = json.loads(scene_data), reference_views()
    members = {"host.json", "Gallery.json"} | {
        f"{stem(r, m)}/{t:03}.rgba16" for r, m in ARMS for t in ticks(r)}
    with zipfile.ZipFile(path) as phone, zipfile.ZipFile(CONTROL) as desktop:
        require(len(phone.namelist()) == len(members) and set(phone.namelist()) == members
                and phone.read("Gallery.json") == scene_data, "Wrong scene, missing grid or duplicate member")
        host = json.loads(phone.read("host.json"))
        required = dict(format="kaiju-u5-v1", package=PACKAGE, model="Surface Duo 2",
                        archive=GAME, scene=SCENE, calibration=CALIBRATION, complete=True)
        require(required.items() <= host.items() and re.fullmatch("[0-9a-f]{64}", host["apk_sha256"])
                and len(host["launches"]) == len(ARMS), "Invalid capture manifest")
        pids, tokens, door_views, stable = set(), set(), set(), {}
        images, errors, gaps = {}, [], []
        for (route, mode), launch in zip(ARMS, host["launches"], strict=True):
            frames, _ = stream(launch, host["version"], route, mode)
            pids.add(launch["pid"])
            tokens.add(launch["request"].split(":")[-1])
            for tick, frame in frames.items():
                validate(frame, scene, views)
                name = f"{stem(route, mode)}/{tick:03}.rgba16"
                raw = phone.read(name)
                require(len(raw) == GRID_BYTES and sha(raw) == frame["grid"], "Wrong grid "+name)
                if route == "door":
                    door_views.add(frame["view"])
                    key = (mode, (tick-1)//40 % 2)
                    require(stable.setdefault(key, frame["hdr"]) == frame["hdr"], "Different repeat door frames")
                rgba = np.frombuffer(raw, "<f2").reshape(14400, 4)
                rgb = rgba[:, :3].astype(float)
                require(np.isfinite(rgba).all() and rgba.min() >= 0 and
                        rgb.max() <= np.array(frame["peak16"], "<u2").view("<f2"), "Invalid grid "+name)
                reference = desktop.read(f"samples/kaiju/{route}/{'on' if mode=='shared' else 'off'}/{tick:03}.rgba16")
                ref = np.frombuffer(reference, "<f2").reshape(14400, 4).astype(float)
                delta = np.abs(rgba-ref)
                errors.append(dict(route=route, mode=mode, tick=tick, max_rgb=float(delta[:, :3].max()),
                                   mean_rgb=float(delta[:, :3].mean()), changed=int(np.any(delta != 0, axis=1).sum()),
                                   alpha_changed=int((delta[:, 3] != 0).sum())))
                light = rgb @ linear.Y
                if mode == "off":
                    keep, truth = linear.matte(scene, route, tick)
                    _, gap = linear.direct(truth, ref[keep, :3] @ linear.Y, light[keep])
                    if gap != "":
                        gaps.append(gap)
                        errors[-1]["direct_gap"] = float(gap)
                    images[route, tick] = (frame["hdr"], float(light.sum()))
                else:
                    hdr, total = images[route, tick]
                    black = (325 <= tick <= 360 or route == "door" and not (tick-1)//40 % 2)
                    require((hdr == frame["hdr"] and total == light.sum()) if black else total < light.sum(),
                            "Unexpected GI response "+name)
    require(len(pids) == len(tokens) == 4 and len(door_views) == 1, "Reused identity or moving door camera")
    linear.check(gaps)
    return dict(archive=GAME, apk_sha256=host["apk_sha256"], version=host["version"], launches=len(pids),
                grids=len(errors), max_desktop_direct_gap=float(max(gaps)), comparisons=errors)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    commands = cli.add_subparsers(required=True, dest="action")
    copy = commands.add_parser("prepare")
    copy.add_argument("project", type=Path)
    copy.add_argument("--source", type=Path, default=CACHE_ROOT / "gi-match-light")
    device = commands.add_parser("capture")
    device.add_argument("archive", type=Path)
    device.add_argument("--apk", required=True, type=Path)
    device.add_argument("--serial", required=True)
    device.add_argument("--sdk", type=Path)
    device.set_defaults(model="Surface Duo 2", receiver="temporal16", subdivisions="6", size="720p")
    commands.add_parser("replay").add_argument("archive", type=Path)
    args = cli.parse_args()
    if args.action == "prepare":
        prepare(args.source, args.project)
        return
    if args.action == "capture":
        capture(args)
    print(json.dumps(replay(args.archive), indent=2))


if __name__ == "__main__":
    main()
