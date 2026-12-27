"""Verify filtered Gallery coverage and print per-block receiver price in ms."""
import argparse
import hashlib
from pathlib import Path
from statistics import mean
import sys

sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "android"))
import passes
import session


def coverage(images, baseline):
    def digest(root, frame):
        return hashlib.sha256((root / f"{frame:03}.png").read_bytes()).digest()

    idle = digest(baseline / "idle-original", 12)
    for mode in ("off", "live", "shared"):
        if digest(images / mode, 12) != idle:
            raise ValueError(f"idle mismatch {mode}")
    if digest(images / "lookup", 12) == idle:
        raise ValueError("inactive atlas")
    for frame in range(10, 373):
        off = digest(baseline / "tour-off", frame)
        for mode in ("live", "shared"):
            if digest(images / ("tour-" + mode), frame) != off:
                raise ValueError(f"coverage or shading change at {frame} in {mode}")
        if digest(images / "tour-lookup", frame) == off:
            raise ValueError(f"inactive frozen atlas at frame {frame}")
    if digest(images / "lookup", 12) != digest(images / "tour-lookup", 361):
        raise ValueError("return pose mismatch")
    print("Idle original = off = remap = zero. Both controls matched 363/363 moving off frames.")
    print("Frozen lookup differs at all 363 frames including blackout. Return matches idle.")


def report(folder):
    info = passes.summarize(folder)
    manifest = info["manifest"]
    if manifest.get("filtered_diagnostic") != session.FILTERED:
        raise ValueError("Expected the isolated static atlas")
    labels = manifest["filtered_diagnostic"]
    print(labels)
    for route in manifest["routes"]:
        print(route, "paired ms, forward and reverse halves in chronological order")
        halves = []
        for trial in range(3):
            arms = manifest["modes"]
            if trial == 1:
                arms = arms[::-1]
            for half, order in enumerate((arms, arms[::-1])):
                block = {}
                for slot, arm in enumerate(order, half*len(order)):
                    path = folder / f"{route}-{trial}-{slot}-{arm}.csv"
                    _, _, p = session.read_capture(path, manifest, arm, route)
                    block[arm] = dict(host=mean(r["ns"] for r in session.measure.read(path))/1e6,
                                      opaque=p["Passes"]["opaque"]["NS"]/120e6,
                                      combine=p["Passes"]["combine"]["NS"]/120e6)
                halves.append(block)
        # A dimensionless drift diagnostic only. The host results above
        # the cost gate are never corrected by rescaling GPU timestamps.
        for arm in ("off", "live", "lookup", "shared"):
            ratios = [v[arm]["opaque"]/v[arm]["combine"] for v in halves]
            print(f"opaque/combine {arm:6}", *(f"{r:.5f}" for r in ratios))
        for metric in ("host", "opaque", "combine"):
            for a,b in (("live","off"),("lookup","off"),("lookup","live"),("shared","live")):
                values = [block[a][metric]-block[b][metric] for block in halves]
                print(f"{metric:7} {a:6} - {b:4} mean {mean(values):+.5f}",
                      *(f"{v:+.5f}" for v in values))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--images", type=Path)
    parser.add_argument("--baseline", type=Path, default=CACHE_ROOT / "gi-images")
    parser.add_argument("--phone", type=Path)
    args = parser.parse_args()
    if not args.images and not args.phone:
        parser.error("Set --images or --phone")
    if args.images:
        coverage(args.images, args.baseline)
    if args.phone:
        report(args.phone)
