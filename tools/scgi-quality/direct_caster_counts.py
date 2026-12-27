"""Compare the separate pipeline-statistics passes for the Radeon caster test.

Pass the DepthGuard9 and DepthClip9 report.json paths in that order.
These counters are not the frame-time measurement runs.
"""
import json
import sys
from pathlib import Path

a, b = (json.loads(Path(p).read_bytes()) for p in sys.argv[1:])
keys = ("Device", "Driver", "Lighting", "Settings", "Graphics", "Raster", "Output")
for key in keys:
    assert a[key] == b[key], key
metrics = ("InputPrimitives", "Vertex", "Clipping", "Fragment", "SamplesPassed")
classes = ("ShadowSolid", "ShadowMasked")
rows = []
for r in (a, b):
    assert r["Raster"] == r["Output"] == [1920, 1080]
    assert r["Device"] == "AMD Radeon(TM) Graphics"
    assert r["Warmup"] == 48 and r["CompleteTimestamps"]
    assert r["Run"]["Action"] == "measure" and r["Run"]["Mode"] == "off"
    assert r["Run"]["Variant"] == "red" and not r["Run"]["FullShadows"]
    assert len(r["Samples"]) == 456
    values = []
    for i, s in enumerate(r["Samples"]):
        t = s["DrawStats"]
        assert t["Supported"] and t["PreciseOcclusion"] and not t["Dropped"]
        assert s["Index"] == i and not s["Dropped"] and not s["Stats"]["Sites"]
        assert s["GPUSequence"] == r["Samples"][0]["GPUSequence"] + i
        values.append([sum(t[c][k] for c in classes) for k in metrics])
    rows.append(values)
for i, (x, y) in enumerate(zip(a["Samples"], b["Samples"], strict=True)):
    for k in ("Index", "Frame", "Phase", "Step", "Position", "DoorYaw", "SunPitch",
              "Power", "Inserted", "Wall", "Stone", "Chip", "ShadowCache",
              "ShadowPagesUpdated", "FullCascades", "ShadowDispatches", "DepthFrames"):
        assert x[k] == y[k], (i, k)
    assert [p["Name"] for p in x["Passes"]] == [p["Name"] for p in y["Passes"]]
    for c in ("EarlySolid", "EarlyMasked", "LateSolid", "LateMasked"):
        assert x["DrawStats"][c]["InputPrimitives"] == y["DrawStats"][c]["InputPrimitives"]
for j, metric in enumerate(metrics):
    before, after = ([v[j] for v in row] for row in rows)
    delta = [x - y for x, y in zip(before, after, strict=True)]
    print(metric, "means", round(sum(before) / 456, 3), round(sum(after) / 456, 3),
          "decreased", sum(d > 0 for d in delta), "increased", sum(d < 0 for d in delta),
          "change %", round(-100 * sum(delta) / sum(before), 3) if sum(before) else None)
