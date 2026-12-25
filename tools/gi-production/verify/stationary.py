"""Audit four saved Windows stationary diagnostics without starting the game.

    python -B tools/gi-production/verify/stationary.py .cache/gi-proof2-gallery

Use --reuse for the submission trial. This verifies recorded commands and
timing coverage. It cannot establish pixel parity or qualify performance.
"""
import argparse
from collections import Counter
import json
from pathlib import Path
import re
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import desktop_chart_cost as win

# Only these failures occur in stationarySubmit, after recording a candidate.
LATE = {"reject_incomplete", "reject_late", "reject_batch", "reject_queries", "reject_changed"}


def read_csv(path, route, mode):
    lines = path.read_text(encoding="utf8").splitlines()
    header = (rf"# mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns=([1-9]\d*) "
              r"timestamp_ns=1 bits=64 gpu=" + re.escape(win.CONFIG["model"]))
    if (len(lines) != 122 or not (match := re.fullmatch(header, lines[0]))
            or lines[1] != win.cost.COLUMNS):
        raise ValueError(f"{path.name} invalid Windows timing header or coverage")
    rows = []
    for i, line in enumerate(lines[2:]):
        if not re.fullmatch(r"\d+(?:,\d+){8}", line):
            raise ValueError(f"{path.name} invalid CSV at tick {i+34}")
        row = dict(zip(lines[1].split(","), map(int, line.split(",")), strict=True))
        # Opaque can be zero only when an actual replacement is witnessed.
        if (row["dropped"] or row["tick"] != i+34 or row["sequence"] != i+33
                or min(row[k] for k in ("ns", "gpu_ns", "record_ns", "present_ns")) <= 0):
            raise ValueError(f"{path.name} invalid submission at tick {i+34}")
        rows.append(row)
    if sum(r["ns"] for r in rows) != int(match[1]):
        raise ValueError(f"{path.name} incorrect elapsed time")
    return rows


def check_frame(row, result, line, token, idle, reuse, sky, sky_rejection, mutable):
    seq = row["sequence"]
    prefix = "AFTERLIGHT_FRAME " + token + " " + " ".join(
        str(row[key]) for key in ("sequence", "gpu_ns", "record_ns", "present_ns", "pacing_ns")) + " "
    if not line.startswith(prefix):
        raise ValueError(f"Frame {seq} does not match the CSV and launch")
    passes = json.loads(line[len(prefix):])
    # Queue rejection is evidence of a fallback, never of a saved draw.
    late = not idle and reuse and result in LATE and seq not in sky
    if idle:
        if result != ("reused" if reuse else "hit"):
            raise ValueError(f"Unexpected idle decision at {seq}: {result}")
    elif sky_rejection and seq in (*sky, sky[-1]+1):
        if result != ("reject_batch" if seq in sky else "cold"):
            raise ValueError(f"Expected rejected sky submissions then one cold successor at {seq}")
    elif result != "globals" and not late and not mutable:
        raise ValueError(f"Unexpected moving decision at {seq}: {result}")
    expected = (["sky_visibility"] if seq in sky else []) + ["point_shadow"]*6
    if not (idle and reuse):
        expected.append("opaque")
    if idle and reuse or late:
        expected.append("stationary-inputs")
    expected.extend(("combine", "blit"))
    if not isinstance(passes, list) or len(passes) != len(expected):
        raise ValueError(f"Wrong number of passes at {seq}")
    for p, name in zip(passes, expected, strict=True):
        if (not isinstance(p, dict) or set(p) != {"Name", "Duration"} or p["Name"] != name
                or type(p["Duration"]) is not int or not 0 < p["Duration"] <= row["gpu_ns"]):
            raise ValueError(f"Missing or invalid {name} pass at {seq}")
    if row["opaque_ns"] != sum(p["Duration"] for p in passes if p["Name"] == "opaque"):
        raise ValueError(f"Incorrect opaque time at {seq}")
    return expected


def read_arm(project, manifest, route, mode, reuse):
    path = project / f"{route}-{mode}.csv"
    rows = read_csv(path, route, mode)
    records = path.with_suffix(".log").read_text(encoding="utf8").splitlines()
    first = rf"AFTERLIGHT_WINDOWS ([0-9a-f]{{16}}) {manifest['exe_sha256']} {manifest['archive']}"
    if len(records) != 246 or not (launch := re.fullmatch(first, records[0])):
        raise ValueError(f"{path.stem} wrong game, archive or log coverage")
    token, scene = launch[1], manifest["scene"]
    controls = {}
    state = win.cost.check_probes(records[1:5], manifest, mode, route, token, controls)
    win.cost.check_selection(records[-1], f"AFTERLIGHT_DONE {token} submitted=120",
                             scene, route, stock_selection=scene == "textured")
    # The frozen Nocturne tour updates each of the three sky slots once.
    sky = (62, 63, 64) if scene == "nocturne" and route == "tour" else ()
    # The original observation-only trial ran before the queue check.
    # With queue validation, a sky dispatch invalidates the previous key.
    controls["sky_rejection"] = bool(sky and (reuse or records[5+62-33].endswith(" reject_batch")))
    results, passes, rejections = Counter(), Counter(), []
    mutable, previous = [], ""
    for row, marker, line in zip(rows, records[5:125], records[125:-1], strict=True):
        seq = row["sequence"]
        decision = re.fullmatch(rf"AFTERLIGHT_STATIONARY {seq} ([a-z_]+)", marker)
        if not decision:
            raise ValueError(f"{path.stem} missing decision for sequence {seq}")
        result = decision[1]
        chart = (scene == "nocturne" and mode == "lookup" and route == "tour"
                 and (result == "reject_mutable_chart" or result == "cold" and previous == "reject_mutable_chart"))
        passes.update(check_frame(row, result, line, token, route == "idle", reuse, sky, controls["sky_rejection"], chart))
        if result == "reject_mutable_chart":
            mutable.append(seq)
        results[result] += 1
        if result.startswith("reject_") and seq not in sky and not chart:
            rejections.append(dict(sequence=seq, reason=result))
        previous = result
    return dict(token=token, submissions=len(rows), decisions=results, passes=passes,
                late_rejections=rejections, mutable_chart_redraws=mutable), controls, state


def audit(project, reuse=False):
    project = Path(project)
    scene = project.name.rsplit("-", 1)[-1]
    if scene not in win.chart_pixels.SCENES:
        raise ValueError("Expected a project directory ending in -gallery, -textured or -nocturne")
    manifest = dict(scene=scene, material_texels=False, exe_sha256=win.digest(project/"build/game.exe"),
                    archive=win.digest(project/"build/game.dat"))
    arms, by_route, by_mode, tokens = {}, {}, {}, set()
    for route in ("idle", "tour"):
        for mode in ("off", "lookup"):
            arm, controls, state = read_arm(project, manifest, route, mode, reuse)
            if (arm["token"] in tokens or controls != by_route.setdefault(route, controls)
                    or state != by_mode.setdefault(mode, state)
                    or controls["allocation"] != by_route["idle"]["allocation"]
                    or controls["poses"][0][1] != by_route["idle"]["poses"][0][1]):
                raise ValueError(f"{route}-{mode} repeated launch or changing controls")
            tokens.add(arm["token"])
            arms[f"{route}-{mode}"] = arm
    flagged = any(a["late_rejections"] for a in arms.values())
    return dict(**manifest, reuse=reuse, late_rejections_flagged=flagged, arms=arms)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("--reuse", action="store_true")
    args = parser.parse_args()
    try:
        result = audit(args.project, args.reuse)
    except (OSError, ValueError) as exc:
        parser.error(str(exc))
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
