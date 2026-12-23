"""Audit integrated-area runs and regenerate the paired evidence tables."""
import argparse
import csv
import math
import shutil
from collections import defaultdict
from itertools import product
from pathlib import Path
from statistics import median

import compare27 as base
from compare_response import conditions_table

SCHEMA = dict(
    time="solver kind run bytes build_alloc query_alloc build_ms first mean p95 p99 peak signal",
    cold="hits scene_bytes field_bytes load_ms setup_ms lighting_ms",
    score=("scene view kind solver hits dark ref brightness error mae noise missing "
           "rays shadows checks regions taps over mass bytes build_ms query_ms"),
    field="scene view hits triangles bytes walks samples build_ms",
    oracle="scene view walks samples ref noise brightness error top1 top4 top16 top64 median95 p95",
    audit="solver view hits lit ref estimate error_sum rgb_mae peak bound linear black",
    table=("scene view solver samples pitch hits donors bytes dark ref brightness error "
           "mae noise missing compile_ms solve_ms"),
    wall="kind solver step good bad lit leak peak",
    prep="solver samples hits donors bytes allocated build_ms",
    rate="solver run warm mean p95 p99 peak allocated signal",
    gpusetup=("solver hits samples donors buffer_bytes bvh_bytes load_ms hits_ms "
              "bvh_ms compile_ms pack_ms init_ms teardown_ms submits"),
    gpurun="solver run warm mean p95 p99 peak",
    gpuparity="solver frame ref estimate error_sum mae peak_diff",
    mask="solver candidates bytes build_ms",
    hidden="solver hits ref brightness error mae",
    motion="scene view solver step hits ref brightness error noise",
)

MODES = "area4,dir4,focus4,mix4,poly8,area16,dir16,focus16,mix16,poly64,area64,dir64,focus64,mix64,area256,dir256,focus256,mix256,poly512,area1024,dir1024,focus1024,mix1024".split(",")
LOW = "area4,dir4,focus4,mix4,poly8,dir16,mix16".split(",")
HIGH = "dir256,focus256,mix256,dir1024,focus1024,mix1024".split(",")
CHOICE = "full512 dir1024 mix1024 poly512".split()
LAYOUTS = "tiny,coarse,mid,medium,fine,unique".split(",")
CHECKED = "wide,guard,tight".split(",")
PLANES = "single partial overlap layers swapped dark divide screen lit cavity".split()
VIEWS = [(s, v) for s, names in [
    ("gallery", "gallery side high offaxis jump turn low upper"),
    ("pleats", "near far cross"), ("held", "front reverse relit"),
    ("fluted", "front reverse relit")] for v in names.split()]
BOTH = ["exact", "face"]
RUNS = [1, 2, 3]


def parse(folder, group):
    lines = (folder / (group + ".txt")).read_text().splitlines()
    base.require(lines and lines[-1] == "PASS", group)
    base.require(sum("DEVICE27," in line and ",4,36308,14," in line for line in lines) == 1, group)
    rows = defaultdict(list)
    for line in lines:
        tag, *data = line.rsplit(": ", 1)[-1].split(",")
        if not tag.startswith("AREA"):
            continue
        key = tag[4:].lower()
        row = dict(group=group)
        for k, v in zip(SCHEMA[key].split(), data, strict=True):
            if k not in ("solver", "kind", "view", "scene"):
                v = int(v) if v.lstrip("-").isdigit() else float(v)
                base.require(math.isfinite(v) and (v >= 0 or k == "step" and v == -1), line)
            row[k] = v
        rows[key].append(row)
    return rows


def passes(r):
    return r["error"] <= .15 and .95 <= r["brightness"] <= 1.05


def summarize(group, solver, kind, rows):
    worst = max(rows, key=lambda r: r["error"])
    lo, hi = (fn(r["brightness"] for r in rows) for fn in (min, max))
    return dict(group=group, solver=solver, kind=kind, views=len(rows),
                passed=sum(map(passes, rows)), gallery=rows[0]["error"],
                worst=worst["error"], scene=worst["scene"], view=worst["view"],
                dim=lo, bright=hi, noise_max=max(r["noise"] for r in rows))


