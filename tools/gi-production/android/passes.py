"""Validate mirrored Afterlight sessions and aggregate GPU pass and shadow totals."""
import argparse
from collections import Counter
import json
from pathlib import Path

import session


def aggregate(reports):
    frames = sum(r["Frames"] for r in reports)
    gpu = sum(r["GPU"] for r in reports)
    passes = Counter()
    counts = Counter()
    for report in reports:
        for name, p in report["Passes"].items():
            passes[name] += p["NS"]
            counts[name] += p["Count"]

    def ms(ns):
        return round(ns / frames / 1e6, 6)

    return {
        "frames": frames,
        "shadow_totals": {key: sum(r[key] for r in reports)
                          for key in ("ShadowPagesUpdated", "ShadowDispatches", "FullCascades", "Cached", "Deferred")},
        "calls": dict(counts),
        "mean_frame_ms": {"gpu": ms(gpu), "outside_opaque": ms(gpu - passes["opaque"]),
                          "gpu_minus_pass_sum": ms(gpu - sum(passes.values())),
                          **{"pass/"+key: ms(ns) for key, ns in passes.items()}}
    }


def summarize(folder, allow_partial=False):
    manifest = json.loads((folder / "manifest.json").read_text())
    modes = manifest["modes"]
    if manifest["action"] != "short" or "off" not in modes or len(set(modes)) != len(modes):
        raise ValueError("Expected mirrored short sessions with an off control")
    routes = {}
    result = {"manifest": manifest, "routes": routes}
    tokens = set()
    sizes = set()
    for route in manifest["routes"]:
        blocks = {m: [] for m in modes}
        trials = []
        for trial in range(3):
            order = modes if trial % 2 == 0 else modes[::-1]
            files = [(m, folder / f"{route}-{trial}-{slot}-{m}.csv")
                     for slot, m in enumerate(order + order[::-1])]
            if allow_partial and any(not path.exists() for _, path in files):
                continue
            for mode, path in files:
                token, dims, report = session.read_capture(path, manifest, mode, route)
                if token in tokens:
                    raise ValueError(f"Repeated launch identity for {path.name}")
                tokens.add(token)
                sizes.add(dims)
                blocks[mode].append(report)
            trials.append(trial)
        entry = routes[route] = {"complete_trials": trials, "complete": len(trials) == 3}
        if not trials:
            continue
        summaries = entry["modes"] = {mode: aggregate(reports) for mode, reports in blocks.items()}
        reference = summaries["off"]["mean_frame_ms"]
        for mode, stats in summaries.items():
            current = stats["mean_frame_ms"]
            stats["increment_ms"] = {k: round(current.get(k, 0) - reference.get(k, 0), 6)
                                     for k in sorted(current.keys() | reference.keys())}
    if len(sizes) != 1:
        raise ValueError("Expected completed blocks at one resolution")
    result["extent"] = "x".join(next(iter(sizes))[0])
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--partial", action="store_true", help="Use only complete mirrored trials")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    data = json.dumps(summarize(args.folder, args.partial), indent=2)
    if args.output:
        args.output.write_text(data+"\n")
    else:
        print(data)
