"""Analyze a complete TestEnergyComparison log. Use the same host's old controls.

python -B meshgi/compare23.py matched.txt --baseline ../kaiju-gi-22/matched.csv
"""
from argparse import ArgumentParser
from pathlib import Path

from compare22 import SOLVERS, read_log, summarize, validate
from scaling22 import records
from summarize import save


def compare(version, description, extra=None):
    parser = ArgumentParser(description=description)
    parser.add_argument("log", type=Path)
    parser.add_argument("--baseline", type=Path, help=f"E{version - 1} matched.csv on the same platform")
    args = parser.parse_args()
    solvers = (*SOLVERS, "energy")
    if version >= 24:
        solvers += ("differential",)
    if version >= 25:
        solvers += ("selective",)
    if version >= 26:
        # E21 remains a scale control. Keep the six-way bridge against v1.
        solvers = tuple(s for s in solvers if s != "sparse") + ("indexed",)
    data = read_log(args.log, f"MESH{version}")
    validate(data, args.baseline, solvers)
    ordered = [data[k] for k in sorted(data)]
    summary, paths, settling = summarize(ordered, solvers)
    warm = records(str(args.log.with_suffix("")), f"WARM{version}", "scene path solver fresh replay "
                   "direct discovery light_discovery initialization_and_warmup_ms", 14 * (len(solvers) - 1))
    if {(r["scene"], r["path"], r["solver"]) for r in warm} != {
        (scene, path, solver) for scene, path, _, solver in data if solver != solvers[0]
    }:
        raise ValueError("Incomplete warmup data")
    print(f"Validated 1,216 matched updates for each of the {len(solvers)} solvers.")
    if args.baseline:
        print(f"Verified {1216 * (len(solvers) - 1):,} archived control rows through E{version - 1}.")
    gates = []
    for row in summary:
        if row["start"] != 1:
            continue
        solver = row["solver"]
        settled = sum(r["first"] is not None for r in settling if r["solver"] == solver)
        error = row["mae"] / summary[0]["mae"]
        for test, value, bound, passed in (
                ("motion_error", error, "<=1.10 of v1 MAE", error <= 1.10),
                ("settling", settled, "8/8", settled == 8),
                ("matched_ms", row["mean"], "<=2 ms", row["mean"] <= 2)):
            gates.append(dict(solver=solver, test=test, passed=passed, observed=value, target=bound))
        print(f"{solver}: MAE {row['mae']:.9f} ({error-1:+.2%} vs v1), change {row['change']:.9f}, "
              f"mean {row['mean']:.4f} ms, p95 {row['p95']:.4f} ms, settled {settled}/8")
    for name, rows in (("matched", ordered), ("summary", summary), ("paths", paths),
                       ("settling", settling), ("warmup", warm), ("matched-gates", gates)):
        save(str(args.log.parent / name), rows)
    if extra:
        extra(args.log, ordered)


if __name__ == "__main__":
    compare(23, __doc__)
