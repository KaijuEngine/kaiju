"""Audit synchronized Bistro Low motion and measurement arms for one device."""
from argparse import ArgumentParser
from pathlib import Path
from statistics import median, quantiles
import json

from PIL import Image


def require(ok, message):
    if not ok:
        raise ValueError(message)


def imported(project):
    source = json.loads((project / "Provenance/source.json").read_text())
    slots = [s for obj in source["objects"].values() for s in obj["slots"].values()]
    require(sum(s["triangles"] for s in slots) == source["triangles"], "source coverage")
    opaque = [s for s in slots if source["groups"][s["group"]]["mat"]["name"]
              != "TransparentGlass.DoubleSided"]
    return source["scene"], len(opaque), sum(s["triangles"] for s in opaque)


def captures(path, size, enabled, *, mismatches=None):
    def frame(i):
        return path / f"{i:03}.png"

    for i in range(456):
        with Image.open(frame(i)) as image:
            require(list(image.size) == size, str(frame(i)))
    # Restore after continuous edits has five additional changing poses.
    # Compare equal camera poses and history ages across different edits.
    for a, b, n in [(149, 245, 19), *((192, j, 24) for j in (288, 336, 384, 432))]:
        for i in range(n):
            if frame(a+i).read_bytes() != frame(b+i).read_bytes():
                if mismatches is None:
                    raise ValueError(f"restoration mismatch {a+i} and {b+i}")
                mismatches.append((path, a+i, b+i))
    if not enabled:
        for i in range(167, 456, 48):
            require(frame(i).read_bytes() == frame(119).read_bytes(), f"direct light {i}")


def distribution(key, values):
    ms = [v / 1e6 for v in values]
    p95 = quantiles(ms, n=100, method="inclusive")[94] if len(ms)>1 else ms[0]
    print(key, "median/p95/max ms", *(round(v, 5) for v in [median(ms), p95, max(ms)]))


def timings(report, enabled):
    s = report["Samples"]
    first = s[0]["GPUSequence"]
    require(report["CompleteTimestamps"] and first > 0, "missing queries")
    for i, f in enumerate(s):
        require(f["GPUSequence"] == first+i and not f["Dropped"], f"query {i}")
        require(min(f["GPUNS"], f["IntervalNS"]) > 0 and (f["PatchesNS"] > 0) == enabled,
                f"durations {i}")
    print("Initial prepare/BVH ms", report["FirstStats"]["PatchPrepareNS"]/1e6,
          report["FirstStats"]["PatchBuildNS"]/1e6)
    print("Whole replay mean ms", sum(f["IntervalNS"] for f in s)/len(s)/1e6)
    # The number of geometry changes is near 5% of the replay. An aggregate
    # percentile may miss every frame that rebuilds the cache.
    if enabled:
        for label, subset in [
            ("geometry", [f for f in s if f["Stats"]["PatchRebuilt"] or f["Stats"]["PatchRefits"]]),
            ("recenter", [f for f in s if f["Stats"]["PatchHistoryCopies"]]),
        ]:
            if subset:
                print(label, len(subset), "frames")
                for field in ("IntervalNS", "PrepareNS"):
                    distribution(label+"."+field, [f[field] for f in subset])
                distribution(label+".BVH", [f["Stats"]["PatchBuildNS"] for f in subset])
    for field in ("IntervalNS", "GPUNS", "OpaqueNS", "PatchesNS", "PrepareNS"):
        distribution(field, [f[field] for f in s])
    for key in s[0]["CPU"]:
        distribution("CPU."+key, [f["CPU"][key] for f in s])
    distribution("BVH", [f["Stats"]["PatchBuildNS"] for f in s])
    print("Peak bytes", {k: max(f["Stats"][k] for f in s) for k in
          ("GPUBytes", "CPUBytes", "PatchScratchBytes", "PatchBVHBytes", "UploadedBytes")})


