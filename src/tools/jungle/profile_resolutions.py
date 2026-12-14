"""Profile the built-in Jungle traversal. Run from the checkout root with Python 3.10+."""

import argparse
import csv
import hashlib
import json
import math
import os
from pathlib import Path
from statistics import mean, median
import subprocess
import warnings

SIZES = ("1280x720", "1920x1080", "2560x1440", "3840x2160")
# Reverse and interleave the timed rounds. Collect hardware counters separately.
ROUNDS = (("r1", SIZES), ("stats", SIZES[::-1]), ("r2", SIZES[::-1]),
          ("r3", (SIZES[1], SIZES[3], SIZES[0], SIZES[2])))


def launch(root, exe):
    dataset = Path(os.environ["KAIJU_JUNGLE"]).resolve(strict=True)
    exe = exe.resolve(strict=True)
    digest = hashlib.sha256(exe.read_bytes()).hexdigest()
    root.mkdir(parents=True)
    # All runs reuse the converted textures in this new directory.
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KAIJU_")}
    for mode, sizes in ROUNDS:
        for size in sizes:
            out = root / f"{size}-{mode}"
            out.mkdir()
            settings = dict(KAIJU_JUNGLE=str(dataset), KAIJU_JUNGLE_OUTPUT=str(root),
                            KAIJU_JUNGLE_RESOLUTION=size, KAIJU_HIZ_CURRENT="adaptive",
                            KAIJU_JUNGLE_REQUIRE_ZERO="1", KAIJU_VULKAN_VALIDATION="0",
                            KAIJU_GPU_STATS="1" if mode == "stats" else "0")
            print("Running", out.name, flush=True)
            (out / "launch.json").write_text(json.dumps(
                dict(exeSHA256=digest, settings=settings), indent=2), encoding="utf-8")
            with (out / "run.log").open("wb") as log:
                subprocess.run([exe, "-integrationtest=jungle-traversal"], env=env | settings,
                               stdout=log, stderr=subprocess.STDOUT, check=True)
            for path in root.glob("traversal-*"):
                path.rename(out / path.name)
            read(out, size, mode)


def read(out, size, mode):
    r = json.loads((out / "traversal-report.json").read_bytes())
    idle = r["Idle"]
    counters = mode == "stats"
    if not (r["Complete"] and len(r["Frames"]) == 144 and len(r["Checks"]) == 5
            and f"{r['Width']}x{r['Height']}" == size and not r.get("MovingPoses")
            and r["ReturnImage"]["Pixels"] == r["Width"] * r["Height"]
            and r["OcclusionMode"] == "adaptive" and r["ShadowMode"] == "incremental"
            and r["TemporalAA"] and r["GrassShadowLOD"] and r["ReceiverCulling"]
            and not r["Validation"] and r["PacingBudgetMS"] == 0
            and r["PipelineStatistics"] == ("enabled" if counters else "disabled")
            and idle["Frames"] == 360 and idle["TotalMallocs"] == idle["TotalBytes"] == idle["GCs"] == 0):
        raise ValueError(f"{out}: invalid configuration, incomplete run or idle allocation")
    for check in r["Checks"]:
        if check["Expected"] <= 0 or check["Expected"] != check["Visible"] + check["Occluded"]:
            raise ValueError(f"{out}: failed visibility check at pose {check['Pose']}")
    for i, frame in enumerate(r["Frames"]):
        gpu = frame["GPU"]
        stats = gpu.get("Statistics")
        if not (i == frame["Pose"] == gpu["Pose"] and gpu["GPUMS"] > 0 and frame["WallMS"] > 0
                and bool(stats) == counters and (not stats or (
                    stats["Supported"] and stats["Queries"] > 0 and stats["Dropped"] == 0))):
            raise ValueError(f"{out}: invalid GPU sample at pose {i}")
    return r


def measure(r):
    frames = r["Frames"]
    g = [f["GPU"] for f in frames]
    gpu = sorted(p["GPUMS"] for p in g)
    wall = sorted(f["WallMS"] for f in frames)
    result = {"ThroughputFPS": 1000 / mean(wall), "IdleWallMedianMS": r["Idle"]["MedianMS"]}
    for name, values in (("GPU", gpu), ("Wall", wall)):
        for percentile in (50, 95, 99):
            result[f"{name}P{percentile}MS"] = values[math.ceil(len(values) * percentile / 100) - 1]
        result[name + "MaxMS"] = max(values)
        result[name + "Over16_67MS"] = sum(t > 16.67 for t in values)
    result["RecordP99MS"] = sorted(p["RecordMS"] for p in g)[math.ceil(len(g) * .99) - 1]
    result["MeanGPUMS"] = mean(gpu)
    result["MeanOpaqueMS"] = mean(p["OpaqueMS"] for p in g)
    result["MeanShadowMS"] = mean(sum(p["ShadowMS"]) for p in g)
    for i in range(3):
        result[f"MeanCascade{i}MS"] = mean(p["ShadowMS"][i] for p in g)
    return result


