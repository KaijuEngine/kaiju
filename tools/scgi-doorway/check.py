"""Check one device's matched doorway replays. Requires Pillow."""
import argparse
import json
from pathlib import Path
from statistics import mean, quantiles, median

from PIL import Image, ImageStat


def check(ok, message):
    if not ok:
        raise ValueError(message)


def summarize(values):
    return [round(v * 1e-6, 6) for v in
            (median(values), quantiles(values, n=100, method="inclusive")[94])]


def timed(report, enabled):
    frames = report["Samples"]
    check(report["CompleteTimestamps"], "missing GPU timestamps")
    seq = [s["GPUSequence"] for s in frames]
    check(seq[0] > 0 and seq == list(range(seq[0], seq[0] + len(seq))), "incomplete GPU sequence")
    for s in frames:
        check(s["Dropped"] == 0 and min(s["IntervalNS"], s["GPUNS"]) > 0, "invalid timing")
        check((s["PatchesNS"] > 0) == enabled, "unexpected patch pass")
    times = {key: summarize([s[key] for s in frames])
             for key in ("IntervalNS", "GPUNS", "PatchesNS", "OpaqueNS", "PrepareNS")}
    for key in ("Setup", "Record", "Submit", "Present"):
        times["CPU." + key] = summarize([s["CPU"][key] for s in frames])
    return {"median_p95_ms": times, "cold": report["FirstStats"]}


def region(im, y):
    x = im.width // 2
    y = round(im.height * y)
    half = round(im.height * 0.032)
    return ImageStat.Stat(im.crop((x-half, y-half, x+half, y+half))).mean[:3]


def capture(path, report, enabled, variant):
    wall, floor = [], []
    primary = 2 if variant == "blue" else 0
    for s in report["Samples"]:
        file = path / f"{s['Index']:03}.png"
        with Image.open(file) as im:
            check(list(im.size) == report["Output"], f"wrong size in {file}")
            wall.append(region(im, .42))
            floor.append(region(im, .89))
            if variant == "dark":
                check(im.convert("RGB").getbbox() is None, f"sun-off energy in {file}")
                continue
            check(floor[-1][primary] > max(floor[-1][2-primary], floor[-1][1]),
                  f"incorrect direct floor color in {file}")
            if enabled:
                check(wall[-1][primary] > max(wall[-1][2-primary], wall[-1][1]),
                      f"missing reflected color in {file}")
            else:
                check(max(wall[-1]) == 0, f"unshaded wall in {file}")
    return {"wall_rgb": list(map(mean, zip(*wall))), "floor_rgb": list(map(mean, zip(*floor))),
            "wall_max_adjacent_delta": max(abs(x-y) for a, b in zip(wall, wall[1:])
                                            for x, y in zip(a, b))}


def audit(paths):
    ref, arms, timings, rows = None, set(), {}, {}
    for path in paths:
        r = json.loads((path / "report.json").read_text())
        run, stats = r["Run"], r["Stats"]
        mode, variant = run["Mode"], run["Variant"]
        enabled = mode == "on"
        frames = r["Samples"]
        check([s["Index"] for s in frames] == list(range(120)), f"missing frames in {path}")
        check(r["Output"] == r["Raster"] and r["Warmup"] == 48, f"unexpected settings in {path}")
        check(not stats["Fallback"] and not stats["Skipped"], f"partial coverage in {path}")
        check((stats["GPUBytes"] > 0) == enabled and (stats["Updates"] > 0) == enabled,
              f"incorrect GI mode in {path}")
        check(enabled or not stats["UploadedBytes"], f"GI upload while disabled in {path}")
        poses = [(s["Frame"], s["Position"]) for s in frames]
        check(len({p[0] for _, p in poses}) > 1, f"stationary camera in {path}")
        matched = (r["Device"], r["Driver"], r["Raster"], r["Lighting"], poses)
        if ref is None:
            ref = matched
        check(ref == matched, f"unmatched device, lighting, resolution or motion in {path}")
        if run["Action"] == "capture":
            rows[str(path)] = capture(path, r, enabled, variant)
            arms.add((mode, variant))
        elif run["Action"] == "measure":
            rows[str(path)] = timed(r, enabled)
            timings[mode, variant] = timings.get((mode, variant), 0) + 1
        else:
            raise ValueError(f"unexpected action in {path}")
    for mode in ("off", "on"):
        for variant in ("red", "blue", "dark"):
            check((mode, variant) in arms, f"missing {mode} {variant} capture")
        check(timings.get((mode, "red"), 0) >= 1, f"missing {mode} red timing")
    return {"device": ref[0], "driver": ref[1], "resolution": ref[2], "runs": rows}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("runs", type=Path, nargs="+")
    print(json.dumps(audit(parser.parse_args().runs), indent=2))
