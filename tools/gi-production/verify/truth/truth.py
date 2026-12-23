"""Reconstruct the authored Gallery, validate the reference and print the comparison."""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import re
import runpy
import subprocess
import tempfile


HERE = Path(__file__).resolve().parent
GAME = HERE.parents[1]
SRC = GAME.parents[1] / "src"


def scene():
    gallery = runpy.run_path(str(GAME / "gallery.py"))
    parts = [dict(name=n, finish=f, center=c, size=s) for n, f, c, s in gallery["parts"]]
    # Draw groups are registered on first encounter of each root material.
    # Keep author order within a group. candidate.go verifies all 276 faces.
    order = list(dict.fromkeys(p["finish"] for p in parts))
    parts.sort(key=lambda p: order.index(p["finish"]))
    materials = {}
    source = (GAME / "material.lua").read_text(encoding="utf-8")
    for name, rgb, metal in re.findall(r"(\w+)=\{\{([\d.,]+)\},[\d.]+,([01])\}", source):
        materials[name] = dict(tint=[float(c) for c in rgb.split(",")], metal=int(metal))
    if len(parts) != 23 or set(materials) != {b["finish"] for b in parts}:
        raise ValueError("Gallery geometry or palette changed")
    with tempfile.TemporaryDirectory() as temp:
        gallery["limestone"](Path(temp))
        png = base64.b64encode((Path(temp) / "Stone.png").read_bytes()).decode()
    return json.dumps(dict(parts=parts, materials=materials, stone=png))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    mode = ap.add_mutually_exclusive_group()
    mode.add_argument("--check", action="store_true", help="Run the analytic tests only")
    mode.add_argument("--atlas", type=Path, help="Export the fixed idle lower-bound atlas")
    mode.add_argument("--area", action="store_true", help="Include the adaptive 168-ray area estimator")
    mode.add_argument("--compact", action="store_true", help="Compare refined sampling and verify compact storage against dense sharing")
    mode.add_argument("--holdout", action="store_true", help="Run the frozen additional Gallery probes with compact sharing")
    args = ap.parse_args()
    files = [HERE / n for n in ("main.go", "reference.go", "candidate.go", "floor.go", "atlas.go")]
    tests = subprocess.run(["go", "test", "-count=1", *files, HERE / "truth_test.go"], cwd=SRC,
                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    if tests.returncode:
        raise SystemExit(tests.stdout)
    if args.check:
        print("Reference checks passed")
        return
    for name in ("gallery.py", "stage.lua", "material.lua", "gameplay/tour.go"):
        print(name, hashlib.sha256((GAME / name).read_bytes()).hexdigest())
    for name, paths in (("truth", sorted(HERE.glob("*.go")) + [Path(__file__)]),
                        ("incident", sorted((SRC / "rendering/gi/incident").glob("*.go")))):
        digest = hashlib.sha256()
        for file in paths:
            if not file.name.endswith("_test.go"):
                digest.update(file.read_bytes())
        print(name, digest.hexdigest())
    print("analytic checks passed", flush=True)
    options = ["-atlas", str(args.atlas.resolve())] if args.atlas else []
    if args.area:
        options.append("-area")
    if args.compact:
        options.append("-compact")
    if args.holdout:
        options.append("-holdout")
    subprocess.run(["go", "run", *files, *options], input=scene(), text=True, cwd=SRC, check=True)


if __name__ == "__main__":
    main()
