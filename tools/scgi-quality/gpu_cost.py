"""Read the four matched GPU profiling routes. Diagnostics are not FPS trials."""
import argparse
from collections import Counter
from pathlib import Path
import json
from statistics import median, quantiles

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("prefix", type=Path)
args = parser.parse_args()
probes = ["probe-primary", "probe-material", "probe-unshadowed", "probe-lit"]
core = ["gi-bounce", "gi-filter"]
raster = "gi-raster"


def load(arm):
    off = arm == "off"
    probe = arm in ("replay", "repeat")
    path = Path(str(args.prefix)+"-"+arm+("-off" if off else "-on")+"-red")
    report = json.loads((path/"report.json").read_text())
    frames = report["Samples"]
    assert report["CompleteTimestamps"] and report["Warmup"] == 48
    assert [s["Index"] for s in frames] == list(range(456))
    assert report["Run"]["Action"] == "measure"
    assert report["Run"]["Mode"] == ("off" if off else "on")
    required = [raster] + ([] if off else core) + (probes if probe else [])
    order = Counter()
    costs = []
    for i, frame in enumerate(frames):
        assert frame["GPUSequence"] == frames[0]["GPUSequence"]+i and not frame["Dropped"]
        stats = frame["Stats"]
        assert not any(stats[k] for k in ("Skipped","Fallback","PatchQueryFailure"))
        assert bool(stats["PatchHardware"]) == (not off)
        assert bool(stats["Updates"]) == (not off)
        seq = [p for p in frame["Passes"] if p["Name"].startswith(("gi-", "probe-"))]
        extra = ["gi-environment"] if any(p["Name"]=="gi-environment" for p in seq) else []
        assert sorted(p["Name"] for p in seq) == sorted(required+extra)
        d = {p["Name"]: p["Duration"]/1e6 for p in seq}
        assert all(v > 0 for v in d.values())
        if probe:
            names = tuple(p["Name"] for p in seq[:4])
            j = probes.index(names[0])
            assert names == tuple(probes[j:]+probes[:j])
            order[names[0]] += 1
            for k, a, b in zip(("material+history","direct math","visibility"), probes, probes[1:]):
                d[k] = d[b]-d[a]
        costs.append(d)
    if probe:
        assert order == Counter({k:114 for k in probes})
    return report, costs


def printrow(arm, label, data):
    p = quantiles(data, n=100, method="inclusive")
    print(f"| {arm} | {label} | {p[4]:.4f} | {median(data):.4f} | {p[94]:.4f} |")


print("Diagnostic GPU durations in ms. Nested scopes and replay differences are not additive.")
print("\n| Route | Scope | p05 | Median | p95 |\n| --- | --- | ---: | ---: | ---: |")
base, control = load("off")
reference, _ = load("timers")
for arm in ("off", "timers", "replay", "repeat"):
    run, costs = load(arm)
    for key in ("Device","Driver","Output","Raster","Lighting"):
        assert base[key] == run[key], key
    for earlier, current in zip(base["Samples"], run["Samples"], strict=True):
        for key in ("Index","Phase","Step","Position","Power","SunPitch","DoorYaw","Inserted","Wall","Stone","Chip"):
            assert earlier[key] == current[key], key
    if arm != "off":
        assert run["Settings"] == reference["Settings"]
        assert run["Settings"]["HardwareQueries"] and run["Settings"]["DenoisePasses"] == 3
        for before, after in zip(reference["Samples"],run["Samples"],strict=True):
            for key in ("Faces","Sites","Lights","Orders","PatchInstances","PatchRefits","PatchRebuilt",
                        "PatchHistoryCopies","PatchCenter","PatchFeedback","PatchDenoisePasses","PatchProbeRays"):
                assert before["Stats"][key] == after["Stats"][key], key
    for name in costs[0]:
        printrow(arm, name, [d[name] for d in costs])
    if arm == "timers":
        printrow(arm, "incremental opaque", [a[raster]-b[raster] for a,b in zip(costs,control)])
