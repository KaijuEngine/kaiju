"""Capture or replay the Duo 2 frozen chart controls. No timing or GI quality claim.

Readback covers the renderer's RGB composite before Android composition.
The placement marker measures a positive frame response, not instance isolation.
Capture --stationary proof first. Use the corresponding JSON as --redraw
with --stationary reuse on a separately built APK with the same game.dat.
For --opaque-depth or --opaque-replacement, pass --baseline with a plain
capture to compare all four RGB streams against a different build.
"""
import argparse
from functools import partial
import hashlib
import json
import math
import os
from pathlib import Path
import queue
import re
import time

import receiver_pixels
import session
from tour_pixels import TICKS, VIEW, capture

ARMS = ("off", "live", "lookup", "off")
FORMAT = "afterlight-chart-tour-v1"
# Frozen chart sites, mirrored source images and draw headers from the
# original geometry controls. Independent of renderer-reported counts.
SCENES = {"gallery": (19132, 3, 2), "textured": (19360, 4, 4), "nocturne": (112172, 3, 1)}
# Nocturne crosses the snapped sky grid twice. The five Duo 2 slots
# refresh on consecutive frames. Each batch must redraw, as must the
# first subsequent submission with no valid predecessor.
SKY_TICKS = (*range(62, 67), *range(301, 306))
# Distinct primary replacements in the matching full Studio / stock scenes.
PIPELINES = dict(gallery=4, textured=5, nocturne=2)


def diagnostic_options(parser):
    trial = parser.add_mutually_exclusive_group()
    trial.add_argument("--stationary", choices=("proof", "reuse"))
    trial.add_argument("--opaque-depth", action="store_const", dest="opaque", const="depth")
    trial.add_argument("--opaque-replacement", action="store_const", dest="opaque", const="replacement")


def check_opaque(scene, option, tick, counters, previous, *, boundary=False):
    """Check the running total, including the first timed sample against its predecessor."""
    if len(counters) != 3 or any(not re.fullmatch(r"0|[1-9][0-9]{0,19}", v) or int(v) >= 2**64 for v in counters):
        raise ValueError(f"Invalid opaque counters at {tick}")
    depth, pipelines, replacements = map(int, counters)
    if option == "depth" and not pipelines and not replacements:
        current = depth
    elif option == "replacement" and not depth and pipelines == PIPELINES[scene]:
        current = replacements
    else:
        raise ValueError(f"Unexpected {option} counters at {tick}: {counters}")
    if (not boundary and not current) or previous is not None and current != previous+1:
        raise ValueError(f"Missing or duplicate {option} draw at {tick}: {previous} -> {current}")
    return current


def decision_for(scene, stationary, idle, tick, *, mode="off", observed="", previous=""):
    if idle:
        return "hit" if stationary == "proof" else "reused"
    if scene == "nocturne":
        if tick in SKY_TICKS:
            return "reject_batch"
        if tick-1 in SKY_TICKS:
            return "cold"
        if mode in ("live", "lookup"):
            if observed == "reject_mutable_chart":
                return observed
            if previous == "reject_mutable_chart":
                return "cold"
    return "globals"


SAMPLE = re.compile(
    r"AFTERLIGHT_TOUR ([0-9a-f]{16}) tick=(\d+) mode=(off|live|lookup) "
    r"rgb=([0-9a-f]{64}) view=([0-9a-f]{64}) projection=([0-9a-f]{64}) "
    r"eye=(\S+) lamp=(\S+) sum=(\d+) GI=(\{.*\}) "
    r"cube=(\d+,\d+,\d+) mirror=(\d+(?:,\d+){6})")


