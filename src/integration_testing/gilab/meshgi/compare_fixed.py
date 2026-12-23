"""Validate fixed-layer evidence and generate per-device results with Python 3.10+."""
import csv
import math
import re
import statistics as stats
import sys
from pathlib import Path

import compare27 as base

GROUPS = ("controls", "fast", "dense", "combined", "guard")
VIEWS = ("gallery", "turn", "side", "high", "offaxis")
HELD = ("front", "reverse", "relit")
FIELDS = {
    "HELDOUT": "solver view hits misses brightness error mae noise missing ref first_misses first_brightness first_error first_noise first_missing first_ref",
    "VISIBLE": "solver view hits ms first_brightness first_error tail_brightness tail_error replaced_brightness replaced_error gathered_brightness gathered_error missing_donors",
    "SUPPORT": "solver deposited supported light_weighted",
    "CEILING": "solver view sites unmapped rays ms",
}


def rows(folder, files, tag):
    result = []
    for name in files:
        path = folder / (name + ".txt")
        lines = path.read_text(encoding="ascii").splitlines()
        base.require(lines and lines[-1] == "PASS", f"Incomplete {path}")
        for line in lines:
            kind, *values = line.split(": ")[-1].split(",")
            if kind != tag:
                continue
            row = dict(zip(FIELDS[tag].split(), values, strict=True))
            for k in row.keys() - {"view", "solver"}:
                value = float(row[k])
                base.require(math.isfinite(value) and (value >= 0 or
                             (value == -1 and k.startswith("first_"))), line)
                row[k] = value
            result.append(row)
    return result


def read(path):
    with path.open(encoding="utf8") as f:
        return list(csv.DictReader(f))


def device(folder):
    logs = [folder / (group + ".txt") for group in GROUPS]
    base.main(logs)
    data, config = base.read(logs)
    for extra in ("visible", "ceiling", "repeat"):
        _, actual = base.read([folder / (extra + ".txt")])
        base.require(config == actual, f"Mismatch {extra}")
    summary = read(folder / "results27.csv")
    names = [r["solver"] for r in summary]
    base.require(set(names) == {"indexed", "fine", "geometry", "geometryhq", "flux", "fluxhq", "surface", "lifted"}, names)
    held = rows(folder, ("blind", *GROUPS[1:]), "HELDOUT")
    base.unique(held, "solver view", [(n, v) for n in names for v in HELD])
    for v in HELD:
        ref = {(r["hits"], r["ref"], r["first_ref"]) for r in held if r["view"] == v}
        base.require(len(ref) == 1, f"Unpaired {v}")
    base.save(folder, "held", held)
    for tag, file, modes, views in [
        ("VISIBLE", "visible", ("geometryhq", "surface"), VIEWS),
        ("HELDOUT", "ceiling", ("geometryhq", "geometryhqexact", "wide", "wideexact"), VIEWS),
        ("CEILING", "ceiling", ("geometryhq", "wide"), [v for v in VIEWS if v != "turn"]),
        ("SUPPORT", "guard", ("flux", "fluxhq", "lifted"), ()),
    ]:
        items = rows(folder, [file], tag)
        if views:
            base.unique(items, "solver view", [(m, v) for m in modes for v in views])
        else:
            base.unique(items, "solver", [(m,) for m in modes])
        base.save(folder, "sites" if tag == "HELDOUT" else tag.lower(), items)

    baseline = next(r for r in summary if r["solver"] == "indexed")
    for r in summary:
        name = r["solver"]
        samples = [s for s in held if s["solver"] == name]
        motion = [s for s in data["FRAME27"] if s["solver"] == name and s["phase"] == "relight"]
        r["blind_worst"] = max(s["error"] for s in samples)
        r["blind_min"] = min(s["brightness"] for s in samples)
        r["blind_max"] = max(s["brightness"] for s in samples)
        r["light_rays"] = stats.mean(s["light_discovery"] for s in motion)
        r["other_checks"] = stats.mean(s["discovery"] for s in motion)
        combined = float(r["fresh"]) + r["light_rays"]
        r["combined_rays"] = combined
        failures = r["failed_checks"].split()
        if combined > .2 * float(baseline["fresh"]):
            failures.append("combined_rays")
        if r["blind_worst"] > .15:
            failures.append("blind_error")
        if r["blind_min"] < .95 or r["blind_max"] > 1.05:
            failures.append("blind_brightness")
        r["failed_checks"] = " ".join(failures)
    base.save(folder, "fixed", summary)


def render(root):
    trials = []
    for block in ("render", "render2", "render3"):
        for name in ("indexed", "geometryhq", "fluxhq", "surface", "lifted", "geometryhq-upload", "surface-upload"):
            directory = root / block / name
            frames = read(directory / "frames.csv")
            expected = [(i, gi, j) for i, gi in enumerate((0, 1, 1, 0)) for j in range(96)]
            actual = [(int(f["block"]), int(f["gi"]), int(f["frame"])) for f in frames]
            base.require(expected == actual, f"Invalid ABBA frames {directory}")
            base.require(all(f["width"] == "1280" and f["height"] == "720" and
                             float(f["gpu_ms"]) > 0 for f in frames), str(directory))
            log = (directory / "log.txt").read_text(encoding="utf8", errors="replace")
            base.require("captures saved" in log, str(directory))
            def mean(field, gi=1):
                return stats.mean(float(f[field]) for f in frames if int(f["gi"]) == gi)
            out = dict(solver=name, trial=block, direct=mean("frame_ms", 0), combined=mean("frame_ms"),
                       delta_ms=mean("frame_ms")-mean("frame_ms", 0), gpu_delta_ms=mean("gpu_ms")-mean("gpu_ms", 0),
                       upload=mean("upload_bytes"), pack_ms=mean("pack_ms"), submit_ms=mean("submit_ms"),
                       drops=mean("pack_drops"), clipped=mean("clipped_channels"))
            for key in ("changed_pixels", "sampled_hits", "cpu_gpu_mae_8bit", "cpu_covered", "cpu_only_lit", "gpu_only_lit"):
                out[key] = float(re.search(r"\b" + key + r"=([0-9.]+)", log)[1])
            trials.append(out)
    base.save(root, "vulkan", trials)
    for name in dict.fromkeys(r["solver"] for r in trials):
        print(name, *(round(stats.median(r[k] for r in trials if r["solver"] == name), 4)
                      for k in ("delta_ms", "gpu_delta_ms", "cpu_gpu_mae_8bit", "drops", "clipped")))


if __name__ == "__main__":
    for arg in sys.argv[1:]:
        path = Path(arg)
        if (path / "render").is_dir():
            render(path)
        else:
            device(path)
