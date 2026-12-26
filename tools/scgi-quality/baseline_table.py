"""Validate matched workload counters and reproduce the Duo 2 attribution table."""
import argparse
import json
from pathlib import Path


# Ordered by the report, with repeat number in each output suffix.
CONTROLS = {
    "base1": "Reference 1",
    "base2": "Warm reference 2",
    "base3": "Shader-suite reference 3",
    "thin1": "Thin after visibility",
    "clip1": "One-pixel scissor",
    "quarter1": "Quarter-area scissor",
    "noopaque1": "Omit opaque draws",
    "flat1": "Constant solid shader",
    "simple1": "Constant solid and masked",
    "reverse1": "Reverse outer batches",
    "noshadow1": "Omit shadow draws",
    "nocompose1": "Omit combine draw",
    "shell1": "Empty scene lists",
    "nosurface1": "No receiver 1",
    "nosurface2": "No receiver 2",
    "litonly1": "Full light visibility",
    "litbare1": "Full visibility, no receiver",
    "nodirect1": "Skip light accumulation",
    "bare1": "Skip lights and receiver",
}


def compare(reference, sample, probe):
    # The shell removes visibility inputs too. All other interventions
    # happen after visibility and streaming have selected the workload.
    if probe == "shell":
        assert sample["Sent"] == sample["Tested"] == sample["Loads"] == 0
        return
    for key in ("OpaqueTriangles", "OpaqueCalls", "MaskedTriangles", "Tested",
                "Loads", "Texels", "Hidden", "HiddenTriangles", "VisibilityTriangles",
                "CompositeBatches", "ShadowBatches"):
        assert reference[key] == sample[key], (probe, key)
    triangles = reference["OpaqueTriangles"]
    replaced = 0
    if probe in ("nosurface", "litonly", "litbare", "nodirect", "bare", "simple"):
        replaced = triangles
    if probe == "flat":
        replaced = triangles - reference["MaskedTriangles"]
    assert sample["ReplacedTriangles"] == replaced
    assert sample["ClipPixels"] == {"quarter": 960 * 540, "clip": 1}.get(probe, 0)
    assert bool(sample["ReverseStreams"]) == (probe == "reverse")
    if probe == "thin":
        assert 0 < sample["Sent"] < triangles
    else:
        assert sample["Sent"] == (0 if probe == "noopaque" else triangles)


def table(folders):
    runs = {}
    for folder in folders:
        for path in folder.glob("off-red-measure-*.costs.json"):
            name = path.name.removeprefix("off-red-measure-").removesuffix(".costs.json")
            assert name not in runs, f"duplicate {name}"
            runs[name] = json.loads(path.read_text())
    assert runs.keys() == CONTROLS.keys(), runs.keys() ^ CONTROLS.keys()
    reference = runs["base1"]["frames"]
    assert len(reference) == 456
    rows = [
        "| Control | FPS | Frame median / p95 (ms) | Mean frame (ms) | Opaque (ms) | Main GPU (ms) | Late at 30 Hz |",
        "| --- | ---: | ---: | ---: | ---: | ---: | ---: |",
    ]
    for name, label in CONTROLS.items():
        run = runs[name]
        assert run["probe"] == name[:-1], name
        for a, b in zip(reference, run["frames"], strict=True):
            compare(a, b, run["probe"])
        costs = run["costs"]
        wall = costs["wall"]
        rows.append(f"| {label} | {run['fps']:.2f} | {wall['median']:.2f} / {wall['p95']:.2f} "
                    f"| {wall['mean']:.2f} | {costs['opaque']['mean']:.2f} "
                    f"| {costs['gpu']['mean']:.2f} | {run['late30']} |")
    return "\n".join(rows)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folders", nargs="+", type=Path)
    print(table(parser.parse_args().folders))
