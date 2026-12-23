"""Check the ordered binary update records and summarize complete Afterlight tours."""
from array import array
import argparse
import csv
import hashlib
import json
import math
from pathlib import Path
import struct

ROW = struct.Struct("<5Q")
PERIOD = 360
FIVE = 300_000_000_000


def stats(values):
    ordered = sorted(values)
    def quantile(q):
        return ordered[math.ceil(len(ordered)*q)-1] / 1e6
    return dict(mean=sum(values)/len(values)/1e6, p50=quantile(.5),
                p95=quantile(.95), p99=quantile(.99), worst=quantile(1))


def read(folder, mode):
    path = folder / (mode+".bin")
    h = hashlib.sha256()
    ns = array("q")
    first, last = 0, 0
    previous = None
    repeated = skipped = dropped = 0
    with path.open("rb") as f:
        while data := f.read(ROW.size*65536):
            h.update(data)
            for frame, at, seq, gpu, overflow in ROW.iter_unpack(data):
                if not gpu or not seq:
                    raise ValueError(f"missing GPU timestamp at {frame}")
                if previous is not None:
                    if frame != previous[0]+1 or at <= previous[1] or seq < previous[2]:
                        raise ValueError(f"discontinuity at {frame}")
                    repeated += int(seq == previous[2])
                    skipped += max(0, seq-previous[2]-1)
                    ns.append(at-previous[1])
                    if len(ns)%PERIOD == 0 and at <= FIVE:
                        first = len(ns)
                previous = frame, at, seq
                dropped += overflow
    if not ns or len(ns)%PERIOD or sum(ns) < 6*FIVE:
        raise ValueError("partial route or short run")
    elapsed = 0
    for delta in reversed(ns):
        if elapsed+delta > FIVE:
            break
        elapsed += delta
        last += 1
    last -= last%PERIOD
    with (folder / (mode+".csv")).open() as f:
        samples = [row for row in csv.DictReader(f) if float(row["seconds"]) >= 10]
    telemetry = {}
    for key in ("working_B", "peak_B", "private_B", "board_W", "gpu_C", "clock_MHz",
                "battery_C", "thermal_status", "app_pss_KiB", "app_rss_KiB", "available_KiB"):
        values = [float(row[key]) for row in samples if row.get(key, "").strip() not in ("", "[N/A]", "N/A")]
        if values:
            telemetry[key] = dict(first=values[0], last=values[-1], max=max(values),
                                  mean=sum(values)/len(values), samples=len(values))
    return ns, dict(sha256=h.hexdigest(), frames=len(ns), seconds=sum(ns)/1e9,
                    gpu_repeated=repeated, gpu_skipped=skipped, pass_overflow=dropped,
                    over_33ms=sum(t > 1e9/30 for t in ns), host_ms=stats(ns),
                    first_5min_ms=stats(ns[:first]), last_5min_ms=stats(ns[-last:]),
                    telemetry=telemetry)


def analyze(folder):
    a, off = read(folder, "off")
    b, shared = read(folder, "shared")
    # Faster runs contain more laps. Pair complete laps from the beginning,
    # and compare all laps separately by averaging over each pose.
    paired = array("q", (y-x for x, y in zip(a, b)))
    def means(ns):
        return [sum(ns[k::PERIOD]) / (len(ns)//PERIOD) for k in range(PERIOD)]
    pose = [y-x for x, y in zip(means(a), means(b))]
    return dict(off=off, shared=shared, paired_frames=len(paired),
                paired_ms=stats(paired), pose_mean_increment_ms=stats(pose),
                difference_of_distributions_ms={key: shared["host_ms"][key]-off["host_ms"][key]
                                                 for key in off["host_ms"]})


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    args = parser.parse_args()
    print(json.dumps(analyze(args.folder), indent=2))
