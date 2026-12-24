"""Collect untimed UE display pairs or separate readback-free host intervals."""
import argparse
import csv
import hashlib
import json
import math
from pathlib import Path
import subprocess

import audit


def identity(root):
    files = {}
    for p in sorted(root.rglob("*")):
        if p.is_file() and "Saved" not in p.relative_to(root).parts:
            with p.open("rb") as f:
                files[p.relative_to(root).as_posix()] = hashlib.file_digest(f, "sha256").hexdigest()
    return files


def launch(player, out, route, mode, name, sparse, measure):
    log = out / (name+".log")
    target = out / (name+".csv") if measure else out/route/mode
    args = [player, "-unattended", "-nosplash", "-nosound", "-NoVSync", "-windowed",
            "-ResX=1280", "-ResY=720", "-ForceRes", "-RenderOffscreen", "-d3d12",
            "-GalleryRoute="+route, "-abslog="+str(log),
            ("-GalleryMeasure=" if measure else "-GalleryCapture=")+str(target)]
    if sparse:
        args.append("-GallerySparse")
    if mode == "off":
        args.append("-GalleryOff")
    subprocess.run(args, cwd=player.parent, check=True, timeout=600)
    lines = log.read_text(encoding="utf8", errors="replace").splitlines()
    end = 169 if measure else audit.FULL[route][-1]
    for marker in (f"Afterlight start route={route} lumen={int(mode=='shared')} poses=360",
                   f"Afterlight complete tick={end}"):
        audit.require(sum(marker in s for s in lines) == 1, f"missing marker {marker}")
    if not measure:
        expected = (audit.SPARSE if sparse else audit.FULL)[route]
        audit.require(sorted(p.name for p in target.glob("*.png")) == [f"{n:03}.png" for n in expected],
                      "missing/extra capture")
        return
    with target.open(newline="") as stream:
        rows = list(csv.DictReader(stream))
    audit.require([int(r["tick"]) for r in rows] == list(range(34,154)), "wrong clock positions")
    values = [float(r["host_ms"]) for r in rows]
    audit.require(all(math.isfinite(v) and v > 0 for v in values), "invalid intervals")
    return values


def collect(player, out, sparse, measure):
    if not player.is_file() or player.name != "Afterlight.exe":
        raise ValueError("Expected packaged Windows Afterlight.exe")
    out.mkdir(parents=True)
    initial = identity(player.parent)
    (out/"build.json").write_text(json.dumps(initial, indent=2))
    if measure:
        results = {}
        for route in ("idle", "tour"):
            samples = {arm: [] for arm in audit.MODES}
            for block in range(3):
                order = audit.MODES[::-1] if block % 2 else audit.MODES
                for slot, arm in enumerate(order+order[::-1]):
                    name = f"{route}-{block}-{slot}-{arm}"
                    samples[arm].extend(launch(player, out, route, arm, name, False, True))
            delta = sorted(a-b for a,b in zip(samples["shared"], samples["off"], strict=True))
            results[route] = dict(pairs=len(delta), mean_ms=sum(delta)/len(delta),
                                  p95_ms=delta[math.ceil(.95*len(delta))-1])
    else:
        results = {}
        hashes = audit.control_hashes()
        for route in ("tour","door"):
            for arm in audit.MODES:
                launch(player, out, route, arm, f"{route}-{arm}", sparse, False)
            results[route] = audit.route_audit(audit.BASE, out, hashes, route, sparse)
    audit.require(identity(player.parent) == initial, "player files changed")
    (out/"results.json").write_text(json.dumps(results,indent=2))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("player",type=Path)
    parser.add_argument("output",type=Path)
    flags = parser.add_mutually_exclusive_group()
    flags.add_argument("--sparse",action="store_true")
    flags.add_argument("--measure",action="store_true")
    opts = parser.parse_args()
    collect(opts.player.resolve(), opts.output.resolve(), opts.sparse, opts.measure)
