"""Validate both regional GI runs and publish the compact measurement record."""
import argparse
import csv
import math
import shutil
from collections import Counter, defaultdict
from itertools import product
from pathlib import Path
from statistics import median

from compare27 import require, save
from compare_response import conditions_table

FIELDS = {
    "RPAIR": "run orbit step direct_ns split_ns lit_ns",
    "RORIGINAL": "triangles bytes",
    "RIMPORT": "bytes build_ms write_ms",
    "RMESH": "triangles subtriangles mesh_bytes prepare_ms",
    "RUPLOAD": "upload_ns bytes",
    "RPIXELS": "step hits saturated parity",
    "RASTER": "run arm step elapsed_ns send_ns",
    "RCOUNT": "density sites bytes16 bytes32 bytes144",
    "RVERIFY": "scene view width policy level blocked weight hits lit dark leaks leak ref brightness error mae noise vs_exact",
    "RBLACK": "width policy level blocked weight hits lit ref estimate absolute mae",
    "RAUDIT": "scene view policy codec words blocked miss fine lit dark leaks leak ref brightness error mae noise linear black bound",
    "SSCORE": "solver scene view samples hits black ref brightness error mae noise missing",
    "RWORK": "scene view rays sites bytes16 bytes32 bytes144 direct clear diagnostic_ms",
    "RHIDDEN": "solver rays brightness error",
    "RINIT": "rays limit records packed valid scratch supply setup_ms",
    "RCOLD": "rays limit step turn screen invalidated hits blocked absent filled resident direct invalidate_ms discover_ms refill_ms decode_ms total_ms energy",
    "RCHECK": "rays limit step hits ref brightness error mae noise missing",
    "RBUILD": "records pages rays direct packed file_bytes mesh_ms build_ms write_ms",
    "RSETUP": "mode slots buffer_bytes input_bytes hit_bytes page_pool_bytes setup_ms",
    "RCUT": "mode frame accepted sites pages loads evictions absent discover_ms classify_ms io_ms copy_ms resolve_ms energy retained parity",
    "RGPU": "mode phase run first cpu mean p95 p99 peak allocated",
    "RGAIN": "scene parents fine disconnected fixed_bytes escaped_bytes ideal_bytes index_ms",
    "RESCUE": "scene view hits replacements clear",
    "RMASK": "steps rejected"
}

QUALITY = dict(SSCORE=144, RWORK=18, RHIDDEN=8)
GROUPS = {
    "source": dict(RVERIFY=210), "quality": QUALITY,
    "gpu": dict(RBUILD=1, RSETUP=2, RCUT=10, RGPU=12),
    "black": dict(RBLACK=10), "check": dict(RVERIFY=48),
    "cold": dict(RINIT=4, RCOLD=250, RCHECK=34), "audit": dict(RAUDIT=144),
    "motion": dict(SSCORE=80, RWORK=10), "near": dict(RAUDIT=32),
    "matched": dict(RMASK=1, SSCORE=8),
    "staged": dict(RBUILD=1, RSETUP=3, RCUT=15, RGPU=18),
    "gain": dict(RGAIN=4, RESCUE=17, SSCORE=119),
}
EXTRA = {"import": dict(RIMPORT=1), "counts": dict(RCOUNT=10), "deep": QUALITY}
TEXT = "scene view policy mode phase solver codec blocked_bool clear".split()


def read(folder, device, group, expected, tables):
    lines = (folder / (group + ".txt")).read_text(encoding="ascii").splitlines()
    require(lines[-1] == "PASS", group)
    found = Counter()
    host = "windows,amd64" if device == "desktop" else "android,arm64"
    require(sum("DEVICE27," + host in row and ",4,36308,14," in row for row in lines) == 1, group)
    for line in lines:
        payload = line.split(": ")[-1]
        if payload.startswith("RCOUNT "):
            payload = payload.replace(" ", ",")
        tag, *values = payload.split(",")
        if tag not in FIELDS:
            continue
        row = dict(device=device, group=group)
        for k, x in zip(FIELDS[tag].split(), values, strict=True):
            if k in TEXT or (tag == "RAUDIT" and k == "blocked"):
                row[k] = x
            else:
                require(math.isfinite(float(x)), line)
                row[k] = float(x) if "." in x or "e" in x else int(x)
        found[tag] += 1
        tables[tag].append(row)
    require(found == expected, (group, found))


def passes(r):
    return r["error"] <= .15 and .95 <= r["brightness"] <= 1.05


def summarize(tables):
    scores = defaultdict(list)
    for r in tables["SSCORE"]:
        if r["view"] != "dark":
            scores[r["device"], r["group"], r["solver"]].append(r)
    for (device, group, solver), rows in scores.items():
        count = {"motion": 10, "matched": 8, "display": 3, "pairs": 3}.get(group, 17)
        require(len({(r["scene"], r["view"]) for r in rows}) == len(rows) == count, solver)
        if group == "motion":
            require(rows[0]["brightness"] == rows[-1]["brightness"] and
                    rows[0]["error"] == rows[-1]["error"], solver)
        worst = max(rows, key=lambda r: r["error"])
        yield dict(device=device, group=group, solver=solver, views=len(rows),
                   passed=sum(map(passes, rows)), worst=worst["error"],
                   scene=worst["scene"], view=worst["view"],
                   dim=min(r["brightness"] for r in rows),
                   bright=max(r["brightness"] for r in rows),
                   primary=rows[0]["error"])


