"""Validate CPU evidence for split transport. Run with one or more per-device directories.

Usage: python -B compare_split.py path/to/desktop path/to/android
A complete measurement can fail the GI gates. GPU results are scored separately.
"""
import csv
import math
import statistics as stats
import sys
from pathlib import Path

import compare27 as base

CONTROLS = ("indexed", "fine", "surface")
NEW = ("mesh", "meshhq", "world", "worldhq", "strata")
VIEWS = ("front", "reverse", "relit")
STEPS = [(v, step) for v in VIEWS for step in ((64,) if v == "front" else (1, 4, 64))]
TERMS = ("first", "tail", "visible", "gather", "replaced", "full")
FIELDS = {
    "HELDOUT": "solver view hits misses brightness error mae noise missing ref first_misses "
               "first_brightness first_error first_noise first_missing first_ref",
    "SPLITBLIND": "solver view step hits misses brightness error mae noise missing ref "
                  "first_brightness first_error tail_brightness tail_error first_ref tail_ref",
    "SPLITHIDDEN": "solver hits ref brightness error",
    "TERMS": "solver view hits absent missing_donors ms " + " ".join(
        f"{k}_brightness {k}_error" for k in TERMS),
}


def measurements(paths):
    result = {tag: [] for tag in FIELDS}
    for path in paths:
        lines = path.read_text(encoding="ascii").splitlines()
        base.require(lines and lines[-1] == "PASS", f"Incomplete {path}")
        for line in lines:
            tag, *values = line.rsplit(": ", 1)[-1].split(",")
            if tag not in result:
                continue
            row = dict(zip(FIELDS[tag].split(), values, strict=True))
            for key in row.keys() - {"solver", "view"}:
                x = float(row[key])
                unavailable = tag in ("SPLITBLIND", "HELDOUT") and x == -1 and key in (
                    "first_misses", "first_brightness", "first_error", "first_missing", "tail_brightness", "tail_error")
                signed = tag == "SPLITHIDDEN" and key == "brightness"
                base.require(math.isfinite(x) and (x >= 0 or signed or unavailable), line)
                row[key] = int(x) if x.is_integer() else x
            if tag == "TERMS":
                base.require(0 <= row["absent"] <= row["hits"] <= 576 and row["hits"] > 0 and
                             row["missing_donors"] <= 768 * row["hits"], line)
            else:
                base.require(row["hits"] == 576 and row.get("misses", 0) <= 576 and row["ref"] > 0, line)
            if tag == "SPLITBLIND":
                base.require(row["first_ref"] > 0 and row["tail_ref"] > 0 and
                             math.isclose(row["ref"], row["first_ref"] + row["tail_ref"], rel_tol=1e-5), line)
                if row["solver"] not in ("indexed", "fine"):
                    expected = row["first_ref"]*row["first_brightness"] + row["tail_ref"]*row["tail_brightness"]
                    base.require(row["first_error"] >= 0 and row["tail_error"] >= 0 and
                                 math.isclose(expected, row["ref"]*row["brightness"], rel_tol=1e-5, abs_tol=1e-6), line)
            result[tag].append(row)
    return result


def check_pairs(rows, keys):
    refs = {}
    for row in rows:
        view = row.get("view", "hidden")
        value = tuple(row[k] for k in keys.split())
        base.require(refs.setdefault(view, value) == value, f"Unpaired reference {row}")


def limits(row, key, samples, prefix=""):
    lo = min(r[prefix+"brightness"] for r in samples)
    hi = max(r[prefix+"brightness"] for r in samples)
    worst = max(r[prefix+"error"] for r in samples)
    row[key+"_min"], row[key+"_max"], row[key+"_worst"] = lo, hi, worst
    return .95 <= lo and hi <= 1.05, worst <= .15


def device(folder, groups=("controls", "mesh", "world", "strata"), controls=CONTROLS, new=NEW,
           required_repeats=frozenset(("mesh", "world")), path_terms=None):
    paths = [folder / f"{group}.txt" for group in groups]
    data, config = base.read(paths)
    repeat, other = base.read([folder / "repeat.txt"])
    base.require(config == other, "Repeat device mismatch")
    repeated = {r["solver"] for r in repeat["DRIVER27"]}
    base.require(required_repeats <= repeated <= set(controls + new), f"Missing repeats {repeated}")
    base.main(paths)
    with (folder / "results27.csv").open() as f:
        summary = list(csv.DictReader(f))
    names = [r["solver"] for r in summary]
    base.require(set(names) == set(controls + new), names)
    extra = measurements([*paths, folder / "blind.txt"])
    held = extra["HELDOUT"]
    blind = extra["SPLITBLIND"]
    hidden = extra["SPLITHIDDEN"]
    terms = extra["TERMS"] if path_terms is None else path_terms
    base.unique(held, "solver view", [(n, v) for n in names for v in VIEWS])
    base.unique(blind, "solver view step", [(n, v, k) for n in names for v, k in STEPS])
    donor = base.unique(hidden, "solver", [(n,) for n in names])
    base.unique(terms, "solver view", [(n, v) for n in new for v in (*base.VIEWS, "turn")])
    stops = base.unique(data["STOP27"], "solver run step",
                        [(n, j, k) for n in names for j in (1, 2, 3) for k in range(1, 5)])
    check_pairs(held, "ref noise first_ref first_noise")
    check_pairs(blind, "ref noise first_ref tail_ref")
    check_pairs(hidden, "ref")
    check_pairs(terms, "hits visible_brightness visible_error" if path_terms is None else "hits first_ref tail_ref")
    for label, rows in (("held", held), ("blind", blind), ("hidden", hidden), ("terms", terms)):
        base.save(folder, label, rows)

    budget = .2 * next(float(r["fresh"]) for r in summary if r["solver"] == "indexed")
    for row in summary:
        name = row["solver"]
        motion = [r for r in data["FRAME27"] if r["solver"] == name and r["phase"] == "relight"]
        row["stop1"] = stats.median(stops[name, j, 1]["ms"] for j in (1, 2, 3))
        row["light_rays"] = stats.mean(r["light_discovery"] for r in motion)
        row["other_checks"] = stats.mean(r["discovery"] for r in motion)
        row["combined_rays"] = float(row["fresh"]) + row["light_rays"]
        gates = dict(combined_rays=row["combined_rays"] <= budget)
        for key, rows in (("held", held), ("blind", blind)):
            settled = [r for r in rows if r["solver"] == name and r.get("step", 64) == 64]
            gates[key+"_brightness"], gates[key+"_error"] = limits(row, key, settled)
        row["hidden_brightness"] = donor[name,]["brightness"]
        row["hidden_error"] = donor[name,]["error"]
        gates["hidden"] = row["hidden_brightness"] > 0
        # Only the native CPU solve is scored here. Fresh gathers are offline diagnostics.
        samples = [r for r in terms if r["solver"] == name]
        for term in ("first", "tail"):
            if samples:
                gates[term+"_brightness"], _ = limits(row, term, samples, term+"_")
            else:
                for suffix in ("_min", "_max", "_worst"):
                    row[term+suffix] = ""
                gates["unmeasured_terms"] = False
        row["failed_checks"] = " ".join(row["failed_checks"].split() + [k for k, ok in gates.items() if not ok])
        print("CPU", config[0], name, row["failed_checks"] or "checks passed")
    base.save(folder, "split", summary)
    return summary


if __name__ == "__main__":
    if len(sys.argv) < 2:
        raise SystemExit(__doc__)
    for arg in sys.argv[1:]:
        device(Path(arg))
