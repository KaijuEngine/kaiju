"""Verify E27 operator audits and write time series and one summary row per solver.

Capture TestOperator27Audit with KAIJU_GI_27=1, go test -count=1 -v.
Run python -B audit27.py audit.txt [other-modes.txt ...] per device/build.
Files must have disjoint solver sets and matching reference samples.

Quality failures are measurements. Missing, inconsistent or nonfinite evidence
is an error. These checks alone cannot qualify a solver. See ACCEPTANCE.md.
"""
import argparse
import csv
import math
from pathlib import Path


FIELDS = {
    "REF27": "n base noise_base moved noise_moved",
    "POWER27": "solver step unit_lit coverage_changes error black",
    "WALL27": "solver phase frame misses brightness l1 rgb_mae projection lag",
    "CAVITY27": "solver room frame n misses dark_misses leaks peak violations red green blue",
    "CLOSE27": "solver phase frame n misses lit mean peak",
}
COUNTS = set("n step unit_lit coverage_changes frame misses room dark_misses leaks violations lit".split())
WALL = ("warm", "jump", "return", "away", "back")
CLOSE = ("open", "screen", "unscreen", "geometry", "reopen")


def parse(tag, values):
    row = dict(zip(FIELDS[tag].split(), values, strict=True))
    for k, v in row.items():
        if k in ("solver", "phase"):
            if not v or v.strip() != v:
                raise ValueError(f"Invalid {k}")
            continue
        x = int(v) if k in COUNTS else float(v)
        if not math.isfinite(x) or (x < 0 and k != "projection" and (k != "lag" or x != -1)):
            raise ValueError(f"Invalid {k} {v}")
        row[k] = x
    n = 1728 if tag == "CAVITY27" else 60
    if row.get("n", n) != n or any(row[k] > n for k in (COUNTS & row.keys()) - {"violations"}):
        raise ValueError(f"Invalid sample counts {row}")
    if tag == "REF27" and min(row["base"], row["moved"]) <= 0:
        raise ValueError("Unlit wall reference")
    if tag == "CAVITY27":
        if row["violations"] > 3 * (n - row["misses"]) or row["leaks"] + row["dark_misses"] > n:
            raise ValueError(f"Invalid cavity counts {row}")
        if bool(row["leaks"]) != bool(row["peak"]):
            raise ValueError(f"Inconsistent cavity leak {row}")
    if tag == "CLOSE27" and (row["lit"] + row["misses"] > n or bool(row["lit"]) != bool(row["peak"])):
        raise ValueError(f"Invalid closure counts {row}")
    if tag == "WALL27":
        if row["phase"] not in ("jump", "return") and (row["lag"], row["projection"]) != (-1, -1):
            raise ValueError(f"Expected undefined wall response {row}")
        if row["frame"] == 32 and row["lag"] not in (-1, 0):
            raise ValueError(f"Nonzero lag relative to frame 32 at frame 32 {row}")
    return row


def read(path):
    data = {tag: [] for tag in FIELDS}
    lines = path.read_text(encoding="utf-8-sig").splitlines()
    if sum("--- PASS: TestOperator27Audit " in line for line in lines) != 1 or any(
            "--- FAIL:" in line for line in lines):
        raise ValueError(f"Expected a single successful operator audit in {path}")
    for number, line in enumerate(lines, 1):
        tag, _, values = line.rsplit(": ", 1)[-1].partition(",")
        if tag in data:
            try:
                data[tag].append(parse(tag, values.split(",")))
            except ValueError as e:
                raise ValueError(f"{path} line {number} {e}") from e
    if len(data["REF27"]) != 1 or not data["WALL27"]:
        raise ValueError(f"Missing audit or ambiguous reference in {path}")
    return data


def series(rows, solver, phases, frames, field="phase"):
    pairs = [(r[field], r["frame"]) for r in rows]
    if pairs != [(p, f) for p in phases for f in frames]:
        raise ValueError(f"Incomplete, duplicate or unordered {solver} {phases} series")
    return dict(zip(pairs, rows))


