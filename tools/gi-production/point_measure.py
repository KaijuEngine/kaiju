"""Compare the additional direct shadow separately from diffuse transport."""
import argparse
import json
import os
from pathlib import Path
import subprocess

import measure

ARMS = ("plain-off", "shadow-off", "shadow-shared")


def compare(game, root, route, reuse):
    runs = {key: [] for key in ARMS}
    for trial in range(3):
        order = ARMS if trial % 2 == 0 else ARMS[::-1]
        for slot, key in enumerate(order+order[::-1]):
            name, mode = key.split("-")
            shadow = name == "shadow"
            path = root / f"{route}-{trial}-{slot}-{key}.csv"
            log = path.with_suffix(".log")
            if not reuse:
                env = dict(os.environ, AFTERLIGHT_MODE=mode, AFTERLIGHT_RECEIVER="published",
                           AFTERLIGHT_POINT_SHADOWS="on" if shadow else "off",
                           AFTERLIGHT_ROUTE=route, AFTERLIGHT_MEASURE=str(path))
                if env.get("AFTERLIGHT_CAPTURE") or env.get("AFTERLIGHT_SUSTAIN"):
                    raise ValueError("Clear capture and sustained variables")
                with log.open("w") as out:
                    subprocess.run([game], cwd=game.parent, env=env, timeout=90, check=True,
                                   stdout=out, stderr=subprocess.STDOUT)
            ticks = [s for s in log.read_text().splitlines() if "Afterlight tick=60 " in s]
            expected = [f"mode={mode} route={route} receiver=published",
                        f"PointActive:{str(shadow).lower()} ", f"PointFaces:{276 if shadow else 0} ",
                        f" Faces:{276 if mode == 'shared' else 0} ", "Skipped:0 ", "Fallback: Donors:",
                        " Recomputed:0 "]
            if len(ticks) != 1 or not all(s in ticks[0] for s in expected):
                raise ValueError(ticks)
            for field in ("PointUpdates", "Updates"):
                enabled = shadow if field == "PointUpdates" else mode == "shared"
                valid = (0,) if not enabled else ((59, 60) if route == "tour" else (1,))
                if shadow and field == "PointUpdates":
                    # A blank initialization can precede the first lamp.
                    valid = (59, 60, 61) if route == "tour" else (1, 2)
                    if route == "idle":
                        first = [s for s in log.read_text().splitlines() if "Afterlight tick=10 " in s]
                        if (len(first) != 1 or "PointUploadedBytes:0 " not in ticks[0] or
                                ticks[0].partition("PointUpdates:")[2].split()[0] !=
                                first[0].partition("PointUpdates:")[2].split()[0]):
                            raise ValueError(ticks)
                if not any(f" {field}:{i} " in (" "+ticks[0].replace("{", " ")) for i in valid):
                    raise ValueError(ticks)
            if "size=1280x720 raster=1280x720" not in path.read_text().splitlines()[0]:
                raise ValueError(path)
            runs[key].extend(measure.read(path))
    result = {}
    for name, base, live in (("direct", 0, 1), ("diffuse", 1, 2), ("combined", 0, 2)):
        a, b = runs[ARMS[live]], runs[ARMS[base]]
        if len(a) != 720 or len(b) != 720 or any((i["tick"], i["sequence"]) !=
                  (j["tick"], j["sequence"]) for i, j in zip(a, b)):
            raise ValueError("Mismatched point-shadow timing")
        result[name] = {
            "baseline": ARMS[base], "active": ARMS[live],
            "absolute_ms": {c: measure.stats([i[c] for i in a]) for c in measure.COLS},
            "increment_ms": {c: measure.stats([i[c]-j[c] for i, j in zip(a, b)]) for c in measure.COLS}}
        print(route, name, result[name]["increment_ms"]["ns"], flush=True)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("game", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--reuse", action="store_true")
    args = parser.parse_args()
    root = args.output.resolve()
    root.mkdir(exist_ok=args.reuse)
    result = {route: compare(args.game.resolve(), root, route, args.reuse) for route in ("idle", "tour")}
    (root/"summary.json").write_text(json.dumps(result, indent=2)+"\n")
