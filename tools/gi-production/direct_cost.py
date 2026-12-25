"""Compare direct rendering costs using validated production cost manifests.

Each manifest must come from desktop_visible_cost.py with matched controls.
Mirror the builds separately for each GI mode, holding the simulation fixed.
"""
import argparse
import json
from pathlib import Path

import desktop_visible_cost as cost


def compare(folder, projects=None, prepared=None):
    if projects:
        manifests = [json.loads(Path(str(p)+"-cost", "manifest.json").read_bytes()) for p in projects]
        folder.mkdir(parents=True)
        (folder/"builds.json").write_text(json.dumps(manifests, indent=2)+"\n")
    else:
        manifests = json.loads((folder/"builds.json").read_bytes())
    a, b = manifests
    for m in manifests:
        cost.check_manifest(m)
    if (a == b or a["modes"] != ["off", "live"]
            or dict(a, exe_sha256=b["exe_sha256"], archive=b["archive"]) != b):
        raise ValueError("Expected distinct builds with identical cost settings")
    seen, result = set(), {}
    for mode in a["modes"]:
        controls, witnesses = {}, {}
        rows = [[], []]
        for slot, arm in enumerate((0, 1, 1, 0)):
            m = manifests[arm]
            path = folder/f"tour-{mode}-{slot}-{arm}.csv"
            token = None
            if projects:
                token = cost.launch(path, projects[arm], m, mode, "tour", prepared=prepared)
            current, control, ticks, _, witness = cost.read_block(path, m, mode, "tour")
            if current in seen or token is not None and current != token:
                raise ValueError(f"Token mismatch in {path.name}")
            if controls.setdefault(mode, control) != control or witnesses.setdefault(mode, witness) != witness:
                raise ValueError(f"Different controls or resource counts in {path.name}")
            seen.add(current)
            rows[arm].extend(ticks)
        pairs = list(zip(*rows, strict=True))
        result[mode] = {k: cost.measure.stats([y[k]-x[k] for x, y in pairs]) for k in cost.win.COLS}
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--output", type=Path)
    action.add_argument("--replay", type=Path)
    parser.add_argument("--projects", nargs=2, type=Path)
    parser.add_argument("--prepared", type=Path)
    args = parser.parse_args()
    if bool(args.output) != bool(args.projects) or args.replay and args.prepared:
        parser.error("Use --projects ORIGINAL NEW with --output only")
    projects = [x.resolve() for x in args.projects] if args.output else None
    result = compare((args.output or args.replay).resolve(), projects, args.prepared)
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
