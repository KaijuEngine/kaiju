"""Check shared-visibility captures and regenerate the paired report."""
import argparse
import csv
import math
import shutil
from collections import defaultdict
from itertools import product
from pathlib import Path
from statistics import median

import compare27 as base
from compare_area import VIEWS, passes
from compare_response import conditions_table

SCHEMA = {
    "SEDGE": "solver index distance level weight ref brightness error noise dark_leaks leak",
    "SSCORE": "solver scene view samples hits dark ref brightness error mae noise missing",
    "SWORK": "solver scene view bytes sites links traces shadows checks queries build_ms lamp_ms lookup_ms",
    "SHIDDEN": "solver samples hits ref brightness error mae",
    "SHYBRID": "solver hits fallback direct",
    "SHAREDWALL": "solver kind step good bad lit leak peak",
    "SHAREDSHADOW": "solver step hits ref brightness error mae blocked linear black bound drift",
    "SMOVE": "solver index step ref brightness error noise drift",
    "SCOLD": "solver bytes sites links allocated load_ms build_ms lamp_ms lookup_ms",
    "STIME": "solver run hits warm update discover query mean p95 p99 peak allocated energy",
    "SHAREDGPUSETUP": "solver hits bytes bvh load_ms discovery_ms bvh_ms capture_ms pack_ms init_ms teardown_ms submits",
    "SHAREDGPUPARITY": "solver frame rays cpu_blocked gpu_blocked different rescaled",
    "SHAREDGPURUN": "solver run warm mean p95 p99 peak",
    "SPAGE": "solver width frame hits total records pages fresh requested_bytes",
    "SRESIDENT": "hits sites bytes index_ms fill_ms brightness error",
    "SBLEND": "run mean p95 p99 peak",
    "STIER": "solver frame hits rejected records fine fresh pages classify_ms",
    "SSTREAM": "solver step sites changed bytes index_ms fill_ms total_ms energy",
    "SSTREAMCHECK": "solver step ref brightness error"
}

ORACLE = "axis8,axis32,axis128,axis512,axis1024,page1,page4,page16,page64".split(",")
WORLD = "sweep8,sweep32,sweep128,sweep512,flux8,flux24,flux124,flux64,leaf24".split(",")
PROJECT = "hybrid32,hybrid128,hybrid512,hybrid1024,brick2,brick8".split(",")
GUARD = ["safe64", "open64"]
FAST = ["sweep8", "flux8", "axis8"]
GPU = ["flux8", "flux24", "flux64", "safe64"]
TIER = ["tier8", "tier16"]
RUNS = [1, 2, 3]


def parse(folder, group):
    lines = (folder / (group + ".txt")).read_text().splitlines()
    base.require(lines and lines[-1] == "PASS", group)
    base.require(sum("DEVICE27," in s and ",4,36308,14," in s for s in lines) == 1, group)
    rows = defaultdict(list)
    for line in lines:
        tag, *data = line.rsplit(": ", 1)[-1].split(",")
        if not tag.startswith("S"):
            continue
        r = dict(group=group)
        for k, v in zip(SCHEMA[tag].split(), data, strict=True):
            if k not in ("solver", "scene", "view", "kind"):
                v = int(v) if v.lstrip("-").isdigit() else float(v)
                base.require(math.isfinite(v) and (v >= 0 or k == "distance" or k == "step" and v == -1), line)
            r[k] = v
        rows[tag].append(r)
    return rows


