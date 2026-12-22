"""Five-way matched GI measurements, including separate differential work diagnostics.

python -B meshgi/compare24.py matched.txt --baseline ../kaiju-gi-23/matched.csv
"""
from collections import defaultdict

from compare23 import compare
from scaling22 import records
from summarize import averages, save, times


TRANSFER = "transfer_edges changed_sources corrected transfer_regions rebuilt unmapped transfer_dropped"
WORK = "fresh replay direct discovery light_discovery"


def checked_diagnostics(path, tag, keys, count, metrics=TRANSFER):
    rows = records(str(path), tag, keys + " " + metrics, count)
    for row in rows:
        if any(int(row[k]) < 0 for k in metrics.split()):
            raise ValueError(f"Negative transfer work in {row}")
    return rows


def summaries(rows, metrics):
    groups = defaultdict(list)
    for row in rows:
        phase = "motion" if int(row["step"]) <= 32 else "stopped"
        for scene in ("all", row["scene"]):
            for path in ("all", row["path"]):
                groups[row["solver"], phase, scene, path].append(row)
    for (solver, phase, scene, path), group in groups.items():
        yield dict(solver=solver, phase=phase, scene=scene, path=path, n=len(group),
                   **averages(group, metrics), **times(group),
                   **{"sum_" + k: sum(int(r[k]) for r in group) for k in metrics.split()})


def measurements(log, ordered, output="transfer"):
    # Hemisphere replays consume work but no new geometry queries. Direct
    # evaluations can short circuit before tracing a shadow segment. Keep
    # those counts separate rather than claiming exact traversal parity.
    for row in ordered:
        row["new_samples"] = sum(int(row[k]) for k in WORK.split() if k != "replay")
    save(str(log.parent / "work"), list(summaries(ordered, WORK + " new_samples")))
    transfer_summary(log, ordered, output, "DELTA24", "differential", TRANSFER)


def transfer_summary(log, ordered, output, tag, solver, metrics):
    diagnostics = checked_diagnostics(log.with_suffix(""), tag, "scene path step", 1216, metrics)
    data = {(r["scene"], r["path"], r["step"]): r for r in diagnostics}
    rows = []
    for r in ordered:
        if r["solver"] == solver:
            key = r["scene"], r["path"], r["step"]
            rows.append(dict(solver=r["solver"], **data.pop(key), ms=r["ms"]))
    if data:
        raise ValueError("Unexpected transfer diagnostic rows")
    save(str(log.parent / output), rows)
    save(str(log.parent / (output + "-summary")), list(summaries(rows, metrics)))


if __name__ == "__main__":
    compare(24, __doc__, measurements)
