"""Compare the two receivers in a single fixed release with no image capture."""
import argparse
import os
from pathlib import Path
import subprocess
import json
import measure

ARMS = (("off", "spatial"), ("lookup", "spatial"), ("lookup", "lattice"),
        ("shared", "lattice"), ("shared", "spatial"))


def compare(game, out, route, reuse, adaptive=False, filtered=False, area=False, compact=False, published=False, temporal=False,
            resolution="1280x720"):
    arms = ARMS
    if filtered:
        arms = tuple((mode, "filtered") for mode in ("off", "live", "lookup", "shared"))
    if adaptive:
        arms = (("off", "spatial"), ("lookup", "adaptive"), ("shared", "adaptive"),
                ("shared", "lattice6"), ("shared", "lattice13"))
    if area:
        arms = tuple((mode, "adaptive") for mode in ("off", "lookup", "shared", "live"))
    if compact or temporal:
        arms = tuple((mode, "adaptive") for mode in ("off", "lookup", "shared"))
    if published:
        arms = tuple((mode, "published") for mode in ("off", "lookup", "shared"))
    sampler = "temporal16" if temporal else "compact" if compact else "area" if area else "cosine"
    runs = {key: [] for key in arms}
    for trial in range(3):
        order = arms if trial % 2 == 0 else arms[::-1]
        for slot, (mode, label) in enumerate(order+order[::-1]):
            receiver = "lattice" if label in ("lattice6", "lattice13") else label
            file = out / f"{route}-{trial}-{slot}-{mode}-{label}.csv"
            log = file.with_suffix(".log")
            if not reuse:
                env = dict(os.environ, AFTERLIGHT_MODE=mode, AFTERLIGHT_RECEIVER=receiver,
                           AFTERLIGHT_SAMPLER=sampler, AFTERLIGHT_RESOLUTION=resolution,
                           AFTERLIGHT_ROUTE=route, AFTERLIGHT_MEASURE=str(file))
                if adaptive:
                    env["AFTERLIGHT_SUBDIVISIONS"] = "13" if label == "lattice13" else "6"
                if env.get("AFTERLIGHT_SUSTAIN") or env.get("AFTERLIGHT_CAPTURE"):
                    raise ValueError("clear diagnostic variables")
                with log.open("w") as stream:
                    subprocess.run([game], cwd=game.parent, env=env, stdout=stream,
                                   stderr=subprocess.STDOUT, check=True, timeout=90)
            lines = log.read_text().splitlines()
            state = [s for s in lines if "Afterlight tick=60 " in s]
            faces = 0 if mode == "off" else 276
            if (len(state) != 1 or f"mode={mode} route={route} receiver={receiver}" not in state[0]
                    or f"Faces:{faces} " not in state[0] or "Skipped:0 " not in state[0]
                    or "Fallback: Donors:" not in state[0]):
                raise ValueError(f"unexpected receiver or fallback {file.name}: {state}")
            if published and "EarlySolves:" in state[0] and " Recomputed:0 " not in state[0]:
                raise ValueError(f"recomputed field in {file.name}")
            if adaptive:
                sites = {"spatial": 0, "adaptive": 6228, "lattice6": 7728, "lattice13": 28980}
                if f"Sites:{sites[label]} " not in state[0]:
                    raise ValueError(f"unexpected site count for {file.name}")
            if filtered and mode != "off" and ("Sites:828 " not in state[0] or "Updates:1 " not in state[0]):
                raise ValueError(f"invalid frozen diagnostic {file.name}")
            if published and mode != "off":
                expected = (1,) if mode == "lookup" or route == "idle" else (59, 60)
                if ("Sites:6228 " not in state[0] or "Donors:0 " in state[0] or "Lights:1 " not in state[0]
                        or not any(f"Updates:{n} " in state[0] for n in expected)):
                    raise ValueError(f"invalid dynamic publication {file.name}: {state}")
            if temporal and mode != "off":
                frozen = mode == "lookup" or route == "idle"
                expected = (1, 2) if frozen else (59, 60)
                if ("Sites:6228 " not in state[0] or "Orders:16 " not in state[0]
                        or "Lights:1 " not in state[0] or "Donors:0 " in state[0]
                        or "temporal16 directions=168" not in lines
                        or not any(f"Updates:{n} " in state[0] for n in expected)):
                    raise ValueError(f"invalid propagation {file.name}: {state}")
            if (area or compact) and mode != "off":
                frozen = mode == "lookup" or route == "idle"
                if ("Sites:6228 " not in state[0] or f"{sampler} directions=168" not in lines
                        or ("Updates:1 " in state[0]) != frozen or "Updates:0 " in state[0]):
                    raise ValueError(f"invalid area field {file.name}")
            if f"size={resolution} raster={resolution} " not in file.read_text().splitlines()[0]:
                raise ValueError(f"resolution mismatch in {file.name}")
            runs[mode, label].extend(measure.read(file))
    result = {}
    base = runs[arms[0]]
    for key, rows in runs.items():
        if any(r["tick"] != b["tick"] or r["sequence"] != b["sequence"] for r, b in zip(rows, base)):
            raise ValueError(f"unmatched submission in {key}")
        result["-".join(key)] = {
            "absolute_ms": {col: measure.stats([a[col] for a in rows]) for col in measure.COLS},
            "increment_ms": {col: measure.stats([a[col]-b[col] for a, b in zip(rows, base)])
                             for col in measure.COLS},
            "trial_ms": [measure.stats([a["ns"]-b["ns"] for a, b in zip(rows[i:i+240], base[i:i+240])])
                         for i in range(0, len(base), 240)]}
        print(route, key, result["-".join(key)]["increment_ms"]["ns"], flush=True)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("game", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--reuse", action="store_true")
    parser.add_argument("--resolution", default="1280x720", choices=("1280x720", "2560x1440", "3840x2160"))
    variant = parser.add_mutually_exclusive_group()
    variant.add_argument("--adaptive", action="store_true", help="Compare selective detail to both uniform controls")
    variant.add_argument("--filtered", action="store_true", help="Only for the isolated filtered.py diagnostic executable")
    variant.add_argument("--area", action="store_true", help="Adaptive lattice with 168 mixed area and cosine directions")
    variant.add_argument("--compact", action="store_true", help="Refined 168-ray compact sharing, frozen and updating")
    variant.add_argument("--temporal16", action="store_true", help="Guided multi-bounce with moving source feedback")
    variant.add_argument("--published", action="store_true", help="Dynamic original-triangle experiment from publish.py")
    args = parser.parse_args()
    out = args.out.resolve()
    out.mkdir(parents=True, exist_ok=args.reuse)
    summary = {route: compare(args.game.resolve(), out, route, args.reuse, args.adaptive, args.filtered, args.area, args.compact, args.published, args.temporal16, args.resolution)
               for route in ("idle", "tour")}
    (out / "summary.json").write_text(json.dumps(summary, indent=2)+"\n")
