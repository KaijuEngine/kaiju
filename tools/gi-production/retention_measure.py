"""Mirrored pilot with per-frame opaque reuse validation. Run on Windows."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import zipfile

import retention

MODES = ("off", "lookup", "shared")


def blocks():
    for route in ("idle", "tour"):
        for trial in range(3):
            order = MODES if trial != 1 else MODES[::-1]
            for slot, mode in enumerate(order + order[::-1]):
                yield route, trial, mode, f"{route}-{trial}-{slot}-{mode}"


def build_id(game):
    return {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in (game, game.with_name("game.dat"))}


def collect(game, dest):
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("AFTERLIGHT_")}
    env.update(AFTERLIGHT_RECEIVER="adaptive", AFTERLIGHT_SAMPLER="temporal16",
               AFTERLIGHT_RESOLUTION="1280x720")
    identity = build_id(game)
    dest.mkdir(parents=True)
    with zipfile.ZipFile(dest/"blocks.zip", "x", compression=zipfile.ZIP_DEFLATED) as archive:
        archive.writestr("inputs.json", json.dumps(identity))
        for route, trial, mode, stem in blocks():
            table, log = dest/(stem+".csv"), dest/(stem+".log")
            env.update(AFTERLIGHT_ROUTE=route, AFTERLIGHT_MODE=mode, AFTERLIGHT_MEASURE=str(table))
            with log.open("x") as stream:
                subprocess.run([game], cwd=game.parent, env=env, stdout=stream, stderr=subprocess.STDOUT,
                               timeout=90, check=True)
            retention.check_reuse(log, route, mode, table, report=False)
            archive.write(table, table.name)
            lines = log.read_text().splitlines()
            markers = [line for line in lines if line.startswith(("Afterlight tick=", "AFTERLIGHT_"))]
            archive.writestr(log.name, "\n".join(markers)+"\n")
        if build_id(game) != identity:
            raise ValueError("Executable or data changed")


def replay(path):
    data = {}
    with zipfile.ZipFile(path) as z, tempfile.TemporaryDirectory() as tmp:
        if len(z.namelist()) != 73 or len(set(z.namelist())) != 73 or z.testzip():
            raise ValueError("Incomplete timing archive")
        print(json.loads(z.read("inputs.json")))
        for route, trial, mode, stem in blocks():
            table, log = Path(tmp)/(stem+".csv"), Path(tmp)/(stem+".log")
            for p in table, log:
                p.write_bytes(z.read(p.name))
            retention.check_reuse(log, route, mode, table, report=False)
            lines = [s for s in log.read_text().splitlines() if s.startswith("Afterlight tick=60 ")]
            faces = 0 if mode == "off" else 276
            if len(lines) != 1 or not all(v in lines[0] for v in (f"mode={mode} route={route} receiver=adaptive",
                                                               f"Faces:{faces} ", "Skipped:0 ", "Fallback: Donors:")):
                raise ValueError("Invalid GI state " + stem)
            data.setdefault((route, trial, mode), []).extend(retention.timing_rows(table, route, mode)[1])
    for route in ("idle", "tour"):
        for mode in MODES[1:]:
            for col in ("ns", "gpu_ns", "record_ns"):
                trials = [[(x[col]-y[col])/1e6 for x, y in zip(data[route, trial, mode], data[route, trial, "off"],
                                                               strict=True)] for trial in range(3)]
                flat = sum(trials, [])
                print(route, mode, col, len(flat), "mean", statistics.mean(flat), "p95",
                      sorted(flat)[math.ceil(.95*len(flat))-1], "means", list(map(statistics.mean, trials)))


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("dest", type=Path)
    ap.add_argument("--game", type=Path)
    args = ap.parse_args()
    if args.game:
        collect(args.game.resolve(), args.dest.resolve())
        replay(args.dest/"blocks.zip")
    else:
        replay(args.dest)