def analyze(folder):
    phone = folder.name == "android"
    raw = {}
    summary, rates, controls = [], [], []

    def read(group):
        raw[group] = parse(folder, group)
        return raw[group]

    for group, modes in [("speed", LOW), ("high", ["mix256"])]:
        data = read(group)
        base.require(len(data["cold"]) == 1 and data["cold"][0]["hits"] == 474, group)
        base.unique(data["time"], "solver kind run", product(modes, BOTH, RUNS))

    def score(group, modes, frozen, n, samples):
        data = read(group)
        fields = base.unique(data["field"], "scene view", VIEWS)
        for r in fields.values():
            base.require((r["walks"], r["samples"]) == (n, samples), r)
        if group != "choice":
            ref = base.unique(data["oracle"], "scene view", VIEWS)
        pairs = [("exact", m) for m in modes] + [("face", m) for m in frozen]
        scores = base.unique(data["score"], "scene view kind solver",
                             [(*v, *p) for v in VIEWS for p in pairs])
        for p in pairs:
            rows = [scores[v + p] for v in VIEWS]
            for v, r in zip(VIEWS, rows):
                base.require(r["hits"] == fields[v]["hits"] and r["ref"] > 0, r)
                if group != "choice":
                    base.require(ref[v]["ref"] == r["ref"], r)
            summary.append(summarize(group, p[1], p[0], rows))

    score("quality", MODES, [m for m in MODES if m.endswith("1024") or m == "poly512"], 4096, 16)
    score("choice", CHOICE, CHOICE, 16384, 16)
    if not phone:
        for group in ["second", "rescore"]:
            score(group, HIGH, [], 8192, 128)
        for key in ("score", "oracle"):
            def values(group):
                return [{k: v for k, v in r.items() if k != "group" and not k.endswith("_ms")}
                        for r in raw[group][key]]
            base.require(values("second") == values("rescore"), key)
    for group, modes in [("audit", MODES), ("extended", ["full512"])]:
        tests = base.unique(read(group)["audit"], "solver view", product(modes, PLANES))
        for m in modes:
            rr = [tests[m, v] for v in PLANES]
            base.require(all(r["hits"] == 48 for r in rr), m)
            controls.append(dict(solver=m, bound=max(r["bound"] for r in rr),
                                 linear=max(r["linear"] for r in rr),
                                 black=max(r["black"] for r in rr),
                                 leak=max(r["estimate"] for r in rr if r["ref"] == 0),
                                 lit=tests[m, "lit"]["lit"], partial=tests[m, "partial"]["error_sum"]
                                 / tests[m, "partial"]["ref"]))

    for group, modes in [("table", LAYOUTS), ("cells", CHECKED)]:
        data = read(group)
        scores = base.unique(data["table"], "scene view solver",
                             [(*v, m) for v in VIEWS for m in modes])
        walls = base.unique(data["wall"], "solver kind step", product(modes, ["screen", "geometry"], RUNS))
        for m in modes:
            rows = [scores[v + (m,)] for v in VIEWS]
            for a, b in zip(rows, raw["quality"]["oracle"]):
                base.require(all(a[k] == b[k] for k in ("scene", "view", "ref")), a)
            summary.append(summarize(group, m, "live", rows))
            base.require(all(r["lit"] > 0 and r["good"] > 0 for r in walls.values()), m)

    steps = [(*v, 0) for v in VIEWS] + [(*VIEWS[0], i) for i in [*range(15, 121, 15), -1]]
    moving = CHECKED + ["unique"]
    tests = base.unique(read("motion")["motion"], "scene view step solver",
                        [(*v, m) for v in steps for m in moving])
    for m in moving:
        rows = [tests[v + (m,)] for v in steps]
        summary.append(summarize("motion", m, "second", rows[:17]))
        summary.append(summarize("motion", m, "lamp", rows[17:-1]))
        summary[-1]["view"] = str(max(rows[17:-1], key=lambda r: r["error"])["step"])
        base.require(rows[0]["error"] == rows[-1]["error"], m)

    for group, modes in [("rate", LAYOUTS), ("cost", CHECKED)]:
        data = read(group)
        base.unique(data["prep"], "solver", product(modes))
        base.unique(data["rate"], "solver run", product(modes, RUNS))

    for group in ["gpu", "shield", "reverse" if phone else "premask"]:
        modes = LAYOUTS if group == "gpu" else CHECKED + ["mask"]
        data = read(group)
        base.unique(data["gpurun"], "solver run", product(modes, RUNS))
        setup = base.unique(data["gpusetup"], "solver", product(modes))
        base.unique(data["gpuparity"], "solver frame", product(modes, [29, 89]))
        for r in setup.values():
            base.require(r["hits"] == 474 and r["submits"] == 458, r)
        for r in data["gpuparity"]:
            base.require(r["ref"] > 0 and r["estimate"] > 0, r)
        if group in ("shield", "reverse"):
            mask, = data["mask"]
            base.require(mask["candidates"] == setup["guard",]["donors"] * 120 and
                         mask["bytes"] == setup["mask",]["buffer_bytes"] - setup["guard",]["buffer_bytes"], mask)

    for key in ("time", "rate", "gpurun"):
        blocks = defaultdict(list)
        for data in raw.values():
            for r in data.get(key, []):
                blocks[r["group"], r["solver"], r.get("kind", "live")].append(r)
                base.require(r["peak"] >= r["p99"] >= r["p95"] and r["mean"] > 0, r)
        for (group, m, kind), rr in blocks.items():
            rates.append(dict(group=group, solver=m, kind=kind, path=key,
                              **{k: median(r[k] for r in rr) for k in ("mean", "p95", "p99")},
                              peak=max(r["peak"] for r in rr)))
    intervention = base.unique(read("hidden")["hidden"], "solver", product(moving))
    for r in intervention.values():
        base.require(r["hits"] == 144 and r["ref"] > 0, r)
    if phone:
        conditions_table(folder, raw.keys())
    for key in SCHEMA:
        base.save(folder, key, [r for data in raw.values() for r in data.get(key, [])])
    base.save(folder, "area", summary)
    base.save(folder, "rates", rates)
    base.save(folder, "controls", controls)
    print(folder, len(summary), "quality comparisons,", len(rates), "timing blocks")


