"""Short Duo 2 timing screen for a frozen placement atlas versus disabled GI.

Build session --chart-cost --point-shadows, adding --material-texels only
for the mirror control. Install with session.py install --receiver chartcost.
Use the same flags for capture. Replay reads the raw directory offline.
Optional --stationary proof and --stationary reuse require dedicated APKs.
Use a separate --opaque-depth or --opaque-replacement APK for one opaque
comparison at a time. The warm submission anchors the first measured draw.
These trials do not update lighting or measure the cost of live transport.
"""
import argparse
from functools import partial
import json
import os
from pathlib import Path
import re

import chart_pixels
import measure
import passes
import receiver_pixels
import session

CONFIG = dict(format="afterlight-chart-cost-v1", receiver="chartcost", action="short",
              model="Surface Duo 2", size="720p", subdivisions="6", routes=["tour", "idle"],
              modes=["off", "lookup"], warm=32, samples=120, trials=3,
              point_shadows=True, readback=False, diagnostic=session.CHART_COST)
COUNTS = dict(point_shadow=720, opaque=120, combine=120, blit=120)
COLUMNS = "tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns"
PROBE = re.compile(
    r"AFTERLIGHT_COST (\w+) tick=(\d+) mode=(\w+) route=(\w+) archive=(\w+) faces=(\d+) "
    r"driver=([1-9]\d*) raster=1280x720 geometry=Original shadows=1 texels=([01]) pixels=false "
    r"view=([0-9a-f]{64}) projection=([0-9a-f]{64}) eye=(\S+) lamp=(\S+) "
    r"cube=\{Published:1 Faces:6 Overflow:0 Invalid:0 Bytes:(\d+) Fallback:\} "
    r"mirror=\{Enabled:(true|false) GPUBytes:(\d+) Images:(\d+) CapturedBytes:(\d+) Headers:(\d+) "
    r"ActiveGroups:(\d+) ActiveSlots:(\d+) ImageSlots:(\d+) Invalidations:0 Rejected:0\} GI=(\{.*\})")


def check_manifest(m):
    if (not isinstance(m, dict) or any(m.get(k) != v for k, v in CONFIG.items())
            or m["point_shadows"] is not True or m["readback"] is not False
            or not isinstance(m.get("material_texels"), bool)
            or not isinstance(m.get("scene"), str) or m["scene"] not in chart_pixels.SCENES
            or m.get("package") not in (session.BASE_PACKAGE, session.BASE_PACKAGE+".research")
            or not isinstance(m.get("os"), str) or not m["os"].strip()
            or not isinstance(m.get("version"), str) or not re.fullmatch("session-chartcost-[0-9a-f]{32}", m["version"])
            or any(not isinstance(m.get(k), str) or not re.fullmatch("[0-9a-f]{64}", m[k])
                   for k in ("archive", "apk_sha256"))):
        raise ValueError("Invalid frozen chart timing manifest")
    check_stock_manifest(m)
    if "opaque" in m and ("stationary" in m or m.get("chart_compute") or m.get("compute") or
                          m["opaque"] not in ("depth", "replacement") or
                          m["scene"] == "textured" and not m.get("stock_selection")):
        raise ValueError("Opaque diagnostics require a separate selection-free trial")
    if "stationary" in m and (m["stationary"] not in ("proof", "reuse") or
                              m["scene"] == "textured" and not m.get("stock_selection")):
        raise ValueError("Stationary diagnostics require the selection-free renderer")


def check_stock_manifest(manifest):
    if "stock_selection" in manifest and (manifest["stock_selection"] is not True or manifest["scene"] != "textured"):
        raise ValueError("Only a textured stock selection trial can request the proof")


