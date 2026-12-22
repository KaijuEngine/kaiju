"""Rebuild the E25 energy, replay, power and reflective panel diagnostics.

From gilab, set KAIJU_GI_AUDIT=1 and KAIJU_GI_SELECTIVE=1. Capture all three
tests in one log on each platform.
go test -count=1 -v -run '^TestMesh(Loss|Differential|Selective)Audit$' ./meshgi
python -B meshgi/audit25.py audit.txt android/audit.txt
"""
import math
import sys
from pathlib import Path
from statistics import mean

from audit24 import audit, save


PHASES = {"panel": 12, "both": 12, "rapid": 16, "stop": 32, "skipped": 1, "recover": 64}
SAMPLES = "fresh replay direct discovery light_discovery".split()
FIELDS = ("solver phase step panel_x lamp_x edits before after common retained removed rebuilt "
          "invalidated scanned transfer_edges pruned affected_jobs corrected active fresh replay direct "
          "discovery light_discovery unmapped dropped misses reference noise estimate mae ms").split()


def panel_audit(path, modes=("e24", "e25")):
    lines = path.read_text(encoding="utf-8-sig").splitlines()
    if "PASS" not in lines or any("--- FAIL:" in line for line in lines):
        raise ValueError(f"Incomplete panel audit in {path}")
    rows = []
    for line in lines:
        if ": PANEL25," not in line:
            continue
        row = dict(zip(FIELDS, line.split(": PANEL25,", 1)[1].split(","), strict=True))
        for k in FIELDS[2:]:
            row[k] = float(row[k]) if k in ("panel_x", "lamp_x", *FIELDS[-5:]) else int(row[k])
            if not math.isfinite(row[k]) or (row[k] < 0 and k not in ("panel_x", "lamp_x")):
                raise ValueError(f"Invalid {k} in {row}")
        rows.append(row)

    # The solver can invalidate individual fine directions, so check
    # sample work independently of the regional graph activity.
    if len(rows) != len(modes) * sum(PHASES.values()):
        raise ValueError(f"Unexpected panel row count in {path}")
    summaries = []
    for phase, n in PHASES.items():
        edits = 0 if phase in ("stop", "recover") else 2 if phase == "skipped" else 1
        pair = []
        for mode in modes:
            group = [r for r in rows if (r["solver"], r["phase"]) == (mode, phase)]
            if [r["step"] for r in group] != list(range(n)):
                raise ValueError(f"Incomplete {mode} {phase}")
            pair.append(group)
            for r in group:
                if r["edits"] != edits or r["retained"] > r["common"]:
                    raise ValueError(f"Invalid link retention in {r}")
                if edits and r["retained"] + r["removed"] != r["before"]:
                    raise ValueError(f"Unaccounted links in {r}")
                if r["rebuilt"] != int(edits == 2 or (mode == "e24" and edits == 1)):
                    raise ValueError(f"Unexpected rebuild in {r}")
            total = sum(r["before"] for r in group)
            kept = sum(r["retained"] for r in group) / total if edits and total else ""
            metrics = {k: mean(r[k] for r in group) for k in FIELDS[6:]}
            summary = dict(solver=mode, phase=phase, frames=n, kept=kept,
                           end_mae=group[-1]["mae"], **metrics)
            summaries.append(summary)
        identical = 0
        for group in zip(*pair, strict=True):
            if any(len({r[k] for r in group}) != 1 for k in ("panel_x", "lamp_x", "reference", "noise")):
                raise ValueError(f"Unpaired scene in {phase} {group[0]['step']}")
            identical += all(len({r[k] for r in group}) == 1 for k in SAMPLES)
        for result in summaries[-len(modes):]:
            result["matched_work_frames"] = identical
            print(result["solver"], phase, "MAE", round(result["mae"], 6),
                  "retained", f'{result["kept"]:.1%}' if result["kept"] != "" else "steady",
                  "corrected", round(result["corrected"]), "matched work", identical, "/", n)
    save(path.parent / "panel.csv", rows)
    save(path.parent / "panel-summary.csv", summaries)


if __name__ == "__main__":
    for name in sys.argv[1:] or ["audit.txt"]:
        audit(Path(name), ("e25",))
        panel_audit(Path(name))
