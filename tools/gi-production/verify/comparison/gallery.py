"""Collect four-arm Windows Gallery timing alongside the independent image replay."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import zipfile

import compare


def digest(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def parity(original, current):
    h = hashlib.sha256()
    for route, end in (("door", 160), ("tour", 372)):
        for tick in range(10, end+1):
            name = f"{tick:03d}.png"
            base = (original/route/"original"/name).read_bytes()
            compare.require(base == (current/route/"off"/name).read_bytes()
                            and base[:8] == b"\x89PNG\r\n\x1a\n"
                            and base[16:24] == bytes.fromhex("00000500000002d0"),
                            f"original/off mismatch at {route} {tick}")
            h.update(hashlib.sha256(base).digest())
    return h.hexdigest()


def collect(args):
    out = args.output.resolve()
    games = {"original": args.original.resolve(), "current": args.current.resolve()}
    compare.require(games["original"] != games["current"], "two distinct executables required")

    def identity():
        return {name: dict(exe=digest(game), archive=digest(game.with_name("game.dat")))
                for name, game in games.items()}

    manifest = dict(builds=identity(), parity=parity(args.original_images, args.current_images))
    out.mkdir(parents=True)
    (out/"inputs.json").write_text(json.dumps(manifest, indent=2))
    modes = ("original", "off", "lookup", "shared")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("AFTERLIGHT_")}
    env.update(AFTERLIGHT_RECEIVER="adaptive", AFTERLIGHT_RESOLUTION="1280x720",
               AFTERLIGHT_SAMPLER="temporal16")
    with zipfile.ZipFile(out/"blocks.zip", "x", compression=zipfile.ZIP_DEFLATED) as archive:
        for route in ("idle", "tour"):
            for trial in range(3):
                order = modes if trial % 2 == 0 else modes[::-1]
                for slot, mode in enumerate(order+order[::-1]):
                    game = games["original" if mode == "original" else "current"]
                    p = out/f"{route}-{trial}-{slot}-{mode}.csv"
                    env.update(AFTERLIGHT_MEASURE=str(p), AFTERLIGHT_ROUTE=route, AFTERLIGHT_MODE=mode)
                    with p.with_suffix(".log").open("x") as log:
                        subprocess.run([game], cwd=game.parent, env=env, stdout=log,
                                       stderr=subprocess.STDOUT, timeout=90, check=True)
                    compare.block(p.read_text(), mode, route)
                    lines = p.with_suffix(".log").read_text().splitlines()
                    if mode != "original":
                        states = [s for s in lines if "Afterlight tick=60 " in s]
                        faces = 0 if mode == "off" else 276
                        compare.require(len(states) == 1 and all(s in states[0] for s in (
                            f"mode={mode} route={route} receiver=adaptive", f"Faces:{faces} ",
                            "Skipped:0 ", "Fallback: Donors:")), f"wrong state at {p}")
                        counts = [s for s in lines if s.startswith("AFTERLIGHT_SCENES ")]
                        if args.require_selection_free:
                            compare.require(counts == ["AFTERLIGHT_SCENES frames=120 selection_free=120"],
                                            f"Selection proof changed in {p}")
                        archive.writestr(p.stem+".log", "\n".join(states+counts)+"\n")
                    archive.write(p, p.name)
        compare.require(manifest["builds"] == identity(), "executable or archive changed during trial")
        archive.write(out/"inputs.json", "inputs.json")
    return out/"blocks.zip"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--require-selection-free", action="store_true",
                        help="Require the unselected combine shortcut in every collected test frame")
    parser.add_argument("--replay", type=Path, help="Read the saved blocks.zip without launching games")
    for key in ("original", "current", "original-images", "current-images", "output"):
        parser.add_argument("--"+key, type=Path)
    args = parser.parse_args()
    if not args.replay and not all((args.original, args.current, args.original_images,
                                    args.current_images, args.output)):
        parser.error("supply both executables, both image directories and a fresh --output")
    path = args.replay or collect(args)
    result = compare.timing(path.read_bytes())
    compare.require(result["trials"] == 3 and result["measured"] == 120 and
                    all(set(v["absolute_ms"]) == {"original", "off", "lookup", "shared"}
                        for v in result["routes"].values()), "expected four arms and three trials")
    print(json.dumps(dict(sha256=digest(path), timing=result), indent=2))


if __name__ == "__main__":
    main()