def check_selection(line, marker, scene, route, stock_selection=False):
    """Check combine eligibility per submission. Controls must match for the entire route."""
    # The original Gallery builds rejected every sample with a count other
    # than one before writing the success marker. No other legacy traces qualify.
    if line == marker and scene == "gallery" and not stock_selection:
        return "1"*CONFIG["samples"]
    prefix = marker+" selection_free="
    trace = line.removeprefix(prefix)
    if not line.startswith(prefix) or not re.fullmatch("[01]{120}", trace):
        raise ValueError("Missing or invalid per-frame selection counters")
    # Both Studio-only fixtures must retain the proven selection-free path.
    # The visible stock ceramic needs the full combine. It can leave the
    # frustum on the moving route, but never on the stationary one.
    if stock_selection:
        if scene != "textured" or "0" in trace:
            raise ValueError("Stock selection proof missing on one or more submissions")
    elif scene == "textured":
        if "0" not in trace or (route == "idle" and "1" in trace):
            raise ValueError("Missing full combine for the visible stock material")
    elif "0" in trace:
        raise ValueError("Lost selection-free combine on an all-Studio fixture")
    return trace


def check_sky(scene, route, durations, gpu, report):
    """A camera grid change updates each in-flight slot once. Compare exact sequences in replay."""
    if len(durations) != 120 or any(not 0 <= ns <= limit for ns, limit in zip(durations, gpu, strict=True)):
        raise ValueError("Invalid sky_visibility duration")
    sequences = tuple(i+33 for i, ns in enumerate(durations) if ns)
    expected = scene == "nocturne" and route == "tour"
    if (bool(sequences) != expected or len(sequences) > 10 or
            any(b != a+1 for a, b in zip(sequences, sequences[1:]))):
        raise ValueError("Unexpected sky_visibility schedule")
    sky = {"sky_visibility": dict(Count=len(sequences), NS=sum(durations))} if sequences else {}
    if (set(report) != set(COUNTS) | set(sky)
            or any(report[k] != v for k, v in sky.items())):
        raise ValueError("Unaccounted GPU pass or inconsistent sky_visibility summary")
    return sequences


def checks(lines, spec, size, model, version, *, manifest, controls):
    _, mode, route, receiver, _, token = spec.split(":")
    if (size, model, receiver, version) != ("720p", CONFIG["model"], "chartcost", manifest["version"]):
        raise ValueError("Incorrect chart timing launch")
    session.diagnostic_markers(lines, receiver, token, version)
    # Ignore ordinary engine log lines. The ordered protocol excludes
    # readback markers, extra views and any second timing or state block.
    records = [s for s in lines if s.startswith(("AFTERLIGHT", "Afterlight tick="))]
    if "stationary" in manifest or "opaque" in manifest:
        count = 121 if "opaque" in manifest else 120
        if len(records) != 132+count or " selection_free=" not in records[-3] or " sky_visibility_ns=" not in records[-3]:
            raise ValueError("Missing frame witnesses")
        controls["witness"] = records[-count-3:-3]
        del records[-count-3:-3]
    if (len(records) != 132 or records[:3] != [f"AFTERLIGHT_DIAGNOSTIC chartcost {token}",
                                              f"AFTERLIGHT_BUILD {version} {token}", chart_pixels.VIEW]
            or not records[-2].startswith("AFTERLIGHT_PASSES ") or records[-1] != "AFTERLIGHT_DONE "+token):
        raise ValueError("Missing chart controls or unexpected diagnostics")
    marker, sep, times = records[-3].partition(" sky_visibility_ns=")
    controls["selection_free"] = check_selection(
        marker, f"AFTERLIGHT_COST_FRAMES {token} submitted=120 valid=120", manifest["scene"], route,
        manifest.get("stock_selection", False))
    if sep and not re.fullmatch(r"\d+(?:,\d+){119}", times):
        raise ValueError("Invalid per-frame sky_visibility record")
    # Older builds can only qualify without any sky dispatches. The pass
    # report and scene expectation both have to confirm this below.
    controls["sky_ns"] = list(map(int, times.split(","))) if sep else [0]*120
    state = check_probes(records[3:7], manifest, mode, route, token, controls)
    if ("stationary" in manifest or "opaque" in manifest) and mode == "lookup":
        controls["chart_bytes"] = tuple(map(int, re.findall(r"Bytes:(\d+)", state)[:2]))
    header = re.fullmatch(
        rf"AFTERLIGHT # mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns=[1-9]\d* "
        r"timestamp_ns=([0-9.]+) bits=(\d+) gpu=Adreno \(TM\) 660", records[7])
    if (not header or not 0 < float(header[1]) or not 1 <= int(header[2]) <= 64
            or records[8] != "AFTERLIGHT "+COLUMNS or
            any(not re.fullmatch(r"AFTERLIGHT \d+(?:,\d+){8}", row) for row in records[9:-3])):
        raise ValueError("Invalid native timing header or rows")
    controls["timestamps"] = header.groups()
    return session.view_dimensions(lines, size, model)


