"""Summarize both opt-in Experiment 21 triangle tests from verbose Go output."""

import csv
from pathlib import Path
import statistics as stats
import sys


def parse(directory, lines, key, columns):
    header = columns.split(",")
    rows = []
    for line in lines:
        _, sep, data = line.partition(key + ",")
        if sep:
            rows.append(dict(zip(header, data.split(","), strict=True)))
    with (directory / (key.lower() + ".csv")).open("w", newline="") as out:
        writer = csv.DictWriter(out, header)
        writer.writeheader()
        writer.writerows(rows)
    return rows


def summarize(rows, label, guard, phase, start, end, expected):
    group = [r for r in rows if start <= int(r["step"]) <= end]
    if len(group) != expected:
        raise ValueError(f"{label} {guard} {phase} expected {expected} rows, got {len(group)}")

    def mean(key):
        # No temporal difference exists before the first moving update.
        return round(stats.mean(float(r[key]) for r in group
                                if not key.endswith("_change") or int(r["step"]) > 1), 9)

    def p95(key):
        return round(stats.quantiles([float(r[key]) for r in group], n=100)[94], 6)

    counts = [sum(int(r[solver + key]) for r in group)
              for key in ("fresh", "replay", "direct", "drops")
              for solver in ("base_", "tri_")]
    return [
        "guard" if guard == "true" else "raw", label, phase, len(group),
        sum(r["matched"] == "true" for r in group),
        mean("base_error"), mean("tri_error"), mean("base_change"), mean("tri_change"),
        mean("mean_abs_delta"), max(float(r["peak_delta"]) for r in group),
        mean("base_ms"), mean("tri_ms"), p95("base_ms"), p95("tri_ms"), *counts,
    ]


def main(log):
    directory = log.parent
    lines = log.read_text(encoding="utf-8-sig").splitlines()
    if not any(line.startswith("ok") for line in lines):
        raise ValueError("Incomplete Go test output")
    builds = parse(directory, lines, "BRIDGE",
                   "scene,path,guard,n,tris,faces,regions,working_bytes,rectangle_bvh,"
                   "triangle_bvh_and_vertices,camera_rays,camera_disagreements,"
                   "triangle_build_ms,camera_ms,warm_base_ms,warm_tri_ms")
    updates = parse(directory, lines, "TRI",
                    "scene,path,guard,tris,step,matched,base_fresh,base_replay,base_direct,"
                    "base_drops,tri_fresh,tri_replay,tri_direct,tri_drops,base_error,"
                    "tri_error,base_change,tri_change,mean_abs_delta,peak_delta,base_ms,tri_ms")
    if len(builds) != 22 or len(updates) != 1600:
        raise ValueError("Expected 22 builds and 1600 paired updates. Run both opt-in tests.")
    with (directory / "summary.csv").open("w", newline="") as out:
        writer = csv.writer(out)
        writer.writerow(("mode,triangles,phase,updates,matched,mae_base,mae_tri,change_base,"
                         "change_tri,mae_delta,peak_delta,mean_ms_base,mean_ms_tri,p95_ms_base,"
                         "p95_ms_tri,base_fresh,tri_fresh,base_replay,tri_replay,base_direct,"
                         "tri_direct,base_dropped,tri_dropped").split(","))
        groups = [("30/80", "false")] + sorted(
            [(b["tris"], b["guard"]) for b in builds if b["n"] != "1"],
            key=lambda row: int(row[0]))
        for label, guard in groups:
            parity = label == "30/80"
            sizes = ("30", "80") if parity else (label,)
            rows = [r for r in updates if r["tris"] in sizes and r["guard"] == guard]
            writer.writerow(summarize(rows, label, guard, "motion", 1, 32, 448 if parity else 32))
            writer.writerow(summarize(rows, label, guard, "stop16", 33, 48, 128 if parity else 16))
            if parity:
                writer.writerow(summarize(rows, label, guard, "stop96", 33, 128, 768))


if __name__ == "__main__":
    main(Path(sys.argv[1]))
