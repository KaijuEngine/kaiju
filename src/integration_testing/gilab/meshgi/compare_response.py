"""Verify bounded response logs. python -B compare_response.py desktop android"""
import math
from pathlib import Path
import statistics as stats
import sys

import compare27 as base
import compare_split as split
import compare_split_gpu as gpu

MODES = ("strata", "factor", "factorhq", "directional", "directionalhq", "exchange", "exchangehq")
VIEWS = ("near", "far", "cross", "low", "upper")
TERMS = ("first", "tail", "four", "fifth", "total")
SCHEMAS = {
    "RESPONSEBLIND": "solver view step term hits misses brightness error mae noise missing ref",
    "RESPONSERANK": "view rank rows taps response_bytes first_brightness first_error tail_brightness "
                    "tail_error total_brightness total_error tail_vs_explicit",
    "STREAM": "solver phase gc_ms scene_ms solve_ms triangles scene_bytes scene_alloc retained_bytes "
              "solve_alloc heap_before heap_after heap_upper fresh post_n post_mallocs post_alloc covered energy max_diff",
    "RESPONSESOURCE": "view pitch shift term hits walks total_traces total_direct combined_ms brightness error",
    "ATLASLAYOUT": "view rows bytes fresh discovery ms",
    "ATLASBAKE": "view traces direct ms",
    "ATLASWARM": "view trial ms",
    "ATLASMASK": "solver view lost",
    "SOLVEPACK": "run frame cpu_ns transfer_ns",
    "RASTER": "run arm frame ns send_ns",
    "RASTERBUILD": "solver load_ms solve_ms mesh_ms retained_bytes geometry_bytes table_bytes",
    "RASTERPARITY": "solver step saturated native_error interpolated_error raster_vs_interpolated",
    "RASTERQUALITY": "solver step hits brightness error"
}


def read(folder, groups, tag, schemas=SCHEMAS, fifth_tolerance=0):
    rows = []
    for group in groups:
        path = folder / (group + ".txt")
        lines = path.read_text(encoding="ascii").splitlines()
        base.require(lines and lines[-1] == "PASS", path)
        for line in lines:
            key, *values = line.rsplit(": ", 1)[-1].split(",")
            if key != tag:
                continue
            row = dict(zip(schemas[tag].split(), values, strict=True))
            for col in row.keys() - {"solver", "view", "term", "phase", "side", "scene", "kind"}:
                x = float(row[col])
                # Fifth is the difference of independently accumulated sums.
                tolerance = fifth_tolerance if col == "brightness" and row.get("term") == "fifth" else 0
                base.require(x >= -tolerance and math.isfinite(x), line)
                row[col] = int(x) if x.is_integer() else x
            rows.append(row)
    return rows


def operators(folder):
    summary = split.device(folder, ("controls", "trial", "combined"), ("indexed", "fine"), MODES, set(MODES))
    samples = read(folder, ("trial", "combined"), "RESPONSEBLIND")
    table = base.unique(samples, "solver view step term", [(m, v, k, t) for m in MODES for v in VIEWS
                                                          for k in (1, 4, 64) for t in TERMS])
    for term in TERMS:
        split.check_pairs([r for r in samples if r["term"] == term], "hits ref noise")
    for mode in MODES:
        for view in VIEWS:
            for step in (1, 4, 64):
                first, tail, four, fifth, total = (table[mode, view, step, t] for t in TERMS)
                for a, b in ((first, tail), (four, fifth)):
                    for key in ("brightness", "unity"):
                        def energy(r):
                            base.require(r["ref"] > 0 and 0 <= r["misses"] <= r["hits"], r)
                            return r["ref"] * r.get(key, 1)
                        base.require(math.isclose(energy(a)+energy(b), energy(total), rel_tol=1e-5, abs_tol=1e-6), total)
    for row in summary:
        mode = row["solver"]
        failed = row["failed_checks"].split()
        for term in ("first", "tail", "total"):
            label = "new_" + term
            if mode in MODES:
                bright, spatial = split.limits(row, label, [table[mode, v, 64, term] for v in VIEWS])
                if not bright:
                    failed.append(label + "_brightness")
                if term == "total" and not spatial:
                    failed.append(label + "_error")
            else:
                for suffix in ("_min", "_max", "_worst"):
                    row[label + suffix] = ""
        row["failed_checks"] = " ".join(failed)
    base.save(folder, "response", summary)
    base.save(folder, "disjoint", samples)
    ranks = read(folder, ["rank"], "RESPONSERANK")
    base.unique(ranks, "view rank", [(v, n) for v in VIEWS for n in (0, 32, 128, 384)])
    split.check_pairs(ranks, "rows taps first_brightness first_error")
    base.save(folder, "rank", ranks)
    stream = read(folder, ["stream"], "STREAM")
    phases = ("cold", "pleats", "edit", "fresh_edit", "screen", "fresh_screen", "reload")
    base.unique(stream, "solver phase", [(m, p) for m in MODES for p in phases])
    for r in stream:
        base.require(r["max_diff"] <= 1e-5 and r["heap_after"] <= r["heap_upper"] and r["energy"] > 0, r)
    base.save(folder, "stream", stream)


