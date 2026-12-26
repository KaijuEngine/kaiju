"""Check a device's default 360-frame dynamic replay and timing pairs."""
import argparse
import json
from pathlib import Path
from statistics import median, quantiles

from PIL import Image


def check(ok, message):
    if not ok:
        raise ValueError(message)


def replay(path, report, enabled):
    def frame(i):
        return path / f"{i:03}.png"

    for i in range(360):
        with Image.open(frame(i)) as image:
            check(list(image.size) == report["Raster"], f"wrong size {frame(i)}")
            if 125 <= i < 144:
                check(not image.convert("RGB").getbbox(), f"light through door {frame(i)}")
    # Door and sun both take six frames. The other edits are instantaneous.
    # Compare restored images at equal history ages and camera positions.
    for a, b, count in [(53, 149, 19), *((96, j, 24) for j in (192, 240, 288, 336))]:
        for i in range(count):
            check(frame(a+i).read_bytes() == frame(b+i).read_bytes(),
                  f"restoration differs {frame(a+i)} vs {frame(b+i)}")
    if not enabled:
        for end in range(71, 360, 48):
            check(frame(23).read_bytes() == frame(end).read_bytes(), f"direct mismatch {frame(end)}")


def timing(samples, enabled):
    first = samples[0]["GPUSequence"]
    for i, s in enumerate(samples):
        check(s["GPUSequence"] == first+i and first > 0 and not s["Dropped"], "lost query")
        check((s["PatchesNS"] > 0) == enabled and min(s["GPUNS"], s["IntervalNS"]) > 0,
              "invalid durations")
    for field in ("IntervalNS", "GPUNS", "OpaqueNS", "PatchesNS", "PrepareNS"):
        values = [s[field] / 1e6 for s in samples]
        print(field, "median/p95 ms", median(values), quantiles(values, n=100, method="inclusive")[94])


def audit(paths):
    reference = None
    arms = set()
    for path in paths:
        r = json.loads((path / "report.json").read_text())
        samples, run = r["Samples"], r["Run"]
        mode, action = run["Mode"], run["Action"]
        print(path, mode, action)
        check(run["Variant"] == "red" and r["Raster"] == r["Output"] and r["Warmup"] == 48,
              "unexpected replay settings")
        check([s["Index"] for s in samples] == list(range(360)), "missing samples")
        keys = ("Frame", "Position", "Phase", "Step", "DoorYaw", "SunPitch", "Power",
                "Inserted", "Wall", "Stone", "Chip")
        poses = [[s[k] for k in keys] for s in samples]
        check(len({s["Position"][0] for s in samples}) > 1, "stationary camera")
        current = (r["Device"], r["Driver"], r["Lighting"], r["Raster"], poses)
        if reference is None:
            reference = current
        check(reference == current, "unmatched devices, lighting, edits or poses")
        enabled = mode == "on"
        for i, s in enumerate(samples):
            g = s["Stats"]
            check(not g["Fallback"] and not g["Skipped"], f"partial coverage at {i}")
            if not enabled:
                check(not any(g[k] for k in ("Updates", "Sites", "GPUBytes", "UploadedBytes")),
                      "GI active in control")
                continue
            check(g["Updates"] == samples[0]["Updates"] + i and g["Sites"] > 0, "missing update")
            check(g["PatchRebuilt"] == (i in (168, 192, 216, 240, 312, 336)), f"rebuild at {i}")
            moving = 120 <= i <= 125 or 144 <= i <= 149 or i in (264, 288)
            check(g["PatchRefits"] == int(moving), f"refit at {i}")
            counts = {"insert": (11, 132), "remove": (9, 108), "replace": (10, 116), "debris": (11, 124)}
            check((g["PatchInstances"], g["Faces"]) == counts.get(s["Phase"], (10, 120)),
                  f"wrong geometry at {i}")
            check(g["Lights"] == (2 if s["Power"] else 1), f"wrong lights at {i}")
        if action == "capture":
            replay(path, r, enabled)
        elif action == "measure":
            check(r["CompleteTimestamps"], "incomplete GPU sequence")
            timing(samples, enabled)
        else:
            raise ValueError(action)
        arms.add((mode, action))
    check(arms == {(m, a) for m in ("off", "on") for a in ("capture", "measure")},
          "need both captures and both timings")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directories", nargs="+", type=Path)
    audit(parser.parse_args().directories)
