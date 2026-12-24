"""Check disabled Gallery parity against the pre-GI engine at the same resolution."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

import measure


def check_images(original, current):
    result = {}
    for route, last in (("door", 160), ("tour", 372)):
        hashes = []
        for tick in range(10, last + 1):
            name = f"{tick:03d}.png"
            a = (original / route / "original" / name).read_bytes()
            b = (current / route / "off" / name).read_bytes()
            if a != b or not a.startswith(b"\x89PNG\r\n\x1a\n") or a[16:24] != bytes.fromhex("00000500000002d0"):
                raise ValueError(f"disabled image mismatch at {route} {tick}")
            hashes.append(hashlib.sha256(a).hexdigest())
        result[route] = hashes
    return result


def compare(games, folder, route, reuse):
    rows = {key: [] for key in games}
    for trial in range(3):
        order = list(games)
        if trial % 2:
            order.reverse()
        for slot, mode in enumerate(order + order[::-1]):
            path = folder / f"{route}-{trial}-{slot}-{mode}.csv"
            if not reuse:
                game = games[mode]
                env = dict(os.environ, AFTERLIGHT_MODE=mode, AFTERLIGHT_ROUTE=route,
                           AFTERLIGHT_RECEIVER="adaptive", AFTERLIGHT_SAMPLER="temporal16",
                           AFTERLIGHT_CAPTURE="", AFTERLIGHT_SUSTAIN="", AFTERLIGHT_MEASURE=str(path),
                           AFTERLIGHT_RESOLUTION="1280x720")
                with path.with_suffix(".log").open("x") as log:
                    subprocess.run([game], cwd=game.parent, env=env, stdout=log,
                                   stderr=subprocess.STDOUT, timeout=90, check=True)
            if not path.read_text().startswith(f"# mode={mode} route={route} size=1280x720 raster=1280x720 "):
                raise ValueError(f"wrong configuration {path}")
            rows[mode].extend(measure.read(path))
    pairs = list(zip(rows["original"], rows["off"], strict=True))
    if any(a["tick"] != b["tick"] or a["sequence"] != b["sequence"] for a, b in pairs):
        raise ValueError(f"unaligned {route} frames")
    return {key: {col: measure.stats([op(a[col], b[col]) for a, b in pairs]) for col in measure.COLS}
            for key, op in (("original", lambda a, b: a), ("off", lambda a, b: b),
                            ("off_minus_original", lambda a, b: b - a))}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("original", type=Path)
    parser.add_argument("off", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--reuse", action="store_true")
    args = parser.parse_args()
    games = {name: getattr(args, name).resolve() for name in ("original", "off")}
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=args.reuse)
    result = {"images": check_images(*(p.with_name(p.name + "-images") for p in games.values()))}
    binaries = {name: p / "build/game.exe" for name, p in games.items()}
    result["sha256"] = {name: {f: hashlib.sha256((p.parent / f).read_bytes()).hexdigest()
                               for f in ("game.exe", "game.dat")} for name, p in binaries.items()}
    for route in ("idle", "tour"):
        stats = compare(binaries, out, route, args.reuse)
        result[route] = stats
        print(route, stats["off_minus_original"]["ns"])
    summary = out / "summary.json"
    if args.reuse:
        if result != json.loads(summary.read_text()):
            raise ValueError("disabled parity replay differs from the saved summary")
    else:
        with summary.open("x") as f:
            f.write(json.dumps(result, indent=2) + "\n")
