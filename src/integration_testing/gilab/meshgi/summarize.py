"""Run beside matched.txt, scale.txt, area.txt and gallery.txt."""
import csv
import math
from collections import defaultdict
from statistics import mean


def save(name, rows):
    with open(name + ".csv", "w", newline="") as output:
        writer = csv.DictWriter(output, fieldnames=rows[0])
        writer.writeheader()
        writer.writerows(rows)


def extract(name, tag, fields, output=None):
    rows = []
    with open(name + ".txt") as source:
        for line in source:
            if tag + "," in line:
                values = line.split(tag + ",", 1)[1].strip().split(",")
                rows.append(dict(zip(fields.split(), values, strict=True)))
    save(output or name, rows)
    return rows


def averages(rows, keys):
    return {key: round(mean(float(r[key]) for r in rows), 9) for key in keys.split()}


def times(rows):
    ms = sorted(float(r["ms"]) for r in rows)
    result = {"mean": round(mean(ms), 9)}
    for p in (50, 95, 99, 100):
        result[f"p{p}"] = ms[math.ceil(len(rows) * p / 100) - 1]
    return result


# Experiment 20 fixed thresholds from the archived settling.csv.
TARGETS = {
    "Flashlight": dict(crossing=.0014076579, forward=.002310268,
                       reverse=.0017706186, shutter=.0023322022),
    "Two rooms": dict(crossing=.0045199724, forward=.0027942013,
                      reverse=.0044921272, shutter=.0030949839),
}


def compare():
    rows = extract("matched", "MESH", "scene path solver step fresh replay direct "
                   "resident active bytes dropped parents edges far invalid misses probes mae change ms")
    groups = defaultdict(list)
    for row in rows:
        groups[row["scene"], row["path"], int(row["step"])].append(row)
    assert len(groups) == 1216
    for group in groups.values():
        assert len(group) == 3
        assert {r["solver"] for r in group} == {"visibility", "sparse", "flat"}
        assert len({(r["fresh"], r["replay"]) for r in group}) == 1

    summary, settling = [], []
    for solver in ("visibility", "sparse", "flat"):
        run = [r for r in rows if r["solver"] == solver]
        for start, end in [(1, 32), (33, 48), (33, 128), (48, 48), (128, 128)]:
            part = [r for r in run if start <= int(r["step"]) <= end]
            result = dict(solver=solver, start=start, end=end, n=len(part))
            result.update(averages(part, "mae fresh replay direct resident active bytes dropped "
                                   "parents edges far invalid misses probes"))
            result.update(averages([r for r in part if r["step"] != "1"], "change"))
            summary.append({**result, **times(part)})
        for scene, targets in TARGETS.items():
            for path, target in targets.items():
                err = [float(r["mae"]) for r in run if r["scene"] == scene
                       and r["path"] == path and int(r["step"]) > 32]
                assert len(err) == 96
                first = next((i+1 for i in range(94) if max(err[i:i+3]) <= target), None)
                stays = next((i+1 for i in range(96) if max(err[i:]) <= target), None)
                settling.append(dict(scene=scene, path=path, solver=solver, target=target,
                                     first=first, stays=stays, step16=err[15], step96=err[-1]))
    save("summary", summary)
    save("settling", settling)


def scale():
    fields = ("label triangles instances geometry build step bytes pages resident active parents "
              "edges far fresh replay direct discovery visible misses dropped evicted invalid delta "
              "missing discover trace lighting ms")
    rows = extract("scale", "SCALE", fields)
    assert len(rows) == 7 * 161 + 3 * 256
    area = extract("area", "SCALE", fields)
    assert len(area) == 8 * 64
    extract("area", "WALL", "label step estimate baseline", "wall")
    gallery = extract("gallery", "SCALE", fields)
    assert len(gallery) == 448
    quality = extract("gallery", "QUALITY", "label step hits missed mae reference estimate noise", "quality")
    rigid = extract("gallery", "RIGID", "step refit active direct indirect", "rigid")
    assert len(quality) == 11 and len(rigid) == 64
    groups = defaultdict(list)
    for row in rows + gallery + area:
        groups[row["label"], row["triangles"], row["instances"]].append(row)
    summary = []
    for (label, tris, n), group in groups.items():
        result = dict(label=label, tris=tris, n=n, count=len(group))
        result.update(averages(group, "geometry build bytes pages resident active parents edges far fresh "
                               "replay direct discovery visible misses dropped evicted invalid delta "
                               "missing discover trace lighting"))
        summary.append({**result, **times(group)})
    save("scaling", summary)


if __name__ == "__main__":
    compare()
    scale()
