"""Independently check saved 720p Gallery door and temporal16 tour evidence."""
import argparse
import csv
import hashlib
import io
import json
import math
from pathlib import Path
import re
import statistics
import zipfile


P1 = Path(__file__).resolve().parents[3] / "docs/research/gi/p1"
MODES = ("off", "shared", "shared-indirect")
HEADER = "tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns"
COLS = ("ns", "gpu_ns", "opaque_ns", "record_ns", "present_ns", "pacing_ns")
DOOR_TICKS = [10, 39, 40, 41, 42, 60, 79, 80, 81, 82, 120, 121, 122, 150]


def require(condition, error):
    if not condition:
        raise ValueError(error)


def check_log(content, label, route, mode, capture=False):
    lines = content.decode("utf-8-sig").splitlines()
    sampler = "orders16" if route == "door" else "temporal16"
    require([s for s in lines if "directions=" in s] ==
            ([] if mode == "off" else [f"{sampler} directions=168"]), f"{label}: sampler")
    ticks = []
    for line in lines:
        if "Afterlight tick=" not in line:
            continue
        m = re.fullmatch(r"Afterlight tick=(\d+) mode=(\S+) route=(\S+) receiver=adaptive GI=\{(.*)}", line)
        require(m and m.groups()[1:3] == (mode, route), f"{label}: {line}")
        t = int(m[1])
        ticks.append(t)
        # The optional nested Applied profile has its own Orders field.
        fields = dict(re.findall(r"(\w+):(\S*)", m[4].partition(" Applied:")[0]))
        moving = route == "tour" and mode.startswith("shared")
        updates = (t - 1, t) if moving else (1, 2)
        expected = {"Faces": 276, "Sites": 6228, "Orders": 16, "Lights": 1}
        if mode == "off":
            expected = dict.fromkeys((*expected, "CPUBytes", "GPUBytes", "UploadedBytes", "Donors"), 0)
            updates = (0,)
        else:
            require(int(fields["Donors"]) > 0, f"{label}: missing donors")
        require("Fallback: Donors:" in line and int(fields["Updates"]) in updates
                and fields["Skipped"] == "0"
                and all(int(fields[k]) == n for k, n in expected.items()), f"{label}: {line}")
    want = DOOR_TICKS if route == "door" else [10, 60, 180] if capture else [10, 60]
    require(ticks == want, f"{label}: incorrect GI snapshots {ticks}")


def block(root, stem, route, mode):
    check_log((root / (stem + ".log")).read_bytes(), stem, route, mode)
    lines = (root / (stem + ".csv")).read_bytes().decode("ascii").splitlines()
    meta = re.fullmatch(rf"# mode={mode} route={route} size=1280x720 raster=1280x720 "
                        r"elapsed_ns=(\d+) timestamp_ns=(\S+) bits=(\d+) gpu=(.+)", lines[0])
    require(meta and 0 < float(meta[2]) < math.inf and 0 < int(meta[3]) <= 64
            and len(lines) == 122 and lines[1] == HEADER, f"{stem}: invalid metadata or row count")
    rows = []
    for tick, record in enumerate(csv.reader(lines[2:]), 34):
        row = dict(zip(HEADER.split(","), map(int, record), strict=True))
        require(row["tick"] == tick and row["sequence"] == tick - 1
                and row["dropped"] == row["pacing_ns"] == 0 and row["ns"] > 0
                and row["gpu_ns"] >= row["opaque_ns"] > 0 and min(row.values()) >= 0,
                f"{stem}: invalid interval at {tick}")
        rows.append(row)
    require(sum(r["ns"] for r in rows) == int(meta[1]), f"{stem}: elapsed time")
    return meta.groups()[1:], rows


def stats(data):
    a = sorted(data)
    return {name: round(v / 1e6, 6) for name, v in (
        ("mean", statistics.mean(a)), ("median", statistics.median(a)),
        ("p95", a[math.ceil(.95 * len(a)) - 1]), ("p99", a[math.ceil(.99 * len(a)) - 1]),
        ("max", max(a)))}


