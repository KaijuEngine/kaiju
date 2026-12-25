"""Short live versus off timing in an installed --visible Duo 2 session APK.

Specify --serial ID --apk FILE --scene NAME --output NEW [--screen]
[--rays 32] [--material-texels] [--opaque-depth]. The same build can run visible_pixels.py
and visible_door.py separately. No timed launch schedules pixel capture.
Use --replay NEW to verify the saved logs, CSV files and GPU totals offline.
"""
import argparse
from functools import partial
import json
import os
from pathlib import Path
import re

import chart_cost
import session
import desktop_visible_cost as shared


CONFIG = dict(shared.CONFIG, format="afterlight-visible-cost-android-v1", model="Surface Duo 2",
              action="short", subdivisions="6")


def check_manifest(m):
    if (not isinstance(m, dict)
            or m.keys()-{"opaque", "cache", "transfer", "stationary", "preparation", "demand_timing"} != CONFIG.keys() | {"scene", "material_texels", "os", "archive", "apk_sha256",
                                           "rays", "trials", "package", "version"}
            or "demand_timing" in m and (m["demand_timing"] is not True or "cache" not in m)
            or not shared.matches(m, CONFIG)
            or m.get("transfer") in shared.visible.WINDOWS_ONLY
            or type(m["trials"]) is not int or m["trials"] not in (1, 3)
            or type(m["rays"]) is not int or not 1 <= m["rays"] <= 64
            or not isinstance(m["material_texels"], bool)
            or not isinstance(m["scene"], str) or m["scene"] not in shared.visible.FACES
            or m["package"] not in (session.BASE_PACKAGE, session.BASE_PACKAGE+".research")
            or not isinstance(m["os"], str) or not m["os"].strip()
            or not isinstance(m["version"], str) or not re.fullmatch(r"session-visible-[0-9a-f]{32}", m["version"])
            or any(not isinstance(m[k], str) or not re.fullmatch("[0-9a-f]{64}", m[k])
                   for k in ("archive", "apk_sha256"))):
        raise ValueError("Invalid Duo 2 visible timing manifest")


def validate(log, spec, size, model, version, *, manifest, evidence=None):
    check_manifest(manifest)
    _, mode, route, receiver, _, token = spec.split(":")
    if ((size, model, version, receiver) != ("720p", CONFIG["model"], manifest["version"], "visible")
            or not log.startswith("AFTERLIGHT_SESSION "+spec+"\n")):
        raise ValueError("Wrong device, session, version or receiver")
    rows, report = session.validate_short(
        log, spec, size, model, version, validate=lambda lines, _, s, gpu, v: session.view_dimensions(lines, s, gpu))
    lines = log.splitlines()[1:]
    session.diagnostic_markers(lines, receiver, token, version)
    records = [s for s in lines if s.startswith(("AFTERLIGHT", "Afterlight tick="))]
    if (len(records) != 374 or records[:3] != [f"AFTERLIGHT_DIAGNOSTIC visible {token}",
            f"AFTERLIGHT_BUILD {version} {token}", chart_cost.chart_pixels.VIEW]
            or records[7:129] != ["AFTERLIGHT "+s for s in rows]
            or not records[-2].startswith("AFTERLIGHT_PASSES ") or records[-1] != "AFTERLIGHT_DONE "+token):
        raise ValueError("Missing submission records or unexpected diagnostics")
    header = re.fullmatch(
        rf"# mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns=[1-9]\d* "
        r"timestamp_ns=(\d+(?:\.\d+)?) bits=(\d+) gpu=Adreno \(TM\) 660", rows[0])
    if not header or not 0 < float(header[1]) or not 1 <= int(header[2]) <= 64:
        raise ValueError("Invalid device, resolution or timestamp support")
    ticks = chart_cost.stationary_rows(rows, report)
    controls, resources = shared.probes(records[3:7], manifest, mode, route, token)
    controls["timestamps"] = header.groups()
    marker, _, sky = records[-3].partition(" sky_visibility_ns=")
    if " selection_free=" not in marker or not re.fullmatch(r"\d+(?:,\d+){119}", sky):
        raise ValueError("Missing selection or sky timing proof")
    controls["selection_free"] = chart_cost.check_selection(
        marker, f"AFTERLIGHT_COST_FRAMES {token} submitted=120 valid=120",
        manifest["scene"], route, manifest["scene"] == "textured")
    block = shared.submitted(records[129:-3], ticks, manifest, mode, route, token, controls, resources)
    if report != block[3] or list(map(int, sky.split(","))) != [t["sky_visibility_ns"] for t in ticks]:
        raise ValueError("Per-submission timings disagree with pass totals or sky trace")
    if evidence is not None:
        evidence.append(block)
    return rows, report


