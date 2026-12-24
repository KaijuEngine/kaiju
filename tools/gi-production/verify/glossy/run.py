"""Directional glossy reference and CPU workload counts on the unchanged Gallery."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
TRUTH = HERE.parent / "truth"
SRC = HERE.parents[3] / "src"


def donor_overlay(out, diverse):
    """Observe the existing direct pass only in the temporary go run build."""
    src = SRC / "rendering/gi/incident/donor.go"
    code = src.read_text(encoding="utf8")
    header = "type donorCache struct {"
    hook = "\tweight := 1 / (math.Pi * matrix.Float(f.directions))\n\tif c.rows != nil {"
    if code.count(header) != 1 or code.count(hook) != 1:
        raise ValueError("Review changed donor cache and direct-pass boundary")
    code = code.replace(header, header + "\n\tobserver *GlossyObserver")
    code = code.replace(hook, "\tif c.observer != nil { c.observer.read(c) }\n" + hook)
    overlay = out / "overlay"
    overlay.mkdir()
    target = overlay / "donor.go"
    target.write_text(code + "\n" + (HERE / "observer.txt").read_text(encoding="utf8"), encoding="utf8")
    config = overlay / "files.json"
    config.write_text(json.dumps({"Replace": {str(src): str(target)}}), encoding="utf8")
    for path in sorted(HERE.glob("donor_*.go.txt")):
        (out / path.stem).write_bytes(path.read_bytes())
    (out / "ranking.go").write_text(f"package main\nconst useDiverse = {str(diverse).lower()}\n", encoding="utf8")
    return ["-overlay", str(config)]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--n", type=int, default=128, help="Fine integration strata per dimension per batch")
    parser.add_argument("--check", action="store_true", help="Only run the mathematical checks")
    parser.add_argument("--guided", action="store_true", help="Compare 32 GGX proposals against a fixed-budget diffuse donor guide")
    parser.add_argument("--partition", action="store_true", help="Compare GGX, whole faces and visibility partitions without timing")
    parser.add_argument("--donors", action="store_true", help="Also rank existing diffuse links with no guide rays")
    parser.add_argument("--diverse", action="store_true", help="Rank outgoing donor luminance with face diversity")
    args = parser.parse_args()
    args.donors |= args.diverse
    args.partition |= args.donors
    if not (16 <= args.n <= 512 and args.n % 2 == 0):
        parser.error("--n must be even and in [16,512]")
    scene = runpy.run_path(str(TRUTH / "truth.py"))["scene"]()
    source = (HERE.parents[1] / "material.lua").read_text(encoding="utf8")
    roughness = {name: float(v) for name, v in re.findall(r"(\w+)=\{\{[\d.,]+\},([\d.]+),[01]\}", source)}
    if set(roughness) != set(json.loads(scene)["materials"]):
        raise ValueError("Changed Gallery palette")
    payload = dict(gallery=json.loads(scene), roughness=roughness, n=args.n, check=args.check,
                   guided=args.guided or args.partition, partition=args.partition)
    print("Gallery", hashlib.sha256(scene.encode()).hexdigest(), "roughness", roughness, flush=True)
    with tempfile.TemporaryDirectory() as folder:
        out = Path(folder)
        # Import the independent box math and the runtime triangle reconstruction
        # unchanged. The original entrypoint stays private to the P1 harness.
        for path in [TRUTH / f for f in ("reference.go", "candidate.go", "atlas.go", "floor.go", "main.go")] + sorted(HERE.glob("*.go")):
            code = path.read_text(encoding="utf8")
            if path.name == "main.go":
                if code.count("func main()") != 1:
                    raise ValueError("Unexpected truth entrypoint")
                code = code.replace("func main()", "func originalP1()")
            (out / path.name).write_text(code, encoding="utf8")
        env = dict(os.environ, GOMAXPROCS="1") if payload["guided"] else None
        options = donor_overlay(out, args.diverse) if args.donors else []
        subprocess.run(["go", "run", *options, *sorted(out.glob("*.go"))], cwd=SRC, check=True, env=env,
                       input=json.dumps(payload), text=True)


if __name__ == "__main__":
    main()
