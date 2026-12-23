"""Audit the two earlier mobile rounds and the adaptive desktop comparison offline."""
import csv
from hashlib import sha256
import json
from pathlib import Path
import re
import runpy
import statistics
import subprocess
import sys

from verify import audit

HERE = Path(__file__).resolve().parent
CACHE = HERE.parents[2] / ".cache"
MOBILE = ("original", "off", "lookup", "shared", "live")
DESKTOP = ("off-spatial", "lookup-adaptive", "shared-adaptive",
           "shared-lattice6", "shared-lattice13")


def read_block(path, route, arm, mobile):
    text = path.read_text(encoding="utf-8-sig").splitlines()
    mode = arm.split("-")[0]
    size = "1892x1344" if mobile else "1280x720"
    gpu = "timestamp_ns=52.083332 bits=48 gpu=Adreno (TM) 660" if mobile else (
        "timestamp_ns=1 bits=64 gpu=NVIDIA GeForce RTX 4070")
    head = f"# mode={mode} route={route} size={size} raster={size} elapsed_ns="
    if len(text) != 122 or not text[0].startswith(head) or not text[0].endswith(gpu):
        raise ValueError(f"Wrong size, route, GPU or length in {path.name}")
    rows = [{k: int(v) for k, v in row.items()} for row in csv.DictReader(text[1:])]
    if sum(r["ns"] for r in rows) != int(text[0][len(head):].split()[0]):
        raise ValueError(f"Elapsed time mismatch in {path.name}")
    for tick, row in enumerate(rows, 34):
        if (row["tick"] != tick or row["sequence"] != tick - 1 or row["dropped"] or
                min(row[k] for k in ("ns", "gpu_ns", "opaque_ns", "record_ns")) <= 0 or
                row["opaque_ns"] > row["gpu_ns"]):
            raise ValueError(f"Invalid tick {tick} in {path.name}")
    if mode != "original":
        log = path.with_suffix(".log").read_text(encoding="utf-8", errors="replace")
        snapshots = [s for s in log.splitlines() if s.startswith("Afterlight tick=")]
        sites = (0 if mode == "off" else 6228 if "adaptive" in arm else
                 28980 if "13" in arm else 7728)
        if len(snapshots) < 2:
            raise ValueError(f"Missing snapshots in {path.name}")
        for line in snapshots[:2]:
            if (f"mode={mode} route={route}" not in line or f"Sites:{sites} " not in line
                    or "Skipped:0 " not in line or "Fallback: " not in line):
                raise ValueError(f"Invalid renderer state in {path.name}")
            if not mobile:
                receiver = "lattice" if "lattice" in arm else arm.split("-")[1]
                if f"receiver={receiver} " not in line:
                    raise ValueError(f"Unexpected desktop receiver in {path.name}")
            tick, updates = map(int, re.search(r"tick=(\d+).*Updates:(\d+)", line).groups())
            expected = (tick - 1, tick)
            if mode == "off":
                expected = (0,)
            elif route == "idle" or mode == "lookup":
                expected = (1,)
            if updates not in expected:
                raise ValueError(f"Invalid update count at {tick} in {path.name}")
    return rows


def timing(mobile, route):
    modes = MOBILE if mobile else DESKTOP
    baseline = "off" if mobile else "off-spatial"
    folder = CACHE / ("gi-duo01" if mobile else "gi-adaptive-trial")
    trials = 2 if mobile else 3
    print(f"{folder.name} {route} {trials} mirrored rounds, 120 ticks per block")
    if mobile:
        print("Earlier spatial receiver. Round 2 was interrupted and resumed after hours.")
    halves = []
    for r in range(trials):
        for half in range(2):
            order = modes if (r + half) % 2 == 0 else modes[::-1]
            block = {}
            for slot, arm in enumerate(order, half * len(order)):
                path = folder / f"{route}-{r}-{slot}-{arm}.csv"
                block[arm] = read_block(path, route, arm, mobile)
            halves.append(block)
    print("Times in ms. Absolute host/GPU/opaque, paired host mean/P95, paired GPU/record and host trial means")
    for mode in modes:
        def values(arm, metric):
            return [row[metric] for half in halves for row in half[arm]]

        def pairs(metric):
            return [(b-a)/1e6 for a, b in zip(values(baseline, metric), values(mode, metric))]

        host = pairs("ns")
        stats = [statistics.fmean(values(mode, metric))/1e6 for metric in ("ns", "gpu_ns", "opaque_ns")]
        stats += [statistics.fmean(host), sorted(host)[(95*len(host)-1)//100],
                  statistics.fmean(pairs("gpu_ns")), statistics.fmean(pairs("record_ns"))]
        stats += [statistics.fmean(host[j:j+240]) for j in range(0, len(host), 240)]
        print(mode, *(f"{v:.5f}" for v in stats))


def captures():
    final = CACHE / "gi-adaptive-images"
    baseline = CACHE / "gi-images"
    audit(final / "tour-audit.log")
    sequences = {}
    for run in ("off", "shared", "shared-indirect", "audit", "live", "indirect"):
        root = baseline if run == "off" else final
        files = root / ("tour-" + run)
        seq = [sha256((files / f"{frame:03}.png").read_bytes()).digest()
               for frame in range(10, 373)]
        if any(a == b for a, b in zip(seq, seq[1:])) or seq[:3] != seq[-3:]:
            raise ValueError(f"Loop or adjacent hash mismatch in {run}")
        sequences[run] = seq
    if sequences["audit"] != sequences["shared"]:
        raise ValueError("Shadow audit changed the rendered image")
    for arm in ("shared", "shared-indirect"):
        if sha256((final / f"idle-{arm}/012.png").read_bytes()).digest() != sequences[arm][361-10]:
            raise ValueError(f"Return differs from idle in {arm}")
    print("Verified 6 x 363 PNGs, loop and return identity, no adjacent repeats. Audit matches shared.", flush=True)
    parts = runpy.run_path(str(HERE.parent / "gallery.py"))["parts"]
    boxes = [dict(name=name, center=center, size=size) for name, _, center, size in parts]
    subprocess.run(["go", "run", HERE / "main.go", HERE / "adaptive.go", "-adaptive", "-baseline", baseline,
                    "-final", final], input=json.dumps(boxes), text=True, check=True)


if __name__ == "__main__":
    timing(True, "tour")
    timing(False, "idle")
    timing(False, "tour")
    if "--timings-only" not in sys.argv:
        captures()