def check_pose(scene, tick, eye, lamp, *, lamp_tick=None):
    y, z, lx, ly, lz, power = ((1.65, 4.9, -.8, 2.3, 1.1, 16) if scene == "nocturne"
                              else (1.55, 3.5, -3, 2.35, 2.1, 12))
    a = math.tau * ((tick-1) % 360) / 360
    lit = not 325 <= tick <= 360
    expected = (.8*math.sin(a), y, z-.8*(1-math.cos(a)), lx, ly, lz+1.25*math.sin(2*a), power if lit else 0)
    if lamp_tick is not None:
        lit = not 37 <= lamp_tick < 55
        expected = (0, y, z, lx, ly, lz-1.25 if 19 <= lamp_tick < 73 else lz, power if lit else 0)
    if (eye.count(",") != 2 or lamp.count(",") != 3 or float(lamp.split(",")[-1]) != expected[-1] or
            any(not math.isclose(float(v), want, abs_tol=1e-5)
                for v, want in zip((eye+","+lamp).split(","), expected))):
        raise ValueError(f"Incorrect {scene} camera or lamp at tick {tick}")
    return lit


def check_mirror(scene, tick, mirror, previous, ordinary=False):
    size, uploaded, images, headers, groups, slots, filtered = mirror
    # Four maps per draw. The varying images still use ordinary filtering.
    # A map can leave the frustum, so filtered slots may plateau for one tick.
    dg, ds, df = (a-b for a, b in zip(mirror[4:], previous))
    if ordinary:
        if (not 64 <= size <= 65536 or any(mirror[1:6]) or df <= 0 or df % 4):
            raise ValueError(f"Missing ordinary texture reads at tick {tick}")
        return
    if ((images, headers) != SCENES[scene][1:] or uploaded != images*64*64*4 or
            not uploaded+(headers+1)*64 <= size <= 2**21 or groups < headers or
            dg <= 0 or ds < dg or df < 0 or ds+df != dg*4 or
            (scene == "nocturne") != (filtered == 0) or (scene == "gallery" and df > dg)):
        raise ValueError(f"Invalid material counters at tick {tick}")


