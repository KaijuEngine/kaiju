"""Validate and summarize GI31 captures. Run with the output directory."""
import csv
import math
from pathlib import Path
import re
from statistics import mean, median
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from gi30.summary import android, desktop, read, report


def fields(line):
    return dict(re.findall(r"(\w+)=([^\s]+)", line))


def metrics(folder):
    for kind, reader, prefix, names in [
        ("Windows frame p95 p99 peak draw upload", lambda s: desktop(folder / s / "frames.csv"),
         "desk", ["base", "staged", "full", "mapped", "direct"]),
        ("Android paced p95 p99 peak request p95 p99 peak draw pipe",
         lambda s: android(folder / (s + ".log"), 31), "phone",
         ["phoneBase", "phoneStaged", "phoneFull", "phoneMapped", "phoneDirect", "legacy"]),
    ]:
        runs = [dict(reader(prefix + str(i))) for i in (1, 2, 3)]
        report(kind, runs)
        for name in names:
            if not ((folder / name).exists() or (folder / (name + ".log")).exists()):
                continue
            result = dict(reader(name))
            print(name, "mixed local crowd travel means ms")
            for stat in ([0, 4] if prefix == "desk" else [0, 4, 8]):
                print(*(round(result[b][stat], 3) for b in ("mixed", "local", "crowd", "travel")))
        if (folder / ("bracketA" if prefix == "desk" else "phoneBracketA.log")).exists():
            key = "bracket" if prefix == "desk" else "phoneBracket"
            for letter in "ABC":
                rows = dict(reader(key + letter))
                print(key+letter, "mixed travel", round(rows["mixed"][0], 3), round(rows["travel"][0], 3))
    report("Windows 640x400 single", [dict(desktop(folder / "large/frames.csv", 640))])


def curves(path):
    text = read(path)
    if "FAIL" in text or "PASS" not in text:
        raise ValueError(f"test failed or incomplete {path}")
    rows = [fields(line) for line in text.splitlines() if "curve=" in line]
    print(path.name, "cumulative ms / RGB MAE combined / indirect at 1 4 8 16 32")
    for name in ("base", "staged", "full", "mapped", "fast"):
        for view in ("combined", "motion", "cut", "gallery"):
            def series(field, mode="0"):
                data = [row for row in rows if (row["curve"], row["view"], row["mode"]) == (name, view, mode)]
                if [int(row["n"]) for row in data] != [1, 4, 8, 16, 32]:
                    raise ValueError(f"incomplete: {path} {name} {view} {mode}")
                return [round(float(r[field]) / (1000 if field.endswith("_us") else 1), 3) for r in data]
            print(name, view, series("total_us"), series("mae"), series("mae", "2"))


def cpu(path):
    text = read(path)
    backend = re.search(r"backend=(\w+)", text).group(1)
    if ("pure" in path.name) != (backend == "scalar"):
        raise ValueError(f"unexpected kernel {path} {backend}")
    print(path.name, backend, "visibility CPU split Vulkan ms")
    if "FAIL" in text or "PASS" not in text:
        raise ValueError("CPU verification incomplete")
    for name in ("room", "crowd", "gallery"):
        block = text.split("TestCPUVisibility/" + name, 1)[1].split("=== RUN", 1)[0]
        data = [fields(line) for line in block.splitlines() if "trial=" in line]
        if len(data) != 3:
            raise ValueError("missing CPU trials")
        print(name, *(round(median(float(row[k]) for row in data) / 1000, 3)
                      for k in ("visibility_us", "cpu_total_us", "split_total_us", "e30_us")))


def stats(values):
    v = sorted(values)
    return [round(x, 3) for x in (mean(v), v[math.ceil(.95*len(v))-1], v[math.ceil(.99*len(v))-1], v[-1])]


