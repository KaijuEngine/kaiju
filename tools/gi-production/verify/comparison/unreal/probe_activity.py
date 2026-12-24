"""Recheck a clean U2 diagnostic pair without retaining machine metadata."""
import argparse
import csv
import json
from math import isfinite
from pathlib import Path
import re

PASSES = ["UpdateLumenSceneBuffers", "LumenSceneUpdate", "LumenSceneLighting", "LumenScreenProbeGather"]


def extract(folder, log, mode):
    s = log.read_text(errors="replace")
    for token in ("-csvGpuStats", "csvprofile frames=100", "Afterlight complete tick=169",
                  "Afterlight start route=tour lumen=%d poses=360" % int(mode == "shared"),
                  "RHI D3D12 with Feature Level SM6 is supported and will be used."):
        if token not in s:
            raise ValueError(token)
    name, = re.findall(r'Capture Ended\. Writing CSV to file : .*/(Profile\(\d+_\d+\)\.csv)', s)
    with (folder / name).open(encoding="utf-8-sig", newline="") as f:
        header, *rows, tail, meta = csv.reader(f)
    if tail != header or meta[0] != "[HasHeaderRowAtEnd]" or len(rows) != 100:
        raise ValueError("invalid profile length")
    result = {}
    for key in PASSES:
        col, = [i for i, field in enumerate(header) if field == "GPU/" + key]
        result[key] = [float(r[col]) for r in rows]
    return result


def score(pair):
    if set(pair) != {"off", "shared"}:
        raise ValueError("missing diagnostic")
    counts = {}
    for mode, record in pair.items():
        if set(record) != set(PASSES):
            raise ValueError("wrong passes")
        counts[mode] = {}
        for k, values in record.items():
            if len(values) != 100 or any(not isfinite(x) or x < 0 for x in values):
                raise ValueError("invalid pass samples")
            counts[mode][k] = sum(x > 0 for x in values)
    print(json.dumps(counts, indent=2))
    for name in ("UpdateLumenSceneBuffers", "LumenScreenProbeGather"):
        if not any(pair["shared"][name][1:]) or any(pair["off"][name][1:]):
            raise ValueError("no distinct sustained probe activity")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    parser.add_argument("--collect", type=Path, nargs=3, metavar=("CSV_DIR", "OFF_LOG", "SHARED_LOG"))
    args = parser.parse_args()
    if args.collect:
        folder, off, shared = args.collect
        pair = {k: extract(folder, f, k) for k, f in (("off", off), ("shared", shared))}
        score(pair)
        with args.archive.open("x") as out:
            json.dump(pair, out, indent=2)
    else:
        score(json.loads(args.archive.read_bytes()))
