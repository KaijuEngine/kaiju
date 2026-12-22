"""Aggregate comparable E27 logs. Use Python 3.10+ and one device per invocation."""
import csv
import math
import statistics as stats
import sys
from pathlib import Path

import audit27

FIELDS = {
    "QUALITY27": "solver view step probes misses brightness error mae noise missing deficit excess reference",
    "BUILD27": "solver view cold bytes fresh direct resident edges dropped",
    "DRIVER27": "solver phase run cold warm first_fresh warm_fresh bytes alloc mean lookup checksum",
    "FRAME27": "solver phase run step ms fresh replay direct discovery light_discovery active edges bytes dropped",
    "STEP27": "solver step ms",
    "STOP27": "solver run step ms",
    "RESOLVE27": "view samples probes ms snapped_brightness snapped_error exact_brightness exact_error",
}
PHASES = ("stationary", "orbit", "relight")
VIEWS = ("gallery", "side", "high", "offaxis")
SAMPLES = {v: [64] for v in (*VIEWS, "orbit")}
SAMPLES.update(jump=[1, 4, 32], relight=range(15, 121, 15), **{"return": [1, 4, 64]})


def require(cond, msg):
    if not cond:
        raise ValueError(msg)


def read(paths):
    data = {k: [] for k in FIELDS}
    devices = set()
    for path in paths:
        lines = path.read_text(encoding="ascii").splitlines()
        require(lines and lines[-1] == "PASS", f"Incomplete log {path}")
        seen = False
        for line in lines:
            tag, *values = line.split(": ")[-1].split(",")
            if tag == "DEVICE27":
                devices.add(tuple(values))
                seen = True
            if tag not in FIELDS:
                continue
            row = dict(zip(FIELDS[tag].split(), values, strict=True))
            for key in row.keys() - {"solver", "phase", "view"}:
                v = float(row[key])
                require(math.isfinite(v) and v >= 0, f"Invalid {key} in {line}")
                row[key] = int(v) if v.is_integer() else v
            data[tag].append(row)
        require(seen, f"Missing configuration {path}")
    require(len(devices) == 1 and next(iter(devices))[3] == "4", f"Configuration mismatch {devices}")
    return data, next(iter(devices))


def save(folder, name, rows):
    if rows:
        with (folder / (name + ".csv")).open("w", newline="", encoding="utf8") as f:
            writer = csv.DictWriter(f, fieldnames=rows[0].keys(), lineterminator="\n")
            writer.writeheader()
            writer.writerows(rows)


def unique(rows, keys, expected):
    items = {tuple(r[k] for k in keys.split()): r for r in rows}
    require(len(rows) == len(items) and items.keys() == set(expected), f"Incomplete or duplicate {keys}")
    return items


def speed(data, name):
    out = {"solver": name}
    d = unique([r for r in data["DRIVER27"] if r["solver"] == name], "phase run",
               [(p, j) for p in PHASES for j in (1, 2, 3)])
    frames = [r for r in data["FRAME27"] if r["solver"] == name]
    unique(frames, "phase run step", [(*pair, k) for pair in d for k in range(1, 121)])
    for phase in PHASES:
        out[phase] = stats.median(d[phase, j]["mean"] for j in (1, 2, 3))
        trials = [sorted(r["ms"] for r in frames if r["phase"] == phase and r["run"] == j)
                  for j in (1, 2, 3)]
        for p in (95, 99):
            out[f"{phase}_p{p}"] = stats.median(t[math.ceil(1.2*p)-1] for t in trials)
        out[phase + "_max"] = max(t[-1] for t in trials)
    out["cold"] = stats.median(r["cold"] for r in d.values())
    out["start32"] = stats.median(r["cold"] + r["warm"] for r in d.values())
    out["alloc"] = max(r["alloc"] for r in d.values())
    out["bytes"] = max(r["bytes"] for r in frames + list(d.values()))
    out["first_fresh"] = stats.median(r["first_fresh"] for r in d.values())
    out["warm_fresh"] = stats.median(r["warm_fresh"] for r in d.values())
    for key in ("fresh", "direct", "edges", "replay"):
        out[key] = stats.mean(r[key] for r in frames if r["phase"] == "relight")
    out["lookup_ns"] = stats.median(d["relight", j]["lookup"] for j in (1, 2, 3))
    return out


