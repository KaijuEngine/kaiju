"""Isolate E24 signed corrections on all 14 matched trajectories.

From gilab after compare24.py has produced matched.csv:

    $env:KAIJU_GI_MESH='1'
    go test -v -count=1 -run '^TestDifferentialAblation$' . | Set-Content -Encoding ascii "$out/ablation.txt"
    python -B meshgi/ablation24.py "$out/ablation.txt"
"""
from argparse import ArgumentParser
import csv
from pathlib import Path

from compare22 import COUNTS, SOLVERS, key, read_log, summarize, validate
from compare24 import WORK
from scaling22 import records
from summarize import save


def check_work(log, data, candidate, version, modes):
    # Only illumination and elapsed time may change under the bypass.
    for (scene, path, step, solver), row in data.items():
        if solver != candidate:
            continue
        control = data[scene, path, step, "bypass"]
        for field in COUNTS:
            if row[field] != control[field]:
                raise ValueError(f"Different {field} at {scene} {path} step {step}")
    warm = records(str(log.with_suffix("")), f"ABWARM{version}",
                   f"scene path solver {WORK} initialization_and_warmup_ms", 14 * (len(modes) - 1))
    paired = {(r["scene"], r["path"], r["solver"]): r for r in warm}
    for scene, path in {(s, p) for s, p, _, _ in data}:
        for field in WORK.split():
            if paired[scene, path, "bypass"][field] != paired[scene, path, candidate][field]:
                raise ValueError(f"Different warm-up {field} at {scene} {path}")
    with log.with_name("matched.csv").open(newline="", encoding="utf-8-sig") as f:
        measured = {key(r): r for r in csv.DictReader(f)}
    for index, row in data.items():
        if row["solver"] == "bypass":
            continue
        for field in (*COUNTS, "mae", "change", "reference", "estimate"):
            if measured[index][field] != str(row[field]):
                raise ValueError(f"Matched comparison differs at {index} in {field}")
    return warm


def effects(summary, candidate):
    def group(r):
        return r.get("scene", "all"), r.get("path", "all"), r["start"], r["end"]
    control = {group(r): r for r in summary if r["solver"] == "bypass"}
    for row in summary:
        if row["solver"] != candidate:
            continue
        scene, path, start, end = group(row)
        before = control[group(row)]
        pair = dict(scene=scene, path=path, start=start, end=end, n=row["n"])
        for k in ("mae", "change", "mean", "p95"):
            pair["bypass_" + k], pair["corrected_" + k] = before[k], row[k]
            pair["delta_" + k] = row[k] - before[k]
        yield pair


def analyze(version, description, modes):
    parser = ArgumentParser(description=description)
    parser.add_argument("log", type=Path)
    log = parser.parse_args().log
    data = read_log(log, f"ABLATE{version}")
    validate(data, None, modes)
    warm = check_work(log, data, modes[-1], version, modes)
    ordered = [data[k] for k in sorted(data)]
    summary, paths, settling = summarize(ordered, modes)
    changes = list(effects(summary + paths, modes[-1]))
    print("Verified all 1,216 paired workloads and all shared solvers against matched.csv.")
    for row in summary:
        if row["start"] == 1:
            solver = row["solver"]
            settled = sum(x["solver"] == solver and x["first"] is not None for x in settling)
            print(f"{solver} MAE {row['mae']:.9f}, change {row['change']:.9f}, "
                  f"mean {row['mean']:.4f} ms, settled {settled}/8")
    for suffix, rows in (("", ordered), ("-warmup", warm), ("-summary", summary),
                         ("-paths", paths), ("-settling", settling), ("-effects", changes)):
        save(str(log.parent / ("ablation" + suffix)), rows)


if __name__ == "__main__":
    analyze(24, __doc__, (SOLVERS[0], "bypass", "differential"))