def read_launch(lines, mode, version, scene, ordinary=False, *, stationary=None, archive=None, idle=False,
                opaque=None, witness=None):
    ticks = receiver_pixels.ticks("charts") if idle else TICKS
    if (scene not in SCENES or not isinstance(lines, list) or len(lines) != len(ticks)+5 or
            any(not isinstance(s, str) for s in lines) or lines.count(VIEW) != 1):
        raise ValueError("Incomplete tour or unexpected markers")
    if stationary not in (None, "proof", "reuse") or idle and not stationary:
        raise ValueError("Invalid stationary control")
    if opaque not in (None, "depth", "replacement") or opaque and (stationary or idle):
        raise ValueError("Invalid opaque control")
    token = lines[0].split(":")[-1]
    spec = session.request("play" if idle else "pixels", mode, "idle" if idle else "tour", "charts", "6", token)
    session.diagnostic_markers(lines, "charts", token, version)
    if (lines[:3] != ["AFTERLIGHT_SESSION "+spec, f"AFTERLIGHT_DIAGNOSTIC charts {token}",
                      f"AFTERLIGHT_BUILD {version} {token}"] or lines.index(VIEW) not in ((3,) if idle else (4, 5))):
        raise ValueError("Incorrect launch, build or view")
    frames = [s for s in lines[3:-1] if s != VIEW]
    digest = hashlib.sha256(("\n".join(frames)+"\n").encode()).hexdigest()
    if lines[-1] != f"AFTERLIGHT_TOUR_END {token} {digest}":
        raise ValueError("Missing or corrupt tour end")
    poses, images, counters = {}, {}, {}
    frozen = set()
    previous = (0, 0, 0)
    previous_decision = ""
    total = None
    for tick, line in zip(ticks, frames, strict=True):
        if opaque:
            line, sep, marker = line.rpartition(" opaque=")
            parts = marker.split(":")
            if not sep or len(parts) != 5 or parts[0] != opaque or parts[-1] != archive:
                raise ValueError(f"Incorrect opaque mode or archive at {tick}")
            total = check_opaque(scene, opaque, tick, parts[1:4], total)
            if witness is not None:
                witness.setdefault("first", total)
                witness.update(last=total, pipelines=int(parts[2]))
        if stationary:
            line, sep, marker = line.rpartition(" stationary=")
            parts = marker.split(":")
            if not sep or len(parts) != 3 or parts[0] != stationary or parts[2] != archive:
                raise ValueError(f"Incorrect stationary mode or archive at {tick}")
            decision = parts[1]
            if decision != decision_for(scene, stationary, idle, tick, mode=mode, observed=decision, previous=previous_decision):
                raise ValueError(f"Unexpected stationary decision at {tick}: {decision}")
            previous_decision = decision
        m = SAMPLE.fullmatch(line)
        if not m or (m[1], m[2], m[3]) != (token, str(tick), mode) or not 0 < int(m[9]) < 1280*720*3*255:
            raise ValueError(f"Invalid tour sample at tick {tick}")
        lit = check_pose(scene, 1 if idle else tick, m[7], m[8])
        sites = receiver_pixels.chart_sites(m[10], mode, scene)
        cpu, gpu, uploaded = map(int, re.findall(r"Bytes:(\d+)", m[10]))
        if (sites != (0 if mode == "off" else SCENES[scene][0]) or uploaded or
                (mode != "off" and min(cpu, gpu) <= 0)):
            raise ValueError(f"Invalid frozen GI allocation or coverage at tick {tick}")
        published, faces, cube_bytes = map(int, m[11].split(","))
        if (published, faces) != (int(lit), 6*lit) or cube_bytes < 6*512*512*2:
            raise ValueError(f"Invalid shadow cube at tick {tick}")
        mirror = tuple(map(int, m[12].split(",")))
        check_mirror(scene, tick, mirror, previous, ordinary)
        previous = mirror[4:]
        frozen.add((m[10], cube_bytes, mirror[:4]))
        if len(frozen) != 1:
            raise ValueError(f"Changing frozen resources at tick {tick}")
        poses[tick] = m[5], m[6], m[7], m[8]
        images[tick] = m[4], int(m[9])
        counters[tick] = cube_bytes, mirror
    if idle:
        if len(set(poses.values())) != 1 or len(set(images.values())) != 1:
            raise ValueError("Unstable idle pose or image")
        return token, poses, images, counters
    if len({p[0] for p in poses.values()}) != 360 or len({p[1] for p in poses.values()}) != 1:
        raise ValueError("Unexpected camera motion or projection")
    if any(poses[t] != poses[t-360] for t in range(370, 373)):
        raise ValueError("Camera or lamp did not wrap")
    return token, poses, images, counters