def timings(root, route):
    # Match occurrences within each mirrored trial, then subtract before ranking.
    door = route == "door"
    modes = ("off", "shared") if door else ("off", "lookup", "shared")
    runs = {k: [] for k in modes}
    devices = set()
    for trial in range(3):
        order = modes if trial % 2 == 0 else modes[::-1]
        for slot, mode in enumerate(order if door else order + order[::-1]):
            stem = f"{trial * 2 + slot}-{mode}" if door else f"{route}-{trial}-{slot}-{mode}-adaptive"
            device, rows = block(root, stem, route, mode)
            devices.add(device)
            runs[mode].extend(rows)
    require(len(devices) == 1, f"{route}: mixed device or timestamp settings")
    trial_rows = 120 if door else 240
    result = {}
    for mode, rows in runs.items():
        delta = [{k: r[k] - b[k] for k in COLS} for r, b in zip(rows, runs["off"], strict=True)]
        result[mode + "-adaptive"] = {
            "absolute_ms": {k: stats(r[k] for r in rows) for k in COLS},
            "increment_ms": {k: stats(r[k] for r in delta) for k in COLS},
            "trial_ms": [stats(r["ns"] for r in delta[i:i + trial_rows])
                         for i in range(0, len(rows), trial_rows)]}
        if door and mode == "shared":
            result["door_event_ms"] = {
                str(t): stats(r["ns"] for r in delta[t - 34::120]) for t in (43, 83, 123)}
    return {"timestamp_ns_bits_gpu": devices.pop(), "samples_per_arm": len(runs["off"]), **result}


def door_pose(t):
    return "open" if 41 <= t <= 80 or t >= 121 else "sealed"


def door_hashes():
    known = {(mode, state): set() for mode in MODES for state in ("open", "sealed")}
    for line in (P1 / "door-final-digests.txt").read_text().splitlines():
        if line.endswith("151 PNG SHA-256"):
            mode = line.split()[0]
        elif re.match(r"^[a-f0-9]{64} ", line):
            digest, ranges = line.split()
            for interval in ranges.split(","):
                start, *end = map(int, interval.split("-"))
                for tick in range(start, (end or [start])[0] + 1):
                    known[mode, door_pose(tick)].add(digest)
    return known


# Fixed control masks from stable-verification.md, plinth first and then metal.
MASKS = {
    27: [(359, 428, 476, 533), (394, 211, 452, 380), (748, 468, 760, 509)],
    110: [(113, 461, 319, 637), (190, 177, 267, 410), (698, 534, 716, 601)],
    148: [(470, 485, 644, 620), (560, 180, 610, 409)],
    310: [(494, 420, 652, 550), (550, 211, 615, 378)],
}