def publish(folders, target):
    """Copy just the compact paired evidence into the milestone record."""
    base.require([p.name for p in folders] == ["desktop", "android"], folders)
    target.mkdir(exist_ok=True, parents=True)

    def rows(folder, name):
        with (folder / (name + ".csv")).open(encoding="utf8", newline="") as f:
            return list(csv.DictReader(f))

    def save(name, data):
        with (target / ("area-" + name + ".csv")).open("w", encoding="utf8", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=data[0].keys(), lineterminator="\n")
            writer.writeheader()
            writer.writerows(data)

    for name in ("rates", "prep", "controls", "wall", "gpusetup", "gpuparity", "mask",
                 "hidden", "oracle", "motion", "cold"):
        save(name, [dict(device=p.name, **r) for p in folders for r in rows(p, name)])
    save("work", [dict(device=p.name, **r) for p in folders for r in rows(p, "score")
                  if r["view"] == "gallery"])
    for p in folders:
        save(p.name, rows(p, "area"))
    save("conditions", rows(folders[1], "conditions"))
    shutil.copyfile(folders[0] / "area.png", target / "area.png")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folders", type=Path, nargs="+")
    parser.add_argument("--publish", type=Path, help="export compact evidence to this directory")
    args = parser.parse_args()
    for folder in args.folders:
        analyze(folder)
    if args.publish:
        publish(args.folders, args.publish)
