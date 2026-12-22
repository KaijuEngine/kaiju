"""Rebuild E26 audits or paired full-update profile tables beside each log.

From gilab, set KAIJU_GI_AUDIT=1 and KAIJU_GI_INDEXED=1 before capturing:
go test -count=1 -v -run '^TestMesh(Loss|Differential|Selective|Indexed)Audit$' ./meshgi
go test -run '^$' -bench '^BenchmarkIndexedRefit$' -benchmem -count=3 -benchtime=256x ./meshgi
python -B meshgi/audit26.py audit.txt android/audit.txt
python -B meshgi/audit26.py --profile profile.txt android/profile.txt

INDEX26 is a paired correctness run. For timing use BenchmarkIndexedRefit:
each iteration measures a placement change and update including maintenance.
"""
import argparse
import csv
import math
from pathlib import Path
from statistics import mean, median

from audit24 import audit, save
from audit25 import panel_audit, PHASES


SCENES = ("sentry", "local", "wide")
MODES = ("e25", "e26")
FIELDS = ("solver phase step slots checks camera index_bytes fallback bytes invalidated "
          "fresh replay direct discovery light_discovery retained removed prepare_ms trace_ms "
          "gather_ms ms").split()
METRICS = ("ns/op init-ms warm-ms prepare-us/op trace-us/op gather-us/op index-B lighting-B "
           "slots/op checks/op camera/op fallback/op invalid/op fresh/op replay/op direct/op "
           "edges/op retained-% B/op allocs/op").split()


def validate(row, fields):
    for k in fields:
        if not math.isfinite(row[k]) or row[k] < 0:
            raise ValueError(f"Invalid {k} in {row}")


def check_paired(a, b, same):
    for k in same:
        if a[k] != b[k]:
            raise ValueError(f"Unmatched {k}: {a} vs {b}")


def check_audit_controls(root):
    # These CSVs were regenerated from the same log by audit24 and audit25.
    # The wall steps include both 256 fresh rays and pure replay. Only the
    # panel sequence changes geometry, so permit its visibility work to vary.
    for name in ("audit", "audit-bounces", "step", "panel"):
        with (root / (name + ".csv")).open(newline="") as f:
            rows = list(csv.DictReader(f))
        a, b = ([r for r in rows if r["solver"] == mode] for mode in MODES)
        skip = {"solver", "bytes", "ms"}
        if name == "panel":
            skip.update(("direct", "discovery"))
        for x, y in zip(a, b, strict=True):
            check_paired(x, y, x.keys() - skip)
        print(name, len(a), "matching E25/E26 rows")


def indexed_audit(path):
    rows = []
    for line in path.read_text(encoding="utf-8-sig").splitlines():
        if ": INDEX26," not in line:
            continue
        r = dict(zip(FIELDS, line.split(": INDEX26,", 1)[1].split(","), strict=True))
        for k in FIELDS[2:]:
            r[k] = float(r[k]) if k in FIELDS[-4:] else int(r[k])
        validate(r, FIELDS[2:])
        if r["camera"] != r["discovery"] or r["checks"] > r["slots"]:
            raise ValueError(f"Incorrect visibility accounting in {r}")
        rows.append(r)

    phases = PHASES | dict.fromkeys(SCENES, 64)
    if len(rows) != len(MODES) * sum(phases.values()):
        raise ValueError(f"Incomplete INDEX26 row count in {path}")
    summaries = []
    for phase, n in phases.items():
        pair = []
        for solver in MODES:
            group = [r for r in rows if (r["phase"], r["solver"]) == (phase, solver)]
            if [r["step"] for r in group] != list(range(n)):
                raise ValueError(f"Incomplete {solver} {phase}")
            pair.append(group)
            metrics = {k: mean(r[k] for r in group) for k in FIELDS[3:]}
            summaries.append(dict(solver=solver, phase=phase, frames=n, **metrics))
        for a, b in zip(*pair, strict=True):
            check_paired(a, b, ("slots", "invalidated", "fresh", "replay", "light_discovery",
                                "retained", "removed"))
            if (a["checks"] != a["slots"] or a["index_bytes"] or not b["index_bytes"]
                    or b["bytes"] != a["bytes"] + b["index_bytes"]):
                raise ValueError(f"Incorrect baseline or memory accounting: {a} vs {b}")
        control = summaries[-2]
        for row in summaries[-2:]:
            for k in ("checks", "camera", "direct"):
                row[k + "_saved"] = 1 - row[k] / control[k] if control[k] else ""
        indexed = summaries[-1]
        print(phase, *(f"{k} saved {indexed[k + '_saved']:.1%}"
                       for k in ("checks", "camera", "direct") if control[k]))
    save(path.parent / "indexed.csv", rows)
    save(path.parent / "indexed-summary.csv", summaries)


def profile(path):
    lines = path.read_text(encoding="utf-8-sig").splitlines()
    if "PASS" not in lines or any("--- FAIL:" in line for line in lines):
        raise ValueError(f"Incomplete profile in {path}")
    rows = []
    for line in lines:
        cols = line.split()
        if len(cols) < 2 or not cols[0].startswith("BenchmarkIndexedRefit/"):
            continue
        _, scene, solver = cols[0].split("/")
        solver = solver.split("-")[0]
        metrics = dict(zip(cols[3::2], map(float, cols[2::2]), strict=True))
        if (scene not in SCENES or solver not in MODES or set(metrics) != set(METRICS)
                or int(cols[1]) <= 0):
            raise ValueError(f"Unexpected refit benchmark row: {line}")
        validate(metrics, METRICS)
        rows.append(dict(scene=scene, solver=solver, iterations=int(cols[1]), **metrics))

    if len({r["iterations"] for r in rows}) != 1:
        raise ValueError(f"Use the same fixed iteration count on all refits in {path}")
    summaries = []
    for scene in SCENES:
        pair = []
        for solver in MODES:
            group = [r for r in rows if (r["scene"], r["solver"]) == (scene, solver)]
            if not group or len(group) * len(MODES) * len(SCENES) != len(rows):
                raise ValueError(f"Missing or unequal profile repeats for {scene} {solver}")
            pair.append(group)
            metrics = {k: median(r[k] for r in group) for k in METRICS}
            summaries.append(dict(scene=scene, solver=solver, repeats=len(group),
                                  iterations=group[0]["iterations"], **metrics))
        for a, b in zip(*pair, strict=True):
            check_paired(a, b, ("iterations", "slots/op", "invalid/op", "fresh/op", "replay/op",
                                "edges/op", "retained-%"))
        a, b = summaries[-2:]
        print(scene, *(f"{k} {a[k]:g} -> {b[k]:g} ({1 - b[k]/a[k]:.1%} saved)"
                       for k in ("ns/op", "checks/op", "camera/op", "direct/op") if a[k]))
    save(path.parent / "indexed-refits.csv", rows)
    save(path.parent / "indexed-refit-summary.csv", summaries)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--profile", action="store_true")
    parser.add_argument("paths", type=Path, nargs="*")
    args = parser.parse_args()
    for path in args.paths or [Path("profile.txt" if args.profile else "audit.txt")]:
        if args.profile:
            profile(path)
        else:
            audit(path, MODES)
            panel_audit(path, ("e24", *MODES))
            indexed_audit(path)
            check_audit_controls(path.parent)
