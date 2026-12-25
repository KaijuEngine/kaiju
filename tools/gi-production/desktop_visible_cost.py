"""Time the Windows game with live first hits and disabled GI at 1280x720.

Build with desktop.py off --receiver charts --project DIR --build-only.
Use --project DIR --scene gallery --output NEW [--screen] [--rays 32]
[--material-texels] [--opaque-depth]. Replay offline with --replay NEW. Each route gets
one ABBA block with --screen, otherwise ABBA / BAAB / ABBA. Each launch
retains 120 submissions after 32 warm frames. No image capture or reuse.
"""
import argparse
import json
import os
from pathlib import Path
import platform
import re
import secrets
import subprocess

import desktop_chart_cost as win
import measure
import visible_pixels as visible


CONFIG = dict(format="afterlight-visible-cost-windows-v1", receiver="visible", model=win.CONFIG["model"],
              routes=["tour", "idle"], modes=["off", "live"], size="720p", warm=32, samples=120,
              point_shadows=True, readback=False)


def zero_config(config, cache=None):
    if cache is not None:
        return dict(config, format=config["format"].replace("-v1", "-cache-v1"),
                    modes=list(visible.ZERO_MODES), rays=32, cache=cache)
    return dict(config, format=config["format"].replace("-v1", "-zero-v1"),
                modes=list(visible.ZERO_MODES), rays=32)


def matches(m, config):
    if "cache" in m:
        if not isinstance(m["cache"], str) or m["cache"] not in visible.CACHE_REQUESTS:
            return False
        expected = zero_config(config, m["cache"])
    else:
        expected = zero_config(config) if m.get("modes") == list(visible.ZERO_MODES) else config
    return (("opaque" not in m or m["opaque"] == "depth")
            and all(m[k] == v and type(m[k]) is type(v) for k, v in expected.items()))


def check_manifest(m):
    if (not isinstance(m, dict)
            or m.keys()-{"opaque", "cache"} != CONFIG.keys() | {"scene", "material_texels", "os", "archive", "exe_sha256", "rays", "trials"}
            or not matches(m, CONFIG)
            or type(m["trials"]) is not int or m["trials"] not in (1, 3)
            or type(m["rays"]) is not int or not 1 <= m["rays"] <= 64
            or not isinstance(m["material_texels"], bool)
            or not isinstance(m["scene"], str) or m["scene"] not in visible.FACES
            or not isinstance(m["os"], str) or not m["os"].startswith("Windows-")
            or any(not isinstance(m[k], str) or not re.fullmatch("[0-9a-f]{64}", m[k])
                   for k in ("exe_sha256", "archive"))):
        raise ValueError("Invalid Windows visible cost manifest")


def state(text, m, mode):
    fields, counters = visible.parse_state(text, cache_lookup="cache" in m and mode == "lookup")
    faces, cap, lights, cpu, gpu, upload, updates, orders, count = fields
    if mode == "off":
        visible.receiver_pixels.chart_sites(text, mode, m["scene"])
    elif ((faces, cap, lights, orders) != (visible.FACES[m["scene"]], 32768, 1, int(mode == "live"))
          or not 0 < count <= cap or min(cpu, gpu, upload, updates) <= 0):
        raise ValueError(f"Invalid live receiver state {text}")
    return (cpu, gpu, upload, counters is not None), updates, count, counters


