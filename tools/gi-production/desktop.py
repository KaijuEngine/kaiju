"""Build and play the saved Gallery with a matching checkout and embedded SDK."""
import argparse
import os
from pathlib import Path
import subprocess

from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["original", "off", "lookup", "live", "reference", "indirect", "shared", "shared-indirect", "audit"])
    parser.add_argument("--reference-rays", choices=["256", "1024"], help="Rays per center in a stationary reference capture")
    parser.add_argument("--route", choices=["tour", "idle", "vault", "lamp", "door"], default="tour")
    parser.add_argument("--receiver", choices=["spatial", "lattice", "adaptive", "charts"], default="spatial",
                        help="Charts use frozen zero for live unless KAIJU_GI_VISIBLE=1 selects current first hits. Lookup shows placement colors.")
    parser.add_argument("--sampler", choices=["cosine", "area", "refined", "compact", "orders16", "temporal16"], default="cosine")
    parser.add_argument("--subdivisions", choices=["6", "13"], default="6")
    parser.add_argument("--engine", type=Path, help="Checkout containing src/go.mod")
    parser.add_argument("--project", type=Path)
    parser.add_argument("--reuse", action="store_true", help="Skip building the existing matching release")
    parser.add_argument("--build-only", action="store_true")
    parser.add_argument("--uniform-maps", action="store_true", help="Enable the optional uniformmaps Studio cook in the runtime")
    args = parser.parse_args()
    original = args.mode == "original"
    if os.getenv("KAIJU_GI_VISIBLE") == "1" and (args.mode not in ("off", "live") or args.receiver not in ("spatial", "charts")
                                                or args.sampler != "cosine" or args.subdivisions != "6" or args.uniform_maps):
        parser.error("Visible first hits require ordinary live or off with default settings or --receiver charts")
    if args.receiver == "charts" and args.mode not in ("off", "live", "lookup", "reference"):
        parser.error("The chart controls support off, live (zero), lookup (placement colors) and reference")
    if args.reference_rays and args.mode != "reference":
        parser.error("--reference-rays requires reference")
    if args.mode == "reference" and (args.receiver != "charts" or args.route != "idle" or args.uniform_maps or
                                     not os.getenv("AFTERLIGHT_CAPTURE") or os.getenv("AFTERLIGHT_MEASURE") or os.getenv("AFTERLIGHT_SUSTAIN")):
        parser.error("Reference requires an untimed --receiver charts --route idle capture with ordinary maps")
    if args.sampler != "cosine" and (original or args.receiver != "adaptive"):
        parser.error("Area sampling requires the adaptive receiver on a current build")
    checkout = (args.engine or (CACHE_ROOT / "gi-original" if original else ROOT)).resolve()
    project = (args.project or CACHE_ROOT / ("gi-production" if original else "gi-live")).resolve()
    game = project / "build/game.exe"
    if not (project / "database/project.json").is_file():
        parser.error(f"Author a Gallery at {project} first")
    if args.route == "door" and not (project / "src/gameplay/door.go").is_file():
        parser.error("Author this route with author.py --door in a new project")
    if not args.reuse:
        tags = [] if original else ["surfacegi"]
        if args.uniform_maps:
            if original:
                parser.error("The original game does not support --uniform-maps")
            tags.append("uniformmaps")
        subprocess.run(["go", "run", "-tags=editor,debug,rawsrc,filedrop",
                        HERE / "android/archive.go", project, *tags], cwd=checkout / "src", check=True)
    if not args.build_only:
        env = dict(os.environ, AFTERLIGHT_MODE=args.mode, AFTERLIGHT_ROUTE=args.route,
                   AFTERLIGHT_RECEIVER=args.receiver, AFTERLIGHT_SUBDIVISIONS=args.subdivisions,
                   AFTERLIGHT_SAMPLER=args.sampler, AFTERLIGHT_REFERENCE_RAYS=args.reference_rays or "1024")
        subprocess.run([game], cwd=project, env=env, check=True)


if __name__ == "__main__":
    main()