def check_probes(records, manifest, mode, route, token, controls):
    """Shared Windows and Android pose, geometry, allocation and frozen state checks."""
    if len(records) != 4:
        raise ValueError("Missing chart probes")
    scene, enabled = manifest["scene"], manifest["material_texels"]
    poses = []
    previous = (0, 0, 0)
    state = None
    for tick, line in zip((20, 160), records[:2]):
        m = PROBE.fullmatch(line)
        if (not m or m.groups()[:6] != (token, str(tick), mode, route, manifest["archive"],
                                      str(receiver_pixels.CHART_FACES[scene]))
                or int(m[8]) != enabled or (m[14] == "true") != enabled or int(m[13]) < 6*512*512*2):
            raise ValueError(f"Wrong geometry, flags, mirror or cube at tick {tick}")
        chart_pixels.check_pose(scene, tick if route == "tour" else 1, m[11], m[12])
        mirror = tuple(map(int, (m[15], m[17], m[16], m[18], m[19], m[20], m[21])))
        chart_pixels.check_mirror(scene, tick, mirror, previous, ordinary=not enabled)
        previous = mirror[4:]
        allocation = (m[7], m[13], *mirror[:4])
        if state is not None and (state != m[22] or allocation != controls["allocation"]):
            raise ValueError("Changing frozen resources")
        controls["allocation"] = allocation
        poses.append((m[9], m[10], m[11], m[12], previous))
        state = m[22]
    if (poses[0][1] != poses[1][1] or (poses[0][0] == poses[1][0]) != (route == "idle")):
        raise ValueError("Unexpected camera motion")
    controls["poses"] = poses
    sites = receiver_pixels.chart_sites(state, mode, scene)
    cpu, gpu, uploaded = map(int, re.findall(r"Bytes:(\d+)", state))
    if (sites != (0 if mode == "off" else chart_pixels.SCENES[scene][0]) or uploaded
            or (mode == "lookup" and min(cpu, gpu) <= 0)):
        raise ValueError("Incomplete or updating chart resources")
    for tick, line in zip((10, 60), records[2:]):
        if line != f"Afterlight tick={tick} mode={mode} route={route} receiver=charts GI={state}":
            raise ValueError(f"GI state changed at tick {tick}")
    return state


def validate(log, spec, size, model, version, *, manifest, controls=None):
    check_manifest(manifest)
    controls = {} if controls is None else controls
    check = partial(checks, manifest=manifest, controls=controls)
    rows, report = session.validate_short(log, spec, size, model, version, validate=check)
    if "stationary" in manifest or "opaque" in manifest:
        _, mode, route, _, _, token = spec.split(":")
        check_witnesses(manifest, mode, route, token, rows, report, controls)
        return rows, report
    names = report["Passes"]
    controls["sky_sequences"] = check_sky(manifest["scene"], spec.split(":")[2], controls["sky_ns"],
                                          [int(row.split(",")[3]) for row in rows[2:]], names)
    if (any(names.get(name, {}).get("Count") != n or names[name]["NS"] <= 0 for name, n in COUNTS.items())
            or any(report.get(k) != 0 for k in ("FullCascades", "Cached", "Deferred",
                                                "ShadowPagesUpdated", "ShadowDispatches"))):
        raise ValueError("Expected six point faces and one ordinary scene per frame")
    return rows, report


def stationary_csv(lines):
    """Check the real CSV even when the original opaque command is absent."""
    header = re.search(r" elapsed_ns=([1-9]\d*) ", lines[0]) if len(lines) == 122 else None
    if not header or lines[1] != COLUMNS:
        raise ValueError("Incomplete stationary interval")
    rows = []
    for i, line in enumerate(lines[2:]):
        if not re.fullmatch(r"\d+(?:,\d+){8}", line):
            raise ValueError("Invalid stationary timing row")
        r = dict(zip(COLUMNS.split(","), map(int, line.split(",")), strict=True))
        if (r["tick"] != i+34 or r["sequence"] != i+33 or r["dropped"] or
                min(r["ns"], r["record_ns"], r["gpu_ns"], r["present_ns"]) <= 0):
            raise ValueError("Missing, dropped or invalid stationary sample")
        rows.append(r)
    if sum(r["ns"] for r in rows) != int(header[1]):
        raise ValueError("Stationary timing or pass totals changed")
    return rows


