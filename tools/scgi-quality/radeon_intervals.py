"""Compare uninstrumented native Shared runs. Pass control then candidate folders.

Use one or more run pairs from the same mode. Separate the 96 advancing
camera poses from the 360 lighting and object edits. Never use the
capture sequence for performance. The cumulative visibility observer
belongs to the CPU callback, so only use its aggregate change.
"""
from pathlib import Path
import json
import statistics as st
import sys


def checked(path):
    data = json.loads((path / "report.json").read_bytes())
    assert data["Device"] == "AMD Radeon(TM) Graphics" and data["Driver"] == 8388939
    assert data["Raster"] == data["Output"] == [1920, 1080] and data["Warmup"] == 48
    assert data["CompleteTimestamps"] and len(data["Samples"]) == 456
    run = data["Run"]
    assert run["Action"] == "measure" and not (path / "actual.sha256").exists()
    assert run["Variant"] == "red" and not run["FullShadows"]
    samples = data["Samples"]
    for i, f in enumerate(samples):
        assert f["Index"] == i and f["GPUSequence"] == samples[0]["GPUSequence"] + i
        assert not f["Dropped"] and not f["DrawStats"]["Supported"]
        assert f["IntervalNS"] > 0 and f["GPUNS"] > 0
        assert f["DepthFrames"] == samples[0]["DepthFrames"] + i > 0
        assert bool(f["Stats"]["Sites"]) == (run["Mode"] == "on")
        assert not f["Stats"]["Skipped"] and not f["Stats"]["Fallback"]
    return data


def check_pair(a, b):
    assert a["Run"]["Mode"] == b["Run"]["Mode"]
    for k in ("Settings", "Graphics", "Lighting"):
        assert a[k] == b[k], k
    for l, r in zip(a["Samples"], b["Samples"], strict=True):
        for k in ("Frame", "Index", "Step", "Phase", "Position", "DoorYaw", "SunPitch",
                  "Power", "Inserted", "Wall", "Stone", "Chip", "ShadowCache",
                  "FullCascades", "ShadowPagesUpdated", "ShadowDispatches"):
            assert l[k] == r[k], (l["Index"], k)
        for k in ("Sites", "Faces", "PatchSiteGroups", "PatchInstances", "PatchMeshes",
                  "PatchReusedFaces", "PatchRefits", "PatchRebuilt", "PatchHardware",
                  "PatchHistoryCopies", "GPUBytes", "UploadedBytes", "Lights", "Orders"):
            assert l["Stats"][k] == r["Stats"][k], (l["Index"], k)
        assert [p["Name"] for p in l["Passes"]] == [p["Name"] for p in r["Passes"]]


def show(samples):
    def ms(fn):
        return st.mean(fn(f) for f in samples) / 1e6
    ts = sorted(f["IntervalNS"] / 1e6 for f in samples)
    means = [1000/st.mean(ts), st.mean(ts), st.median(ts)]
    means += [ts[(n*len(ts)-1)//100] for n in (95, 99)]
    means += [ms(lambda f: f[k]) for k in ("GPUNS", "OpaqueNS", "PatchesNS")]
    means += [ms(lambda f: f["CPU"][k]) for k in ("Record", "Fence", "Acquire")]
    print(len(ts), " ".join("%.3f" % v for v in means), sum(t <= 1000/60 for t in ts))


if __name__ == "__main__":
    paths = [Path(n) for n in sys.argv[1:]]
    assert len(paths) and len(paths) % 2 == 0
    sets = [[], []]
    for a, b in zip(paths[::2], paths[1::2], strict=True):
        reports = [checked(a), checked(b)]
        check_pair(*reports)
        for j, r in enumerate(reports):
            if sets[j]:
                check_pair(sets[j][0], r)
            sets[j].append(r)
            rows = r["Samples"]
            print([a, b][j].name, "reuse counter at indices 0/95/455",
                  [rows[i].get("VisibilityReuses") for i in (0, 95, 455)])
    print("N FPS mean median p95 p99 GPU opaque patches record fence acquire within-budget")
    for start, end in [(0, 456), (0, 96), (96, 456)]:
        for arm in sets:
            show([s for r in arm for s in r["Samples"][start:end]])