def read_block(path, m, mode, route, *, device=None):
    if device is not None:
        if not device.installed():
            raise RuntimeError("Expected the same installed --visible APK")
        print(path.name, flush=True)
        saved = chart_cost.validate_stationary_saved if "stationary" in m and route == "idle" else None
        device.short(path, mode, route, validate=partial(validate, manifest=m), validate_saved=saved)
    log = path.with_suffix(".log").read_text(encoding="utf8")
    token = log.partition("\n")[0].split(":")[-1]
    spec = session.request("short", mode, route, "visible", "6", token)
    evidence = []
    rows, report = validate(log, spec, m["size"], m["model"], m["version"], manifest=m, evidence=evidence)
    if (path.read_text().splitlines() != rows
            or json.loads(path.with_suffix(".passes.json").read_bytes()) != report):
        raise ValueError(f"Log, CSV or pass report changed in {path.name}")
    return evidence[0]


def replay(folder):
    if (folder/"failure.json").exists():
        raise ValueError("Failed capture, inspect failure.json and retained logs")
    m = json.loads((folder/"manifest.json").read_bytes())
    check_manifest(m)
    return shared.paired(folder, m, read_block)


def capture(args):
    device = session.Device(args)
    shared.visible.check_transfer_apk(device, args.transfer, args.stationary, opaque_depth=args.opaque_depth)
    device.check()
    config = shared.transfer_config(CONFIG, args.transfer) if args.transfer else CONFIG
    m = dict(shared.zero_config(CONFIG, args.cache) if args.zero or args.cache else config,
             scene=args.scene, material_texels=args.material_texels, rays=args.rays or 32,
             trials=1 if args.screen else 3, package=session.PACKAGE, version=device.version,
             os=device.call("shell", "getprop", "ro.build.version.release"),
             archive=device.archive, apk_sha256=device.digest)
    if args.opaque_depth:
        m["opaque"] = "depth"
    if args.stationary:
        m["stationary"] = args.stationary
    if args.demand_timing:
        m["demand_timing"] = True
    check_manifest(m)
    folder = args.output
    folder.mkdir(parents=True)
    (folder/"manifest.json").write_text(json.dumps(m, indent=2)+"\n")
    try:
        result = shared.paired(folder, m, partial(read_block, device=device))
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
    p.add_argument("--scene", choices=shared.visible.FACES)
    p.add_argument("--serial")
    p.add_argument("--apk", type=Path)
    p.add_argument("--sdk", type=Path)
    p.add_argument("--rays", type=int)
    p.add_argument("--material-texels", action="store_true")
    p.add_argument("--opaque-depth", action="store_true", help="Require recorded depth on every frame, including reuse")
    p.add_argument("--screen", action="store_true", help="One four-launch block on each route")
    p.add_argument("--zero", action="store_true", help="Measure the 32-direction mapped-zero comparator against off")
    p.add_argument("--cache", choices=shared.visible.CACHE_REQUESTS, help="Measure the mapped-zero or frozen surface cache against off")
    p.add_argument("--transfer", choices=shared.visible.ANDROID_TRANSFERS, help="Measure sparse first-bounce transfer against off")
    p.add_argument("--stationary", choices=("reuse",))
    p.add_argument("--demand-timing", action="store_true", help="Require the nested request timer in a matching cache build")
    p.set_defaults(model=CONFIG["model"], receiver="visible", subdivisions="6", size="720p")
    args = p.parse_args(argv)
    if args.stationary and not args.transfer:
        p.error("--stationary reuse requires --transfer")
    if not shared.visible.relay_valid(args.transfer, args.stationary, args.opaque_depth):
        p.error(f"--transfer {args.transfer} requires --opaque-depth --stationary reuse")
    if args.transfer and (args.replay or args.zero or args.cache or args.rays not in (None, 32)):
        p.error("--transfer requires --rays 32. Replay uses the saved manifest")
    if args.demand_timing and not args.cache:
        p.error("--demand-timing requires --cache zero or frozen. Replay uses the saved manifest")
    if args.cache and (args.replay or args.zero or args.rays not in (None, 32)):
        p.error("--cache selects a 32-direction lookup comparison. Replay uses the saved manifest")
    if args.replay:
        if (args.apk or args.serial or args.sdk or args.scene or args.rays is not None or args.material_texels
                or args.screen or args.zero or args.opaque_depth):
            p.error("--replay uses only the saved manifest")
        result = replay(args.replay)
    else:
        if args.zero and args.rays not in (None, 32):
            p.error("--zero requires 32 directions")
        if not args.serial or not args.apk or not args.scene or args.rays is not None and not 1 <= args.rays <= 64:
            p.error("Use --serial --apk --scene with optional --rays 1..64")
        args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"])/"Android/Sdk"
        result = capture(args)
    summary = {r: dict(v["increment_ms"]) for r, v in result["results"].items()}
    if result["manifest"].get("demand_timing"):
        for route, values in summary.items():
            values["nested_surface_demand_ms"] = result["results"][route]["lookup"]["surface_demand"]["stats_ms"]
    print(json.dumps(summary, indent=2))


if __name__ == "__main__":
    main()