def stationary_rows(lines, report):
    rows = stationary_csv(lines)
    totals = report["Passes"]
    if (sum(r["gpu_ns"] for r in rows) != report["GPU"] or
            sum(r["opaque_ns"] for r in rows) != totals.get("opaque", {}).get("NS", 0) or
            report["PassNS"] != sum(p["NS"] for p in totals.values())):
        raise ValueError("Stationary timing or pass totals changed")
    return rows


def check_witnesses(manifest, mode, route, token, lines, report, controls):
    """Join each measured decision and every timestamp to its submission."""
    scene, option = manifest["scene"], manifest.get("stationary")
    opaque = manifest.get("opaque")
    idle = route == "idle"
    ticks = stationary_rows(lines, report)
    expected = {}
    decisions, transitions, sky = [], [], []
    witnesses = controls.pop("witness")
    if opaque:
        prefix = f"AFTERLIGHT_OFRAME {token} {opaque} "
        first = witnesses.pop(0)
        if not first.startswith(prefix+"32 "):
            raise ValueError("Missing opaque boundary submission")
        counts = first.removeprefix(prefix+"32 ").split(" ")
        draws = chart_pixels.check_opaque(scene, opaque, 32, counts, None, boundary=True)
        controls["opaque"] = dict(boundary=draws, pipelines=int(counts[1]))
    for row, raw, sky_ns in zip(ticks, witnesses, controls["sky_ns"], strict=True):
        seq = row["sequence"]
        parts = raw.split(" ")
        if opaque:
            if len(parts) != 8:
                raise ValueError(f"Incomplete opaque witness at {seq}")
            draws = chart_pixels.check_opaque(scene, opaque, seq, parts[4:7], draws)
            marker = prefix+str(seq)+" "+" ".join(parts[4:7])+" "
            decision = None
        else:
            if len(parts) != 6:
                raise ValueError(f"Incomplete stationary witness at {seq}")
            decision = chart_pixels.decision_for(scene, option, idle, seq, mode=mode,
                                                  observed=parts[4], previous=decisions[-1] if decisions else "")
            marker = f"AFTERLIGHT_SFRAME {token} {option} {seq} {decision} "
        names = ["point_shadow"]*6
        if not idle and scene == "nocturne" and seq in chart_pixels.SKY_TICKS:
            sky.append(seq)
            names.insert(0, "sky_visibility")
        names += ["stationary-inputs" if decision == "reused" else "opaque", "combine", "blit"]
        passes = raw.removeprefix(marker).split(",")
        if not raw.startswith(marker) or len(names) != len(passes):
            raise ValueError(f"Incorrect renderer decision or pass count at {seq}")
        times = {}
        for name, item in zip(names, passes):
            m = re.fullmatch(name+r"=([1-9]\d*)", item)
            if not m or int(m[1]) > row["gpu_ns"]:
                raise ValueError(f"Invalid {name} timestamp at {seq}")
            ns = int(m[1])
            total = expected.setdefault(name, dict(Count=0, NS=0))
            total["Count"] += 1
            total["NS"] += ns
            times[name] = ns
        if row["opaque_ns"] != times.get("opaque", 0) or sky_ns != times.get("sky_visibility", 0):
            raise ValueError(f"Unmatched opaque or sky timestamp at {seq}")
        decisions.append(decision)
        transitions.append(times.get("stationary-inputs", 0))
    if (report["Passes"] != expected or any(report.get(k) != 0 for k in
            ("FullCascades", "Cached", "Deferred", "ShadowPagesUpdated", "ShadowDispatches"))):
        raise ValueError("Per-frame witnesses do not match the submitted pass totals")
    controls["sky_sequences"] = tuple(sky)
    if opaque:
        controls["opaque"].update(last=draws, frames=len(ticks))
    else:
        controls.update(decisions=decisions, transition_ns=transitions)


def validate_stationary_saved(path, report):
    stationary_rows(path.read_text().splitlines(), report)


