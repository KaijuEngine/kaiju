"""Check original 1080p PNGs and report timings from independent timed replays."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

import numpy as np
from PIL import Image

ARMS = ("off-medium", "on-low", "on-one", "on-filter", "on-raw", "on-black", "on-medium")


def report(path, arm, action, ref=None):
    r = json.loads((path / "report.json").read_text())
    mode, variant = arm.split("-")
    assert (r["Run"]["Mode"], r["Run"]["Variant"], r["Run"]["Action"]) == (mode, variant, action)
    assert r["Warmup"] == 48 and r["Raster"] == r["Output"] == [1920, 1080]
    opt = r["Settings"]
    on = mode == "on"
    multi = on and variant not in ("low", "one", "filter")
    spatial = on and variant not in ("low", "one", "raw")
    assert opt["MultiBounce"] == multi and opt["SpatialFilter"] == spatial
    if on:
        assert opt["Mode"] == 1 and opt["PatchSize"] == (.25 if variant == "low" else .125)
        assert opt["Cascades"] == 4 and opt["Directions"] == 2
        assert opt["TemporalFrames"] == (0 if variant == "low" else 32)
    else:
        assert opt["Mode"] == 0 and not r["Stats"]["GPUBytes"]
    if action != "still":
        assert len(r["Samples"]) == 120
    for i, s in enumerate(r["Samples"]):
        t = s["Stats"]
        assert not t["Fallback"] and t["PatchFeedback"] == multi and t["PatchFiltered"] == spatial
        if action != "still":
            assert s["Index"] == i and s["Frame"] == r["Samples"][0]["Frame"] + i
            assert t["Lights"] == int(on and not 48 <= i < 72)
            if ref:
                assert s["Position"] == ref["Samples"][i]["Position"]
        if on:
            assert t["Faces"] == 132 and t["PatchInstances"] == 11 and t["PatchMeshes"] == 1
            assert t["Orders"] == (2 if multi else 1) and t["Sites"] > 0
            assert s["Updates"] == r["Warmup"] + s["Index"]
        else:
            assert not s["Updates"]
    return r


def read(path, index):
    with Image.open(path / f"{index:03d}.png") as im:
        assert im.size == (1920, 1080)
        return np.asarray(im.convert("RGB"))


def measure(x):
    floor = x[460:660, 1100:1400, 0].astype(float)
    wall = x[140:340, 500:800, 0]
    return dict(red=floor.mean(), roughness=np.abs(np.diff(floor, axis=1)).mean(),
                wall=wall.mean(), shieldPeak=int(x[440:, 1040:].max()))


def check(root, mobile, movies, motion_only, first):
    def path(arm, action="capture", n=1):
        if mobile:
            return root / "duo-medium" / f"{arm}-{action}-alc{first+n-1}"
        prefix = {"capture": "motion", "still": "energy", "measure": f"time{n}"}[action]
        return root / f"alcove-{prefix}-{arm}"

    ref = report(path(ARMS[0]), ARMS[0], "capture")
    assert len({tuple(s["Position"]) for s in ref["Samples"]}) >= 12
    print(ref["Device"], ref["Driver"], "native", ref["Output"])
    traces = {}
    for arm in ARMS:
        p = path(arm)
        r = report(p, arm, "capture", ref)
        seq, hashes = [], []
        for i in range(120):
            x = read(p, i)
            hashes.append(hashlib.sha256(x).digest())
            sample = measure(x)
            if 48 <= i < 72:
                assert not x.any(), (arm, i, "blackout")
            else:
                assert x[600:720, 510:680, 0].min() > 200, (arm, i, "beam")
                if arm in ("on-medium", "on-raw"):
                    if i in (0, 72):
                        assert sample["shieldPeak"] == 0, (arm, i, "instantaneous feedback")
                    else:
                        assert sample["red"] > 0, (arm, i, "no second bounce")
                else:
                    assert sample["shieldPeak"] == 0, (arm, i, "shield leak")
                if arm in ("on-black", "off-medium"):
                    assert sample["wall"] == 0
                elif i in (47, 119):
                    assert sample["wall"] > 0
            seq.append(sample)
        assert hashes[:48] == hashes[72:], (arm, "restoration")
        traces[arm] = seq
        t = r["FirstStats"]
        print(arm, "sites/CPU/GPU/BVH bytes/build ns/prepare ns",
              *(t[k] for k in ("Sites", "CPUBytes", "GPUBytes", "PatchBVHBytes", "PatchBuildNS", "PatchPrepareNS")),
              "floor R", *(round(seq[i]["red"], 4) for i in (0, 1, 23, 47, 48, 72, 119)),
              "wall R", round(seq[47]["wall"], 4), "floor horizontal abs diff", round(seq[47]["roughness"], 5))
    assert traces["on-medium"][47]["roughness"] < traces["on-raw"][47]["roughness"]
    p = path("on-steady", "still")
    r = report(p, "on-steady", "still")
    steady = {s["Index"]: measure(read(p, s["Index"])) for s in r["Samples"]}
    assert 479 in steady
    print("steady at equal poses, frame, wall R, floor R")
    for i, sample in steady.items():
        if i % 24 == 23:
            print(i, round(sample["wall"], 3), round(sample["red"], 3))
    traces["steady"] = steady
    name = "duo-alcove" if mobile else "desktop-alcove"
    (root / (name + ".json")).write_text(json.dumps(traces, indent=1))
    if movies:
        for arm in ("on-medium", "on-low"):
            subprocess.run(["ffmpeg", "-n", "-loglevel", "error", "-filter_complex_threads", "3",
                "-threads", "3", "-framerate", "24", "-i", str(path(ARMS[0]) / "%03d.png"),
                "-threads", "3", "-framerate", "24", "-i", str(path(arm) / "%03d.png"),
                "-filter_complex", "[0:v]scale=960:540[a];[1:v]scale=960:540[b];[a][b]hstack",
                "-an", "-pix_fmt", "yuv420p", "-c:v", "libx264", "-crf", "14", "-threads", "4",
                "-movflags", "+faststart", str(root / f"{name}-{arm}.mp4")], check=True)
    if motion_only:
        return
    for n in ((1, 2) if mobile else (2, 3)):
        arms = ["off-medium", "on-low", "on-medium"]
        if not mobile and n == 3:
            arms += ["on-one", "on-raw", "on-filter"]
        for arm in arms:
            p = path(arm, "measure", n)
            r = report(p, arm, "measure", ref)
            assert r["CompleteTimestamps"] and all(
                (s["PatchesNS"] > 0) == arm.startswith("on-") and not s["Dropped"] for s in r["Samples"])
            print(p.name, "ms median/p95", {k: np.round(np.percentile(
                [s[k] for s in r["Samples"]], [50, 95]) / 1e6, 5).tolist()
                for k in ("IntervalNS", "GPUNS", "PatchesNS", "OpaqueNS", "PrepareNS")})


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("--first", type=int, default=1, help="first mobile replay ID")
    parser.add_argument("--mobile", action="store_true")
    parser.add_argument("--movies", action="store_true")
    parser.add_argument("--motion-only", action="store_true")
    check(**vars(parser.parse_args()))
