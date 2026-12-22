"""Analyze the two scale sweeps and one reference run from the output directory.

Run in src/integration_testing/gilab/meshgi (PowerShell 7):

    $out = Join-Path $env:TEMP 'kaiju-gi-22'
    New-Item -ItemType Directory -Force $out | Out-Null
    $env:KAIJU_GI_MESH='1'
    go test -v -count=1 -run '^TestMeshWallReference$' . | Set-Content -Encoding ascii "$out/wall-ref.txt"
    foreach($id in 21,22) {
        $env:KAIJU_GI_PERSISTENT = [string]($id - 21)
        go test -count=1 -v -run '^Test(Mesh(Scale|Streaming|VisibleArea|Gallery|Locality)|SealedRooms)$' . | Set-Content -Encoding ascii "$out/e$id-scale.txt"
        go test -count=3 -run '^$' -bench '^BenchmarkGeometryRefit$' -benchmem -benchtime=1000x . | Set-Content -Encoding ascii "$out/e$id-refit.txt"
    }
    Remove-Item Env:KAIJU_GI_MESH, Env:KAIJU_GI_PERSISTENT
    $script = Resolve-Path scaling22.py
    Push-Location $out
    python $script
    Pop-Location
"""
from collections import defaultdict
from pathlib import Path
from statistics import mean, median
from math import isfinite

from summarize import averages, save, times


def records(name, tag, fields, count):
    rows = []
    for line in Path(name + ".txt").read_text().splitlines():
        if ": " + tag + "," in line:
            data = line.split(": " + tag + ",", 1)[1].split(",")
            rows.append(dict(zip(fields.split(), data, strict=True)))
    if len(rows) != count:
        raise ValueError(f"{name} {tag} got {len(rows)}, expected {count}")
    return rows


def batches(rows, keys):
    groups = defaultdict(list)
    for row in rows:
        groups[tuple(row[k] for k in keys.split())].append(row)
    return groups


def total(rows, key):
    return sum(float(row[key]) for row in rows)


def ratio(a, b):
    if not (b > 0 and isfinite(a) and isfinite(b)):
        raise ValueError("invalid brightness or timing measurement")
    return round(a / b, 9)


def luminance(row):
    return sum(float(row[k]) * w for k, w in zip("rgb", (.2126, .7152, .0722)))


def evaluate_wall(name, refs, groups):
    # Aggregate all 64 updates for zoom consistency. Every eighth update
    # also has an absolute 4096-path reference for every point on the wall.
    walls = records(name, "WALL", "label step estimate baseline", 8 * 64)
    probes = records(name, "WALLPROBE", "label step i hit r g b", 8 * 8 * 60)
    save(name + "-wall", walls)
    save(name + "-probes", probes)
    result = []
    details = batches(probes, "label")
    for (label,), rows in batches(walls, "label").items():
        ps = details[label,]
        if {(p["step"], p["i"]) for p in ps} != set(refs):
            raise ValueError("incomplete wall probes")
        mae = mean(abs(float(p[k]) - float(refs[p["step"], p["i"]][k]))
                   for p in ps for k in "rgb")
        prediction = mean(map(luminance, ps))
        reference = mean(map(luminance, refs.values()))
        stats = groups[label, "64000", "64"]
        result.append(dict(label=label,
                           brightness=ratio(total(rows, "estimate"), total(rows, "baseline")),
                           prediction=prediction, reference=reference,
                           absolute_ratio=ratio(prediction, reference), mae=mae,
                           noise=mean(float(r["noise"]) for r in refs.values()),
                           avg_missed_probes=total(stats, "missing") / 64,
                           discovery_miss_fraction=ratio(total(stats, "misses"), total(stats, "visible")),
                           **averages(stats, "bytes active edges parents ms")))
    save(name + "-brightness", result)
    return {r["label"]: r for r in result}


def evaluate_locality(name):
    rows = records(name, "LOCAL", "rooms trial step refit solver total bytes fresh replay "
                   "direct active invalid misses panel_samples panel_luminance", 4 * 3 * 64)
    save(name + "-local", rows)
    indexes = records(name, "REFITINDEX", "rooms trial bytes", 4 * 3)
    result = {}
    for (rooms,), part in batches(rows, "rooms").items():
        trials = batches(part, "trial")
        assert len(trials) == 3 and all(len(trial) == 64 for trial in trials.values())
        item = {"rooms": int(rooms)}
        item["index_bytes"] = max(int(r["bytes"]) for r in indexes if r["rooms"] == rooms)
        for k in ("refit", "solver", "total"):
            item[k] = median(total(trial, k) / 64 for trial in trials.values())
        item.update(averages(part, "bytes fresh replay direct active invalid misses "
                                  "panel_samples panel_luminance"))
        item["min_panel_samples"] = min(int(r["panel_samples"]) for r in part)
        result[int(rooms)] = item
    save(name + "-locality", list(result.values()))
    return result