def main(paths):
    folder = paths[0].parent
    data, device = read(paths)
    audit27.main(paths)
    with (folder / "audit-summary.csv").open() as f:
        audits = {r["solver"]: r for r in csv.DictReader(f)}
    for k in ("QUALITY27", "BUILD27", "DRIVER27", "FRAME27"):
        require({r["solver"] for r in data[k]} == audits.keys(), f"Mismatch {k}")
    for tag, rows in data.items():
        if tag != "FRAME27":
            save(folder, tag.lower(), rows)
    speeds = {name: speed(data, name) for name in audits}
    baseline = speeds["indexed"]
    refs = {}
    for name, row in speeds.items():
        q = unique([r for r in data["QUALITY27"] if r["solver"] == name], "view step",
                   [(v, step) for v, steps in SAMPLES.items() for step in steps])
        builds = unique([r for r in data["BUILD27"] if r["solver"] == name], "view", [(v,) for v in VIEWS])
        row["bytes"] = max(row["bytes"], *(b["bytes"] for b in builds.values()))
        for key, r in q.items():
            ref = (r["reference"], r["noise"], r["probes"])
            require(refs.setdefault(key, ref) == ref, f"Unmatched reference {name} {key}")
            require(r["reference"] > 0 and r["probes"] >= r["misses"] and
                    abs(r["error"]-r["missing"]-r["deficit"]-r["excess"]) < 1e-5, f"Bad quality {r}")
        for v in (*VIEWS, "orbit", "return"):
            row[v + "_error"] = q[v, 64]["error"]
        fixed = [r for (v, k), r in q.items() if k == 64 or (v, k) == ("jump", 32)]
        moving = [r["error"] for (v, _), r in q.items() if v == "relight"]
        row.update(gallery_brightness=q["gallery", 64]["brightness"],
                   worst_error=max(r["error"] for r in fixed),
                   dimmest=min(r["brightness"] for r in fixed),
                   brightest=max(r["brightness"] for r in fixed),
                   sweep=stats.mean(moving), sweep_max=max(moving),
                   jump1=q["jump", 1]["error"], jump4=q["jump", 4]["error"],
                   jump32=q["jump", 32]["error"], orbit_misses=q["orbit", 64]["misses"])
        saved = baseline["relight"] - row["relight"]
        rays = baseline["fresh"] - row["fresh"]
        row["time_payback"] = math.ceil(max(0, row["start32"]-baseline["start32"])/saved) if saved > 0 else ""
        row["ray_payback"] = math.ceil(max(0, row["warm_fresh"]-baseline["warm_fresh"])/rays) if rays > 0 else ""
        gates = dict(fresh_rays=row["fresh"] <= .2*baseline["fresh"], memory=row["bytes"] <= 16_000_000,
                     spatial=row["worst_error"] <= .15, brightness=row["dimmest"] >= .95 and row["brightest"] <= 1.05)
        if device[0] == "android":
            gates.update(idle=row["stationary"] <= .2, moving=row["relight"] <= 1.5)
        row["failed_checks"] = " ".join([k for k in gates if not gates[k]] + audits[name]["failed_checks"].split())
        print(device[0], name, round(row["relight"], 3), row["failed_checks"])
    save(folder, "results27", list(speeds.values()))
    for extra in ("repeat", "resolve", "sensitivity"):
        path = folder / (extra + ".txt")
        if not path.exists():
            continue
        aux, config = read([path])
        require(device == config, "Mismatched secondary log")
        if extra == "repeat":
            save(folder, "repeat27", [speed(aux, name) for name in dict.fromkeys(r["solver"] for r in aux["DRIVER27"])])
        else:
            samples = (1024,) if extra == "sensitivity" else (16, 128, 1024)
            unique(aux["RESOLVE27"], "view samples", [(v, n) for v in (*VIEWS, "orbit") for n in samples])
            save(folder, extra + "27", aux["RESOLVE27"])
            if extra == "sensitivity":
                save(folder, "sensitivity-fine27", aux["QUALITY27"])


if __name__ == "__main__":
    if len(sys.argv) == 1:
        raise SystemExit("Pass disjoint complete suite logs including indexed, one device per invocation.")
    main([Path(arg) for arg in sys.argv[1:]])
