"""Offline independent Windows disjoint tour audit using bounded row chunks.

python -B tools/gi-production/verify/disjoint_sustain.py FOLDER [--launch LOG] [--build DIR]

FOLDER holds off/shared .log, .csv and .bin pairs from sustain.py. The binary
contains boundary samples. Elapsed intervals, not boundary rows, are paired.
GPU poll counts and common completed sequence differences are diagnostics.
"""
import argparse
from collections import Counter
import csv
import hashlib
import json
import math
from pathlib import Path
import re
import statistics
import struct

import numpy as np


PERIOD = 360
SPAN = 1_800_000_000_000
WINDOW = SPAN // 6
ROW = struct.Struct("<5Q")
CHUNK = 64  # complete laps
BUILDS = {
    "game.exe": "86548edef3814e7910e4c3585249c016d8bc6274fd754bd94d04fa706bf5a8ee",
    "game.dat": "0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174",
}


def check(ok, why):
    if not ok:
        raise ValueError(why)


def hash_file(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def identity(launch, build):
    if launch:
        markers = launch.read_text(encoding="utf-8-sig").splitlines()
        expected = [f"{k} {v}" for k, v in BUILDS.items()] + ["off finished", "shared finished"]
        check([s.strip() for s in markers if s.strip()] == expected, "launch hash or completion markers")
    if build:
        check({name:hash_file(build/name) for name in BUILDS} == BUILDS, "installed desktop build changed")
    return dict(launch_checked=bool(launch), build_checked=bool(build), expected=BUILDS)


def distribution(values, factor=1e6):
    # Exact nearest ranks from the observed integer nanoseconds. No per-row
    # Python objects are kept. Windows clock readings have many ties.
    counts = values if isinstance(values, Counter) else Counter(values)
    n = sum(counts.values())
    check(n > 0, "no observations")
    ranks = [("p50", 50), ("p95", 95), ("p99", 99), ("p999", 99.9)]
    out = dict(count=n, mean=sum(float(x)*k for x, k in counts.items()) / n / factor,
               min=float(min(counts))/factor, max=float(max(counts))/factor)
    seen = 0
    for x in sorted(counts):
        seen += counts[x]
        while ranks and seen >= math.ceil(n*ranks[0][1]/100):
            rank, _ = ranks.pop(0)
            out[rank] = float(x)/factor
        if not ranks:
            break
    return out


def add(counts, values):
    x, n = np.unique(values, return_counts=True)
    counts.update(dict(zip(x.tolist(), n.tolist(), strict=True)))


def telemetry(path):
    names = "seconds working_B peak_B private_B board_W gpu_C clock_MHz".split()
    with path.open(encoding="utf-8-sig") as stream:
        reader = csv.DictReader(stream, skipinitialspace=True)
        check(reader.fieldnames == names, "unexpected telemetry format")
        rows = []
        for row in reader:
            check(None not in row and all(s is not None for s in row.values()), "damaged telemetry row")
            values = {k:float(v) for k, v in row.items() if v.strip() not in ("", "[N/A]", "N/A")}
            check("seconds" in values and all(math.isfinite(v) and v >= 0 for v in values.values()),
                  "invalid telemetry")
            check(not rows or values["seconds"] > rows[-1]["seconds"], "reversed telemetry clock")
            check(values.get("peak_B", math.inf) >= values.get("working_B", 0), "inconsistent process peak")
            rows.append(values)
    samples = [r for r in rows if r["seconds"] >= 10]
    check(len(samples) >= 2, "missing telemetry")
    end = samples[-1]["seconds"]
    stats = dict(first_s=rows[0]["seconds"], last_s=end, samples=len(samples),
                 max_gap_s=max(b["seconds"]-a["seconds"] for a, b in zip(rows, rows[1:])))
    for k in names[1:]:
        values = [v[k] for v in samples if k in v]
        if not values:
            stats[k] = dict(samples=0)
            continue
        stats[k] = dict(samples=len(values), first=values[0], last=values[-1],
                        mean=statistics.mean(values), min=min(values), max=max(values))
        for field, mask in (("first_5min", lambda s: s <= 300), ("last_5min", lambda s: s >= end-300)):
            window = [r[k] for r in samples if k in r and mask(r["seconds"])]
            stats[k][field] = statistics.mean(window) if window else None
    return stats


def progress(path, mode, laps):
    lines = path.read_text(encoding="utf-8-sig").splitlines()
    shared = mode == "shared"
    if shared:
        check(lines.pop(0) == "temporal16 directions=168", "sampler or directions")
    marker = f"mode={mode} route=tour"
    faces = 276 if shared else 0
    for tick in (10, 60, 180):
        line = lines.pop(0)
        check(line.startswith(f"Afterlight tick={tick} {marker} receiver=adaptive GI={{Faces:{faces} ") and
              "Skipped:0 " in line and "Fallback: Donors:" in line, f"invalid state at tick {tick}")
        state = dict(re.findall(r"(\w+):(\d+)", line.split(" Applied:")[0]))
        for key, value in (("Sites", 6228), ("Lights", 1), ("Donors", 10048), ("Orders", 16)):
            check(int(state[key]) == (value if shared else 0), f"invalid {key}")
        check(int(state["Updates"]) in ({tick-1, tick} if shared else {0}), "warm update count")
    status = f"size=1280x720 faces={faces}"
    updates = 325 if shared else 0
    check(lines.pop(0) == f"start {marker} {status} updates={updates}", "start marker")
    stamps = {}
    for lap, line in zip(sorted({*range(0, laps, 100), laps}), lines, strict=True):
        tick = 361 + PERIOD*lap
        expected = f"tick={tick} ns=(\\d+) {status} updates={updates*(lap+1)}"
        match = re.fullmatch(expected, line)
        check(match, f"checkpoint mismatch at lap {lap}")
        stamps[lap] = int(match[1])
    return stamps


def sizes(path):
    rows, extra = divmod(path.stat().st_size, ROW.size)
    laps, partial = divmod(rows-1, PERIOD)
    check(extra == partial == 0 and laps > 0, f"incomplete record or lap for {path.name}")
    return laps


def load(stream, begin, count):
    stream.seek(begin*ROW.size)
    raw = stream.read((count+1)*ROW.size)
    check(len(raw) == (count+1)*ROW.size, "truncated record")
    return np.frombuffer(raw, dtype="<i8").reshape(-1,5)


def arm(folder, name):
    path = folder/(name+".bin")
    laps = sizes(path)
    stamps = progress(folder/(name+".log"), name, laps)
    check(stamps[laps]-stamps[0] >= SPAN, "short elapsed time")
    host, gpu, lag, jumps = (Counter() for _ in range(4))
    windows = {"first":Counter(), "last":Counter()}
    pose_sum = np.zeros(PERIOD, dtype=np.int64)
    lap_ns = np.zeros(laps, dtype=np.int64)
    h = hashlib.sha256()
    overflow = skipped = 0
    largest = (0, 0)
    with path.open("rb") as stream:
        for i in range(0, laps, CHUNK):
            n = min(laps-i, CHUNK)
            block = load(stream, i*PERIOD, n*PERIOD)
            h.update(memoryview(block[1:] if i else block))
            frame, at, seq, duration, drops = block.T
            dt, step = np.diff(at), np.diff(seq)
            check(frame[0] == 362+i*PERIOD and np.all(np.diff(frame)==1) and min(at[0], drops.min()) >= 0
                  and dt.min() > 0 and duration.min() > 0 and seq.min() > 0 and step.min() >= 0
                  and np.all(frame >= seq), f"discontinuity at {name} lap {i}")
            check(np.all(np.diff(duration)[step==0] == 0), "repeated sequence changed duration")
            for j in range(i, i+n+1):
                if j in stamps:
                    check(stamps[j] == at[(j-i)*PERIOD], f"checkpoint time at {j}")
            if i+n == laps:
                check(at[-1-PERIOD] < SPAN <= at[-1], "wrong final boundary")
            overflow += int(drops[1 if i else 0:].sum())
            skipped += int(np.maximum(0, step-1).sum())
            add(jumps, step)
            add(lag, frame[1:]-seq[1:])
            add(gpu, duration[1:][step>0])
            add(host, dt)
            local = int(dt.argmax())
            largest = max(largest, (int(dt[local]), i*PERIOD+local))
            times = dt.reshape(n, PERIOD)
            lap_ns[i:i+n] = times.sum(axis=1)
            pose_sum += times.sum(axis=0)
            add(windows["first"], times[at[PERIOD::PERIOD] <= WINDOW])
            add(windows["last"], times[stamps[laps]-at[:-1:PERIOD] <= WINDOW])
    check(not overflow and sizes(path)==laps and int(lap_ns.sum()) == stamps[laps]-stamps[0],
          "query overflow, file growth or elapsed mismatch")
    report = dict(laps=laps, seconds=int(lap_ns.sum())/1e9, checkpoints=len(stamps), sha256=h.hexdigest(),
                  host_ms=distribution(host), completed_gpu_ms=distribution(gpu), lag_rows=dict(lag),
                  repeated=jumps[0], skipped=skipped, sequence_steps=dict(jumps), pass_overflow=overflow,
                  intervals_over_30fps_budget=sum(v for k,v in host.items() if k*30>1e9),
                  host_hz=laps*PERIOD*1e9/int(lap_ns.sum()), laps_below_30=int((lap_ns>12_000_000_000).sum()),
                  first_5min_ms=distribution(windows["first"]), last_5min_ms=distribution(windows["last"]),
                  worst_lap_position_1based=[largest[1]//PERIOD+1,largest[1]%PERIOD+1],
                  lap_mean_ms=distribution(lap_ns.tolist(), PERIOD*1e6),
                  telemetry=telemetry(folder/(name+".csv")))
    return report, pose_sum/laps


def gpu_series(stream, offset, begin, length, max_lag):
    # Polls may repeat and the recorder can skip a completed sample. Read a
    # short overlap, keep the first observed advance, and compare IDs only
    # within this chunk of 360-aligned sequence numbers. The offset shifts
    # whole laps for end alignment. This does not assign GPU work to a pose.
    start = max(0, begin-max_lag)
    rows = load(stream, offset+start, begin+length-start)
    seq = rows[:,2]-offset
    low = 362+begin-max_lag
    keep = (np.diff(seq)>0) & (seq[1:]>low) & (seq[1:]<=low+length)
    return seq[1:][keep], rows[1:,3][keep]


def paired(folder, off, shared, tail):
    laps = min(off["laps"], shared["laps"])
    max_lag = max(max(s["lag_rows"]) for s in (off, shared))
    check(max_lag <= PERIOD, "more than a lap of GPU lag")
    offsets = [(s["laps"]-laps)*PERIOD if tail else 0 for s in (off, shared)]
    host, gpu, lap_means = Counter(), Counter(), Counter()
    exceeds = np.zeros(PERIOD, dtype=np.int64)
    relight = [Counter() for _ in range(3)]
    elapsed = [0, 0]
    observed = [0, 0]
    groups = []
    worst = None
    with (folder/"off.bin").open("rb") as f, (folder/"shared.bin").open("rb") as g:
        arms = list(zip((f, g), offsets))
        q, rem = divmod(laps, min(30, laps))
        cursor = 0
        for group in range(min(30, laps)):
            stop = cursor + q + int(group < rem)
            counts = Counter()
            for start in range(cursor, stop, CHUNK):
                begin = start*PERIOD
                length = min(CHUNK, stop-start)*PERIOD
                intervals, completed = [], []
                for i, (stream, shift) in enumerate(arms):
                    at = load(stream, shift+begin, length)[:,1]
                    elapsed[i] += int(at[-1]-at[0])
                    intervals.append(np.diff(at))
                    completed.append(gpu_series(stream, shift, begin, length, max_lag))
                    observed[i] += len(completed[-1][0])
                (u, a), (v, b) = completed
                _, left, right = np.intersect1d(u, v, assume_unique=True, return_indices=True)
                add(gpu, b[right]-a[left])
                delta = intervals[1]-intervals[0]
                add(counts, delta)
                local = int(delta.argmax())
                sample = (int(delta[local]), begin+local)
                if worst is None or sample[0] > worst[0]:
                    worst = sample
                matrix = delta.reshape(-1, PERIOD)
                add(lap_means, matrix.sum(axis=1))
                exceeds += (matrix>1_500_000).sum(axis=0)
                for j, hist in enumerate(relight):
                    add(hist, matrix[:,j])
            host.update(counts)
            groups.append(distribution(counts))
            cursor = stop
    check(cursor == laps and sum(host.values()) == laps*PERIOD, "unpaired host intervals")
    busiest = int(exceeds.argmax())
    skipped = [laps*PERIOD-count for count in observed]
    overlap = sum(gpu.values())
    check(max(observed) <= laps*PERIOD and 0 < overlap <= min(observed), "GPU sequence intersection")
    return dict(laps=laps, seconds=[x/1e9 for x in elapsed], host_ms=distribution(host),
                lap_mean_ms=distribution(lap_means, PERIOD*1e6), paired_gpu_ms=distribution(gpu),
                missing_gpu_ids=skipped, unmatched_gpu_ids=laps*PERIOD-overlap,
                over_1_5ms=int(exceeds.sum()), worst_index=worst[1],
                most_exceedances_position=busiest, most_exceedances_count=int(exceeds[busiest]),
                relight_positions_0_1_2_ms=[distribution(x) for x in relight],
                groups=len(groups),
                group_ranges_ms={k:[min(v[k] for v in groups), max(v[k] for v in groups)]
                                 for k in ("mean", "p95", "p99")})


def replay(folder, launch=None, build=None):
    report = dict(identity=identity(launch, build))
    stamps = {p:p.stat() for mode in ("off", "shared") for p in
              (folder/(mode+ext) for ext in (".bin", ".log", ".csv"))}
    report["off"], off = arm(folder, "off")
    report["shared"], shared = arm(folder, "shared")
    report["all_pose_ms"] = distribution((shared-off).tolist())
    for label, tail in (("leading", False), ("trailing", True)):
        report[label] = paired(folder, report["off"], report["shared"], tail)
    for path, before in stamps.items():
        after = path.stat()
        check((before.st_size, before.st_mtime_ns) == (after.st_size, after.st_mtime_ns), "changed during read")
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--launch", type=Path, help="sustain.py stdout including completion markers")
    parser.add_argument("--build", type=Path, help="Directory containing the disjoint game.exe and game.dat")
    args = parser.parse_args()
    print(json.dumps(replay(args.folder, args.launch, args.build), indent=2))