def probes(records, m, mode, route, token):
    # The host probes validate camera and resources outside the time window.
    # Their asynchronous status is never used for a measured submission.
    scene = m["scene"]
    enabled = m["material_texels"]
    poses, allocations, resources = [], set(), set()
    previous = (0, 0, 0)
    for tick, line in zip((20, 160), records[:2], strict=True):
        p = win.cost.PROBE.fullmatch(line)
        if (not p or p.groups()[:6] != (token, str(tick), mode, route, m["archive"], str(visible.FACES[scene]))
                or int(p[8]) != enabled or (p[14] == "true") != enabled or int(p[13]) < 6*512*512*2):
            raise ValueError(f"Wrong launch, camera, cube or mirror at {tick}")
        win.chart_pixels.check_pose(scene, tick if route == "tour" else 1, p[11], p[12])
        mirror = tuple(map(int, (p[15], p[17], p[16], p[18], p[19], p[20], p[21])))
        win.chart_pixels.check_mirror(scene, tick, mirror, previous, ordinary=not enabled)
        previous = mirror[4:]
        poses.append((p[9], p[10], p[11], p[12], previous))
        allocations.add((p[7], p[13], *mirror[:4]))
        resources.add(state(p[22], m, mode)[0])
    if len(allocations) != 1 or poses[0][1] != poses[1][1] or (poses[0][0] == poses[1][0]) != (route == "idle"):
        raise ValueError("Unexpected resources or camera movement")
    for tick, line in zip((10, 60), records[2:], strict=True):
        prefix = f"Afterlight tick={tick} mode={mode} route={route} receiver=charts GI="
        if not line.startswith(prefix):
            raise ValueError("Missing GI host probe")
        resources.add(state(line[len(prefix):], m, mode)[0])
    if len(resources) != 1:
        raise ValueError("GI resource change during timing")
    resource = resources.pop()
    controls = dict(poses=poses, allocation=allocations.pop())
    if resource[3]:
        controls["cache_counters"] = True
    return controls, resource


def read_block(path, m, mode, route):
    csv = path.read_text(encoding="utf8").splitlines()
    lines = path.with_suffix(".log").read_text(encoding="utf8").splitlines()
    records = [s for s in lines if s.startswith(("AFTERLIGHT", "Afterlight tick="))]
    if (len(csv) != 122 or len(records) != 248
            or any(s.startswith(("panic:", "fatal error:")) for s in lines)):
        raise ValueError(f"Incomplete visible timing or unexpected diagnostics in {path.name}")
    first = re.fullmatch(r"AFTERLIGHT_WINDOWS ([0-9a-f]{16}) "+m["exe_sha256"]+" "+m["archive"], records[0])
    header = re.fullmatch(
        rf"# mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns=[1-9]\d* "
        r"timestamp_ns=(\d+(?:\.\d+)?) bits=(\d+) gpu="+re.escape(m["model"]), csv[0])
    if (not first or not header or not float(header[1]) > 0 or not 1 <= int(header[2]) <= 64
            or csv[1] != win.cost.COLUMNS or any(not re.fullmatch(r"\d+(?:,\d+){8}", s) for s in csv[2:])):
        raise ValueError(f"Invalid executable, archive or timing rows in {path.name}")
    token = first[1]
    controls, resources = probes(records[1:5], m, mode, route, token)
    controls["timestamps"] = header.groups()
    if " selection_free=" not in records[-1]:
        raise ValueError("Missing selection counters")
    controls["selection_free"] = win.cost.check_selection(
        records[-1], f"AFTERLIGHT_DONE {token} submitted=120", m["scene"], route, m["scene"] == "textured")
    return submitted(records[5:-1], measure.read(path), m, mode, route, token, controls, resources)


def submitted(records, ticks, m, mode, route, token, controls, resources):
    """Same boundary, frame timings and completed-slot evidence on both platforms."""
    prefix = f"AFTERLIGHT_BASE {token} 32 "
    if len(records) != 242 or not records[0].startswith(prefix):
        raise ValueError("Missing baseline or incomplete timing interval")
    boundary = win.check_opaque(m, 32, records[0][len(prefix):])
    if "opaque" in m:
        if m["opaque"] != "depth" or not boundary:
            raise ValueError("Missing depth at timing boundary")
        controls["opaque_depth"] = dict(boundary=boundary, first=boundary+1, last=boundary+len(ticks))
    # check_frames checks each exact CSV submission's three counters,
    # starting with the increment from the last warm frame.
    report = win.check_frames(records[2::2], ticks, token, m, boundary,
                              demand=m.get("demand_timing") and mode == "lookup")
    controls["sky_sequences"] = win.cost.check_sky(
        m["scene"], route, [r["sky_visibility_ns"] for r in ticks], [r["gpu_ns"] for r in ticks], report["Passes"])
    # The boundary submission catches a stale first measured sample.
    counts, cache_counters = [], []
    for seq, line in enumerate(records[1::2], 32):
        prefix = f"AFTERLIGHT_SITES {token} {seq} rays={m['rays']}{visible.cache_marker(m)} GI="
        if not line.startswith(prefix):
            raise ValueError(f"Unmatched site record at sequence {seq}")
        allocation, updates, count, counters = state(line[len(prefix):], m, mode)
        if seq == 32:
            base = updates
        if allocation != resources or updates != base + (seq-32)*(mode != "off"):
            raise ValueError(f"Unstable allocation or update gap at sequence {seq}")
        if seq != 32:
            counts.append(count)
            cache_counters.append(counters)
    if route == "idle" and (len(set(counts)) != 1 or len(set(cache_counters)) != 1):
        raise ValueError("Stationary site count or cache counters changed")
    witness = dict(cpu_bytes=resources[0], gpu_bytes=resources[1], uploaded_bytes=resources[2],
                   updates=[base+int(mode != "off"), updates], site_range=[min(counts), max(counts)],
                   site_counts=counts)
    if "cache" in m:
        witness.update(visible.cache_summary(cache_counters, resources[2], trace=True))
    return token, controls, ticks, report, witness


