"""Summarize TestPersistentComparison from a complete 'go test -v' log.

Usage: python -B meshgi/compare22.py matched.txt [--baseline ../kaiju-gi-21/matched.csv]
Writes matched.csv, summary.csv, paths.csv and settling.csv next to the log.
"""
import argparse
import csv
import math
from pathlib import Path
from statistics import mean

from summarize import TARGETS, averages, save, times


SOLVERS = ("visibility", "sparse", "persistent")
PATHS = ("forward", "reverse", "shutter", "crossing", "jittered", "eased", "reversal")
COUNTS = ("fresh replay direct resident active bytes dropped parents edges far invalid "
          "misses probes discovery light_discovery visible admission_misses evicted").split()
FIELDS = ("scene path solver step fresh replay direct resident active bytes dropped parents "
          "edges far invalid misses probes mae change ms discovery light_discovery visible admission_misses "
          "evicted reference estimate").split()
WINDOWS = ((1, 32), (33, 48), (33, 128), (48, 48), (128, 128))


def key(row):
    return row["scene"], row["path"], int(row["step"]), row["solver"]


def read_log(path, tag="MESH22"):
    rows = {}
    passed = False
    for line in path.read_text(encoding="utf-8-sig").splitlines():
        if line.strip() == "PASS":
            passed = True
        if tag + "," not in line:
            continue
        values = line.split(tag + ",", 1)[1].split(",")
        row = dict(zip(FIELDS, values, strict=True))
        index = key(row)
        if index in rows:
            raise ValueError(f"Duplicate measurement {index}")
        for field in COUNTS:
            if int(row[field]) < 0:
                raise ValueError(f"Invalid {field} at {index}")
        if not 0 <= int(row["misses"]) <= int(row["probes"]) or int(row["probes"]) == 0:
            raise ValueError(f"Invalid probe count at {index}")
        for field in ("mae", "change", "ms", "reference", "estimate"):
            v = float(row[field])
            if not math.isfinite(v) or v < 0:
                raise ValueError(f"Invalid {field} at {index}")
        row["total"] = int(row["fresh"]) + int(row["replay"])
        rows[index] = row
    if not passed:
        raise ValueError("Missing go test PASS. Check for a partial or failed comparison.")
    return rows


def validate(rows, baseline, solvers=SOLVERS):
    for scene, targets in TARGETS.items():
        for path in PATHS:
            steps = 128 if path in targets else 32
            for step in range(1, steps + 1):
                group = [rows[scene, path, step, solver] for solver in solvers]
                if len({(r["probes"], r["reference"]) for r in group}) != 1:
                    raise ValueError(f"Reference mismatch at {scene} {path} step {step}")
                counts = {r["solver"]: (int(r["fresh"]), int(r["replay"]), r["total"])
                          for r in group}
                if len(set(counts.values())) != 1:
                    raise ValueError(f"Fresh/replay/total mismatch at {scene} {path} step {step}: {counts}")
    if len(rows) != 1216 * len(solvers):
        raise ValueError(f"Expected {1216 * len(solvers)} rows, got {len(rows)}")
    if baseline:
        with baseline.open(newline="", encoding="utf-8-sig") as stream:
            archived = {key(r): r for r in csv.DictReader(stream)}
        for index, row in rows.items():
            if row["solver"] == solvers[-1]:
                continue
            prior = archived[index]
            for field in ("fresh", "replay", "direct", "misses", "probes", "mae", "change"):
                if float(prior[field]) != float(row[field]):
                    raise ValueError(f"Archived {field} mismatch at {index}: {prior[field]} vs {row[field]}")


def aggregate(rows, solver, start, end):
    result = dict(solver=solver, start=start, end=end, n=len(rows))
    result.update(averages(rows, "mae reference estimate " + " ".join(COUNTS)))
    result.update(averages([r for r in rows if r["step"] != "1"], "change"))
    for field in ("fresh", "replay", "total", "direct", "discovery", "light_discovery", "misses", "probes"):
        result["sum_" + field] = sum(int(r[field]) for r in rows)
    result["peak_bytes"] = max(int(r["bytes"]) for r in rows)
    return {**result, **times(rows)}


def summarize(rows, solvers=SOLVERS):
    summary, paths, settling = [], [], []
    for solver in solvers:
        run = [r for r in rows if r["solver"] == solver]
        for start, end in WINDOWS:
            section = [r for r in run if start <= int(r["step"]) <= end]
            summary.append(aggregate(section, solver, start, end))
        for scene, targets in TARGETS.items():
            for path in PATHS:
                seq = [r for r in run if r["scene"] == scene and r["path"] == path]
                for start, end in WINDOWS[:3]:
                    if len(seq) >= end:
                        paths.append(dict(scene=scene, path=path,
                                          **aggregate(seq[start-1:end], solver, start, end)))
                if path not in targets:
                    continue
                target = targets[path]
                errors = [float(r["mae"]) for r in seq[32:]]
                first = next((i+1 for i in range(94) if max(errors[i:i+3]) <= target), None)
                stays = next((i+1 for i in range(96) if max(errors[i:]) <= target), None)
                settling.append(dict(scene=scene, path=path, solver=solver, target=target,
                                     first=first, stays=stays, step16=errors[15], step96=errors[-1]))
    return summary, paths, settling


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    parser.add_argument("--baseline", type=Path, help="Experiment 21 matched.csv on this platform")
    args = parser.parse_args()
    data = read_log(args.log)
    validate(data, args.baseline)
    ordered = [data[k] for k in sorted(data)]
    summary, paths, settling = summarize(ordered)
    for name, records in (("matched", ordered), ("summary", summary),
                          ("paths", paths), ("settling", settling)):
        save(str(args.log.parent / name), records)
    print("Validated 1,216 updates per solver, including 448 in motion and 768 stopped.")
    moving = [row for row in summary if row["start"] == 1]
    for row in moving:
        solver = row["solver"]
        settled = sum(r["first"] is not None for r in settling if r["solver"] == solver)
        print(f"{solver}: MAE {row['mae']:.9f} ({row['mae']/moving[0]['mae']-1:+.2%} vs v1), "
              f"change {row['change']:.9f}, mean {row['mean']:.4f} ms, "
              f"p95 {row['p95']:.4f} ms, settled {settled}/8")


if __name__ == "__main__":
    main()