def write_csv(path, rows):
    with path.open("w", newline="", encoding="utf-8") as f:
        writer = csv.DictWriter(f, fieldnames=rows[0].keys())
        writer.writeheader()
        writer.writerows(rows)


def configuration(r):
    return tuple(r[k] for k in (
        "SceneSHA256", "SourceSHA256", "GPUName", "DriverVersion", "GoVersion",
        "GOMAXPROCS", "Warmup", "PoolMiB", "UploadMiB", "OcclusionMode", "ShadowMode",
        "GrassShadowLOD", "ReceiverCulling", "RenderThread", "ClusteredLighting",
        "TemporalAA", "SplitInstances", "SurfacePlacements", "VirtualSections",
        "Ranges", "PageSize", "PlacementUploadBudgetBytes"))


def invocations(stats):
    counts = {}
    for surface in ("Solid", "Masked"):
        for stage in ("Vertex", "Clipping", "Fragment", "SamplesPassed"):
            camera = shadow = None
            if stage != "SamplesPassed" or stats.get("PreciseOcclusion"):
                camera = sum(stats[group + surface][stage] for group in ("Early", "Late"))
                shadow = stats["Shadow" + surface][stage]
            counts["Camera" + surface + stage] = camera
            counts["Shadow" + surface + stage] = shadow
    return counts


def missing_samples(report, *, required=True):
    # The built-in path sees foliage at every pose. Zero is a legal result
    # for arbitrary draws, but indicates an incomplete capture on this route.
    missing = []
    for f in report["Frames"]:
        stats = f["GPU"]["Statistics"]
        if not stats.get("PreciseOcclusion"):
            if required:
                raise ValueError("Precise occlusion queries are unavailable")
            continue
        counts = invocations(stats)
        if not counts["CameraMaskedSamplesPassed"] or not counts["CameraMaskedFragment"]:
            missing.append(f["Pose"])
    return missing


def counter_rows(report, size, name, *, required=True):
    missing = missing_samples(report, required=required)
    if missing:
        warnings.warn(f"{size} {name}: rejecting occlusion counts for entire run. "
                      f"Missing masked samples at poses {missing}")
    for f in report["Frames"]:
        values = invocations(f["GPU"]["Statistics"])
        if missing:
            # Never average partial data. Pipeline statistics have their own pool.
            for key in values:
                if key.endswith("SamplesPassed"):
                    values[key] = None
        yield values


def summarize(root):
    runs, poses = [], []
    common = None
    for size in SIZES:
        camera = None
        timed = []
        for mode, _ in ROUNDS:
            out = root / f"{size}-{mode}"
            r = read(out, size, mode)
            launch_info = json.loads((out / "launch.json").read_bytes())
            setup = launch_info["exeSHA256"], configuration(r)
            # The camera fingerprint includes width and height.
            if ((common is not None and common != setup) or
                    (camera is not None and camera != r["CameraSHA256"])):
                raise ValueError(f"{out}: mixed settings or camera")
            common, camera = setup, r["CameraSHA256"]
            if mode == "stats":
                diagnostic = r
            else:
                runs.append(dict(Size=size, Trial=mode, **measure(r)))
                timed.append(r)
        for i, counts in enumerate(counter_rows(diagnostic, size, "stats", required=False)):
            g = [r["Frames"][i]["GPU"] for r in timed]
            row = dict(Size=size, Pose=i)
            for key in ("GPUMS", "WallMS", "RecordMS", "FenceMS", "OpaqueMS"):
                row[key] = median(p[key] for p in g)
            row["ShadowMS"] = median(sum(p["ShadowMS"]) for p in g)
            for j in range(3):
                row[f"Cascade{j}MS"] = median(p["ShadowMS"][j] for p in g)
            row.update(counts)
            poses.append(row)
    write_csv(root / "runs.csv", runs)
    write_csv(root / "poses.csv", poses)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path, help="profile directory")
    parser.add_argument("--run", type=Path, help="engine executable for a fresh sweep, otherwise summarize existing data")
    args = parser.parse_args()
    directory = args.directory.resolve()
    if args.run:
        launch(directory, args.run)
    summarize(directory)