def verify_launches(data):
    if (not isinstance(data, dict) or "capture_error" in data or data.get("format") not in (FORMAT, FORMAT+"-ordinary")
            or data.get("model") != "Surface Duo 2" or not isinstance(data.get("scene"), str)
            or data["scene"] not in SCENES or not isinstance(data.get("version"), str)
            or data.get("package") not in (session.BASE_PACKAGE, session.BASE_PACKAGE+".research")
            or any(not isinstance(data.get(k), str) or not re.fullmatch("[0-9a-f]{64}", data[k])
                   for k in ("archive", "apk_sha256"))
            or not isinstance(data.get("launches"), list) or len(data["launches"]) != len(ARMS)):
        raise ValueError("Invalid chart tour manifest")
    stationary = data.get("stationary")
    opaque = data.get("opaque")
    if (("opaque" in data and (opaque not in ("depth", "replacement") or stationary
                               or data.get("chart_compute") or data.get("compute")))
            or "baseline" in data and not opaque):
        raise ValueError("Invalid opaque trial")
    if (("stationary" in data and stationary not in ("proof", "reuse"))
            or ("idle" in data) != bool(stationary) or ("redraw" in data) != (stationary == "reuse")):
        raise ValueError("Incomplete stationary comparison")
    options = dict(scene=data["scene"], ordinary=data["format"] == FORMAT+"-ordinary",
                   stationary=stationary, archive=data["archive"], opaque=opaque)
    tokens, arms, streams, evidence = set(), [], [], []
    redraws, allocations = {}, set()
    witnesses = []
    for mode, lines in zip(ARMS, data["launches"]):
        witness = {}
        token, poses, rgb, counters = read_launch(lines, mode, data["version"], witness=witness, **options)
        witnesses.append(witness)
        mutable = [tick for tick, line in zip(TICKS, (s for s in lines if s.startswith("AFTERLIGHT_TOUR ")), strict=True)
                   if ":reject_mutable_chart:" in line]
        if mutable != redraws.setdefault(mode != "off", mutable):
            raise ValueError("Changing mutable chart schedule")
        if (stationary or opaque) and mode != "off":
            allocations.add(re.search(r"CPUBytes:(\d+) GPUBytes:(\d+)", lines[3]).groups())
        evidence.append((poses, rgb, counters, mutable))
        if token in tokens:
            raise ValueError("Reused chart launch token")
        if not arms:
            reference, resources = poses, counters
        for tick in TICKS:
            if poses[tick] != reference[tick] or counters[tick] != resources[tick]:
                raise ValueError(f"Unmatched pose or material / shadow counters at {mode} tick {tick}")
        tokens.add(token)
        arms.append(rgb)
        streams.append(hashlib.sha256(b"".join(bytes.fromhex(rgb[t][0]) for t in TICKS)).hexdigest())
    # Check pixel results only after all four runs, preserving the paired
    # distribution even when a single differing pixel already fails the arm.
    off, zero, placement, repeat = arms
    gains = {t: placement[t][1]-off[t][1] for t in TICKS}
    errors = dict(zero=[t for t in TICKS if off[t] != zero[t]],
                  repeat_off=[t for t in TICKS if off[t] != repeat[t]],
                  placement=[t for t in TICKS if off[t][0] == placement[t][0] or gains[t] <= 0],
                  wrap=[(i, t) for i, arm in enumerate(arms) for t in range(370, 373) if arm[t] != arm[t-360]],
                  distinct=[i for i, arm in enumerate(arms) if len({v[0] for v in arm.values()}) != 360])
    if any(errors.values()):
        raise ValueError("Chart pixel failures "+json.dumps(errors))
    cube, mirror = resources[TICKS[-1]]
    blackout = sum(float(p[3].split(",")[-1]) == 0 for p in reference.values())
    result = dict(scene=data["scene"], launches=len(tokens), samples_per_launch=len(TICKS),
                stream_sha256=dict(zip(receiver_pixels.CHART_MODES, streams)), cube_bytes=cube,
                mirror_bytes=mirror[0], mirrored_slots=mirror[5], filtered_slots=mirror[6],
                powered=len(TICKS)-blackout, blackout=blackout, zero_equal=len(TICKS), repeat_off_equal=len(TICKS),
                placement_positive=len(gains), min_rgb_sum_increase=min(gains.values()))
    if opaque:
        if len(allocations) != 1:
            raise ValueError("Changing opaque chart allocation")
        cpu_bytes, gpu_bytes = map(int, allocations.pop())
        result.update(opaque=opaque, chart_cpu_bytes=cpu_bytes, chart_gpu_bytes=gpu_bytes,
                      witnesses=dict(zip(receiver_pixels.CHART_MODES, witnesses)))
    if stationary:
        if not isinstance(data["idle"], list) or len(data["idle"]) != len(ARMS):
            raise ValueError("Missing idle arms")
        samples = []
        for mode, lines in zip(ARMS, data["idle"]):
            token, poses, rgb, counters = read_launch(lines, mode, data["version"], idle=True, **options)
            if token in tokens or samples and (poses, counters) != (idle_poses, idle_counters):
                raise ValueError("Unmatched idle controls")
            if poses[60][1] != reference[10][1] or counters[60][1][:4] != mirror[:4] or counters[60][0] != cube:
                raise ValueError("Idle projection or allocation changed")
            if mode != "off":
                allocations.add(re.search(r"CPUBytes:(\d+) GPUBytes:(\d+)", lines[4]).groups())
            tokens.add(token)
            idle_poses, idle_counters = poses, counters
            samples.append(rgb[60])
            evidence.append((poses, rgb, counters, []))
        if samples[0] != samples[1] or samples[0] != samples[3] or samples[2][0] == samples[0][0] or samples[2][1] <= samples[0][1]:
            raise ValueError("Idle chart response failed")
        if len(allocations) != 1:
            raise ValueError("Changing stationary chart allocation")
        cpu_bytes, gpu_bytes = map(int, allocations.pop())
        result.update(stationary=stationary, chart_cpu_bytes=cpu_bytes, chart_gpu_bytes=gpu_bytes,
                      idle_launches=len(samples), mutable_chart_redraws=redraws[True],
                      idle_per_launch=len(rgb), idle_rgb=dict(zip(receiver_pixels.CHART_MODES, samples)))
    return result, tokens, evidence


