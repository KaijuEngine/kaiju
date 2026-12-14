"""Profile 4K Jungle camera geometry. Run from the repository root."""

import argparse
from collections import Counter, defaultdict
import json
import os
from pathlib import Path
from statistics import mean, median
import subprocess

if __package__:
    from . import geometry_variants as probes, profile_foliage as foliage, profile_resolutions as profile
else:
    import geometry_variants as probes
    import profile_foliage as foliage
    import profile_resolutions as profile


SIZE = profile.SIZES[-1]
FIRST = ("control", "cut", "tiny", "discard", "skip")
COUNTS = ("InputPrimitives", "Vertex", "Clipping", "Fragment")
BUCKETS = ("ClippedAway", "UnderQuarterPixel", "UnderPixel", "NoCenter")


def jobs():
    for name in probes.BUILDS:
        yield name, "stats"
    for i, order in enumerate((FIRST, FIRST[::-1], ("control", "cut")), 1):
        for name in order:
            yield name, f"r{i}"


def launch(root):
    dataset = Path(os.environ["KAIJU_JUNGLE"]).resolve(strict=True)
    root.mkdir(parents=True)
    probes.build_variants(root / "build")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KAIJU_")}
    startup = None
    if os.name == "nt":
        startup = subprocess.STARTUPINFO()
        startup.dwFlags |= subprocess.STARTF_USESHOWWINDOW
        startup.wShowWindow = subprocess.SW_HIDE
    for name, trial in jobs():
        exe = root / "build" / f"{name}.exe"
        out = root / f"{SIZE}-{name}-{trial}"
        out.mkdir()
        settings = dict(KAIJU_JUNGLE=str(dataset), KAIJU_JUNGLE_OUTPUT=str(root),
                        KAIJU_JUNGLE_RESOLUTION=SIZE, KAIJU_HIZ_CURRENT="adaptive",
                        KAIJU_JUNGLE_REQUIRE_ZERO="1", KAIJU_VULKAN_VALIDATION="0",
                        KAIJU_TRAVERSAL_POOL_MIB="32", KAIJU_TRAVERSAL_UPLOAD_MIB="4",
                        KAIJU_GPU_STATS="1" if trial == "stats" else "0")
        info = dict(exeSHA256=foliage.digest(exe), settings=settings)
        (out / "launch.json").write_text(json.dumps(info, indent=2), encoding="utf-8")
        print("Running", out.name, flush=True)
        with (out / "run.log").open("wb") as log:
            subprocess.run([exe, "-integrationtest=jungle-traversal"], cwd=probes.SRC.parent,
                           env=env | settings, stdout=log, stderr=subprocess.STDOUT,
                           startupinfo=startup, check=True)
        # Only texture conversion is shared between runs.
        for path in root.glob("traversal-*"):
            path.rename(out / path.name)
        if name in probes.ATTRIBUTION:
            (root / "camera-geometry.json").rename(out / "camera-geometry.json")
        profile.read(out, SIZE, trial)


def camera(gpu, surface="Masked"):
    stats = gpu["Statistics"]
    return {k: sum(stats[s + surface][k] for s in ("Early", "Late")) for k in COUNTS}


def estimate(row):
    # Weight inside each draw before pooling. The sample cap otherwise
    # systematically underweights the largest sections.
    n = row["Sampled"]
    triangles = row["Triangles"]
    if not (0 < n <= triangles == row["InputPrimitives"] and
            0 <= row["ClippedAway"] <= n and
            0 <= row["UnderQuarterPixel"] <= row["UnderPixel"] <= n - row["ClippedAway"] and
            0 <= row["NoCenter"] <= n - row["ClippedAway"]):
        raise ValueError(f"Invalid coverage counts at pose {row['Pose']}")
    return {f"Est{k}": triangles * row[k] / n for k in BUCKETS}