def verify(project, paths, *, check_settings=None):
    mismatches = []
    scene, instances, faces = imported(project)
    reference = None
    seen = set()
    for path in paths:
        r = json.loads((path / "report.json").read_text())
        samples, run = r["Samples"], r["Run"]
        mode, action = run["Mode"], run["Action"]
        enabled = mode == "on"
        print(path, r["Device"], r["Driver"], mode, action, r["Raster"])
        require(run["Variant"] == "red" and r["Warmup"] == 48, "unexpected run")
        require(r["Raster"] == r["Output"] == ([1920,1080] if scene == "Shared" else [2560,1440]),
                "scale or resolution")
        require([f["Index"] for f in samples] == list(range(456)), "incomplete replay")
        keys = ("Position", "Phase", "Step", "DoorYaw", "SunPitch", "Power",
                "Inserted", "Wall", "Stone", "Chip")
        poses = [[s[k] for k in keys] for s in samples]
        current = (r["Device"], r["Driver"], r["Lighting"], r["Raster"], run["FullShadows"], poses)
        if reference is None:
            reference = current
        require(current == reference, "unmatched settings, camera or edits")
        require(len({s["Position"][0] for s in samples}) > 24, "stationary")
        if enabled:
            q = r["Settings"]
            if check_settings is None:
                require((q["Cascades"], q["PatchSize"], q["Directions"]) == (4, .25, 2), "Low")
                orders = 1
            else:
                orders = check_settings(r)
        for i, s in enumerate(samples):
            g = s["Stats"]
            require(not g["Fallback"] and not g["Skipped"], f"coverage {i}")
            require(s["Frame"] == samples[0]["Frame"] + i, f"dropped pose {i}")
            if not enabled:
                require(not any(g[k] for k in ("Updates", "Sites", "GPUBytes", "UploadedBytes")),
                        "GI active in control")
                continue
            require(g["Updates"] == samples[0]["Updates"]+i and g["Sites"] > 0 and
                    g["Orders"] == orders, f"missing bounce {i}")
            require(g["PatchRebuilt"] == (i in (96,264,288,312,336,408,432)), f"rebuild {i}")
            door = 216 <= i <= 221 or 240 <= i <= 245
            refits = (2 if scene == "Exterior" else 1) if door else int(i in (360,384))
            require(g["PatchRefits"] == refits, f"refits {i}")
            boxes = int(s["Wall"]) + int(s["Inserted"])
            wedges = int(s["Stone"]) + int(s["Chip"])
            require(g["PatchInstances"] == instances+boxes+wedges and
                    g["Faces"] == faces+12*boxes+8*wedges, f"geometry {i}")
            require(g["Lights"] == (5 if s["Power"] else 4), f"lights {i}")
            if i and g["PatchCenter"] != samples[i-1]["Stats"]["PatchCenter"] and i < 96:
                require(g["PatchHistoryCopies"] > 0, f"camera dropped all history {i}")
        if action == "capture":
            captures(path, r["Raster"], enabled, mismatches=mismatches)
        elif action == "measure":
            timings(r, enabled)
        else:
            raise ValueError(action)
        seen.add((mode, action))
    require(seen == {(m,a) for m in ("off","on") for a in ("capture","measure")},
            "both capture and timing pairs required")
    # Preserve a strict verdict while also checking every timing arm.
    if mismatches:
        for path, i, j in mismatches:
            from PIL import ImageChops
            with Image.open(path/f"{i:03}.png") as a, Image.open(path/f"{j:03}.png") as b:
                delta = ImageChops.difference(a.convert("RGB"), b.convert("RGB"))
                print("restoration mismatch", path, i, j, delta.getbbox(), delta.getextrema())
        raise ValueError(f"{len(mismatches)} restoration pairs not byte-identical")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("runs", type=Path, nargs="+")
    args = parser.parse_args()
    verify(args.project, args.runs)
