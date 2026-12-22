"""Analyze E26 desktop or Android logs, including the cost of refitting geometry.

Use the desktop commands in scaling25.py with $out set to kaiju-gi-26.
Extend the solver loop through 26, setting $env:KAIJU_GI_INDEXED to
[string][int]($id -eq 26). Keep it enabled for mobile-quality and relight.
Run scaling26.py in the log directory. Use --relight for just the lamp test.
"""
from argparse import ArgumentParser
import csv
from pathlib import Path
from statistics import mean

from compare24 import checked_diagnostics
from compare25 import SELECTIVE
from compare26 import INDEXED
from scaling22 import batches, ratio, total
from scaling23 import analyze_logs
from scaling24 import compact, summarize_transfer
from scaling25 import relight
from summarize import averages, save, times


def load(name):
    with Path(name + ".csv").open() as stream:
        return list(csv.DictReader(stream))


def check_parity(gates):
    # Compare the measurements themselves. Do not count elapsed time,
    # extra storage or skipped direct and camera tests as output changes.
    for suffix, excluded in (
        ("scale", {"build", "bytes", "ms", "discover", "trace", "lighting"}),
        ("scale-local", {"refit", "solver", "total", "bytes", "direct"}),
        ("scale-probes", set()), ("rigid", {"refit"}), ("quality", set()),
    ):
        before, after = load("e25-" + suffix), load("e26-" + suffix)
        matched = 0
        for old, new in zip(before, after, strict=True):
            fields = old.keys() - excluded
            if new.get("label") == "rigid":
                fields -= {"direct", "discovery"}
            matched += all(old[field] == new[field] for field in fields)
        gates.append(dict(solver="e26", test=suffix + "_parity", passed=matched == len(before),
                          observed=matched, target=f"{len(before)} matching E25 records"))


def refits(gates, local):
    if local:
        keys, count = "rooms trial step", 4 * 3 * 64
        label, suffix, control = "LOCAL", "local", "LOCSLOTS25"
    else:
        keys, count = "label triangles instances step", 7 * 161 + 3 * 256 + 8 * 64 + 448
        label, suffix, control = "TRANSFER", "scale", "SLOTS25"
    summarize_transfer(label + "24", keys, "e24-transfer-" + suffix, count)
    # E25 is the unindexed full scan. Its extra counters are separate so
    # archived E25 logs still work with scaling25.py.
    full = checked_diagnostics("e25-scale", control, keys, count, "ray_checks ray_slots camera_checks")
    save("e25-checks-" + suffix, full)
    changes = {}
    for solver, metrics, prefix in (("e25", SELECTIVE, "e25-"), ("e26", INDEXED, "")):
        diag = summarize_transfer(label + solver[1:], keys, prefix + "transfer-" + suffix,
                                  count, solver, metrics)
        source = load(solver + ("-scale-local" if local else "-scale"))
        if not local:
            refit = {r["step"]: float(r["refit"]) for r in load(solver + "-rigid")}
        rows = []
        for row, extra, exhaustive in zip(source, diag, full, strict=True):
            if any(row[k] != exhaustive[k] for k in keys.split()):
                raise ValueError(f"Unpaired {control} row at {row}")
            if not local and row["label"] != "rigid":
                continue
            if solver == "e25":
                extra.update(exhaustive)
            # Include the placement change on both paths. The locality
            # fixture times end-to-end. Gallery records these separately.
            elapsed = float(row["total"]) if local else refit[row["step"]] + float(row["ms"])
            if not 0 <= int(extra["ray_checks"]) <= int(extra["ray_slots"]):
                raise ValueError(f"Invalid ray candidates at {extra}")
            if solver == "e25" and extra["ray_checks"] != extra["ray_slots"]:
                raise ValueError(f"Incomplete E25 exhaustive scan at {extra}")
            rows.append({**row, **extra, "ms": elapsed})
        if len(rows) != (768 if local else 64):
            raise ValueError(f"Unexpected {suffix} refit count")
        name = "local" if local else "rigid"
        retained = sum(int(r["retained_links"]) > 0 and int(r["rebuilt"]) == 0 for r in rows)
        gates.append(dict(solver=solver, test=name + "_persistent", passed=retained == len(rows),
                          observed=retained, target=f"links retained on all {len(rows)} refits"))
        changes[solver] = batches(rows, "rooms" if local else "label")
    for (case,), group in changes["e26"].items():
        before = changes["e25"][case,]
        result = dict(case="rooms_" + case if local else case, n=len(group))
        for solver, rows in (("e25", before), ("e26", group)):
            stats = averages(rows, "ray_checks ray_slots camera_checks fresh replay direct bytes")
            stats.update(times(rows))
            result.update({solver + "_" + k: v for k, v in stats.items()})
        result.update(index_bytes=max(int(r["index_bytes"]) for r in group),
                      fallbacks=int(total(group, "index_fallbacks")))
        for k, field in (("rays", "ray_checks"), ("camera", "camera_checks"), ("time", "ms")):
            result[k + "_saved"] = 1 - ratio(total(group, field), total(before, field))
        print(f"{result['case']}: {result['rays_saved']:.1%} fewer ray checks, "
              f"{result['camera_saved']:.1%} fewer camera checks, {result['time_saved']:.1%} less time")
        for field, bound in (("rays_saved", .75), ("time_saved", .50)):
            gates.append(dict(solver="e26", test=result["case"] + "_" + field,
                              passed=result[field] >= bound, observed=result[field],
                              target=f">={bound:.0%} vs E25"))
        yield result


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--relight", action="store_true")
    if parser.parse_args().relight:
        relight(("bypass26", "e26"))
        return
    samples, gates = analyze_logs(26)
    compact(samples, gates, ("e23", "e24", "e25", "e26"))
    check_parity(gates)
    save("indexed-motion", [*refits(gates, False), *refits(gates, True)])
    errors = {}
    for solver in ("e25", "e26"):
        group = [r for r in samples if r["solver"] == solver and r["instance"] == "-1"
                 and r["label"] == "rigid"]
        if sorted(r["step"] for r in group) != ["223", "255"]:
            raise ValueError(f"Missing rigid quality probes for {solver}")
        errors[solver] = mean(r["mae"] for r in group)
    error = ratio(errors["e26"], errors["e25"])
    gates.append(dict(solver="e26", test="rigid_mae", passed=error <= 1.05, observed=error,
                      target="<=1.05 of E25 MAE"))
    save("scaling-gates", gates)
    if Path("relight.txt").exists():
        relight(("bypass26", "e26"))


if __name__ == "__main__":
    main()