def images(root, route):
    from PIL import Image, ImageChops

    def peak_rgb(img):
        r, g, b = img.split()
        return ImageChops.lighter(ImageChops.lighter(r, g), b)

    door = route == "door"
    ticks = range(10, 161 if door else 373)
    hashes = door_hashes()
    streams = {mode: hashlib.sha256() for mode in MODES}
    unknown = dict.fromkeys(MODES, 0)
    for mode in MODES:
        check_log((root / (mode + ".log")).read_bytes(), mode, route, mode, capture=True)
        require({f.name for f in (root / mode).glob("*.png")} == {f"{t:03}.png" for t in ticks},
                f"{mode}: wrong capture frame set")
    previous, first, groups, issues = {}, {}, {}, {}
    pose_changes = {m: {"max_channel": 0, "max_pixels": 0} for m in MODES}
    metal = {"samples": 0, "changed": 0, "above_one": 0, "indirect_nonzero": 0}

    def check(test, why):
        if not test:
            issues.setdefault(why, []).append(t)

    for t in ticks:
        state = door_pose(t) if door else "blackout" if 325 <= t <= 360 else "lit"
        rgb = []
        for mode in MODES:
            file = root / mode / f"{t:03}.png"
            data = file.read_bytes()
            if door and hashlib.sha256(data).hexdigest() not in hashes[mode, state]:
                unknown[mode] += 1
            with Image.open(io.BytesIO(data)) as im:
                require(im.format == "PNG" and im.size == (1280, 720) and im.mode in ("RGB", "RGBA")
                        and (im.mode == "RGB" or im.getchannel("A").getextrema() == (255, 255)),
                        f"{file}: expected opaque 720p PNG")
                raw = im.convert("RGBA").tobytes()
                streams[mode].update(raw)
                rgb.append(im.convert("RGB"))
            if door:
                original = first.setdefault((mode, state), rgb[-1])
                drift = peak_rgb(ImageChops.difference(original, rgb[-1]))
                p = pose_changes[mode]
                peak = drift.getextrema()[1]
                p["max_channel"] = max(p["max_channel"], peak)
                p["max_pixels"] = max(p["max_pixels"], sum(drift.histogram()[1:]))
                check(peak <= 1, mode + " held pose changed above one code")
                if t in (81, 121):
                    check(peak == 0, mode + " returned pose differs")
            else:
                digest = hashlib.sha256(raw).digest()
                # A black isolated view should repeat when the lamp is off.
                if mode != "shared-indirect" or state == "lit":
                    check(previous.get(mode) != digest, mode + " repeated adjacent frame")
                previous[mode] = digest
                if t <= 12:
                    first[mode, t] = digest
                if t >= 370:
                    check(first[mode, t - 360] == digest, mode + " loop differs")
        off, shared, indirect = rgb
        diff = peak_rgb(ImageChops.difference(off, shared))
        bounce = peak_rgb(indirect)
        dh, bh = diff.histogram(), bounce.histogram()
        changed, positive = sum(dh[1:]), sum(bh[1:])
        groups.setdefault(state, []).append((changed, sum(dh[2:]), diff.getextrema()[1], positive,
                                             sum(bh[2:]), bounce.getextrema()[1]))
        if state in ("sealed", "blackout"):
            check(not changed, "shared differs from off")
            check(not positive, "nonblack indirect")
        else:
            check(sum(dh[2:]) and sum(bh[2:]), "missing response")
            masks = [(550, 460, 730, 600), (86, 513, 132, 537)] if door else MASKS.get(t, [])
            for i, box in enumerate(masks):
                d, b = diff.crop(box).histogram(), bounce.crop(box).histogram()
                if i == 0:
                    check(d[0] == b[0] == 0, "unresponsive matte pixels")
                    check(ImageChops.subtract(shared.crop(box), off.crop(box)).getchannel("R")
                          .getextrema()[0] > 0, "matte red did not increase")
                else:
                    metal["samples"] += sum(d)
                    metal["changed"] += sum(d[1:])
                    metal["above_one"] += sum(d[2:])
                    metal["indirect_nonzero"] += sum(b[1:])
                    check(not sum(b[1:]), "nonblack metal indirect")
                    check(not sum(d[2:]), "metal changed above one code")
    names = ("changed", "changed_gt1", "max_delta", "indirect_nonzero", "indirect_gt1", "indirect_max")
    result = {"issues": issues, "metal": metal,
              "rgba_sha256": {mode: h.hexdigest() for mode, h in streams.items()}}
    if door:
        result["unknown_pngs_vs_door_final"] = unknown
        result["door_drift_from_first_pose"] = pose_changes
    for state, rows in groups.items():
        result[state] = {"frames": len(rows), **{
            k: {"min": min(a), "max": max(a), **({} if "max" in k else {"total": sum(a)})}
            for k, a in zip(names, zip(*rows))}}
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("door", "tour", "door-timing", "tour-timing"):
        parser.add_argument("--" + flag, type=Path)
    parser.add_argument("--check-composite", type=Path, metavar="ARCHIVE",
                        help="Require off and shared RGBA identity against an archived capture report")
    args = parser.parse_args()
    if not any(vars(args).values()):
        parser.error("choose a capture directory or timing directory/zip")
    if args.check_composite and not (args.door or args.tour):
        parser.error("--check-composite requires --door or --tour")
    report = {}
    for path, routes in [(args.door_timing, ["door"]), (args.tour_timing, ["idle", "tour"])]:
        if path:
            if path.is_dir():
                for route in routes:
                    report[route + "_timing"] = timings(path, route)
            else:
                with zipfile.ZipFile(path) as archive:
                    require(len(set(archive.namelist())) == len(archive.namelist()), "duplicate archive entry")
                    for route in routes:
                        report[route + "_timing"] = timings(zipfile.Path(archive), route)
    for path, route in [(args.door, "door"), (args.tour, "tour")]:
        if path:
            report[route] = images(path, route)
            if args.check_composite:
                with zipfile.ZipFile(args.check_composite) as archive:
                    old = json.loads(archive.read(f"images/{route}/counts.json"))[route]
                for mode in ("off", "shared"):
                    if old["rgba_sha256"][mode] != report[route]["rgba_sha256"][mode]:
                        report[route]["issues"][mode + " differs from archived composite"] = "stream"
    print(json.dumps(report, indent=2))
    if any(r.get("issues") for r in report.values()):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
