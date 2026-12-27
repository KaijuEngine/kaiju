"""Run fresh desktop builds in paired order, preserving raw submissions."""
import argparse
import csv
import json
import os
from pathlib import Path
import statistics
import subprocess

from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[2]
MODES = ("original", "off", "lookup", "shared", "live")
COLS = ("ns", "gpu_ns", "opaque_ns", "record_ns", "present_ns", "pacing_ns")


def read(path):
    with path.open() as f:
        meta = f.readline().strip()
        rows = [{k: int(v) for k, v in row.items()} for row in csv.DictReader(f)]
    if len(rows) != 120 or not meta.startswith("# mode="):
        raise ValueError(f"missing capture in {path}")
    for i, row in enumerate(rows):
        if (row["dropped"] or min(row["ns"], row["sequence"], row["gpu_ns"], row["opaque_ns"]) <= 0
                or row["tick"] != rows[0]["tick"] + i or row["sequence"] != rows[0]["sequence"] + i):
            raise ValueError(f"invalid frame {path} {row}")
    if f'elapsed_ns={sum(r["ns"] for r in rows)} ' not in meta:
        raise ValueError(f"invalid interval sum in {path}")
    return rows


def run(out, route, mode):
    game = CACHE_ROOT / ("gi-production" if mode == "original" else "gi-live")
    env = dict(os.environ, AFTERLIGHT_MEASURE=str(out), AFTERLIGHT_MODE=mode, AFTERLIGHT_ROUTE=route)
    with out.with_suffix(".log").open("w") as log:
        subprocess.run([game / "build/measure.exe"], cwd=game, env=env, stdout=log,
                       stderr=subprocess.STDOUT, timeout=90, check=True)
    lines = out.with_suffix(".log").read_text()
    if mode not in ("original", "off") and ("Faces:276 " not in lines or "Fallback: " not in lines):
        raise ValueError(f"check GI state for {out}")
    return read(out)


def stats(values):
    a = sorted(values)
    return {k: round(v / 1e6, 6) for k, v in [
        ("mean", statistics.mean(a)), ("median", statistics.median(a)),
        ("p95", a[(95*len(a)-1)//100]), ("p99", a[(99*len(a)-1)//100]), ("max", a[-1]) ]}


def measure(folder, route, reuse):
    by_mode = {m: [] for m in MODES}
    for trial in range(3):
        order = MODES if trial % 2 == 0 else MODES[::-1]
        for slot, m in enumerate(order + order[::-1]):
            path = folder / f"{route}-{trial}-{slot}-{m}.csv"
            rows = read(path) if reuse else run(path, route, m)
            by_mode[m].append(rows)
    result = {}
    for mode, blocks in by_mode.items():
        pairs = [(r, s) for a, b in zip(blocks, by_mode["off"]) for r, s in zip(a, b)]
        if any(r["tick"] != s["tick"] for r, s in pairs):
            raise ValueError("mismatched simulation ticks")
        result[mode] = {
            "absolute_ms": {k: stats([r[k] for r, _ in pairs]) for k in COLS},
            "increment_ms": {k: stats([r[k]-s[k] for r, s in pairs]) for k in COLS},
            "trial_mean_increment_ms": [stats([r["ns"]-s["ns"] for r, s in pairs[i:i+240]])["mean"]
                                        for i in range(0, len(pairs), 240)]}
        print(route, mode, result[mode]["absolute_ms"]["ns"], result[mode]["increment_ms"]["ns"], flush=True)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--reuse", action="store_true", help="Analyze existing raw results")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=args.reuse)
    results = {r: measure(out, r, args.reuse) for r in ("tour", "idle")}
    (out / "summary.json").write_text(json.dumps(results, indent=2) + "\n")
