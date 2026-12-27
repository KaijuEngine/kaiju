"""Check saved Afterlight captures and the synchronized direct-sharing audit."""
import argparse
import hashlib
import json
import math
from pathlib import Path
import sys
import re
import runpy
import subprocess

sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
CACHE = CACHE_ROOT


def audit(path):
    rows = []
    snapshots = 0
    for line in path.read_text(encoding="utf-8").splitlines():
        if line.startswith("Afterlight tick="):
            if ("mode=audit route=tour" not in line or "Skipped:0 " not in line
                    or not re.search(r"Fallback: Donors:[1-9]\d* ", line)):
                raise ValueError(f"Inactive donor audit or fallback in {line}")
            snapshots += 1
        if line.startswith("audit "):
            _, frame, updates, lights, error = line.split()
            rows.append((int(frame), int(updates), int(lights), float(error)))
    if not snapshots:
        raise ValueError(f"No active donor statistics in {path}")
    if [row[0] for row in rows] != list(range(3, 373)):
        raise ValueError(f"Missing or duplicate audit row in {path}")
    lit = []
    for frame, updates, lights, error in rows:
        on = not 325 <= frame <= 360
        expected = frame if frame <= 325 else max(325, frame - 35)
        if updates != expected or lights != int(on):
            raise ValueError(f"Unsynchronized audit at frame {frame}, updates {updates}")
        if not math.isfinite(error) or error < 0 or (not on and error != 0):
            raise ValueError(f"Invalid audit residual at frame {frame}")
        if on:
            lit.append((error, frame))
        if frame in (101, 102):
            print(f"Audit {frame} relative error {error:.6%}")
    peak, frame = max(lit)
    print(f"Audit {len(lit)} lit rows, mean {sum(e for e, _ in lit)/len(lit):.6%}, "
          f"peak {peak:.6%} at {frame}", flush=True)
    if peak > .15:
        raise ValueError("Shared donor error exceeds 15%")


def tour(baseline, final):
    """Check exact PNG file identity for the deterministic desktop encoder."""
    def digest(path):
        return hashlib.sha256(path.read_bytes()).digest()

    def hashes(folder):
        result = {n: digest(folder / f"{n:03}.png") for n in range(10, 373)}
        for n in range(11, 373):
            if result[n] == result[n - 1]:
                raise ValueError(f"Repeated adjacent frame {n} in {folder}")
        for n in (370, 371, 372):
            if result[n] != result[n - 360]:
                raise ValueError(f"Loop mismatch at {n} in {folder}")
        return result

    off = hashes(baseline / "tour-off")
    shared = hashes(final / "tour-shared")
    indirect = hashes(final / "tour-shared-indirect")
    if [n for n in shared if shared[n] == off[n]] != list(range(325, 361)):
        raise ValueError("Unexpected disabled and shared match interval")
    if shared != hashes(final / "replay-audit"):
        raise ValueError("Audit replay changed shared output")
    for name, frames in (("shared", shared), ("shared-indirect", indirect)):
        if frames[361] != digest(final / f"idle-{name}" / "012.png"):
            raise ValueError(f"Return does not match idle for {name}")
    print("Tour hashes match at the return, blackout and loop boundaries.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--baseline", type=Path, default=CACHE / "gi-images")
    parser.add_argument("--final", type=Path, default=CACHE / "gi-final")
    parser.add_argument("--candidate", type=Path, help="Compare spatial and lattice captures")
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--tour", action="store_true", help="Also check blackout and four PNG sequences")
    modes.add_argument("--temporal-only", action="store_true", help="Only run audit and EastPier checks")
    modes.add_argument("--ideal", action="store_true", help="Run CPU panel quadrature without saved PNGs")
    parser.add_argument("--subdivisions", type=int, choices=[6, 13], default=6)
    parser.add_argument("--adaptive", action="store_true", help="Use area-based levels in the ideal panel test")
    parser.add_argument("--bilinear", action="store_true", help="Test paired square filtering in the ideal panel test")
    args = parser.parse_args()
    parts = runpy.run_path(str(HERE.parent / "gallery.py"))["parts"]
    boxes = [dict(name=name, center=center, size=size) for name, _, center, size in parts]
    if args.ideal:
        for name in ("gallery.py", "stage.lua", "material.lua", "gameplay/tour.go",
                     "verify/ideal/main.go"):
            digest = hashlib.sha256((HERE.parent / name).read_bytes()).hexdigest()
            print(name, digest, flush=True)
        settings = ["-adaptive"] if args.adaptive else ["-n", str(args.subdivisions)]
        if args.bilinear:
            settings.append("-bilinear")
            print("Bilinear paired faces", flush=True)
        result = subprocess.run(["go", "run", HERE / "ideal/main.go", *settings],
                                input=json.dumps(boxes), text=True)
        raise SystemExit(result.returncode)
    audit(args.final / "replay-audit.log")
    cmd = ["go", "run", HERE / "main.go", "-baseline", args.baseline, "-final", args.final]
    if args.candidate:
        cmd.extend(["-candidate",args.candidate])
    if args.temporal_only:
        cmd.append("-temporal-only")
    if args.tour:
        cmd.append("-tour")
    subprocess.run(cmd, input=json.dumps(boxes), text=True, check=True)
    if args.tour:
        tour(args.baseline, args.final)


if __name__ == "__main__":
    main()
