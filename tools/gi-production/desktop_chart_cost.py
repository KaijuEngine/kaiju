"""Short Windows screen of frozen chart lookup against disabled GI.

Build the matching saved game with desktop.py off --receiver charts
--project DIR --build-only. Capture with --project DIR --scene gallery
--point-shadows [--material-texels] [--opaque-depth | --opaque-replacement]
--output FOLDER. Use --stock-selection for textured. Use --replay FOLDER
for offline verification. No image readback, live transport or idle reuse.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import secrets
import subprocess
import sys

import measure

sys.path.insert(0, str(Path(__file__).resolve().parent/"android"))
import chart_cost as cost
import chart_pixels
import session


CONFIG = dict(cost.CONFIG, format="afterlight-chart-cost-windows-v1", model="NVIDIA GeForce RTX 4080 SUPER")
WITNESSED = "afterlight-chart-cost-windows-v2"
# Primary pipelines, not material instances. See the saved blend comparison.
REPLACEMENTS = chart_pixels.PIPELINES
EXTRA = ("point_shadow", "combine", "blit", "sky_visibility")
COLS = measure.COLS + tuple(name+"_ns" for name in EXTRA)
COUNTS = {name: n//CONFIG["samples"] for name, n in cost.COUNTS.items()}


def check_manifest(m):
    if (not isinstance(m, dict) or m.get("format") not in (CONFIG["format"], WITNESSED)
            or m.keys() - CONFIG.keys() - {"scene", "material_texels", "os", "archive", "exe_sha256",
                                          "stock_selection", "opaque"}
            or any(m.get(k) != v for k, v in CONFIG.items() if k != "format")
            or m["point_shadows"] is not True or m["readback"] is not False
            or not isinstance(m.get("material_texels"), bool)
            or not isinstance(m.get("scene"), str) or m["scene"] not in chart_pixels.SCENES
            or not isinstance(m.get("os"), str) or not m["os"].startswith("Windows-")
            or any(not isinstance(m.get(k), str) or not re.fullmatch("[0-9a-f]{64}", m[k])
                   for k in ("archive", "exe_sha256"))):
        raise ValueError("Invalid Windows chart timing manifest")
    cost.check_stock_manifest(m)
    if "opaque" in m and (m["format"] != WITNESSED or m["opaque"] not in ("depth", "replacement")
                          or m["scene"] == "textured" and not m.get("stock_selection")):
        raise ValueError("Expected one witnessed opaque option with selection-free rendering")


def check_opaque(manifest, seq, counters, previous=None):
    if "opaque" not in manifest:
        if counters != "opaque=0,0,0":
            raise ValueError(f"Expected ordinary opaque control at {seq}")
        return 0
    if not counters.startswith("opaque="):
        raise ValueError(f"Missing opaque witness at {seq}")
    return chart_pixels.check_opaque(manifest["scene"], manifest["opaque"], seq,
                                     counters[7:].split(","), previous, boundary=previous is None)


def check_frames(records, ticks, token, manifest, previous, *, demand=False, reused=False):
    # Each line was written from the exact submitted frame used in the CSV.
    # GPU pass intervals may overlap. Keep their sum separate from frame time.
    counts = dict(COUNTS)
    if reused:
        if manifest.get("stationary") != "reuse" or "transfer" not in manifest or demand:
            raise ValueError("Unexpected stationary trial")
        counts["stationary-inputs"] = counts.pop("opaque")
    totals = {name: dict(Count=0, NS=0) for name in (*counts, "sky_visibility")}
    for row, line in zip(ticks, records, strict=True):
        keys = ("sequence", "gpu_ns", "record_ns", "present_ns", "pacing_ns")
        prefix = f"AFTERLIGHT_FRAME {token} "+" ".join(str(row[k]) for k in keys)+" "
        if not line.startswith(prefix):
            raise ValueError(f"CSV does not match submission at tick {row['tick']}")
        raw = line[len(prefix):]
        if previous is not None:
            # Totals alone can hide a missed draw followed by a duplicate.
            counters, _, raw = raw.partition(" ")
            previous = check_opaque(manifest, row["sequence"], counters, previous)
        passes = json.loads(raw)
        if demand:
            # The nested timer follows opaque in recording order and is
            # already included in that pass and in the complete GPU time.
            if not isinstance(passes, list) or len(passes) not in (10, 11):
                raise ValueError(f"Missing surface-demand scope at tick {row['tick']}")
            scope = passes.pop(-3)
            if (not isinstance(scope, dict) or scope.get("Name") != "surface-demand"
                    or type(scope.get("Duration")) is not int or not 0 < scope["Duration"] <= row["opaque_ns"]):
                raise ValueError(f"Invalid surface-demand scope at tick {row['tick']}")
            row["surface_demand_ns"] = scope["Duration"]
        if not isinstance(passes, list) or len(passes) not in (9, 10):
            raise ValueError("Incorrect shadow or scene pass count")
        calls = dict.fromkeys(totals, 0)
        times = dict.fromkeys(totals, 0)
        for p in passes:
            if (not isinstance(p, dict) or not isinstance(p.get("Name"), str) or p["Name"] not in totals
                    or type(p.get("Duration")) is not int or not 0 < p["Duration"] <= row["gpu_ns"]):
                raise ValueError(f"Unknown or invalid GPU pass at tick {row['tick']}")
            calls[p["Name"]] += 1
            times[p["Name"]] += p["Duration"]
        if calls != dict(counts, sky_visibility=0 if reused else len(passes)-9) or row["opaque_ns"] != times.get("opaque", 0):
            raise ValueError(f"Expected six faces and one scene at tick {row['tick']}")
        if previous is not None:
            scene = "stationary-inputs" if reused else "opaque"
            expected = ["sky_visibility"]*calls["sky_visibility"] + ["point_shadow"]*6 + [scene, "combine", "blit"]
            if [p["Name"] for p in passes] != expected:
                raise ValueError(f"Unexpected pass order at tick {row['tick']}")
        for name in totals:
            totals[name]["Count"] += calls[name]
            totals[name]["NS"] += times[name]
        for name in EXTRA:
            row[name+"_ns"] = times[name]
        if reused:
            row["stationary_inputs_ns"] = times["stationary-inputs"]
    # The Windows hook rejects directional work, dropped queries, extra
    # selections and unsupported timestamps before writing a frame.
    if not totals["sky_visibility"]["Count"]:
        del totals["sky_visibility"]
    report = dict(Frames=len(ticks), FullCascades=0, ShadowPagesUpdated=0,
                  ShadowDispatches=0, Cached=0, Deferred=0, Passes=totals,
                  GPU=sum(r["gpu_ns"] for r in ticks), PassNS=sum(p["NS"] for p in totals.values()))
    if not reused:  # Reused rows already went through stationary_csv and have no opaque pass.
        session.validate_passes(ticks, report)
    return report


def read_block(path, manifest, mode, route):
    csv = path.read_text(encoding="utf8").splitlines()
    log = path.with_suffix(".log").read_text(encoding="utf8").splitlines()
    records = [s for s in log if s.startswith(("AFTERLIGHT", "Afterlight tick="))]
    witnessed = manifest["format"] == WITNESSED
    replacement = manifest.get("opaque") == "replacement"
    if len(records) != 126+witnessed+replacement or len(csv) != 122:
        raise ValueError(f"Incomplete submission or unexpected diagnostic in {path.name}")
    first = re.fullmatch(r"AFTERLIGHT_WINDOWS ([0-9a-f]{16}) "+manifest["exe_sha256"]+" "+manifest["archive"],
                         records[0])
    if not first:
        raise ValueError(f"Wrong launch or build for {path.name}")
    header = re.fullmatch(
        rf"# mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns=[1-9]\d* "
        r"timestamp_ns=(\d+(?:\.\d+)?) bits=(\d+) gpu="+re.escape(CONFIG["model"]), csv[0])
    if (not header or not 0 < float(header[1]) or not 1 <= int(header[2]) <= 64 or csv[1] != cost.COLUMNS
            or any(not re.fullmatch(r"\d+(?:,\d+){8}", row) for row in csv[2:])):
        raise ValueError(f"Invalid Windows timing header or rows in {path.name}")
    token = first[1]
    controls = dict(timestamps=header.groups())
    if replacement and records.pop(1) != f"AFTERLIGHT_REPLACEMENTS {REPLACEMENTS[manifest['scene']]}":
        raise ValueError("Wrong opaque pipeline marker")
    baseline = None
    if witnessed:
        line = records.pop(5)
        prefix = f"AFTERLIGHT_BASE {token} 32 "
        if not line.startswith(prefix):
            raise ValueError("Missing opaque counter baseline")
        baseline = check_opaque(manifest, 32, line[len(prefix):])
        controls["opaque"] = dict(mechanism=manifest.get("opaque", "control"),
                                  pipelines=REPLACEMENTS[manifest["scene"]] if replacement else 0,
                                  verified_submissions=CONFIG["samples"])
        if " selection_free=" not in records[-1]:
            raise ValueError("Missing selection trace on witnessed block")
    controls["selection_free"] = cost.check_selection(
        records[-1], f"AFTERLIGHT_DONE {token} submitted=120", manifest["scene"], route,
        manifest.get("stock_selection", False))
    cost.check_probes(records[1:5], manifest, mode, route, token, controls)
    ticks = measure.read(path)
    if ticks[0]["tick"] != 34 or ticks[0]["sequence"] != 33:
        raise ValueError("Incorrect Windows timing interval")
    report = check_frames(records[5:-1], ticks, token, manifest, baseline)
    controls["sky_sequences"] = cost.check_sky(
        manifest["scene"], route, [r["sky_visibility_ns"] for r in ticks],
        [r["gpu_ns"] for r in ticks], report["Passes"])
    return token, controls, ticks, report


def replay(folder):
    m = json.loads((folder/"manifest.json").read_bytes())
    check_manifest(m)
    return cost.summarize(folder, m, read_block, COLS)


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def launch(path, project, m, mode, route):
    # A fresh process per block. Disable inherited game diagnostics and never
    # profile a different build or a different game.dat in a paired run.
    exe = project/"build/game.exe"
    if digest(exe) != m["exe_sha256"] or digest(project/"build/game.dat") != m["archive"]:
        raise ValueError("Windows game or archive changed during trial")
    env = {k: v for k, v in os.environ.items() if not k.startswith("AFTERLIGHT_")
           and k not in ("KAIJU_OPAQUE_DEPTH", "KAIJU_GPU_STATS")}
    if m.get("opaque") == "depth":
        env["KAIJU_OPAQUE_DEPTH"] = "1"
    elif m.get("opaque") == "replacement":
        env["AFTERLIGHT_OPAQUE_REPLACEMENT"] = "1"
    env.update(AFTERLIGHT_MODE=mode, AFTERLIGHT_ROUTE=route, AFTERLIGHT_RECEIVER="charts",
               AFTERLIGHT_SUBDIVISIONS="6", AFTERLIGHT_MEASURE=str(path),
               AFTERLIGHT_MATERIAL_TEXELS=str(int(m["material_texels"])), AFTERLIGHT_POINT_SHADOWS="1",
               AFTERLIGHT_COST_ARCHIVE=m["archive"], AFTERLIGHT_COST_EXE=m["exe_sha256"],
               AFTERLIGHT_CHART_COST=secrets.token_hex(8))
    with path.with_suffix(".log").open("xb") as log:
        subprocess.run([exe], cwd=project, env=env, stdout=log, stderr=subprocess.STDOUT,
                       timeout=90, check=True)


def capture(args):
    project, folder = args.project.resolve(), args.output.resolve()
    m = dict(CONFIG, format=WITNESSED, scene=args.scene, material_texels=args.material_texels, os=platform.platform(),
             exe_sha256=digest(project/"build/game.exe"), archive=digest(project/"build/game.dat"))
    if args.opaque:
        m["opaque"] = args.opaque
    if args.stock_selection:
        m["stock_selection"] = True
    check_manifest(m)
    info = folder/"manifest.json"
    if args.resume:
        if json.loads(info.read_bytes()) != m:
            raise ValueError("Changed Windows chart build or manifest")
    else:
        folder.mkdir(parents=True)
        info.write_text(json.dumps(m, indent=2)+"\n")
    seen, controls = set(), {}
    for route, mode, path in cost.blocks(folder):
        if not path.exists():
            print(path.name, flush=True)
            launch(path, project, m, mode, route)
        token, state, _, _ = read_block(path, m, mode, route)
        if token in seen or state != controls.setdefault(route, state):
            raise ValueError(f"Repeated launch or unmatched chart controls in {path.name}")
        seen.add(token)
    result = replay(folder)
    (folder/"summary.json").write_text(json.dumps(result, indent=2)+"\n")
    return result


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--output", type=Path)
    action.add_argument("--replay", type=Path)
    parser.add_argument("--scene", type=str.lower, choices=chart_pixels.SCENES)
    parser.add_argument("--project", type=Path)
    parser.add_argument("--point-shadows", action="store_true")
    parser.add_argument("--stock-selection", action="store_true",
                        help="Require the selection-free combine on every textured submission")
    parser.add_argument("--material-texels", action="store_true")
    opaque = parser.add_mutually_exclusive_group()
    opaque.add_argument("--opaque-depth", action="store_const", dest="opaque", const="depth",
                        help="Require an opaque depth prepass on every submitted frame")
    opaque.add_argument("--opaque-replacement", action="store_const", dest="opaque", const="replacement",
                        help="Require a draw using proven opaque blend removal on every submitted frame")
    parser.add_argument("--resume", action="store_true", help="Continue after the last complete validated block")
    args = parser.parse_args(argv)
    if args.replay:
        if args.resume or args.project or args.scene or args.point_shadows or args.material_texels or args.stock_selection or args.opaque:
            parser.error("--replay uses only the saved manifest")
        result = replay(args.replay)
    else:
        if args.stock_selection and args.scene != "textured":
            parser.error("--stock-selection requires --scene textured")
        if args.opaque and args.scene == "textured" and not args.stock_selection:
            parser.error("textured opaque trials require --stock-selection")
        if not args.project or not args.scene or not args.point_shadows:
            parser.error("--output requires --project --scene --point-shadows")
        result = capture(args)
    print(json.dumps({r: v["increment_ms"] for r, v in result["results"].items()}, indent=2))


if __name__ == "__main__":
    main()