def blocks(folder):
    for route in CONFIG["routes"]:
        for trial in range(CONFIG["trials"]):
            order = CONFIG["modes"][::1 if trial % 2 == 0 else -1]
            for slot, mode in enumerate(order+order[::-1]):
                yield route, mode, folder/f"{route}-{trial}-{slot}-{mode}.csv"


def read_block(path, manifest, mode, route):
    log = path.with_suffix(".log").read_text(encoding="utf8")
    first = log.partition("\n")[0]
    token = first.split(":")[-1]
    spec = session.request("short", mode, route, "chartcost", "6", token)
    if first != "AFTERLIGHT_SESSION "+spec:
        raise ValueError(f"Unexpected launch in {path.name}")
    controls = {}
    rows, report = validate(log, spec, manifest["size"], manifest["model"], manifest["version"],
                            manifest=manifest, controls=controls)
    if (path.read_text().splitlines() != rows or json.loads(path.with_suffix(".passes.json").read_bytes()) != report):
        raise ValueError(f"Log, CSV or pass report changed in {path.name}")
    if "stationary" in manifest:
        ticks = stationary_rows(rows, report)
        for row, ns in zip(ticks, controls.pop("transition_ns"), strict=True):
            row["stationary_inputs_ns"] = ns
    else:
        ticks = measure.read(path)
        session.validate_passes(ticks, report)
    for row, ns in zip(ticks, controls.pop("sky_ns"), strict=True):
        row["sky_visibility_ns"] = ns
    return token, controls, ticks, report


def replay(folder):
    manifest = json.loads((folder/"manifest.json").read_bytes())
    check_manifest(manifest)
    columns = measure.COLS+("sky_visibility_ns",)
    if "stationary" in manifest:
        columns += ("stationary_inputs_ns",)
    return summarize(folder, manifest, read_block, columns)


def check_repeat(state, route, mode, decisions):
    # Visible instance changes can invalidate only the mapped arm. Repeat
    # that exact schedule within each arm. Pose, sky and allocation controls
    # must still agree between mapped and disabled submissions.
    if "decisions" in state:
        trace = state.pop("decisions")
        if trace != decisions.setdefault(route+"-"+mode, trace):
            raise ValueError("Changing stationary fallback schedule")
    if "chart_bytes" in state:
        allocation = state.pop("chart_bytes")
        if allocation != decisions.setdefault("chart_cpu_gpu_bytes", allocation):
            raise ValueError("Changing chart allocation")


def summarize(folder, manifest, read, columns):
    """Pair the same validated tick intervals and trial ordering on both platforms."""
    seen, controls, timing, gpu, decisions = set(), {}, {}, {}, {}
    for route, mode, path in blocks(folder):
        token, state, ticks, report = read(path, manifest, mode, route)
        check_repeat(state, route, mode, decisions)
        if token in seen or state != controls.setdefault(route, state):
            raise ValueError(f"Repeated launch or unmatched chart controls in {path.name}")
        seen.add(token)
        timing.setdefault((route, mode), []).append(ticks)
        gpu.setdefault((route, mode), []).append(report)
    result = {}
    for route in CONFIG["routes"]:
        if any(controls[route][k] != controls["tour"][k] for k in ("allocation", "timestamps")):
            raise ValueError("Device or resources changed between routes")
        refs, samples = (timing[route, m] for m in CONFIG["modes"])
        # ABBA and BAAB. Pair each block with its adjacent opposite,
        # matching simulation ticks and sequence numbers within a trial.
        pairs = [(b, a) for arm, ref in zip(samples, refs) for b, a in zip(arm, ref)]
        summary = {}
        for mode, i in (("off", 1), ("lookup", 0)):
            summary[mode] = dict(absolute_ms={k: measure.stats([r[i][k] for r in pairs]) for k in columns},
                                 passes=passes.aggregate(gpu[route, mode]))
        summary["increment_ms"] = {k: measure.stats([b[k]-a[k] for b, a in pairs]) for k in columns}
        summary["trial_mean_ms"] = [measure.stats([b["ns"]-a["ns"] for b, a in pairs[i:i+240]])["mean"]
                                    for i in range(0, len(pairs), 240)]
        summary["whole_run_delta_ms"] = {
            k: round(v-summary["off"]["absolute_ms"]["ns"][k], 6)
            for k, v in summary["lookup"]["absolute_ms"]["ns"].items()}
        result[route] = summary
    if decisions:
        controls["opaque" if manifest.get("opaque") in ("depth", "replacement") else "stationary"] = decisions
    return dict(manifest=manifest, controls=controls, results=result)


