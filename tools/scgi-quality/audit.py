"""Validate all four desktop tiers against the same GI-off trajectory."""
from argparse import ArgumentParser
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scgi-bistro"))
from check import distribution, require, verify

# Values in the game settings report, before expansion of zero defaults.
tiers = {
    "low":    (.25,     4, 2,  0, 0, 0),
    "medium": (.125,    4, 2, 32, 0, 0),
    "high":   (.09375,  5, 4, 16, 2, 1),
    "ultra":  (.0625,   6, 8,  8, 2, 3),
}


def settings(r, tier, hardware):
    q = r["Settings"]
    names = ("PatchSize", "Cascades", "Directions", "TemporalFrames",
             "WarmupMultiplier", "DenoisePasses")
    expected = tiers[tier]
    require(tuple(q[n] for n in names) == expected, (tier, q))
    feedback = tier != "low"
    probe = tier in ("high", "ultra")
    require(q["Mode"] == 1 and q["HardwareQueries"] == hardware and
            q["DistanceFallback"] == probe and q["MultiBounce"] == feedback and
            q["SpatialFilter"] == feedback, q)
    start = r["FirstStats"]
    stats = [s["Stats"] for s in r["Samples"]]
    for i, g in enumerate([start, *stats]):
        require(g["PatchFeedback"] == g["PatchFiltered"] == feedback and
                g["PatchDenoisePasses"] == expected[-1] and
                g["PatchProbeRays"] == (384 if probe else 0), f"work {i}")
        require(not g["PatchQueryFailure"] and g["PatchHardware"] == hardware and
                (g["PatchNativeBytes"] > 0) == hardware, f"traversal {i}")
    print("Tier", tier, "native" if hardware else "software", "settings", expected)
    print("Sites min/max", min(g["Sites"] for g in stats), max(g["Sites"] for g in stats))
    print("Native bytes and scratch peak", *[max(g[k] for g in [start, *stats])
          for k in ("PatchNativeBytes", "PatchNativeScratchBytes")])
    if hardware:
        require(start["PatchNativeBuildNS"] > 0 and start["PatchNativeScratchBytes"] > 0,
                "missing initial native build")
        print("Native startup ms", start["PatchNativeBuildNS"]/1e6)
        # Endpoint-only replays omit the edit frames that trigger builds.
        if r["Run"]["Action"] == "still":
            return 2 if feedback else 1
        durations = [g["PatchNativeBuildNS"] for g in stats if g["PatchNativeBuildNS"]]
        require(durations, "no native updates")
        print("Native rebuilds", len(durations))
        distribution("Native build (wall)", durations)
    return 2 if feedback else 1


def main():
    p = ArgumentParser(description=__doc__)
    p.add_argument("project", type=Path)
    p.add_argument("prefix", type=Path, help="e.g. .cache/scgi/room5")
    p.add_argument("--motion-prefix", type=Path,
                   help="separate prefix for the lossless captures, e.g. D:/scgi/room6b")
    p.add_argument("--tiers", choices=tiers, nargs="+", default=list(tiers))
    p.add_argument("--software", action="store_true",
                   help="also require software timing and compare its inputs")
    args = p.parse_args()
    paths = []
    expected = {}
    for action in ("motion", "measure"):
        prefix = args.motion_prefix if action == "motion" and args.motion_prefix else args.prefix
        paths.append(Path(f"{prefix}-{action}-off-off-red"))
        for t in args.tiers:
            for backend in (["", "sw-"] if args.software and action == "measure" else [""]):
                path = Path(f"{prefix}-{backend}{action}-{t}-on-red")
                paths.append(path)
                expected[path.resolve()] = (t, backend == "")
    # Anchor report identity to the paths read, before calling the common
    # checks for coverage, edits, matching poses, timestamps and restoration.
    for path in paths:
        r = json.loads((path/"report.json").read_text())
        require(Path(r["Run"]["Output"]).resolve() == path.resolve(), path)
        require(r["Run"]["Action"] == ("capture" if "-motion-" in path.name else "measure"), path)
        if path.resolve() not in expected:
            require(r["Run"]["Mode"] == "off", path)
            for g in [r["FirstStats"], *(s["Stats"] for s in r["Samples"])]:
                require(not any(g[k] for k in ("PatchNativeBytes", "PatchNativeBuildNS",
                                               "PatchHardware", "PatchProbeRays")), path)
        else:
            require(r["Run"]["Mode"] == "on", path)
    verify(args.project, paths, check_settings=lambda r: settings(
        r, *expected[Path(r["Run"]["Output"]).resolve()]))


if __name__ == "__main__":
    main()
