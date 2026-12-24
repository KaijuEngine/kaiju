"""Run the visible Unity desktop diagnostic. No cross-engine scoring."""
import argparse
import csv
from hashlib import sha256
import json
from math import ceil
from pathlib import Path
from statistics import mean
import subprocess


def identity(player):
    files = [player, player.parent / "UnityPlayer.dll"]
    data = player.parent / (player.stem + "_Data")
    files.extend(sorted(f for f in data.rglob("*") if f.is_file()))
    return {p.relative_to(player.parent).as_posix(): sha256(p.read_bytes()).hexdigest() for p in files}


def blocks():
    for route in ("tour", "idle"):
        for trial in range(3):
            modes = ("off", "on") if trial % 2 == 0 else ("on", "off")
            for slot, mode in enumerate(modes + modes[::-1]):
                yield route, trial, slot, mode


def read(path, route, mode):
    with path.open(encoding="utf-8-sig") as f:
        fields = dict(kv.split("=", 1) for kv in next(f).strip().split()[1:])
        rows = list(csv.DictReader(f))
    if (fields["route"].lower() != route or fields["shared"] != str(mode == "on")
            or fields["graphics"] != "Vulkan" or fields["size"] != "1280x720"
            or not fields["version"].startswith("6000.7.") or int(fields["frequency"]) <= 0
            or [int(r["tick"]) for r in rows] != list(range(34, 154))):
        raise ValueError("Wrong session or incomplete sequence in " + str(path))
    data = [int(r["host_ticks"]) * 1000 / int(fields["frequency"]) for r in rows]
    if min(data) <= 0:
        raise ValueError("Nonpositive interval")
    return data


def summarize(out):
    raw = {}
    for route, trial, slot, mode in blocks():
        path = out / f"{route}-{trial}-{slot}-{mode}.csv"
        raw.setdefault(route, {}).setdefault(trial, {}).setdefault(mode, []).append(read(path, route, mode))
    results = {}
    for route, trials in raw.items():
        delta, trial_means, data = [], [], {"on": [], "off": []}
        for trial in trials.values():
            start = len(delta)
            for mode in data:
                for run in trial[mode]:
                    data[mode].extend(run)
            for on, off in zip(trial["on"], trial["off"], strict=True):
                delta.extend(a - b for a, b in zip(on, off, strict=True))
            trial_means.append(mean(delta[start:]))
        results[route] = dict(pairs=len(delta), off=mean(data["off"]), on=mean(data["on"]),
                              mean=mean(delta), p95=sorted(delta)[ceil(.95 * len(delta))-1],
                              maximum=max(delta), trial_means=trial_means)
    return results


def launch(player, out, route, mode, name, capture, linear=False):
    log = out / (name + ".log")
    target = out / (name if capture else name + ".csv")
    command = [player, "-force-vulkan", "-screen-width", "1280", "-screen-height", "720",
               "-screen-fullscreen", "0", "-galleryRoute", route, "-logFile", log,
               "-galleryCapture" if capture else "-galleryMeasure", target]
    if mode == "off":
        command.append("-galleryOff")
    if linear:
        command.append("-galleryLinear")
    subprocess.run(command, cwd=player.parent, timeout=180, check=True)
    text = log.read_text(encoding="utf8", errors="replace")
    complete = "Afterlight capture complete" if capture else "Afterlight timing complete"
    marker = f"Afterlight {route.title()} Vulkan 1280x720 GI={mode == 'on'} multi=True patches=True"
    if (complete not in text or marker not in text or "Exception:" in text or "Afterlight invalid" in text
            or "Shader error" in text or "Surface Cache GI cannot" in text):
        raise ValueError("Check " + str(log))
    if not capture:
        read(target, route, mode)
    elif linear:
        if "Afterlight linear R16G16B16A16_SFloat range=100" not in text or "target=texture" not in text:
            raise ValueError("Missing linear calibration marker in " + str(log))
        count = 17 if route == "tour" else 11
        frames = list(target.glob("*.rgba16"))
        if len(frames) != count or any(f.stat().st_size != 1280 * 720 * 8 for f in frames):
            raise ValueError("Invalid linear files in " + str(target))
    print(name, flush=True)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("action", choices=["capture", "linear", "measure", "replay"])
    ap.add_argument("out", type=Path)
    ap.add_argument("--player", type=Path)
    args = ap.parse_args()
    out = args.out.resolve()
    if args.action != "replay":
        if not args.player:
            ap.error("--player is required")
        player = args.player.resolve(strict=True)
        out.mkdir(parents=True, exist_ok=False)
        initial = identity(player)
        (out / "files.json").write_text(json.dumps(initial, indent=2), encoding="utf8")
        if args.action in ("capture", "linear"):
            linear = args.action == "linear"
            for route in (("tour", "door") if linear else ("idle", "tour", "door")):
                for mode in ("off", "on"):
                    launch(player, out, route, mode, f"{route}-{mode}", True, linear)
        else:
            for route, trial, slot, mode in blocks():
                launch(player, out, route, mode, f"{route}-{trial}-{slot}-{mode}", False)
        if initial != identity(player):
            raise ValueError("Player changed")
    if args.action in ("measure", "replay"):
        print(json.dumps(summarize(out), indent=2))


if __name__ == "__main__":
    main()