def verify(data):
    result, tokens, evidence = verify_launches(data)
    if "baseline" in data:
        other, baseline = plain_capture(data, data["baseline"])
        if tokens & other:
            raise ValueError("Repeated opaque baseline launch")
        mismatch = [(arm, tick) for arm, (actual, plain) in enumerate(zip(evidence, baseline, strict=True))
                    for tick in TICKS if any(actual[k][tick] != plain[k][tick] for k in range(3))]
        if mismatch:
            raise ValueError("Opaque baseline mismatch at arm and tick "+json.dumps(mismatch))
        result["baseline_equal"] = sum(len(rgb) for _, rgb, _, _ in evidence)
    if data.get("stationary") == "reuse":
        redraw = data["redraw"]
        if (not isinstance(redraw, dict) or redraw.get("stationary") != "proof" or
                any(redraw.get(k) != data[k] for k in ("scene", "package", "model", "format", "archive")) or
                any(redraw.get(k) == data[k] for k in ("apk_sha256", "version"))):
            raise ValueError("Expected independent forced redraw on the same archive")
        control, baseline_tokens, baseline = verify_launches(redraw)
        if (tokens & baseline_tokens or evidence != baseline or
                any(result[k] != control[k] for k in ("chart_cpu_bytes", "chart_gpu_bytes"))):
            raise ValueError("Repeated launch or stationary images or poses differ from forced redraw")
        result["redraw_equal"] = sum(len(rgb) for _, rgb, _, _ in evidence)
    return result


def plain_capture(data, baseline):
    if (not isinstance(baseline, dict) or "opaque" in baseline or "stationary" in baseline or
            any(baseline.get(k) != data[k] for k in ("scene", "package", "model", "format", "archive")) or
            any(baseline.get(k) == data[k] for k in ("apk_sha256", "version"))):
        raise ValueError("Expected independent ordinary capture on the same archive")
    _, tokens, evidence = verify_launches(baseline)
    return tokens, evidence


