"""Independent CPU-only finite-order and long-path Gallery controls."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import runpy
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
TRUTH = HERE.parent / "truth"
SRC = HERE.parents[3] / "src"


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    group = ap.add_mutually_exclusive_group()
    group.add_argument("--probes", type=Path, default=HERE / "gallery.json")
    group.add_argument("--synthetic", action="store_true", help="Only run aperture, cavity and hidden-path fixtures")
    ap.add_argument("--candidate", action="store_true", help="Also sample the production propagation field")
    ap.add_argument("--guided", action="store_true", help="Measure NewGuidedPropagation instead of NewPropagation")
    ap.add_argument("--cell", type=float, default=.35, help="Candidate sharing radius")
    ap.add_argument("--n", type=int, default=96, help="Fine strata per axis per batch (even, 16..512)")
    args = ap.parse_args()
    env = dict(os.environ, GOMAXPROCS="2")
    scene = runpy.run_path(str(TRUTH / "truth.py"))["scene"]()
    probes = b"[]" if args.synthetic else args.probes.read_bytes()
    payload = json.dumps(dict(gallery=json.loads(scene), probes=json.loads(probes)))
    print("Gallery", hashlib.sha256(scene.encode()).hexdigest())
    print("probes", hashlib.sha256(probes).hexdigest())
    # Compile the original P1 control in isolation. Keep its suite and digest unchanged.
    with tempfile.TemporaryDirectory() as td:
        out = Path(td)
        for name in ("reference.go", "candidate.go", "atlas.go", "floor.go", "main.go"):
            src = (TRUTH / name).read_text(encoding="utf8")
            if name == "main.go":
                assert src.count("func main()") == 1
                src = src.replace("func main()", "func originalP1()")
            (out / name).write_text(src, encoding="utf8")
        for name in ("transport.go", "controls.go"):
            (out / name).write_bytes((HERE / name).read_bytes())
        if args.candidate or args.guided:
            adapter = (HERE / "measure.go").read_bytes()
            if args.guided:
                assert adapter.count(b"incident.NewPropagation(") == 1
                adapter = adapter.replace(b"incident.NewPropagation(", b"incident.NewGuidedPropagation(")
            print("candidate", "guided" if args.guided else "original")
            (out / "measure.go").write_bytes(adapter)
            h = hashlib.sha256()
            for f in sorted((SRC / "rendering/gi/incident").glob("*.go")):
                if not f.name.endswith("_test.go"):
                    h.update(f.read_bytes())
            print("incident", h.hexdigest())
        files = sorted(out.glob("*.go"))
        print("compiled controls", hashlib.sha256(b"".join(p.read_bytes() for p in files)).hexdigest(), flush=True)
        result = subprocess.run(["go", "run", *files, "-n", str(args.n), "-cell", str(args.cell)],
                                cwd=SRC, input=payload, env=env, text=True)
        raise SystemExit(result.returncode)


if __name__ == "__main__":
    main()