def analyze(folder):
    phone = folder.name == "android"
    raw = {}
    summary, controls, rates = [], [], []

    def read(group):
        raw[group] = parse(folder, group)
        return raw[group]

    adaptive = ["tier16"] if phone else TIER
    trials = dict(oracle=ORACLE, world=WORLD, project=PROJECT, guard=GUARD,
                  paired=GUARD + ["flux64", "axis1024", "page64"], adaptive=adaptive)
    if not phone:
        trials["adaptiverepeat"] = TIER + ["brick8"]
        trials["basis"] = ["basis16"]
    refs = {}
    for group, modes in trials.items():
        data = read(group)
        n = 8192 if group in ("paired", "adaptiverepeat") else 4096
        keys = [(m, *v) for m in modes for v in VIEWS]
        scores = base.unique(data["SSCORE"], "solver scene view", keys)
        work = base.unique(data["SWORK"], "solver scene view", keys)
        base.unique(data["SHIDDEN"], "solver", product(modes))
        for key in keys:
            r = scores[key]
            pair = (r["ref"], r["noise"], r["hits"])
            base.require(r["samples"] == n and r["ref"] > 0 and r["dark"] <= r["hits"], r)
            base.require(refs.setdefault((n, *key[1:]), pair) == pair, key)
        for m in modes:
            rr = [scores[(m, *v)] for v in VIEWS]
            worst = max(rr, key=lambda r: r["error"])
            main = work[m, "gallery", "gallery"]
            base.require(rr[0]["hits"] == 474, m)
            summary.append(dict(group=group, solver=m, samples=n,
                                passed=sum(map(passes, rr)), worst=worst["error"],
                                scene=worst["scene"], view=worst["view"],
                                dim=min(r["brightness"] for r in rr),
                                bright=max(r["brightness"] for r in rr),
                                gallery=rr[0]["error"], gallery_bytes=main["bytes"]))
    base.unique(raw["project"]["SHYBRID"], "solver", product(PROJECT[:4]))
    tests = dict(audit=WORLD + ORACLE + ["tight"], fixed=["hybrid128", "hybrid1024", "brick2", "brick8"],
                 repair=GUARD, adaptivecheck=adaptive)
    if not phone:
        tests["basischeck"] = ["basis16"]
    for group, modes in tests.items():
        data = read(group)
        rows = base.unique(data["SHAREDWALL"], "solver kind step", product(modes, ["screen", "geometry"], RUNS))
        shadow = base.unique(data["SHAREDSHADOW"], "solver step", product(modes, range(1, 5)))
        for m in modes:
            w = [r for r in rows.values() if r["solver"] == m]
            s = [shadow[m, j] for j in range(1, 5)]
            base.require(all(r["hits"] == 60 and r["ref"] > 0 for r in s), m)
            controls.append(dict(solver=m, lit_min=min(r["good"] for r in w),
                                 leaks=sum(r["bad"] for r in w), peak=max(r["peak"] for r in w),
                                 worst=max(r["error"] for r in s), passed=sum(map(passes, s)),
                                 **{k: max(r[k] for r in s) for k in ("linear", "black", "bound", "drift")}))
    move = read("motion")["SMOVE"]
    base.unique(move, "solver index", product(["flux8", "safe64", "axis1024"], range(10)))
    for r in move:
        base.require(r["step"] == (r["index"] % 9) * 15 and r["ref"] > 0, r)

    def rate(rows, modes, cpu=False):
        base.unique(rows, "solver run", product(modes, RUNS))
        for m in modes:
            rr = [r for r in rows if r["solver"] == m]
            for r in rr:
                base.require(r["peak"] >= r["p99"] >= r["p95"] and r["mean"] > 0, r)
                if cpu:
                    base.require(r["energy"] > 0 and
                                 abs(sum(r[k] for k in ("discover", "update", "query")) - r["mean"]) < .00001, r)
            rates.append(dict(group=rr[0]["group"], solver=m,
                              **{k: median(r[k] for r in rr) if k in rr[0] else ""
                                 for k in ("update", "discover", "query", "mean", "p95", "p99")},
                              peak=max(r["peak"] for r in rr)))

    for group, modes in dict(light=FAST, cut=FAST, high=["safe64", "flux24"], orbit=["safe64"]).items():
        data = read(group)
        base.unique(data["SCOLD"], "solver", product(modes))
        rate(data["STIME"], modes, True)
    for group in ["gpu", "reverse"]:
        data = read(group)
        base.unique(data["SHAREDGPUSETUP"], "solver", product(GPU))
        for r in data["SHAREDGPUSETUP"]:
            base.require(r["submits"] == 458 and r["hits"] == 474, r)
        base.unique(data["SHAREDGPUPARITY"], "solver frame", product(GPU, [29, 89]))
        for r in data["SHAREDGPUPARITY"]:
            base.require(0 < r["cpu_blocked"] < r["rays"] and 0 < r["gpu_blocked"] < r["rays"], r)
        rate(data["SHAREDGPURUN"], GPU)

    demand = read("pages")
    base.unique(demand["SPAGE"], "solver width frame", product(ORACLE[-4:], [320, 1280], range(6)))
    for r in demand["SPAGE"]:
        base.require(r["requested_bytes"] == r["fresh"] * 4096 and r["fresh"] <= r["pages"], r)
    primary, = demand["SRESIDENT"]
    base.require(primary["hits"] == 474 and primary["bytes"] == primary["sites"] * 32, primary)
    base.unique(demand["SBLEND"], "run", product(RUNS))
    base.unique(read("tier")["STIER"], "solver frame", product(TIER, range(6)))
    data = read("stream")
    base.unique(data["SSTREAMCHECK"], "solver step", product(["tier16"], range(-1, 120, 15)))
    stream = base.unique(data["SSTREAM"], "solver step", product(["tier16"], range(-1, 120)))
    for (_, i), r in stream.items():
        base.require(r["bytes"] == r["sites"] * 32 and r["energy"] > 0 and
                     r["changed"] in ([8] if i == -1 else [0, 4]), r)
    if phone:
        # The independent exact-depth control used the ADB shell for quality only.
        conditions_table(folder, [g for g in raw if g != "oracle"])
    else:
        base.unique(read("basiswall")["SEDGE"], "solver index", product(["basis16"], range(8)))
        edge = read("edge")["SEDGE"]
        base.unique(edge, "solver index", product(["tight", "safe64", "page64", "tier16", "refine"], range(8)))
        base.unique(read("dense")["SSCORE"], "solver view", product(["safe64", "tier16"], ["side"]))
        base.unique(read("panels")["SSCORE"], "solver view",
                    product(["sweep32", "flux8", "open64", "safe64", "tier16"], ["side", "jump"]))
    for key in SCHEMA:
        base.save(folder, key.lower(), [r for data in raw.values() for r in data.get(key, [])])
    base.save(folder, "shared", summary)
    base.save(folder, "rates", rates)
    base.save(folder, "controls", controls)
    print(folder, len(summary), "quality comparisons,", len(rates), "timing blocks")


