"""Validate order and report medians of three GI30 runs at matched resolution."""
import csv
from pathlib import Path
import re
from statistics import mean, median
import sys

BLOCKS = ("still", "mixed", "local", "crowd", "travel", "gallery")
SCENES = (1, 1, 3, 2, 2, 0)
WARM, N = 32, 120


def read(path):
    blob = path.read_bytes()
    return blob.decode("utf-16" if blob.startswith(b"\xff\xfe") else "utf-8-sig")


def timing(values):
    v = sorted(values)
    return mean(v), v[113], v[118], v[-1]


def desktop(path, width=320):
    rows = list(csv.DictReader(read(path).splitlines()))
    if len(rows) != N * len(BLOCKS):
        raise ValueError(f"incomplete desktop capture {path}")
    for k, name in enumerate(BLOCKS):
        group = rows[k*N:(k+1)*N]
        for i, r in enumerate(group):
            if (r["block"], int(r["index"]), int(r["width"]), int(r["height"])) != (name, i, width, width*5//8):
                raise ValueError(f"unexpected desktop frame {r}")
        draw = [int(r["draw_us"])/1000 for r in group]
        frame = [int(r["frame_us"])/1000 for r in group]
        yield name, [*timing(frame), mean(draw), mean(int(r["upload_us"])/1000 for r in group)]
        if name in ("still", "gallery"):
            yield name+"-active", [mean(frame[:32]), mean(draw[:32])]
            yield name+"-cached", [mean(frame[32:]), mean(draw[32:])]


def android(path, version=30):
    # Android may pause at startup. Interrupted samples are never spliced.
    text = read(path).rsplit("benchmark interrupted", 1)[-1]
    if "benchmark complete" not in text:
        raise ValueError(f"incomplete Android trial {path}")
    rows = re.findall(rf"GI{version} frame=(\d+) scene=(\d+) draw_us=(\d+) pipe_us=(\d+)", text)
    size = WARM + N
    if [(int(i), int(scene)) for i, scene, *_ in rows] != [(i, SCENES[i//size]) for i in range(size*len(BLOCKS))]:
        raise ValueError(f"missing or unexpected renderer frames {path}")
    for k, name in enumerate(BLOCKS):
        lines = re.findall(r"benchmark "+name+r" (.*)", text)
        if len(lines) != 1:
            raise ValueError(f"missing or duplicate block {name}")
        values = dict(re.findall(r"(\w+)=([\d.]+)", lines[0]))
        group = rows[k*size+WARM:(k+1)*size]
        draw = [int(r[2])/1000 for r in group]
        stats = [float(values[f"{label}_{stat}_ms"]) for label in ("paced", "wall")
                 for stat in ("mean", "p95", "p99", "max")]
        yield name, [*stats, mean(draw), mean(int(r[3])/1000 for r in group)]
        if name in ("still", "gallery"):
            yield name+"-active", [mean(draw[:32])]
            yield name+"-cached", [mean(draw[32:])]


def report(label, trials):
    print(label)
    for name in trials[0]:
        print(name, *(round(median(v), 3) for v in zip(*(trial[name] for trial in trials))))


if __name__ == "__main__":
    folder = Path(sys.argv[1])
    report("Windows frame p95 p99 max draw upload", [
        dict(desktop(folder / f"desk{i}/frames.csv")) for i in (1, 2, 3)])
    if (folder / "large/frames.csv").exists():
        report("Windows 640x400 single trial", [dict(desktop(folder / "large/frames.csv", 640))])
    report("Android paced p95 p99 max request p95 p99 max draw pipe", [
        dict(android(folder / f"phone{i}.log")) for i in (1, 2, 3)])
