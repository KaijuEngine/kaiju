"""Check all frame indices and report medians across three process launches."""
import csv
from pathlib import Path
import re
from statistics import mean, median
import sys

BLOCKS = ("still", "lights", "rigid", "deform", "mixed", "direct", "rebuild", "broad", "repeat")
WARM, COUNT = 32, 120


def read_text(path):
    raw = path.read_bytes()
    return raw.decode("utf-16" if raw.startswith(b"\xff\xfe") else "utf-8-sig")


def desktop(path):
    rows = list(csv.DictReader(read_text(path).splitlines()))
    if len(rows) != len(BLOCKS) * COUNT:
        raise ValueError(f"Incomplete desktop trace {path}")
    for i, name in enumerate(BLOCKS):
        group = rows[i * COUNT : (i + 1) * COUNT]
        if any(r["block"] != name or int(r["index"]) != j for j, r in enumerate(group)):
            raise ValueError(f"Unexpected frame order {path} {name}")
        times = [int(r["frame_us"]) / 1000 for r in group]
        yield name, [mean(times), sorted(times)[113], sorted(times)[118], *(
            mean(int(r[col]) for r in group) / 1000 for col in ("solve_us", "pack_us", "upload_us")
        ), mean(int(r["links"]) for r in group), int(group[0]["bytes"])]


def android(path):
    text = read_text(path)
    last = text.rfind("GI29 frame=0 ")
    if last < 0 or "benchmark complete" not in text[last:]:
        raise ValueError(f"Missing complete Android trial {path}")
    text = text[last:]
    frames = re.findall(r"GI29 frame=(\d+) flags=(\d+) solve_us=(\d+) vulkan_us=(\d+) pipe_us=(\d+) links=(\d+) bytes=(\d+)", text)
    size = WARM + COUNT
    if [int(f[0]) for f in frames] != list(range(len(BLOCKS) * size)):
        raise ValueError(f"Duplicate or missing renderer frames {path}")
    for i, name in enumerate(BLOCKS):
        data = re.search(r"benchmark " + name + r" wall_mean_ms=([\d.]+) wall_p95_ms=([\d.]+) paced_mean_ms=([\d.]+) paced_p95_ms=([\d.]+)", text)
        group = frames[i * size + WARM : (i + 1) * size]
        for j, row in enumerate(group):
            flags = (63, 191, 319, 575, 959, 959, 1983, 124 if j % 2 else 959, 959)[i]
            if int(row[1]) != flags or data is None:
                raise ValueError(f"Unexpected {name} block {path}")
        yield name, [*map(float, data.groups()), *(
            mean(int(r[k]) for r in group) / 1000 for k in (2, 3, 4)
        ), mean(int(r[5]) for r in group), int(group[0][6])]


def summarize(directory):
    for reader, columns, pattern in [
        (desktop, "frame p95 p99 solve pack upload links solver_bytes", "desk{}/frames.csv"),
        (android, "request p95 paced paced_p95 solve vulkan pipe links solver_bytes", "phone{}.log"),
    ]:
        trials = [dict(reader(directory / pattern.format(k))) for k in (1, 2, 3)]
        print(reader.__name__, columns)
        for name in BLOCKS:
            values = zip(*(trial[name] for trial in trials))
            print(name, *(round(median(col), 3) for col in values))


if __name__ == "__main__":
    summarize(Path(sys.argv[1]))
