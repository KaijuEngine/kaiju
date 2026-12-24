"""Describe paired and same-mode interval variation. No correction of scored host time."""
import argparse
import json
import math
from pathlib import Path
import random
import statistics

import analyze_sustained as sustained


def block_means(laps, rng):
    n = len(laps)
    if n < 10:
        raise ValueError("Need at least two five-lap blocks")
    for _ in range(2000):
        total = 0
        for i in range(0, n, 5):
            start = rng.randrange(n)
            total += sum(laps[(start+j) % n] for j in range(min(5, n-i)))
        yield total/n


def arm(folder, name):
    host, data = sustained.read(folder, name)
    if data["gpu_repeated"] or data["gpu_skipped"] or data["pass_overflow"]:
        raise ValueError("No unambiguous sequence of GPU samples")
    # Discard the first boundary, without assuming the completed work matches
    # the current camera. Compare lap means only, never per-tick GPU deltas.
    rows = sustained.ROW.iter_unpack((folder / (name+".bin")).read_bytes())
    next(rows)
    gpu = [row[3] for row in rows]
    count = sustained.PERIOD

    def laps(times):
        return [sum(times[i:i+count])/(count*1e6) for i in range(0, len(times), count)]

    def placebo(gap):
        d = gap*count
        return sustained.stats([b-a for a,b in zip(host, host[d:])])

    h, g = laps(host), laps(gpu)
    corr = statistics.correlation(h, g) if min(statistics.pstdev(v) for v in (h,g)) > 0 else None
    return h, dict(laps=len(h), below_30=sum(t > 1000/30 for t in h),
                   adjacent_ms=placebo(1), half_run_ms=placebo(len(h)//2),
                   host_ms=data["host_ms"], first_ms=data["first_5min_ms"],
                   last_ms=data["last_5min_ms"], completed_gpu_ms=sustained.stats(gpu),
                   lap_mean_host_gpu_corr=corr, mean_host_ms=statistics.mean(h),
                   mean_gpu_ms=statistics.mean(g))


def replay(folder):
    score = sustained.analyze(folder)
    off, a = arm(folder, "off")
    on, b = arm(folder, "shared")
    rng = random.Random(381)
    first = list(block_means(off, rng))
    dist = sorted(y-x for x, y in zip(first, block_means(on, rng), strict=True))
    return dict(off=a, shared=b, paired_ms=score["paired_ms"], pose_ms=score["pose_mean_increment_ms"],
                independent_block_mean_ms=[dist[math.ceil(q*len(dist))-1] for q in (.025, .975)],
                all_lap_increment_ms=statistics.mean(on)-statistics.mean(off),
                completed_gpu_increment_ms=b["mean_gpu_ms"]-a["mean_gpu_ms"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    print(json.dumps(replay(parser.parse_args().folder), indent=2))