def source(folder):
    data = read(folder, ["source"], "RESPONSESOURCE")
    cells = [(0, 0)] + [(x, y) for x in (1, .5, .25) for y in (0, .37)]
    base.unique(data, "view pitch shift term", [(v, x, y, t) for v in VIEWS for x, y in cells
                                              for t in ("first", "tail", "total")])
    base.save(folder, "source", data)
    dense = read(folder, ["dense"], "RESPONSEBLIND")
    base.unique(dense, "solver view term", [(m, v, t) for m in ("masked", "cell") for v in VIEWS[-2:] for t in TERMS])
    base.save(folder, "dense", dense)
    base.save(folder, "densebake", read(folder, ["dense"], "ATLASBAKE"))
    atlas = read(folder, ["atlas"], "RESPONSEBLIND")
    base.unique(atlas, "solver view term", [(m, v, t) for m in ("masked", "cell") for v in VIEWS for t in TERMS])
    base.save(folder, "atlas", atlas)
    for tag in ("ATLASLAYOUT", "ATLASBAKE", "ATLASWARM", "ATLASMASK"):
        rows = read(folder, ["atlas"], tag)
        if tag == "ATLASMASK":
            base.unique(rows, "solver view", [(m, v) for m in ("masked", "cell") for v in VIEWS])
        elif tag == "ATLASWARM":
            base.unique(rows, "view trial", [(v, j) for v in VIEWS if v != "far" for j in range(3)])
        else:
            views = ("near", "low") if tag == "ATLASLAYOUT" else ("near", "cross", "low", "upper")
            base.unique(rows, "view", [(v,) for v in views])
        base.save(folder, tag.lower(), rows)


def display(folder):
    conditions_table(folder, ("team", "controls", "trial", "combined", "stream", "rank", "repeat", "blind",
                  "raster-exchange", "raster-exchangehq", "profile"))
    cooperative(folder)
    raster(folder)


def conditions_table(folder, groups):
    conditions = []
    for group in groups:
        path = folder / group
        log = (path / "log.txt").read_text(encoding="ascii").splitlines()
        base.require(log[-1] == "COMPLETE" and log[-2].startswith("FOREGROUND,true,") and
                     log[:-2] == (folder / (group + ".txt")).read_text(encoding="ascii").splitlines(), group)
        status = (path / "device.txt").read_text(encoding="ascii").splitlines()
        for key, prefix in (("temperature", "temperature:"), ("status", "Thermal Status:")):
            values = [int(s.split(":")[-1]) for s in status if s.strip().startswith(prefix)]
            base.require(len(values) == 2, status)
            if key == "temperature":
                start, end = values
            else:
                conditions.append(dict(group=group, start_c=start/10, end_c=end/10,
                                       thermal_before=values[0], thermal_after=values[1]))
    base.save(folder, "conditions", conditions)


def cooperative(folder):
    data = gpu.parse(folder / "team.txt")
    base.unique(data["GPUFRAME"], "solver trial frame", [("strata", r, i) for r in (1, 2, 3) for i in range(120)])
    base.unique(data["GPURUN"], "solver trial", [("strata", r) for r in (1, 2, 3)])
    base.unique(data["GPUQUALITY"], "solver view", [("strata", v) for v in (*gpu.VIEWS, "move")])
    for trial in data["GPURUN"]:
        values = sorted(r["ms"] for r in data["GPUFRAME"] if r["trial"] == trial["trial"])
        for key, value in zip(("mean", "p95", "p99", "max"), (stats.mean(values), values[113], values[118], values[119])):
            base.require(abs(value-trial[key]) < 2e-6, trial)
    for tag in ("GPURUN", "GPUQUALITY", "GPUVIEW"):
        base.save(folder, tag.lower(), data[tag])


def raster(folder):
    profile = read(folder, ["profile"], "SOLVEPACK")
    base.unique(profile, "run frame", [(r, i) for r in range(3) for i in range(120)])
    timings = []
    for run in range(3):
        trial = [r for r in profile if r["run"] == run]
        cpu = stats.mean(r["cpu_ns"] for r in trial)
        total = stats.mean(r["transfer_ns"] for r in trial)
        base.require(0 < cpu < total, "Invalid embedded CPU timing")
        timings.append(dict(run=run, cpu_ms=cpu/1e6, transfer_and_upload_ms=(total-cpu)/1e6, total_ms=total/1e6))
    base.save(folder, "profile", timings)
    runs, quality, builds, parity = [], [], [], []
    for mode in ("exchange", "exchangehq"):
        group = ["raster-" + mode]
        rows = read(folder, group, "RASTER")
        base.unique(rows, "run arm frame", [(r, a, i) for r in range(3) for a in range(4) for i in range(120)])
        quality += read(folder, group, "RASTERQUALITY")
        builds += read(folder, group, "RASTERBUILD")
        parity += read(folder, group, "RASTERPARITY")
        for j in range(3):
            for arm, name in enumerate(("direct", "live", "orbit", "reuse")):
                frames = [r for r in rows if r["run"] == j and r["arm"] == arm]
                values = sorted(r["ns"]/1e6 for r in frames)
                runs.append(dict(solver=mode, run=j, phase=name, mean=stats.mean(values),
                                 p95=values[113], p99=values[118], peak=values[-1],
                                 update_upload=stats.mean(r["send_ns"]/1e6 for r in frames)))
    base.unique(quality, "solver step", [(m, k) for m in ("exchange", "exchangehq") for k in (29, 89, 59)])
    base.unique(builds, "solver", [("exchange",), ("exchangehq",)])
    base.unique(parity, "solver step", [(m, k) for m in ("exchange", "exchangehq") for k in (29, 89, 59)])
    base.save(folder, "raster-parity", parity)
    base.save(folder, "raster", runs)
    base.save(folder, "raster-quality", quality)
    base.save(folder, "raster-build", builds)


if __name__ == "__main__":
    if not sys.argv[1:]:
        raise SystemExit(__doc__)
    for arg in sys.argv[1:]:
        folder = Path(arg)
        operators(folder)
        if folder.name == "desktop":
            source(folder)
            cooperative(folder)
        elif folder.name == "android":
            display(folder)