def windows(folder):
    frames, draw, upload = [], [], []
    heap, start, end = [], [], []
    with (folder / "long/sustain.csv").open() as source:
        for i, row in enumerate(csv.DictReader(source), 1):
            if int(row["index"]) != i:
                raise ValueError("missing frame")
            frames.append(int(row["frame_us"]) / 1000)
            draw.append(int(row["draw_us"]) / 1000)
            upload.append(int(row["upload_us"]) / 1000)
            sample = int(row["elapsed_us"]), int(row["heap_bytes"]), int(row["allocs"]), i
            if sample[0] <= 300000000:
                start.append(frames[-1])
            if sample[0] > 1500000000:
                end.append(frames[-1])
            if not heap or sample[2] != heap[-1][2]:
                heap.append(sample)
    if sample[0] < 1800000000:
        raise ValueError("Windows sustain interrupted")
    print("Windows frames", i, "duration us", sample[0], "frame, draw, upload", stats(frames), stats(draw), stats(upload))
    print("heap first max last", heap[0][1], max(h[1] for h in heap), heap[-1][1],
          "process allocs/frame", round((heap[-1][2]-heap[0][2])/(heap[-1][3]-1), 2))
    print("first / last 300 seconds", stats(start), stats(end))
    gpu = list(csv.reader(read(folder / "gpu.csv").splitlines()))
    for k, name in enumerate(("W","C","util","MHz","MiB"), 1):
        values = [float(row[k]) for row in gpu]
        print("board", name, len(values), min(values), round(mean(values), 2), max(values))


def phone(path):
    text = read(path).rsplit("benchmark interrupted", 1)[-1]
    bins = [fields(line) for line in text.splitlines() if "sustain bin=" in line]
    count = 0
    for i, row in enumerate(bins, 1):
        count += int(row["frames"])
        if i != int(row["bin"]) or int(row["total"]) != count:
            raise ValueError("missing Android bins")
    if not bins or int(bins[-1]["elapsed_ms"]) < 1800000 or f"benchmark complete frames={count}" not in text:
        raise ValueError("Android sustain interrupted")
    print("Android frames", count, "duration ms", bins[-1]["elapsed_ms"], "bins", len(bins))
    print(next(line.split("percentiles ")[1] for line in text.splitlines() if "sustain percentiles " in line))
    children = [fields(line) for line in text.splitlines() if "GI31 child count" in line]
    if len(children) > 1:
        children = children[1:]
        n = sum(int(r["count"]) for r in children)
        print("child samples", n, "mean draw and pipe ms",
              *(round(sum(int(r[k]) for r in children)/n/1000, 3) for k in ("draw_us", "pipe_us")))
        heaps = [int(r["heap_bytes"]) for r in children]
        print("child heap first max last", heaps[0], max(heaps), heaps[-1],
              "allocs/frame", round((int(children[-1]["allocs"]) - int(children[0]["allocs"])) / (n-int(children[0]["count"])), 2))
    sensors = Path(str(path)+".sensors")
    if sensors.exists():
        for k, pattern in [("SKIN", r"mValue=([.\d]+), mType=3"), ("RSS KiB", r"\b\d+\s+\d+\s+\d+\s+(\d+)\s+.*libgi31.so")]:
            vals = list(map(float, re.findall(pattern, read(sensors))))
            if vals:
                print(k, len(vals), vals[0], min(vals), median(vals), max(vals), vals[-1])
    for group in [bins, bins[:30], bins[-30:]]:
        for label in ["paced", "wall"]:
            total = sum(int(row["frames"]) for row in group)
            avg = sum(float(row[label+"_mean_ms"]) * int(row["frames"]) for row in group) / total
            print(label, "mean, median bin p95 p99, peak", round(avg, 3),
                  *(median(float(r[label+"_"+k+"_ms"]) for r in group) for k in ("p95","p99")),
                  max(float(r[label+"_max_ms"]) for r in group))
    for k in ("level","current_ua","voltage_mv","usb","temp_deci_c","thermal","activity_pss_kib"):
        values = [int(r[k]) for r in bins if r[k] != "na"]
        if values:
            print(k, values[0], min(values), median(values), max(values), values[-1])


if __name__ == "__main__":
    folder = Path(sys.argv[1])
    metrics(folder)
    for file in ["quality.log", "quality31.log"]:
        if (folder / file).exists():
            curves(folder / file)
    for file in ["cpu-native.log", "cpu-purego.log", "cpu31.log", "pure31.log"]:
        if (folder / file).exists():
            cpu(folder / file)
    if "--sustained" in sys.argv:
        windows(folder)
        phone(folder / "sustain.log")