def blocks(folder, m):
    for route in m["routes"]:
        for trial in range(m["trials"]):
            order = m["modes"][::1 if trial % 2 == 0 else -1]
            for slot, mode in enumerate(order+order[::-1]):
                yield route, mode, folder/f"{route}-{trial}-{slot}-{mode}.csv"


def summarize(folder, m, project=None):
    check_manifest(m)
    return paired(folder, m, read_block, project)


def paired(folder, m, read, project=None):
    """Pair validated submissions in mirrored order. Android supplies a device reader."""
    seen, controls, witnesses, rows, reports = set(), {}, {}, {}, {}
    for route, mode, path in blocks(folder, m):
        expected = None
        if project is not None:
            print(path.name, flush=True)
            expected = launch(path, project, m, mode, route)
        token, control, ticks, report, witness = read(path, m, mode, route)
        if token in seen or (expected is not None and token != expected):
            raise ValueError(f"Repeated or incorrect token in {path.name}")
        if control != controls.setdefault(route, control):
            raise ValueError(f"Unmatched game controls in {path.name}")
        key = route, mode
        if witness != witnesses.setdefault(key, witness):
            raise ValueError(f"Unmatched site counters or updates in {path.name}")
        seen.add(token)
        rows.setdefault(key, []).extend(ticks)
        reports.setdefault(key, []).append(report)
    if any(controls["idle"][k] != controls["tour"][k] for k in ("allocation", "timestamps")):
        raise ValueError("Device or controls changed between routes")
    results = {}
    for route in m["routes"]:
        result = results[route] = {}
        for mode in m["modes"]:
            key = route, mode
            result[mode] = dict(absolute_ms={k: measure.stats([r[k] for r in rows[key]]) for k in win.COLS},
                                passes=win.cost.passes.aggregate(reports[key]), **witnesses[key])
            if m.get("demand_timing") and mode == "lookup":
                samples = [r["surface_demand_ns"] for r in rows[key]]
                result[mode]["surface_demand"] = dict(samples_ns=samples, stats_ms=measure.stats(samples))
        # Adjacent opposite arms always have equal simulation ticks and
        # sequence numbers. Preserve the sign enabled minus off in both orders.
        enabled = m["modes"][1]
        pairs = list(zip(rows[route, enabled], rows[route, "off"], strict=True))
        result["increment_ms"] = {k: measure.stats([a[k]-b[k] for a, b in pairs]) for k in win.COLS}
        result["trial_mean_ms"] = [measure.stats([a["ns"]-b["ns"] for a, b in pairs[i:i+240]])["mean"]
                                   for i in range(0, len(pairs), 240)]
        result["whole_run_delta_ms"] = {
            k: round(v-result["off"]["absolute_ms"]["ns"][k], 6)
            for k, v in result[enabled]["absolute_ms"]["ns"].items()}
    return dict(manifest=m, controls=controls, results=results)


def replay(folder):
    if (folder/"failure.json").exists():
        raise ValueError("Failed capture, inspect failure.json and retained raw logs")
    return summarize(folder, json.loads((folder/"manifest.json").read_bytes()))


