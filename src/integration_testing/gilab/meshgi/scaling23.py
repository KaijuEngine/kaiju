"""Analyze Experiment 23 desktop or Android logs in the current directory.

Desktop from src/integration_testing/gilab/meshgi in PowerShell:

    $out = Join-Path $env:TEMP 'kaiju-gi-23'
    New-Item -ItemType Directory -Force $out | Out-Null
    $env:KAIJU_GI_MESH='1'
    go test -v -count=1 -run '^TestMeshWallReference$' . | Set-Content -Encoding ascii "$out/wall-ref.txt"
    foreach($id in 21,22,23) {
        $env:KAIJU_GI_PERSISTENT = [string][int]($id -eq 22)
        $env:KAIJU_GI_ENERGY = [string][int]($id -eq 23)
        go test -count=1 -v -run '^Test(Mesh(Scale|Streaming|VisibleArea|Gallery|Locality)|SealedRooms)$' . | Set-Content -Encoding ascii "$out/e$id-scale.txt"
        go test -count=1 -v -run '^TestMeshEnergyValidation$' . | Set-Content -Encoding ascii "$out/e$id-validation.txt"
        go test -count=3 -run '^$' -bench '^BenchmarkGeometryRefit$' -benchmem -benchtime=1000x . | Set-Content -Encoding ascii "$out/e$id-refit.txt"
    }
    go test -count=1 -v -run '^TestMeshMobileProfile$' . | Set-Content -Encoding ascii "$out/mobile-quality.txt"
    Remove-Item Env:KAIJU_GI_MESH, Env:KAIJU_GI_PERSISTENT, Env:KAIJU_GI_ENERGY
    $script = Resolve-Path scaling23.py
    Push-Location $out
    python -B $script
    Pop-Location

Reference figures use sums of luminance over hit probes. Each row with
instance=-1 combines the corresponding instance rows, without double-counting.
Deficit and excess include covered hits only. Missing is the reference
luminance of missed lookups. Bounce columns belong to the independent
1,024-walk reference.
"""
import math
from pathlib import Path

from scaling22 import analyze, batches, ratio, records, total
from summarize import save


def check_log(name, solver, count):
    text = Path(name + ".txt").read_text()
    if "\nPASS\n" not in text:
        raise ValueError(f"Missing PASS in {name}")
    flags = [("WORKLOAD", "persistent", "e22"), ("SOLVER", "energy", "e23")]
    if solver == "e24" or ": DIFFERENTIAL," in text:
        flags.append(("DIFFERENTIAL", "enabled", "e24"))
    if solver == "e25" or ": SELECTIVE," in text:
        flags.append(("SELECTIVE", "enabled", "e25"))
    if solver == "e26" or ": INDEXED," in text:
        flags.append(("INDEXED", "enabled", "e26"))
    for tag, setting, selection in flags:
        modes = records(name, tag, "mode", count)
        if any(r["mode"] != f"{setting}=" + str(solver == selection).lower() for r in modes):
            raise ValueError(f"Incorrect {setting} flag in {name}")


def energy(name, solver, count):
    fields = ("label step instance mesh hits missed reference missing estimate "
              "deficit excess error b1 b2 b3 b4 b5").split()
    quality = records(name, "QUALITY", "label step hits missed mae reference estimate noise", count)
    check = {(r["label"], r["step"]): r for r in quality}
    if len(check) != count:
        raise ValueError(f"Duplicate quality records in {name}")
    data = []
    for line in Path(name + ".txt").read_text().splitlines():
        if ": ENERGY," not in line:
            continue
        raw = line.split(": ENERGY,", 1)[1].split(",")
        row = dict(zip(fields, raw, strict=True))
        if solver is None:
            if row["label"] not in ("mobile21", "mobile22", "mobile23", "mobile24", "mobile25", "mobile26"):
                raise ValueError("unexpected reduced profile label")
            row["solver"] = "e" + row["label"][-2:]
        else:
            row["solver"] = solver
        for field in fields[4:]:
            row[field] = float(row[field])
            if not (math.isfinite(row[field]) and row[field] >= 0):
                raise ValueError(f"Invalid {field} in {name}")
        row["hits"], row["missed"] = int(row["hits"]), int(row["missed"])
        if not 0 <= row["missed"] <= row["hits"] or row["hits"] == 0:
            raise ValueError(f"Invalid coverage count in {name}")
        balance = row["reference"] - row["missing"] - row["deficit"] + row["excess"]
        verify(balance, row["estimate"], name + " energy")
        verify(sum(row[f"b{i}"] for i in range(1, 6)), row["reference"], name + " bounces")
        data.append(row)
    groups = batches(data, "label step")
    if set(groups) != set(check):
        raise ValueError(f"Missing energy data for {name}")
    for key, group in groups.items():
        agg, = [r for r in group if r["instance"] == "-1"]
        parts = [r for r in group if r["instance"] != "-1"]
        for field in fields[4:]:
            verify(agg[field], total(parts, field), name + " " + field)
        for field in ("reference", "estimate", "mae"):
            value = agg[field if field != "mae" else "error"] / agg["hits"]
            verify(value, float(check[key][field]), name + " " + field)
    return data