def capture(args):
    device = session.Device(args)
    device.check()
    m = dict(CONFIG, scene=args.scene, package=session.PACKAGE, os=device.call("shell", "getprop", "ro.build.version.release"),
             material_texels=args.material_texels, version=device.version, archive=device.archive, apk_sha256=device.digest)
    if args.stock_selection:
        m["stock_selection"] = True
    if getattr(args, "stationary", None) or getattr(args, "opaque", None):
        if args.stationary:
            m["stationary"] = args.stationary
        if args.opaque:
            m["opaque"] = args.opaque
        if args.scene == "textured":
            m["stock_selection"] = True
    check_manifest(m)
    folder = args.output
    folder.mkdir(parents=True, exist_ok=args.resume)
    info = folder/"manifest.json"
    if args.resume:
        if json.loads(info.read_bytes()) != m:
            raise ValueError("Changed chart build or manifest")
    else:
        info.write_text(json.dumps(m, indent=2)+"\n")
    tokens, controls, decisions = set(), {}, {}
    for route, mode, path in blocks(folder):
        if not path.exists():
            if not device.installed():
                raise RuntimeError("Expected the identical installed chartcost APK")
            print(path.name, flush=True)
            failed = [path.with_suffix(ext) for ext in (".log", ".partial", ".passes.json")]
            if any(f.exists() for f in failed):
                # Preserve an interrupted attempt before explicitly resuming.
                reject = folder/"rejected"
                reject.mkdir(exist_ok=True)
                attempt = len(list(reject.iterdir()))
                for f in failed:
                    if f.exists():
                        f.rename(reject/f"{attempt}-{f.name}")
            extra = dict(validate_saved=validate_stationary_saved) if "stationary" in m else {}
            device.short(path, mode, route, validate=partial(validate, manifest=m), **extra)
        token, state, _, _ = read_block(path, m, mode, route)
        check_repeat(state, route, mode, decisions)
        if token in tokens or state != controls.setdefault(route, state):
            raise ValueError(f"Repeated launch or unmatched chart controls in {path.name}")
        tokens.add(token)
    result = replay(folder)
    (folder/"summary.json").write_text(json.dumps(result, indent=2)+"\n")
    return result


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--output", type=Path)
    action.add_argument("--replay", type=Path)
    parser.add_argument("--scene", type=str.lower, choices=chart_pixels.SCENES)
    parser.add_argument("--serial")
    parser.add_argument("--apk", type=Path)
    parser.add_argument("--sdk", type=Path)
    parser.add_argument("--point-shadows", action="store_true")
    parser.add_argument("--stock-selection", action="store_true",
                        help="Require the selection-free combine on every textured submission")
    parser.add_argument("--material-texels", action="store_true")
    chart_pixels.diagnostic_options(parser)
    parser.add_argument("--resume", action="store_true")
    parser.set_defaults(model=CONFIG["model"], size="720p", receiver="chartcost", subdivisions="6")
    args = parser.parse_args(argv)
    if args.replay:
        if args.resume or args.apk or args.serial or args.material_texels or args.point_shadows or args.scene or args.stock_selection:
            parser.error("--replay uses the saved manifest")
        result = replay(args.replay)
        if args.stationary and args.stationary != result["manifest"].get("stationary"):
            parser.error("Stationary mode mismatch")
        if args.opaque and args.opaque != result["manifest"].get("opaque"):
            parser.error("Opaque mode mismatch")
    else:
        if args.stock_selection and args.scene != "textured":
            parser.error("--stock-selection requires --scene textured")
        if not args.serial or not args.apk or not args.scene or not args.point_shadows:
            parser.error("--output requires --serial --apk --scene --point-shadows")
        args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"])/"Android/Sdk"
        result = capture(args)
    print(json.dumps({r: v["increment_ms"] for r, v in result["results"].items()}, indent=2))


if __name__ == "__main__":
    main()