def capture_idle(device, mode, lines, validate):
    with device.launch_stream("play", mode, "idle") as (pid, spec, messages):
        deadline = time.monotonic()+90
        check_at = 0
        while time.monotonic() < deadline:
            if time.monotonic() >= check_at:
                device.check(foreground=True)
                if device.pid() != pid:
                    raise RuntimeError("Idle process changed")
                check_at = time.monotonic()+2
            try:
                line = messages.get(timeout=.5)
            except queue.Empty:
                continue
            if not isinstance(line, str) or line.startswith("AFTERLIGHT_INVALID"):
                raise RuntimeError("Idle stream failed")
            if line.startswith("AFTERLIGHT_"):
                lines.append(line)
            if line.startswith("AFTERLIGHT_TOUR_END "):
                if lines[0] != "AFTERLIGHT_SESSION "+spec:
                    raise ValueError("Idle launch mismatch")
                device.check(foreground=True)
                if device.pid() != pid:
                    raise RuntimeError("Idle process changed")
                break
        else:
            raise TimeoutError("Missing stationary idle samples")
    for line in iter(messages.get_nowait, None):
        if not isinstance(line, str) or line.startswith("AFTERLIGHT_"):
            raise RuntimeError("Unexpected post-capture marker or interruption")
    validate(lines, mode, device.version, idle=True)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--replay", type=Path)
    action.add_argument("--output", type=Path)
    parser.add_argument("--scene", type=str.lower, choices=SCENES)
    parser.add_argument("--apk", type=Path)
    parser.add_argument("--serial")
    parser.add_argument("--ordinary", action="store_true", help="Require ordinary image samplers on every material slot")
    diagnostic_options(parser)
    parser.add_argument("--baseline", type=Path, help="Embed matching ordinary capture for an opaque trial")
    parser.add_argument("--redraw", type=Path, help="Saved --stationary proof JSON for a reuse capture")
    parser.add_argument("--sdk", type=Path)
    parser.set_defaults(model="Surface Duo 2", receiver="charts", subdivisions="6", size="720p")
    args = parser.parse_args(argv)
    if args.replay:
        data = json.loads(args.replay.read_text(encoding="utf8"))
        if (args.redraw or args.baseline or args.stationary and args.stationary != data.get("stationary")
                or args.opaque and args.opaque != data.get("opaque")):
            parser.error("Replay uses the saved renderer mode and embedded controls")
        if args.ordinary and data.get("format") != FORMAT+"-ordinary":
            parser.error("Replay does not certify ordinary samplers")
        if args.scene and args.scene != data.get("scene"):
            parser.error("Replay scene mismatch")
    else:
        if not args.apk or not args.serial or not args.scene:
            parser.error("--output requires --serial, --apk and --scene")
        if (args.stationary == "reuse") != bool(args.redraw):
            parser.error("Only --stationary reuse requires --redraw PROOF.json")
        if args.baseline and not args.opaque:
            parser.error("--baseline requires an opaque trial")
        args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk"
        device = session.Device(args)
        data = dict(format=FORMAT+"-ordinary" if args.ordinary else FORMAT, package=session.PACKAGE, model=args.model, scene=args.scene,
                    version=device.version, archive=device.archive, apk_sha256=device.digest, launches=[])
        if args.stationary:
            data.update(stationary=args.stationary, idle=[])
        if args.opaque:
            data.update(opaque=args.opaque)
        if args.baseline:
            baseline = json.loads(args.baseline.read_bytes())
            plain_capture(data, baseline)
            data["baseline"] = baseline
        if args.redraw:
            baseline = json.loads(args.redraw.read_bytes())
            if (verify(baseline).get("stationary") != "proof" or
                    any(baseline[k] != data[k] for k in ("format", "scene", "archive", "model", "package")) or
                    any(baseline[k] == data[k] for k in ("apk_sha256", "version"))):
                parser.error("Expected a matching proof capture and a separate reuse APK")
            data["redraw"] = baseline
        validate = partial(read_launch, scene=args.scene, ordinary=args.ordinary,
                           stationary=args.stationary, archive=device.archive, opaque=args.opaque)
        with args.output.open("x", encoding="utf8") as out:
            try:
                runs = [("launches", capture)]
                if args.stationary:
                    runs.insert(0, ("idle", capture_idle))
                for key, collect in runs:
                    for mode in ARMS:
                        if not device.installed():
                            raise RuntimeError("Expected matching installed charts APK")
                        data[key].append([])
                        collect(device, mode, data[key][-1], validate=validate)
            except BaseException as exc:
                # A final PID, focus, or logcat failure can occur even after
                # every sample has arrived. Keep it visible to offline replay.
                data["capture_error"] = type(exc).__name__
                raise
            finally:
                json.dump(data, out, indent=2)
    result = verify(data)
    print(json.dumps(dict(apk_sha256=data["apk_sha256"], archive=data["archive"], **result), indent=2))


if __name__ == "__main__":
    main()