def attribution(name, rows, frames):
    totals = defaultdict(Counter)
    by_pose = [Counter() for _ in frames]
    for row in rows:
        pose = row["Pose"]
        if not 0 <= pose < len(frames):
            raise ValueError(f"Invalid geometry pose {pose}")
        counts = {k: row[k] for k in COUNTS}
        by_pose[pose].update(counts)
        key = tuple(row[k] for k in ("Prototype", "Name", "Section", "Band", "MinPixels", "MaxPixels"))
        totals[key].update(dict(**counts, **estimate(row), Sampled=row["Sampled"],
                                Placements=row["Placements"], Vertices=row["Vertices"]))
    bands = [dict(Probe=name, Prototype=p, Name=label, Section=s, Band=b, MinPixels=lo,
                  MaxPixels=hi, **values) for (p, label, s, b, lo, hi), values in sorted(totals.items())]
    residuals = []
    for frame, counted in zip(frames, by_pose):
        total = camera(frame["GPU"])
        remaining = {k: total[k] - counted[k] for k in COUNTS}
        if not counted or min(remaining.values()) < 0 or (not remaining["InputPrimitives"] and any(remaining.values())):
            raise ValueError(f"Missing or inconsistent geometry at pose {frame['Pose']}")
        # Non-paged masked draws do not have placement IDs or sampled coverage.
        residuals.append(dict(Probe=name, Pose=frame["Pose"], **remaining))
    return bands, residuals


def workload(report):
    # The cut changes camera dispatches. Diagnostic readback can grow the arena.
    excluded = {"VisibilityDispatches", "SharedDispatches", "ArenaBytes"}
    result = []
    for frame in report["Frames"]:
        gpu = frame["GPU"]
        placements = {k: v for k, v in frame["Placements"].items() if k not in excluded}
        result.append((frame["Staged"], frame["Streaming"], placements,
                       gpu["FullCascades"], gpu["Pages"], gpu["ShadowDispatches"]))
    return profile.configuration(report), report["CameraSHA256"], result


def summarize(root):
    counters, bands, residuals, runs = [], [], [], []
    times = defaultdict(list)
    hashes = {name: foliage.digest(root / "build" / f"{name}.exe") for name in probes.BUILDS}
    if len(set(hashes.values())) != len(hashes):
        raise ValueError("Geometry probe builds must be distinct")
    controls = {}
    setup = None
    for name, trial in jobs():
        out = root / f"{SIZE}-{name}-{trial}"
        info = json.loads((out / "launch.json").read_bytes())
        report = profile.read(out, SIZE, trial)
        work = workload(report)
        if info["exeSHA256"] != hashes[name] or (setup is not None and setup != work):
            raise ValueError(f"{out}: mixed build, workload or camera")
        setup = work
        frames = report["Frames"]
        if trial == "stats":
            probes.check_counters(name, report, controls.get("control"))
            if name in ("control", "cut"):
                controls[name] = report
            if name in probes.ATTRIBUTION:
                reference = controls["cut" if name in probes.CUT else "control"]
                for frame, ref in zip(frames, reference["Frames"]):
                    for surface in ("Solid", "Masked"):
                        a, b = camera(frame["GPU"], surface), camera(ref["GPU"], surface)
                        if any(a[k] != b[k] for k in ("InputPrimitives", "Clipping")):
                            raise ValueError(f"{out}: attribution changed geometry at pose {frame['Pose']}")
                rows = json.loads((out / "camera-geometry.json").read_bytes())
                groups, extra = attribution(name, rows, frames)
                bands.extend(groups)
                residuals.extend(extra)
            for f in frames:
                gpu = f["GPU"]
                stages = gpu["OpaqueStages"]
                if stages["EarlyMS"] <= 0 or stages["VirtualMS"] <= 0:
                    raise ValueError(f"{out}: missing opaque checkpoints")
                solid = {f"Solid{k}": v for k, v in camera(gpu, "Solid").items()}
                counters.append(dict(Probe=name, Pose=f["Pose"], **camera(gpu), **solid, **stages))
        else:
            opaque = [f["GPU"]["OpaqueMS"] for f in frames]
            if not all(t > 0 for t in opaque):
                raise ValueError(f"{out}: missing opaque timestamps")
            times[name].append(opaque)
            start = report["Legs"][-1]["Start"]
            runs.append(dict(Probe=name, Trial=trial, **profile.measure(report),
                             ReturnOpaqueMS=mean(opaque[start:]),
                             ReturnGPUMS=mean(f["GPU"]["GPUMS"] for f in frames[start:])))
    poses = [dict(Pose=i, **{name: median(t[i] for t in trials)
                            for name, trials in times.items()}) for i in range(144)]
    for key, values in (("runs", runs), ("opaque_ms", poses), ("counters", counters),
                        ("bands", bands), ("nonpaged", residuals)):
        profile.write_csv(root / f"{key}.csv", values)
    for name, trials in times.items():
        print(name, "opaque ms", *(round(mean(t), 3) for t in trials))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--run", action="store_true", help="build and launch a fresh sweep")
    args = parser.parse_args()
    directory = args.directory.resolve()
    if args.run:
        launch(directory)
    summarize(directory)
