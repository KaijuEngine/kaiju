"""Isolate masked camera shading costs in the stock Jungle traversal."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
from statistics import mean, median
import subprocess

if __package__:
    from . import foliage_variants as shaders, profile_resolutions as profile
else:
    import foliage_variants as shaders
    import profile_resolutions as profile


UHD = profile.SIZES[-1]
PROBES = ("control", "coverage", "material", "coarse")
ROUNDS = (PROBES, PROBES[::-1], ("material", "control", "coarse", "coverage"))
CONTENT = Path("src/editor/editor_embedded_content/editor_content")


def jobs():
    for i, order in enumerate(ROUNDS, 1):
        for name in order:
            yield UHD, name, f"r{i}"
    for size in profile.SIZES:
        yield size, "control", "stats"
    for name in PROBES[1:]:
        yield UHD, name, "stats"


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def launch(root, exe):
    dataset = Path(os.environ["KAIJU_JUNGLE"]).resolve(strict=True)
    exe = exe.resolve(strict=True)
    # An embedded editor silently ignores every SPIR-V substitution.
    build = subprocess.check_output(["go", "version", "-m", exe], text=True)
    if not any("rawsrc" in field.removeprefix("-tags=").split(",")
               for field in build.split() if field.startswith("-tags=")):
        raise ValueError(f"{exe}: build with -tags=debug,editor,filedrop,rawsrc")
    root.mkdir(parents=True)
    shaders.compile_variants(root / "probe-check")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("KAIJU_")}
    # rawsrc opens ./src at startup. Keep even the control in an isolated copy.
    for name in PROBES:
        content = root / name / CONTENT
        shutil.copytree(shaders.RENDERER.parent, content)
        shutil.copyfile(root / "probe-check" / f"{name}.spv",
                        content / "renderer/spv" / shaders.SHIPPED.name)
    for size, name, trial in jobs():
        cwd = root / name
        out = root / f"{size}-{name}-{trial}"
        settings = dict(KAIJU_JUNGLE=str(dataset), KAIJU_JUNGLE_OUTPUT=str(root),
                        KAIJU_JUNGLE_RESOLUTION=size, KAIJU_HIZ_CURRENT="adaptive",
                        KAIJU_JUNGLE_REQUIRE_ZERO="1", KAIJU_VULKAN_VALIDATION="0",
                        KAIJU_TRAVERSAL_POOL_MIB="32", KAIJU_TRAVERSAL_UPLOAD_MIB="4",
                        KAIJU_GPU_STATS="1" if trial == "stats" else "0")
        info = dict(exeSHA256=digest(exe), settings=settings,
                    shaderSHA256=digest(cwd / CONTENT / "renderer/spv" / shaders.SHIPPED.name))
        for attempt in range(3):
            out.mkdir()
            (out / "launch.json").write_text(json.dumps(info, indent=2), encoding="utf-8")
            print("Running", out.name, flush=True)
            with (out / "run.log").open("wb") as log:
                subprocess.run([exe, "-integrationtest=jungle-traversal"], cwd=cwd, env=env | settings,
                               stdout=log, stderr=subprocess.STDOUT, check=True)
            for path in root.glob("traversal-*"):
                path.rename(out / path.name)
            report = profile.read(out, size, trial)
            if trial != "stats" or attempt == 2 or not (missing := profile.missing_samples(report)):
                break
            reason = f"{out}: missing masked samples at poses {missing}"
            print(reason, "Retaining rejected capture and repeating counters", flush=True)
            out.rename(root / f"rejected-{attempt + 1}-{out.name}")


def workload(report):
    # GPU occupancy and draw ordering can vary. Check the submitted scene,
    # streaming and shadow work independently of GPU measurements.
    return report["CameraSHA256"], [
        (f["Staged"], f["Streaming"], f["Placements"], f["GPU"]["FullCascades"],
         f["GPU"]["Pages"], f["GPU"]["ShadowDispatches"]) for f in report["Frames"]]


def summarize(root):
    expected = {name: digest(root / "probe-check" / f"{name}.spv") for name in PROBES}
    if expected["control"] != digest(shaders.SHIPPED) or len(set(expected.values())) != len(PROBES):
        raise ValueError("Missing or stale shader control")
    runs, counters = [], []
    builds, workloads = {}, {}
    timings = {name: [] for name in PROBES}
    setup = None
    for size, name, trial in jobs():
        out = root / f"{size}-{name}-{trial}"
        r = profile.read(out, size, trial)
        info = json.loads((out / "launch.json").read_bytes())
        stats = trial == "stats"
        build = info["exeSHA256"]
        if builds.setdefault(stats, build) != build or info["shaderSHA256"] != expected[name]:
            raise ValueError(f"{out}: mixed executables or incorrect shader")
        config = profile.configuration(r)
        work = workload(r)
        if (setup is not None and config != setup) or workloads.setdefault(size, work) != work:
            raise ValueError(f"{out}: mixed configuration, camera or workload")
        setup = config
        if stats:
            for i, values in enumerate(profile.counter_rows(r, size, name)):
                counters.append(dict(Size=size, Probe=name, Pose=i, **values))
        else:
            opaque = [f["GPU"]["OpaqueMS"] for f in r["Frames"]]
            if not all(t > 0 for t in opaque):
                raise ValueError(f"{out}: missing opaque timestamp")
            timings[name].append(opaque)
            row = dict(Probe=name, Trial=trial, **profile.measure(r))
            for leg in r["Legs"]:
                row[leg["Name"] + "OpaqueMS"] = mean(opaque[leg["Start"]:leg["End"]])
            runs.append(row)
    poses = [dict(Pose=i, **{name: median(t[i] for t in trials)
                             for name, trials in timings.items()}) for i in range(144)]
    profile.write_csv(root / "runs.csv", runs)
    profile.write_csv(root / "counters.csv", counters)
    profile.write_csv(root / "opaque_ms.csv", poses)
    controls = list(map(mean, timings["control"]))
    for name, trials in timings.items():
        times = list(map(mean, trials))
        saved = median(a - b for a, b in zip(controls, times))
        print(name, "opaque ms", *(round(t, 3) for t in times), "median paired saving", round(saved, 3))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--run", type=Path, help="rawsrc executable for a fresh sweep")
    args = parser.parse_args()
    directory = args.directory.resolve()
    if args.run:
        launch(directory, args.run)
    summarize(directory)
