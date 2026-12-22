"""Rebuild differential diagnostics next to each complete audit log.

From gilab, set KAIJU_GI_AUDIT=1 first. Capture both tests in the same log:
go test -count=1 -v -run '^TestMesh(Loss|Differential)Audit$' ./meshgi
python -B meshgi/audit24.py audit.txt android/audit.txt

first99 uses the signed fraction of a requested power change relative to
the final 16 warm-up updates. band3 requires three successive samples
within one percent of that step. An empty crossing is a failed response.
Other phases have no power-step target. MAE uses independent wall walks.
"""
import csv
import math
import sys
from collections import defaultdict
from pathlib import Path
from statistics import mean


PHASES = {"static": 96, "dim": 32, "restore": 32, "off": 16, "on": 64,
          "jump": 32, "return": 32, "sweep": 12, "blocked": 32, "clear": 64}
POWER = {"dim": (1, .25), "restore": (.25, 1), "off": (1, 0), "on": (0, 1)}
MEANS = ("reference estimate mae change ms sample_work direct transfer_edges "
         "changed_sources corrected regions rebuilt misses").split()


def save(path, data):
    with path.open("w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=list(data[0]))
        writer.writeheader()
        writer.writerows(data)


def phase_summary(solver, fresh, phase, target, rows):
    y = [r["estimate"] / target for r in rows]
    first99 = band = overshoot = ""
    if phase in POWER:
        start, end = POWER[phase]
        progress = [(v - start) / (end - start) for v in y]
        first99 = next((i + 1 for i, v in enumerate(progress) if v >= .99), "")
        band = next((i + 1 for i in range(len(rows) - 2)
                     if max(abs(v - 1) for v in progress[i:i+3]) <= .01), "")
        overshoot = max(0, max(progress) - 1)
    return dict(solver=solver, fresh=fresh, phase=phase, frames=len(rows), target=target,
                first99=first99, band3=band, overshoot=overshoot,
                first_warm_fraction=y[0], last_warm_fraction=y[-1],
                drift=y[-1] - y[0], peak_mae=max(r["mae"] for r in rows), end_mae=rows[-1]["mae"],
                **{k: mean(r[k] for r in rows) for k in MEANS})


def summaries(events, warm, solvers=("e23", "bypass", "e24")):
    groups = defaultdict(list)
    for row in events:
        for field in list(row)[2:]:
            cast = float if field in ("reference", "estimate", "mae", "change", "ms") else int
            row[field] = cast(row[field])
            if not math.isfinite(row[field]) or row[field] < 0:
                raise ValueError(f"Invalid {field} in {row}")
        if row["fresh"] + row["replay"] != 2048:
            raise ValueError(f"Hemisphere budget mismatch in {row}")
        if row["sample_work"] != 2048 + row["direct"] + row["discovery"] + row["light_discovery"]:
            raise ValueError(f"Sample work mismatch in {row}")
        groups[row["solver"], row["fresh"], row["phase"]].append(row)
    results = []
    for fresh in (256, 0):
        for solver in solvers:
            targets = [float(w["target"]) for w in warm
                       if w["solver"] == solver and int(w["fresh_budget"]) == fresh]
            if len(targets) != 5 or not min(targets) > 0 or max(targets) - min(targets) > 1e-6:
                raise ValueError(f"Inconsistent warm-up for {solver}, {fresh}: {targets}")
            run, crossings = [], []
            for phase, n in PHASES.items():
                rows = groups[solver, fresh, phase]
                if [r["step"] for r in rows] != list(range(1, n + 1)):
                    raise ValueError(f"Missing steps for {solver}, {fresh}, {phase}")
                control = groups["e23", 256, phase]
                if [r["reference"] for r in rows] != [r["reference"] for r in control]:
                    raise ValueError(f"Reference mismatch for {solver}, {fresh}, {phase}")
                result = phase_summary(solver, fresh, phase, targets[0], rows)
                results.append(result)
                run.extend(rows)
                if phase in ("off", "on"):
                    crossings.append(result["first99"])
            print(solver, fresh, "total sample work", sum(r["sample_work"] for r in run),
                  "transfer edges", sum(r["transfer_edges"] for r in run),
                  "MAE", round(mean(r["mae"] for r in run), 6),
                  "mean ms", round(mean(r["ms"] for r in run), 4), "off/on 99%", crossings)
    return results


def audit(path, extra=()):
    root = path.parent
    logs = path.read_text(encoding="utf-8-sig").splitlines()
    if "PASS" not in logs or any("--- FAIL:" in line for line in logs):
        raise ValueError(f"Incomplete log {path}")

    def rows(tag, headers, expected=None):
        cols = headers.split()
        result = [dict(zip(cols, line.split(tag + ",", 1)[1].split(","), strict=True))
                  for line in logs if ": " + tag + "," in line]
        if expected is not None and len(result) != expected:
            raise ValueError(f"Expected {expected} {tag} in {path}, found {len(result)}")
        return result

    bounce_modes = ("e22", "e23", "e24", *extra)
    wall_modes = ("e23", "bypass", "e24", *extra)
    hops = rows("HOP", "solver bounce reference camera_miss absent incompatible reached rescue "
                "projected substitution_error raw displayed pack_error", 5 * len(bounce_modes))
    instances = rows("AUDIT", "solver instance name hits missed reference camera_miss absent "
                     "incompatible reached rescue projected substitution_error first_link estimate")
    for solver in bounce_modes:
        layers = [r for r in hops if r["solver"] == solver]
        all_hits, = [r for r in instances if r["solver"] == solver and r["instance"] == "-1"]
        if [int(r["bounce"]) for r in layers] != [1, 2, 3, 4, 5]:
            raise ValueError(f"Incomplete bounces for {solver}")
        for src, dest in (("reference", "reference"), ("displayed", "estimate")):
            if not math.isclose(sum(float(r[src]) for r in layers), float(all_hits[dest]), abs_tol=1e-6):
                raise ValueError(f"Bounce sum mismatch for {solver} {src}")
        print(solver, "displayed / reference",
              [round(float(r["displayed"]) / float(r["reference"]), 4) for r in layers])
    refs = rows("STEPREF", "lamp_x panel_width panel_x reference noise", 14)
    warm = rows("STEPWARM", "solver phase fresh_budget fresh replay direct discovery light_discovery ms target",
                10 * len(wall_modes))
    events = rows("STEP24", "solver phase step fresh replay direct discovery light_discovery sample_work "
                  "edges transfer_edges changed_sources corrected regions rebuilt bytes invalidated misses "
                  "reference estimate mae change ms", 2 * len(wall_modes) * sum(PHASES.values()))
    by_phase = summaries(events, warm, wall_modes)
    save(root / "audit.csv", instances)
    save(root / "audit-bounces.csv", hops)
    save(root / "step-reference.csv", refs)
    save(root / "step-warm.csv", warm)
    save(root / "step.csv", events)
    save(root / "step-summary.csv", by_phase)


if __name__ == "__main__":
    for name in sys.argv[1:] or ["audit.txt"]:
        audit(Path(name))
