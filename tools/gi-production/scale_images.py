"""Compare Gallery RGB frames at native desktop sizes without keeping raw PNGs."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

HERE = Path(__file__).resolve().parent
MODES = ("original", "off", "shared", "shared-indirect")


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build(project, out, label, tags):
    src = project / "src"
    overlay = out / (label + ".json")
    files = {str(src / "gameplay/capture.go"): str(HERE / "gameplay/capture.go"),
             str(src / "afterlight_window_windows.go"): str(HERE / "window_windows.go.txt")}
    overlay.write_text(json.dumps(dict(Replace=files)), encoding="utf8")
    game = project / "build" / ("digests-" + out.name + ".exe")
    if game.exists():
        raise FileExistsError(game)
    subprocess.run(["go", "build", "-overlay", overlay, *tags, "-ldflags=-s -w", "-o", game, "./"],
                   cwd=src, check=True)
    return game


def read(path, route, mode, size):
    rows = {}
    lines = path.read_text().splitlines()
    width, height = map(int, size.split("x"))
    for line in lines:
        if not line.startswith("AFTERLIGHT_RGB "):
            continue
        _, actual_route, actual_mode, tick, extent, raster, rgb, total = line.split()
        if ((actual_route, actual_mode, extent, raster) != (route, mode, size, size)
                or int(tick) != 10 + len(rows) or not re.fullmatch("[0-9a-f]{64}", rgb)
                or not 0 <= int(total) <= width * height * 765):
            raise ValueError(f"invalid record in {path}: {line}")
        rows[int(tick)] = (rgb, int(total))
    if len(rows) != (363 if route == "tour" else 151):
        raise ValueError(f"incomplete {path}")
    if mode != "original":
        states = [line for line in lines if line.startswith("Afterlight tick=")]
        faces = 0 if mode == "off" else 276
        if not states or any(f"Faces:{faces} " not in s or "Skipped:0 " not in s
                             or "Fallback: Donors:" not in s for s in states):
            raise ValueError(f"invalid state in {path}")
    return rows


def check(data, size, route):
    original, off, shared, indirect = (data[m] for m in MODES)
    gains = []
    errors = {}
    for tick, base in off.items():
        dark = 325 <= tick <= 360 if route == "tour" else ((tick-1)//40) % 2 == 0
        if original[tick] != base:
            errors.setdefault("disabled", []).append(tick)
        if dark:
            if shared[tick] != base:
                errors.setdefault("dark_combined", []).append(tick)
            if indirect[tick][1]:
                errors.setdefault("dark_indirect", []).append(tick)
        else:
            gains.append(shared[tick][1] - base[1])
            if gains[-1] <= 0 or not indirect[tick][1]:
                errors.setdefault("positive", []).append(tick)
        if route == "tour" and tick >= 370 and any(r[tick] != r[tick-360] for r in data.values()):
            errors.setdefault("repeat", []).append(tick)
    return dict(size=size, route=route, ticks=len(off), lit=len(gains), min_gain=min(gains), errors=errors)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("original", type=Path)
    ap.add_argument("current", type=Path)
    ap.add_argument("out", type=Path)
    ap.add_argument("--reuse", action="store_true")
    ap.add_argument("--sizes", nargs="+", choices=("1280x720", "2560x1440", "3840x2160"),
                    default=["2560x1440", "3840x2160"])
    args = ap.parse_args()
    out = args.out.resolve()
    if not args.reuse:
        out.mkdir(parents=True)
        games = dict(original=build(args.original.resolve(), out, "original", []),
                     current=build(args.current.resolve(), out, "current", ["-tags=surfacegi,uniformmaps"]))
        manifest = {key: dict(exe=digest(game), archive=digest(game.with_name("game.dat")))
                    for key, game in games.items()}
        (out / "manifest.json").write_text(json.dumps(manifest, indent=2))
    failed = False
    for size in args.sizes:
        for route, sampler in (("door", "orders16"), ("tour", "temporal16")):
            data = {}
            for mode in MODES:
                path = out / f"{size}-{route}-{mode}.log"
                if not args.reuse:
                    game = games["original" if mode == "original" else "current"]
                    env = dict(os.environ, AFTERLIGHT_DIGESTS="1", AFTERLIGHT_CAPTURE=str(out),
                               AFTERLIGHT_MEASURE="", AFTERLIGHT_SUSTAIN="", AFTERLIGHT_MODE=mode,
                               AFTERLIGHT_ROUTE=route, AFTERLIGHT_SAMPLER=sampler,
                               AFTERLIGHT_RECEIVER="adaptive", AFTERLIGHT_RESOLUTION=size)
                    with path.open("x") as log:
                        subprocess.run([game], cwd=game.parent, env=env, stdout=log,
                                       stderr=subprocess.STDOUT, timeout=300, check=True)
                data[mode] = read(path, route, mode, size)
            result = check(data, size, route)
            print(json.dumps(result), flush=True)
            failed |= bool(result["errors"])
    return int(failed)


if __name__ == "__main__":
    raise SystemExit(main())