def verify(a, b, name):
    if not math.isclose(a, b, abs_tol=1e-7, rel_tol=1e-5):
        raise ValueError(f"{name} mismatch: {a} vs {b}")


def fractions(r):
    ref = r["reference"]
    covered = ref - r["missing"]
    return dict(brightness=ratio(r["estimate"], ref) if ref else "",
                covered_brightness=ratio(r["estimate"], covered) if covered > 0 else "",
                missed_fraction=ratio(r["missing"], ref) if ref else "",
                under_fraction=ratio(r["deficit"], ref) if ref else "",
                over_fraction=ratio(r["excess"], ref) if ref else "",
                mae=ratio(r["error"], r["hits"]))


def analyze_logs(version):
    reference = records("wall-ref", "WALLREF", "step i r g b noise", 8 * 60)
    save("wall-ref", reference)
    refs = {(r["step"], r["i"]): r for r in reference}
    if len(refs) != 8 * 60:
        raise ValueError("Duplicate wall probes")
    gates, samples = [], []
    solvers = [f"e{i}" for i in range(21, version + 1)]
    for solver in solvers:
        name = solver + "-scale"
        check_log(name, solver, 5)
        gates.extend(analyze(solver, refs))
        rows = energy(name, solver, 11)
        primary = next(r for r in rows if r["label"] == "gallery"
                       and r["step"] == "63" and r["instance"] == "-1")
        name = solver + "-validation"
        check_log(name, solver, 1)
        cases = energy(name, solver, 4)
        if {r["label"] for r in cases} != {"gallery", "side", "high", "offaxis"}:
            raise ValueError("missing gallery validation poses")
        repeated = next(r for r in cases if r["label"] == "gallery" and r["instance"] == "-1")
        for field in ("reference", "estimate", "hits", "missed", "error"):
            verify(primary[field], repeated[field], name + " " + field)
        rows.extend(r for r in cases if r["label"] != "gallery")
        samples.extend(rows)
    if "\nPASS\n" not in Path("mobile-quality.txt").read_text():
        raise ValueError("Missing mobile profile log")
    reduced = energy("mobile-quality", None, len(solvers))
    if {r["solver"] for r in reduced} != set(solvers):
        raise ValueError("Incomplete mobile profile controls")
    samples.extend(reduced)
    targets = {}
    for row in samples:
        label = row["label"]
        case = ("gallery" if label.startswith("mobile") else label, row["step"], row["instance"])
        expected = targets.setdefault(case, row)
        for field in ("hits", "reference", "b1", "b2", "b3", "b4", "b5"):
            verify(expected[field], row[field], str(case) + " " + field)
        row.update(fractions(row))
        if row["instance"] != "-1" or row["step"] != "63":
            continue
        if label in ("gallery", "side", "high", "offaxis") or label.startswith("mobile"):
            v = row["brightness"]
            print(f"{row['solver']} {label}: {v:.2%} of reference, "
                  f"missing {row['missed_fraction']:.2%}, "
                  f"under {row['under_fraction']:.2%}, over {row['over_fraction']:.2%}")
            gates.append(dict(solver=row["solver"], test=label + "_energy",
                              passed=.95 <= v <= 1.05, observed=v, target="0.95..1.05 vs walks"))
    save("energy", [r for r in samples if r["instance"] == "-1"])
    save("energy-instances", [r for r in samples if r["instance"] != "-1"])
    return samples, gates


if __name__ == "__main__":
    _, gates = analyze_logs(23)
    save("scaling-gates", gates)