def timings(tables):
    rates = defaultdict(list)
    for r in tables["RGPU"]:
        rates[r["device"], r["group"], r["mode"], r["phase"]].append(r)
    require(len(rates) == 20, "missing GPU blocks")
    for (device, group, mode, phase), rows in rates.items():
        require(sorted(r["run"] for r in rows) == [1, 2, 3], rows)
        yield dict(device=device, group=group, mode=mode, phase=phase,
                   **{k: median(r[k] for r in rows) for k in ["cpu", "mean", "p95", "p99"]},
                   peak=max(r["peak"] for r in rows), allocated=max(r["allocated"] for r in rows))


def verify(tables):
    cuts = {}
    for r in tables["RCUT"]:
        k = r["device"], r["group"], r["mode"], r["frame"]
        require(k not in cuts and r["parity"] < .002, k)
        cuts[k] = r
    for device in ("desktop", "android"):
        for j in range(5):
            a = cuts[device, "staged", "full", j]
            b = cuts[device, "staged", "staged", j]
            require(abs(a["energy"]/b["energy"] - 1) < .001, (a, b))
            require(a["absent"] == b["absent"] == 0, (a, b))
        for rays in (16, 128):
            trace = [r for r in tables["RCOLD"] if r["device"] == device and
                     r["rays"] == rays and r["limit"] == 4]
            require([r["step"] for r in trace] == list(range(1, 125)), device)
            require([r["step"] for r in trace if r["invalidated"]] == [61, 81], device)
            require(all(r["filled"] <= 4 for r in trace), device)
    for r in tables["RAUDIT"]:
        require(r["linear"] <= 1e-5 and r["black"] == 0 and r["bound"] <= 1e-5, r)
        if r["scene"] == "divider" and r["policy"] == "split":
            require(r["leaks"] == 0, r)


def raster(rows):
    means = {}
    for run, arm in product(range(3), range(4)):
        block = [r for r in rows if (r["run"], r["arm"]) == (run, arm)]
        require([r["step"] for r in block] == list(range(120)), (run, arm))
        times = sorted(r["elapsed_ns"] / 1e6 for r in block)
        avg = means[run, arm] = sum(times) / len(times)
        yield dict(run=run, phase="move" if arm < 2 else "orbit", gi=arm % 2,
                   mean=avg, p95=times[113], p99=times[118], peak=times[-1],
                   delta_ms=avg-means[run, arm-arm % 2])


def paired(rows):
    for run, orbit in product(range(3), range(2)):
        block = [r for r in rows if (r["run"], r["orbit"]) == (run, orbit)]
        require([r["step"] for r in block] == list(range(120)), (run, orbit))
        mean = {}
        for key in ("direct_ns", "split_ns", "lit_ns"):
            times = sorted(r[key] / 1e6 for r in block)
            mean[key] = sum(times)/120
            yield dict(run=run, phase="orbit" if orbit else "move", arm=key[:-3],
                       mean=mean[key], p95=times[113], p99=times[118], peak=times[-1],
                       delta_ms=mean[key]-mean["direct_ns"])


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("root", type=Path)
    cli.add_argument("--publish", type=Path, required=True)
    args = cli.parse_args()
    args.publish.mkdir(parents=True, exist_ok=True)
    tables = defaultdict(list)
    has_pairs = (args.root / "android/pairs.txt").is_file()
    for device in ("desktop", "android"):
        groups = dict(GROUPS)
        if device == "desktop":
            groups.update(EXTRA)
        else:
            groups["display"] = dict(RMESH=1, RUPLOAD=1, RPIXELS=3, SSCORE=6, RASTER=1440)
            if has_pairs:
                groups["pairs"] = dict(RMESH=1, RUPLOAD=1, RPIXELS=3, SSCORE=6, RPAIR=720, RORIGINAL=1)
        for group, expected in groups.items():
            read(args.root / device, device, group, expected, tables)
    verify(tables)
    tables["summary"] = list(summarize(tables))
    tables["rates"] = list(timings(tables))
    tables["raster_blocks"] = list(raster(tables.pop("RASTER")))
    if has_pairs:
        tables["paired"] = list(paired(tables.pop("RPAIR")))
    conditions_table(args.root / "android", list(GROUPS) + ["display"] + (["pairs"] if has_pairs else []))
    for name in ("direct", "indirect", "lit", "reverse", "moved"):
        shutil.copyfile(args.root / "android/display" / (name + ".png"),
                        args.publish / ("regional-" + name + ".png"))
    with (args.root / "android/conditions.csv").open() as f:
        tables["conditions"] = list(csv.DictReader(f))
    for tag, rows in tables.items():
        save(args.publish, "regional-" + tag.lower(), rows)
    for mode, frame in product(("full", "stream"), (0, 3)):
        name = f"regional-{mode}-{frame}.png"
        shutil.copyfile(args.root / "android/staged" / name, args.publish / name)


if __name__ == "__main__":
    main()