def publish(folders, target):
    base.require([p.name for p in folders] == ["desktop", "android"], folders)
    target.mkdir(exist_ok=True, parents=True)

    def rows(p, name):
        with (p / (name + ".csv")).open(encoding="utf8", newline="") as f:
            return list(csv.DictReader(f))

    def save(name, data):
        with (target / ("shared-" + name + ".csv")).open("w", encoding="utf8", newline="") as f:
            writer = csv.DictWriter(f, fieldnames=data[0].keys(), lineterminator="\n")
            writer.writeheader()
            writer.writerows(data)

    for name in ("rates", "controls", "scold", "stime", "shybrid", "shidden", "sharedgpuparity",
                 "sharedgpusetup", "smove", "spage", "stier", "sblend", "sresident", "sstream", "sstreamcheck"):
        save(name.removeprefix("shared") if name.startswith("sharedgpu") else name[1:] if name.startswith("s") else name,
             [dict(device=p.name, **r) for p in folders for r in rows(p, name)])
    save("wall", [dict(device=p.name, **r) for p in folders for r in rows(p,"sharedwall")])
    save("shadow", [dict(device=p.name, **r) for p in folders for r in rows(p,"sharedshadow")])
    save("work", [dict(device=p.name, **r) for p in folders for r in rows(p, "swork") if r["view"] == "gallery"])
    save("edge", rows(folders[0], "sedge"))
    save("dense", [r for r in rows(folders[0], "sscore") if r["scene"] == "dense"])
    for p in folders:
        save(p.name, rows(p, "shared"))
    save("conditions", rows(folders[1], "conditions"))
    for view in ["side", "jump"]:
        shutil.copyfile(folders[0] / ("shared-" + view + ".png"), target / ("shared-" + view + ".png"))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folders", type=Path, nargs="+")
    parser.add_argument("--publish", type=Path, help="export compact evidence to this directory")
    args = parser.parse_args()
    for folder in args.folders:
        analyze(folder)
    if args.publish:
        publish(args.folders, args.publish)