def analyze(solver, refs):
    name = solver + "-scale"
    if "\nPASS\n" not in Path(name + ".txt").read_text():
        raise ValueError(f"{name} tests did not pass")
    fields = ("label triangles instances geometry build step bytes pages resident active parents "
              "edges far fresh replay direct discovery visible misses dropped evicted invalid delta "
              "missing discover trace lighting ms")
    count = 7 * 161 + 3 * 256 + 8 * 64 + 448
    rows = records(name, "SCALE", fields, count)
    discovery = records(name, "DISCOVER", "label triangles instances step light_discovery", count)
    for r, d in zip(rows, discovery, strict=True):
        assert all(r[k] == d[k] for k in ("label", "triangles", "instances", "step"))
        r["light_discovery"] = d["light_discovery"]
        if not all(isfinite(float(v)) for k, v in r.items() if k != "label"):
            raise ValueError("non-finite statistic")
    save(name, rows)
    groups = batches(rows, "label triangles instances")
    result = []
    for (label, tris, n), part in groups.items():
        item = dict(label=label, tris=tris, n=n, count=len(part))
        item.update(averages(part, "geometry build bytes pages resident active parents edges far fresh "
                             "replay direct discovery light_discovery visible misses dropped evicted "
                             "invalid delta missing discover trace lighting"))
        item.update(times(part))
        result.append(item)
    save(solver + "-scaling", result)
    quality = records(name, "QUALITY", "label step hits missed mae reference estimate noise", 11)
    rigid = records(name, "RIGID", "step refit active direct indirect", 64)
    stream = records(name, "STREAMWALL", "label step missed luminance", 3 * 256)
    save(solver + "-quality", quality)
    save(solver + "-rigid", rigid)
    save(solver + "-stream", stream)
    wall = evaluate_wall(name, refs, groups)
    local = evaluate_locality(name)
    sealed, = records(name, "SEALED", "persistent checks positive", 1)
    assert sealed["persistent"] == ("true" if solver == "e22" else "false")
    runs = records(name, "WORKLOAD", "mode", 5)
    assert all(r["mode"] == "persistent=" + sealed["persistent"] for r in runs)
    tests = []

    def check(key, passed, observed, target):
        tests.append(dict(solver=solver, test=key, passed=bool(passed),
                          observed=observed, target=target))

    check("sealed", int(sealed["checks"]) > 0 and float(sealed["positive"]) > 0,
          sealed["checks"], "all checked samples black and positive control lit")
    for label in ("area64", "coarse64", "large64"):
        v = wall[label]["brightness"]
        check(label + "_retention", v >= .95, v, ">=0.95 vs own one-room wall")
        # Extra diagnostic. The original retention gate can pass at any
        # absolute brightness. Use a two-sided band to catch overexposure.
        v = wall[label]["absolute_ratio"]
        check(label + "_reference_guard", .95 <= v <= 1.05, v, "0.95..1.05 vs walks")
    primary = [r for r in rows if r["label"] not in ("large", "large64", "fine")]
    for label, part in (("standard", primary), ("including_large_controls", rows)):
        peak = max(int(r["bytes"]) for r in part)
        check(label + "_bytes", peak <= 16_000_000, peak, "<=16000000")
    for label in ("motion", "area64", "coarse64"):
        v = max(r["mean"] for r in result if r["label"] == label)
        check(label + "_ms", v <= 2, v, "<=2 per sweep mean")
    for label in ("motion", "stream512"):
        v = total([r for r in rows if r["label"] == label], "misses")
        check(label + "_discovery_misses", v == 0, int(v), "0")
    for label in ("solver", "total"):
        growth = ratio(local[1024][label], local[1][label])
        check("locality_" + label, growth <= 1.2, growth, "<=1.20 at 1024 rooms vs 1")
    v = min(r["min_panel_samples"] for r in local.values())
    check("panel_participation", v > 0, v, ">0 in every update")
    return tests


if __name__ == "__main__":
    reference = records("wall-ref", "WALLREF", "step i r g b noise", 8 * 60)
    save("wall-ref", reference)
    by_probe = {(r["step"], r["i"]): r for r in reference}
    assert len(by_probe) == 8 * 60
    save("scaling-gates", analyze("e21", by_probe) + analyze("e22", by_probe))