def summary(solver, data):
    def rows(tag):
        return [r for r in data[tag] if r["solver"] == solver]

    power = rows("POWER27")
    if [r["step"] for r in power] != list(range(5)):
        raise ValueError(f"Incomplete, duplicate or unordered {solver} power series")
    wall = series(rows("WALL27"), solver, WALL, (1, 2, 3, 4, 8, 16, 32))
    cavity = series(rows("CAVITY27"), solver, (0, 1), (1, 4, 32, 40), "room")
    close = series(rows("CLOSE27"), solver, CLOSE, (1, 4, 32))
    settled = [wall[p, 32] for p in WALL]
    late = [cavity[i, 32][k] for i in (0, 1) for k in ("red", "green", "blue")]
    result = dict(solver=solver, **data["REF27"][0],
                  wall_min=min(r["brightness"] for r in settled),
                  wall_max=max(r["brightness"] for r in settled),
                  wall_worst_l1=max(r["l1"] for r in settled),
                  wall_max_misses=max(r["misses"] for r in settled),
                  rgb_max_error=max(r["error"] for r in power),
                  black_max=max(r["black"] for r in power),
                  bound_violations=sum(r["violations"] for r in cavity.values()),
                  cavity_min=min(late), cavity_max=max(late),
                  cavity_peak_leak=max(r["peak"] for r in cavity.values()),
                  dark_min_covered=min(1728 - cavity[i, 40]["dark_misses"] for i in (0, 1)))
    for phase in ("jump", "return"):
        result[phase + "_projection1"] = wall[phase, 1]["projection"]
        result[phase + "_lag4"] = wall[phase, 4]["lag"]
    gates = dict(
        wall_brightness=.95 <= result["wall_min"] and result["wall_max"] <= 1.05,
        wall_spatial=result["wall_worst_l1"] <= .15,
        response=all(wall[p, 1]["projection"] > 0 for p in ("jump", "return")),
        convergence=all(0 <= wall[p, 4]["lag"] <= .05 for p in ("jump", "return")),
        power_control=all(r["unit_lit"] > 0 for r in power),
        rgb_linear=result["rgb_max_error"] <= 1e-5,
        blackout=result["black_max"] == 0,
        diffuse_bound=result["bound_violations"] == 0,
        cavity_integral=.95 <= min(late) and max(late) <= 1.05,
        cavity_control=result["dark_min_covered"] > 0 and min(late) > 0,
        sealed=result["cavity_peak_leak"] == 0,
        open_control=all(close[p, f]["lit"] > 0 for p in ("open", "unscreen", "reopen")
                         for f in (1, 4, 32)),
    )
    for p in ("screen", "geometry"):
        samples = [close[p, f] for f in (1, 4, 32)]
        result[p + "_peak"] = max(r["peak"] for r in samples)
        result[p + "_mean32"] = samples[-1]["mean"]
        gates[p + "_control"] = all(r["misses"] < 60 for r in samples)
        gates[p + "_sealed"] = result[p + "_peak"] == 0
    result["failed_checks"] = " ".join(k for k, passed in gates.items() if not passed)
    return result


def main(paths):
    summaries = {}
    tables = {tag: [] for tag in FIELDS if tag != "REF27"}
    reference = None
    for path in paths:
        data = read(path)
        if reference is not None and data["REF27"] != reference:
            raise ValueError(f"Reference mismatch in {path}. Process each device separately.")
        reference = data["REF27"]
        for mode in dict.fromkeys(r["solver"] for tag in tables for r in data[tag]):
            if mode in summaries:
                raise ValueError(f"Duplicate solver {mode} in {path}")
            summaries[mode] = summary(mode, data)
        for tag in tables:
            tables[tag].extend(data[tag])
    outputs = {"summary": list(summaries.values())}
    outputs.update({tag[:-2].lower(): rows for tag, rows in tables.items()})
    for name, rows in outputs.items():
        with (paths[0].parent / f"audit-{name}.csv").open("w", newline="", encoding="utf-8") as f:
            writer = csv.DictWriter(f, fieldnames=rows[0].keys())
            writer.writeheader()
            writer.writerows(rows)
    for mode, result in summaries.items():
        print(mode, "failed checks", result["failed_checks"] or "none")
    print("Misses count as black. Zero leakage requires coverage and a lit control.")
    print("Lag uses the solver's own frame 32. A lag of -1 is undefined. Quality gates use independent targets.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("paths", nargs="+", type=Path)
    main(parser.parse_args().paths)
