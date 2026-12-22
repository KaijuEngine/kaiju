"""Analyze Experiment 24 desktop or Android logs in the current directory.

Desktop from src/integration_testing/gilab/meshgi in PowerShell:

    $out = Join-Path $env:TEMP 'kaiju-gi-24'
    New-Item -ItemType Directory -Force $out | Out-Null
    $env:KAIJU_GI_MESH='1'
    go test -v -count=1 -run '^TestMeshWallReference$' . | Set-Content -Encoding ascii "$out/wall-ref.txt"
    foreach($id in 21,22,23,24) {
        $env:KAIJU_GI_PERSISTENT = [string][int]($id -eq 22)
        $env:KAIJU_GI_ENERGY = [string][int]($id -eq 23)
        $env:KAIJU_GI_DIFFERENTIAL = [string][int]($id -eq 24)
        go test -count=1 -v -run '^Test(Mesh(Scale|Streaming|VisibleArea|Gallery|Locality)|SealedRooms)$' . | Set-Content -Encoding ascii "$out/e$id-scale.txt"
        go test -count=1 -v -run '^TestMeshEnergyValidation$' . | Set-Content -Encoding ascii "$out/e$id-validation.txt"
        go test -count=3 -run '^$' -bench '^BenchmarkGeometryRefit$' -benchmem -benchtime=1000x . | Set-Content -Encoding ascii "$out/e$id-refit.txt"
        if ($id -ge 23) {
            go test -count=1 -v -run '^TestMeshEnergyCompact$' . | Set-Content -Encoding ascii "$out/e$id-compact.txt"
            go test -count=1 -v -run '^TestMeshEnergyDense$' . | Set-Content -Encoding ascii "$out/e$id-dense.txt"
        }
    }
    go test -count=1 -v -run '^TestMeshMobileProfile$' . | Set-Content -Encoding ascii "$out/mobile-quality.txt"
    Remove-Item Env:KAIJU_GI_MESH, Env:KAIJU_GI_PERSISTENT, Env:KAIJU_GI_ENERGY, Env:KAIJU_GI_DIFFERENTIAL
    $script = Resolve-Path scaling24.py
    Push-Location $out
    python -B $script
    Pop-Location
"""
import csv
from pathlib import Path

from compare24 import TRANSFER, checked_diagnostics
from scaling22 import batches
from scaling23 import analyze_logs, check_log, energy, fractions, verify
from summarize import averages, save


def summarize_transfer(tag, keys, output, count, solver="e24", metrics=TRANSFER):
    rows = checked_diagnostics(solver + "-scale", tag, keys, count, metrics)
    source = solver + ("-scale-local" if tag.startswith("LOCAL") else "-scale")
    with Path(source + ".csv").open() as f:
        for row, sample in zip(rows, csv.DictReader(f), strict=True):
            if any(sample[k] != row[k] for k in keys.split()):
                raise ValueError(f"Missing or misplaced {tag} record at {row}")
    save(output, rows)
    result = []
    # Keep trial number in each locality row but pool trials per room count.
    by = "rooms" if tag.startswith("LOCAL") else "label triangles instances"
    for index, group in batches(rows, by).items():
        keys = dict(zip(by.split(), index, strict=True))
        result.append(dict(**keys, n=len(group), **averages(group, metrics),
                           **{"sum_" + k: sum(int(r[k]) for r in group) for k in metrics.split()}))
    save(output + "-summary", result)
    return rows


def main():
    samples, gates = analyze_logs(24)
    summarize_transfer("TRANSFER24", "label triangles instances step", "transfer-scale",
                       7 * 161 + 3 * 256 + 8 * 64 + 448)
    summarize_transfer("LOCAL24", "rooms trial step", "transfer-local", 4 * 3 * 64)
    compact(samples, gates, ("e23", "e24"))
    save("scaling-gates", gates)


def compact(samples, gates, solvers):
    profiles = []
    expected = {r["label"]: r for r in samples if r["solver"] == "e23"
                and r["step"] == "63" and r["instance"] == "-1"}
    for solver in solvers:
        for profile in ("compact", "dense"):
            name = solver + "-" + profile
            check_log(name, solver, 1)
            rows = energy(name, solver, 4)
            if {r["label"] for r in rows} != {"gallery", "side", "high", "offaxis"}:
                raise ValueError(f"Missing validation poses in {name}")
            for row in rows:
                if row["instance"] != "-1":
                    continue
                for field in ("hits", "reference", "b1", "b2", "b3", "b4", "b5"):
                    verify(expected[row["label"]][field], row[field], name + " " + field)
                profiles.append(dict(profile=profile, **row, **fractions(row)))
                v = profiles[-1]["brightness"]
                gates.append(dict(solver=solver, test=profile + "_" + row["label"] + "_energy",
                                  passed=.95 <= v <= 1.05, observed=v, target="0.95..1.05 vs walks"))
    save("compact-quality", profiles)


if __name__ == "__main__":
    main()