def launch(path, project, m, mode, route):
    exe, archive = project/"build/game.exe", project/"build/game.dat"
    identity = m["exe_sha256"], m["archive"]
    if (win.digest(exe), win.digest(archive)) != identity:
        raise ValueError("Build changed before launch")
    env = {k: v for k, v in os.environ.items() if not k.startswith(("AFTERLIGHT_", "KAIJU_GI_VISIBLE"))
           and k not in ("KAIJU_GPU_STATS", "KAIJU_OPAQUE_DEPTH")}
    token = secrets.token_hex(8)
    env.update(KAIJU_GI_VISIBLE="1", KAIJU_GI_VISIBLE_RAYS=str(m["rays"]), AFTERLIGHT_VISIBLE_COST=token,
               AFTERLIGHT_COST_ARCHIVE=m["archive"], AFTERLIGHT_COST_EXE=m["exe_sha256"],
               AFTERLIGHT_MODE=mode, AFTERLIGHT_ROUTE=route, AFTERLIGHT_RECEIVER="charts",
               AFTERLIGHT_SUBDIVISIONS="6", AFTERLIGHT_RESOLUTION="1280x720", AFTERLIGHT_MEASURE=str(path),
               AFTERLIGHT_MATERIAL_TEXELS=str(int(m["material_texels"])), AFTERLIGHT_POINT_SHADOWS="1")
    if m.get("opaque") == "depth":
        env["KAIJU_OPAQUE_DEPTH"] = "1"
    visible.select_cache(env, m)
    with path.with_suffix(".log").open("xb") as log:
        subprocess.run([exe], cwd=project, env=env, stdout=log, stderr=subprocess.STDOUT, timeout=300, check=True)
    if (win.digest(exe), win.digest(archive)) != identity:
        raise ValueError("Build changed during launch")
    return token


def capture(args):
    project, folder = args.project.resolve(), args.output.resolve()
    m = dict(zero_config(CONFIG, args.cache) if args.zero or args.cache else CONFIG,
             scene=args.scene, material_texels=args.material_texels, os=platform.platform(),
             rays=args.rays or 32, trials=1 if args.screen else 3,
             exe_sha256=win.digest(project/"build/game.exe"), archive=win.digest(project/"build/game.dat"))
    if args.opaque_depth:
        m["opaque"] = "depth"
    check_manifest(m)
    folder.mkdir(parents=True)
    (folder/"manifest.json").write_text(json.dumps(m, indent=2)+"\n")
    try:
        result = summarize(folder, m, project)
    except BaseException as exc:
        (folder/"failure.json").write_text(json.dumps(dict(error=type(exc).__name__, detail=str(exc)))+"\n")
        raise
    (folder/"summary.json").write_text(json.dumps(result, indent=2)+"\n")
    return result


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__)
    action = p.add_mutually_exclusive_group(required=True)
    action.add_argument("--output", type=Path)
    action.add_argument("--replay", type=Path)
    p.add_argument("--scene", choices=visible.FACES)
    p.add_argument("--project", type=Path)
    p.add_argument("--rays", type=int)
    p.add_argument("--material-texels", action="store_true")
    p.add_argument("--opaque-depth", action="store_true", help="Require depth-first opaque on every submission")
    p.add_argument("--screen", action="store_true", help="One four-launch block on each route")
    p.add_argument("--zero", action="store_true", help="Measure the 32-direction mapped-zero comparator against off")
    p.add_argument("--cache", choices=visible.CACHE_REQUESTS, help="Measure the mapped-zero or frozen surface cache against off")
    args = p.parse_args(argv)
    if args.cache and (args.replay or args.zero or args.rays not in (None, 32)):
        p.error("--cache selects a 32-direction lookup comparison. Replay uses the saved manifest")
    if args.replay:
        if args.project or args.scene or args.rays is not None or args.material_texels or args.screen or args.zero or args.opaque_depth:
            p.error("--replay uses only the saved manifest")
        result = replay(args.replay)
    else:
        if args.zero and args.rays not in (None, 32):
            p.error("--zero requires 32 directions")
        if not args.project or not args.scene or args.rays is not None and not 1 <= args.rays <= 64:
            p.error("--output requires --project and --scene, with optional --rays 1..64")
        result = capture(args)
    print(json.dumps({r: v["increment_ms"] for r, v in result["results"].items()}, indent=2))


if __name__ == "__main__":
    main()
