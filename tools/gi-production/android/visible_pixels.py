"""Verify the live first-hit response at every pose of the public 720p tour.

Use --project DIR for an existing Windows build or --serial ID --apk FILE
for the installed Android session --visible --point-shadows build. Supply
--scene NAME --output NEW.json and match --rays, --material-texels and
--opaque-depth. Select --cache zero or --cache frozen for the surface cache.
Replay with --replay FILE.json or compare the two controls using
--replay ZERO.json --compare-frozen FROZEN.json. This is an untimed display check. Full-frame
RGB hashes cannot establish spatial isolation or photometric accuracy.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
from tempfile import TemporaryDirectory

import chart_pixels
import receiver_pixels
import session
import tour_pixels
from tour_pixels import TICKS, VIEW

FORMAT = "afterlight-visible-tour-v1"
ZERO_FORMAT = "afterlight-visible-zero-tour-v1"
CACHE_FORMAT = "afterlight-visible-cache-tour-v1"
CACHE_REQUESTS = {"zero": "3", "frozen": "4", "vertex": "5", "direct": "6"}
MODES = ("off", "live")
ZERO_MODES = ("off", "lookup")
FACES = receiver_pixels.CHART_FACES
PROBE = re.compile(
    r"tick=(\d+) mode=(off|live|lookup) route=(?:tour|door|idle) rays=(\d+) faces=(\d+) "
    r"raster=1280x720 geometry=Original shadows=true texels=(true|false) "
    r"view=([0-9a-f]{64}) projection=([0-9a-f]{64}) eye=(\S+) lamp=(\S+) "
    r"cube=\{Published:(\d+) Faces:(\d+) Overflow:0 Invalid:0 Bytes:(\d+) Fallback:\} "
    r"mirror=\{Enabled:(true|false) GPUBytes:(\d+) Images:(\d+) CapturedBytes:(\d+) Headers:(\d+) "
    r"ActiveGroups:(\d+) ActiveSlots:(\d+) ImageSlots:(\d+) Invalidations:0 Rejected:0\} GI=(\{.*\})")
STATE = re.compile(
    r"\{Faces:(\d+) Sites:(\d+) Lights:(\d+) CPUBytes:(\d+) GPUBytes:(\d+) UploadedBytes:(\d+) "
    r"Skipped:0 Updates:(\d+) Fallback: Donors:0 RelativeError:0 Orders:(\d+) FeedbackAge:0 Restored:false "
    r"Applied:\{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false\} "
    r"SiteCount:(\d+) SiteFailure:0(?: CacheRejected:(\d+) CacheDrawBytes:(\d+))?\}")


def parse_state(text, *, cache_lookup=False):
    """Older builds predate the two trailing request counters."""
    match = STATE.fullmatch(text)
    if not match:
        raise ValueError(f"Missing site counters or failed GI publication {text}")
    counters = None
    if match[10] is not None:
        rejected, draws = counters = int(match[10]), int(match[11])
        if cache_lookup:
            if rejected > 320*180 or not 0 < draws < 2**32 or draws % 4:
                raise ValueError(f"Invalid cache request or draw counters {text}")
        elif counters != (0, 0):
            raise ValueError(f"Unexpected cache work outside lookup {text}")
    return tuple(map(int, match.groups()[:9])), counters


def cache_summary(counters, uploaded, *, trace=False):
    """Only request-grid rejection is counted. Draw uploads are additional to the fixed base."""
    if all(item is None for item in counters):
        return {}
    if None in counters:
        raise ValueError("Missing cache counters within a launch")
    rejected, draws = zip(*counters)
    def series(values):
        info = dict(range=[min(values), max(values)], sum=sum(values))
        if trace:
            info["samples"] = list(values)
        return info
    return dict(cache_rejected=series(rejected), cache_draw_bytes=series(draws),
                total_uploaded_bytes=series([uploaded+value for value in draws]))


def cache_marker(manifest):
    return " cache="+manifest["cache"] if "cache" in manifest else ""


def select_cache(env, manifest):
    if "cache" in manifest:
        env["KAIJU_GI_REQUESTS"] = CACHE_REQUESTS[manifest["cache"]]
    elif env.get("KAIJU_GI_REQUESTS") in CACHE_REQUESTS.values():
        raise ValueError("Specify --cache zero or --cache frozen for surface cache controls")


def android_frames(lines, mode, version, route="tour", ticks=TICKS):
    if len(lines) != len(ticks)+5 or lines.count(VIEW) != 1 or lines.index(VIEW) not in (4, 5):
        raise ValueError("Incomplete 720p Android tour")
    token = lines[0].split(":")[-1]
    spec = session.request("pixels", mode, route, "visible", "6", token)
    session.diagnostic_markers(lines, "visible", token, version)
    if lines[:3] != ["AFTERLIGHT_SESSION "+spec, f"AFTERLIGHT_DIAGNOSTIC visible {token}",
                     f"AFTERLIGHT_BUILD {version} {token}"]:
        raise ValueError("Incorrect session launch")
    frames = [s for s in lines[3:-1] if s != VIEW]
    digest = hashlib.sha256(("\n".join(frames)+"\n").encode()).hexdigest()
    if lines[-1] != f"AFTERLIGHT_TOUR_END {token} {digest}":
        raise ValueError("Corrupt tour digest")
    return token, frames


def samples(data, mode, lines, route="tour", ticks=TICKS, *, witness=None):
    if not isinstance(lines, list) or not all(isinstance(s, str) for s in lines):
        raise ValueError("Invalid tour records")
    if "opaque" in data and data["opaque"] != "depth":
        raise ValueError("Invalid visible opaque option")
    previous = None
    for tick, proof, rgb, total in raw_samples(data, mode, lines, route, ticks):
        if "opaque" in data:
            proof, sep, suffix = proof.rpartition(" opaque=")
            fields = suffix.split(":")
            if not sep or len(fields) != 5 or fields[0] != "depth" or fields[-1] != data["archive"]:
                raise ValueError(f"Wrong opaque depth mode or archive at {tick}")
            previous = chart_pixels.check_opaque(data["scene"], "depth", tick, fields[1:4], previous)
            if witness is not None:
                witness.setdefault("first", previous)
                witness["last"] = previous
        if " opaque=" in proof or " stationary=" in proof:
            raise ValueError(f"Unexpected opaque or stationary proof at {tick}")
        marker = cache_marker(data)
        if not proof.endswith(marker):
            raise ValueError(f"Incorrect cache control at {tick}")
        proof = proof.removesuffix(marker)
        yield tick, proof, rgb, total


def raw_samples(data, mode, lines, route, ticks):
    if data["platform"] == "android":
        token, frames = android_frames(lines, mode, data["version"], route, ticks)
        for tick, line in zip(ticks, frames, strict=True):
            m = re.fullmatch(r"AFTERLIGHT_TOUR (\w+) rgb=([a-f0-9]{64}) sum=(\d+) archive=(\w+) (.+)", line)
            if not m or m[1] != token or m[4] != data["archive"]:
                raise ValueError(f"Invalid Android frame or archive at {tick}")
            yield tick, m[5], m[2], int(m[3])
        return
    yield from windows_samples(lines, mode, route, ticks)


def windows_samples(lines, mode, route, ticks):
    frames = [s for s in lines if s.startswith(("AFTERLIGHT_VISIBLE", "AFTERLIGHT_RGB"))]
    markers = ("AFTERLIGHT_POINT_SHADOWS ", "AFTERLIGHT_VISIBLE ", "AFTERLIGHT_RGB ")
    if len(frames) != 2*len(ticks) or any(s.startswith(("panic:", "fatal error:")) or
            s.startswith("AFTERLIGHT_") and not s.startswith(markers) for s in lines):
        raise ValueError("Incomplete Windows capture or invalid launch")
    for tick, proof, line in zip(ticks, frames[::2], frames[1::2], strict=True):
        m = re.fullmatch(r"AFTERLIGHT_RGB (\w+) (\w+) (\d+) 1280x720 1280x720 ([0-9a-f]{64}) (\d+)", line)
        if not m or m.groups()[:3] != (route, mode, str(tick)) or not proof.startswith("AFTERLIGHT_VISIBLE "):
            raise ValueError(f"Invalid Windows sample at {tick}")
        yield tick, proof.removeprefix("AFTERLIGHT_VISIBLE "), m[4], int(m[5])


def probe(proof, route, tick, scene, mode, rays, material_texels, previous, *, cache_counters=None):
    texels = str(material_texels).lower()
    m = PROBE.fullmatch(proof)
    if (not m or m.groups()[:5] != (str(tick), mode, str(rays), str(FACES[scene]), texels)
            or m[13] != texels or f" route={route} " not in proof):
        raise ValueError(f"Invalid {mode} camera or materials at {tick}")
    if route == "door":
        if scene != "gallery" or (m[8], m[9]) != ("5.7,1.55,2.6", "-3,2.35,2.1,12"):
            raise ValueError(f"Incorrect partition camera or lamp at {tick}")
        lit = True
    else:
        lit = chart_pixels.check_pose(scene, tick if route == "tour" else 1, m[8], m[9])
    if (int(m[10]), int(m[11])) != (int(lit), 6*lit) or int(m[12]) < 6*512*512*2:
        raise ValueError(f"Incorrect {mode} shadow publication at {tick}")
    mirror = tuple(int(m[i]) for i in (14, 16, 15, 17, 18, 19, 20))
    chart_pixels.check_mirror(scene, tick, mirror, previous, ordinary=not material_texels)
    state, counters = parse_state(m[21], cache_lookup=cache_counters is not None and mode == "lookup")
    if cache_counters is not None:
        cache_counters.append(counters)
    faces, capacity, lights, cpu, gpu, uploaded, update, orders, count = state
    if mode == "off":
        receiver_pixels.chart_sites(m[21], mode, scene)
    elif ((faces, capacity, lights, orders) != (FACES[scene], 32768, int(lit), int(mode == "live"))
          or mode == "lookup" and (route != "tour" or rays != 32 or count == 0)
          or count > capacity or min(cpu, gpu, uploaded, update) <= 0):
        raise ValueError(f"Invalid current first-hit publication at tick {tick} {m[21]}")
    return (m[6], m[7], m[8], m[9], int(m[12]), mirror), (cpu, gpu, uploaded, update, count)


def launch(data, mode, lines):
    scene, enabled = data["scene"], mode != "off"
    poses, colors, updates, counts = {}, {}, [], []
    previous, allocations = (0, 0, 0), set()
    depth = {}
    cache_counters = [] if "cache" in data else None
    for tick, proof, rgb, total in samples(data, mode, lines, witness=depth):
        poses[tick], stats = probe(proof, "tour", tick, scene, mode, data["rays"], data["material_texels"], previous,
                                   cache_counters=cache_counters)
        cpu, gpu, uploaded, update, count = stats
        cube, mirror = poses[tick][4:]
        previous = mirror[4:]
        if not 0 < total < 1280*720*3*255 or enabled and updates and update != updates[-1]+1:
            raise ValueError(f"Invalid {mode} output or update at {tick}")
        # The returned counter describes the last retired slot. It cannot
        # identify which camera or lamp produced the current RGB sample.
        counts.append(count)
        updates.append(update)
        allocations.add((cpu, gpu, uploaded, cube, mirror[:4]))
        colors[tick] = rgb, total
    if (len({p[0] for p in poses.values()}) != 360 or len({p[1] for p in poses.values()}) != 1 or
            any(poses[t][:4] != poses[t-360][:4] for t in range(370, 373))):
        raise ValueError(f"Incorrect {mode} camera motion or wrap")
    if len(allocations) != 1 or enabled and not max(counts):
        raise ValueError(f"Unstable {mode} allocations or no retired receivers")
    cpu, gpu, uploaded, cube, mirror = allocations.pop()
    evidence = dict(rgb_sha256=hashlib.sha256(b"".join(bytes.fromhex(c[0]) for c in colors.values())).hexdigest(),
                    updates=[updates[0], updates[-1]], retired_site_range=[min(counts), max(counts)],
                    nonempty_retired_slots=sum(n > 0 for n in counts), cpu_bytes=cpu, gpu_bytes=gpu,
                    uploaded_bytes=uploaded, cube_bytes=cube, mirror_bytes=mirror[0])
    if depth:
        evidence["opaque_depth"] = depth
    if cache_counters is not None:
        evidence.update(cache_summary(cache_counters, uploaded))
    return poses, colors, evidence


def verify(data):
    door = isinstance(data, dict) and data.get("format") == "afterlight-visible-door-v1"
    cache = isinstance(data, dict) and data.get("format") == CACHE_FORMAT
    lookup = cache or isinstance(data, dict) and data.get("format") == ZERO_FORMAT
    if (not isinstance(data, dict) or (not door and not lookup and data.get("format") != FORMAT) or "capture_error" in data or
            data.get("platform") not in ("android", "windows") or not isinstance(data.get("scene"), str)
            or data["scene"] not in FACES or type(data.get("rays")) is not int or not 1 <= data["rays"] <= 64
            or not isinstance(data.get("material_texels"), bool) or not isinstance(data.get("launches"), list)
            or len(data["launches"]) != 2 or any(not isinstance(data.get(k), str)
                or not re.fullmatch("[0-9a-f]{64}", data[k]) for k in ("archive", "executable"))):
        raise ValueError("Invalid live first-hit tour manifest")
    android = data["platform"] == "android"
    keys = {"format", "scene", "platform", "rays", "material_texels", "archive", "executable", "launches"}
    if android:
        keys.update(("model", "package", "version"))
    if cache:
        if not isinstance(data.get("cache"), str) or data["cache"] not in CACHE_REQUESTS or data["rays"] != 32:
            raise ValueError("Invalid cache control")
        keys.add("cache")
    if data.keys() - keys - {"opaque"} or "opaque" in data and data["opaque"] != "depth":
        raise ValueError("Unexpected visible capture settings")
    options = {k: data[k] for k in ("cache", "opaque") if k in data}
    if android and (data.get("model") != "Surface Duo 2" or not isinstance(data.get("version"), str)
                    or data.get("package") not in (session.BASE_PACKAGE, session.BASE_PACKAGE+".research")):
        raise ValueError("Invalid Android manifest")
    a, b = data["launches"]
    if door:
        import visible_door
        if not android or data["scene"] != "gallery" or a[0].split(":")[-1] == b[0].split(":")[-1]:
            raise ValueError("Invalid Android door launches")
        if options:
            # Door verification consumes the same samples via its own
            # reader. Check the two depth ranges without changing its API.
            ranges = [{}, {}]
            for mode, lines, depth in zip(MODES, (a, b), ranges, strict=True):
                for _ in samples(data, mode, lines, "door", visible_door.TICKS, witness=depth):
                    pass
            if ranges[0] != ranges[1]:
                raise ValueError("Unmatched door depth counters")
            options["opaque_depth"] = ranges[0]
        return dict(platform="android", archive=data["archive"], executable=data["executable"], **options,
                    **visible_door.verify(a, b, data["rays"], data["material_texels"], data=data))
    poses, off, disabled = launch(data, "off", a)
    other, live, enabled = launch(data, "lookup" if lookup else "live", b)
    if disabled.get("opaque_depth") != enabled.get("opaque_depth"):
        raise ValueError("Unmatched tour depth counters")
    if ("cache_rejected" in disabled) != ("cache_rejected" in enabled):
        raise ValueError("Unmatched tour cache counter versions")
    if android and a[0].split(":")[-1] == b[0].split(":")[-1]:
        raise ValueError("Repeated launch token")
    blackout = range(325, 361)
    # Frozen markers are deliberately independent of lamp state. Check
    # every pair including the 36 dark ticks for a positive contribution.
    frozen = data.get("cache") == "frozen"
    zero = lookup and not frozen
    gains = {t: live[t][1]-off[t][1] for t in TICKS if frozen or t not in blackout}
    errors = dict(unmatched=[t for t in TICKS if poses[t] != other[t]],
                  blackout=[t for t in blackout if not frozen and off[t] != live[t]],
                  powered=[t for t in gains if (off[t] != live[t] if zero else gains[t] <= 0 or off[t][0] == live[t][0])],
                  wrap=[(i, t) for i, arm in enumerate((off, live)) for t in range(370, 373) if arm[t] != arm[t-360]],
                  distinct=[i for i, arm in enumerate((off, live)) if len({v[0] for v in arm.values()}) != 360])
    if any(errors.values()):
        raise ValueError("Visible tour mismatches "+json.dumps(errors))
    if frozen:
        return dict(scene=data["scene"], platform=data["platform"], archive=data["archive"], executable=data["executable"],
                    rays=data["rays"], material_texels=data["material_texels"], samples_per_launch=len(TICKS),
                    frozen_positive=len(gains), blackout_positive=len(blackout), minimum_rgb_gain=min(gains.values()),
                    off=disabled, lookup=enabled, **options)
    if zero:
        return dict(scene=data["scene"], platform=data["platform"], archive=data["archive"], executable=data["executable"],
                    rays=data["rays"], material_texels=data["material_texels"], samples_per_launch=len(TICKS),
                    equal_rgb=len(TICKS), off=disabled, lookup=enabled, **options)
    return dict(scene=data["scene"], platform=data["platform"], archive=data["archive"], executable=data["executable"],
                rays=data["rays"], material_texels=data["material_texels"], samples_per_launch=len(TICKS),
                blackout_equal=len(blackout), powered_positive=len(gains), minimum_rgb_gain=min(gains.values()),
                last_lit_gain=gains[324], first_restored_gain=gains[361], off=disabled, live=enabled, **options)


def compare_cache(zero, frozen):
    """Check that the same game, poses and counters supplied both controls."""
    baseline, markers = verify(zero), verify(frozen)
    if baseline.get("cache") != "zero" or markers.get("cache") != "frozen":
        raise ValueError("Expected zero then frozen cache controls")
    # Android selectors are linked into separate APKs. Their validated
    # launch identities can differ, but the archive must stay unchanged.
    keys = ["platform", "scene", "archive", "material_texels", "opaque", "package", "model"]
    if zero["platform"] == "windows":
        keys.append("executable")
    if any(zero.get(k) != frozen.get(k) for k in keys):
        raise ValueError("Unmatched surface cache builds or settings")
    for i, mode in enumerate(ZERO_MODES):
        left = samples(zero, mode, zero["launches"][i])
        right = samples(frozen, mode, frozen["launches"][i])
        for a, b in zip(left, right, strict=True):
            if a[:2] != b[:2] or mode == "off" and a[2:] != b[2:]:
                raise ValueError(f"Unmatched cache {mode} controls at tick {a[0]}")
        if baseline[mode].get("opaque_depth") != markers[mode].get("opaque_depth"):
            raise ValueError("Unmatched cache depth counters")
    return dict(matched_ticks=len(TICKS), zero=baseline, frozen=markers)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def windows(data, project):
    game, archive = project / "build/game.exe", project / "build/game.dat"
    identity = sha(game), sha(archive)
    data.update(platform="windows", executable=identity[0], archive=identity[1])
    env = {k: v for k, v in os.environ.items() if not k.startswith(("AFTERLIGHT_", "KAIJU_GI_VISIBLE"))
           and k not in ("KAIJU_GPU_STATS", "KAIJU_OPAQUE_DEPTH")}
    env.update(KAIJU_GI_VISIBLE="1", KAIJU_GI_VISIBLE_RAYS=str(data["rays"]), AFTERLIGHT_RECEIVER="charts",
               AFTERLIGHT_POINT_SHADOWS="1", AFTERLIGHT_MATERIAL_TEXELS=str(int(data["material_texels"])),
               AFTERLIGHT_RESOLUTION="1280x720", AFTERLIGHT_DIGESTS="1", AFTERLIGHT_ROUTE="tour")
    if data.get("opaque") == "depth":
        env.update(KAIJU_OPAQUE_DEPTH="1", AFTERLIGHT_COST_ARCHIVE=data["archive"])
    select_cache(env, data)
    for mode in ZERO_MODES if data["format"] in (ZERO_FORMAT, CACHE_FORMAT) else MODES:
        with TemporaryDirectory() as tmp:
            env.update(AFTERLIGHT_CAPTURE=tmp, AFTERLIGHT_MODE=mode)
            try:
                proc = subprocess.run([game], cwd=project, env=env, stdout=subprocess.PIPE,
                                      stderr=subprocess.STDOUT, timeout=900)
            except subprocess.TimeoutExpired as exc:
                data["launches"].append((exc.stdout or b"").decode(errors="replace").splitlines())
                raise
        data["launches"].append(proc.stdout.decode(errors="replace").splitlines())
        proc.check_returncode()
        if (sha(game), sha(archive)) != identity:
            raise ValueError("Windows executable or archive changed during capture")


def android(data, args):
    args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk"
    device = session.Device(args)
    data.update(platform="android", version=device.version, executable=device.digest, archive=device.archive,
                model=args.model, package=session.PACKAGE)
    for mode in ZERO_MODES if data["format"] in (ZERO_FORMAT, CACHE_FORMAT) else MODES:
        if not device.installed():
            raise ValueError("Expected matching installed --visible APK")
        data["launches"].append([])
        if args.door:
            import visible_door
            def validate(lines, name, version):
                return android_frames(lines, name, version, "door", visible_door.TICKS)
            tour_pixels.capture(device, mode, data["launches"][-1], validate=validate, timeout=900, route="door")
        else:
            tour_pixels.capture(device, mode, data["launches"][-1], validate=android_frames, timeout=900)


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__)
    action = p.add_mutually_exclusive_group(required=True)
    action.add_argument("--output", type=Path)
    action.add_argument("--replay", type=Path)
    p.add_argument("--compare-frozen", type=Path, help="Compare a frozen tour with --replay ZERO.json")
    p.add_argument("--project", type=Path)
    p.add_argument("--door", action="store_true", help="Capture Gallery partition switches on Android")
    p.add_argument("--zero", action="store_true", help="Require bit-identical off and mapped-zero tours at 32 directions")
    p.add_argument("--cache", choices=CACHE_REQUESTS, help="Check the mapped-zero or frozen surface cache against off")
    p.add_argument("--scene", choices=FACES)
    p.add_argument("--apk", type=Path)
    p.add_argument("--serial")
    p.add_argument("--sdk", type=Path)
    p.add_argument("--rays", type=int)
    p.add_argument("--material-texels", action="store_true")
    p.add_argument("--opaque-depth", action="store_true", help="Require depth-first opaque on both arms")
    p.set_defaults(model="Surface Duo 2", receiver="visible", subdivisions="6", size="720p")
    args = p.parse_args(argv)
    if args.compare_frozen and not args.replay:
        p.error("--compare-frozen requires --replay ZERO.json")
    if args.cache and (args.zero or args.door or args.replay or args.rays not in (None, 32)):
        p.error("--cache selects a 32-direction lookup tour. Replay uses the saved format")
    if args.zero and (args.door or args.replay or args.rays not in (None, 32)):
        p.error("--zero is a 32-direction tour capture. Replay uses the saved format")
    if args.door and (args.scene != "gallery" or args.project or args.replay):
        p.error("Use --door with --scene gallery and an Android capture")
    if args.rays is not None and not 1 <= args.rays <= 64:
        p.error("Choose 1..64 rays")
    if args.replay:
        data = json.loads(args.replay.read_bytes())
        if (args.project or args.serial or args.apk or args.sdk or args.scene and args.scene != data.get("scene")
                or args.rays and args.rays != data.get("rays") or args.material_texels and not data.get("material_texels")
                or args.opaque_depth and data.get("opaque") != "depth"):
            p.error("Replay expects the saved settings without a project or device")
    else:
        if not args.scene or (args.project and (args.apk or args.serial or args.sdk)
                              or not args.project and not (args.apk and args.serial and args.serial.strip())):
            p.error("Use --scene and either --project or --serial and --apk")
        kind = "afterlight-visible-door-v1" if args.door else ZERO_FORMAT if args.zero else FORMAT
        data = dict(format=kind, scene=args.scene, material_texels=args.material_texels,
                    rays=args.rays or 32, launches=[])
        if args.cache:
            data.update(format=CACHE_FORMAT, cache=args.cache)
        if args.opaque_depth:
            data["opaque"] = "depth"
        with args.output.open("x", encoding="utf8") as out:
            try:
                if args.project:
                    windows(data, args.project.resolve())
                else:
                    android(data, args)
            except BaseException as exc:
                data["capture_error"] = type(exc).__name__
                raise
            finally:
                json.dump(data, out, indent=2)
    if args.compare_frozen:
        result = compare_cache(data, json.loads(args.compare_frozen.read_bytes()))
    else:
        result = verify(data)
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
