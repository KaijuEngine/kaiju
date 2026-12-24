"""Replay the separate Kaiju box-shadow build against both shadowed U3 controls."""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import re
import zipfile

import numpy as np
from audit import FULL, MODES
from calibrate import SCENE, check, inspect_log, linear, ticks
from shadow_ceiling import UNREAL, visible

CONTROL = UNREAL.with_name("unreal-shadow.zip")
U5 = UNREAL.with_name("unity-linear.zip")
PINS = {
    U5: "355842971d48248cf74ade128c640c14a8e23532fc425e3272c6951807a03160",
    UNREAL: "4614817e5415be6d73782b881cadd0ba6942390414b0586fd64b9abbed39377c",
    CONTROL: "5389c4af3ed067c2d82cc97f5efa47e04509085712e9c955e6a13d430de53015",
}
BUILD = {
    "game.exe": "7f08e2f49c447555c6450ac0b15e6775222732adcf2d71b9b3a07233ba5c4789",
    "game.dat": "d8fe22f7bbc315375c248ad29d17c34ae5c79aaeabac392c73ead0bb35f39d5b",
}
STATS = {"tour": [10, 60, 180], "door": [10, 39, 40, 41, 42, 60, 79, 80, 81, 82, 120, 121, 122, 150]}
PLANES = [f"{r}/{m}/{t:03}.rgba16" for r in FULL for m in MODES for t in ticks(r)]
LOGS = [f"{r}/{m}.log" for r in FULL for m in MODES]
ZERO = sha256(bytes(1280 * 720 * 3)).hexdigest()


def dark(route, t):
    return 325 <= t <= 360 if route == "tour" else (t - 1) // 40 % 2 == 0


def validate_log(route, mode, lines):
    """Asynchronous statistics and frame prints can interleave. Check each stream in order."""
    shared = mode == "shared"
    if shared:
        launch = "orders16" if route == "door" else "temporal16"
        check(lines and lines[0] == f"{launch} directions=168", "wrong solver")
        lines = lines[1:]
    frames, stats = [], []
    for line in lines:
        rgb = re.fullmatch(rf"AFTERLIGHT_RGB {route} {mode} (\d+) 1280x720 1280x720 ([a-f0-9]{{64}}) (\d+)", line)
        if rgb:
            t = int(rgb[1])
            frames.append(t)
            check((rgb[2] == ZERO) == dark(route, t) == (int(rgb[3]) == 0), "display blackout or door")
            continue
        status = re.fullmatch(
            rf"Afterlight tick=(\d+) mode={mode} route={route} receiver=adaptive GI={{"
            r"PointUpdates:(\d+) PointFaces:(\d+) PointCPUBytes:\d+ PointGPUBytes:(\d+) PointRingBytes:\d+ "
            r"PointUploadedBytes:\d+ PointRasterNS:\d+ PointActive:(true|false) "
            r"Faces:(\d+) Sites:(\d+) Lights:(\d+) CPUBytes:\d+ GPUBytes:\d+ UploadedBytes:\d+ "
            r"Skipped:0 Updates:\d+ Fallback: Donors:\d+ RelativeError:0 Orders:(\d+) FeedbackAge:\d+ "
            r"Restored:(true|false) Applied:{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}",
            line)
        check(status is not None, "unexpected log record")
        stats.append(int(status[1]))
        check(status.groups()[5:9] == (("276", "6228", "1", "16") if shared else ("0",) * 4),
              "wrong field statistics")
        # Shared stats are often overwritten by diffuse publication in this capture build.
        active = int(status[2]) > 0 and status.groups()[2:5] == ("276", "6912", "true")
        cleared = status.groups()[1:5] == ("0", "0", "0", "false")
        check(active or (shared and cleared), "wrong point table")
    check(tuple(frames) == FULL[route] and stats == STATS[route], "capture sequence")


def grid(raw):
    rgba = np.frombuffer(raw, "<f2").reshape(720, 1280, 4)
    rgb = rgba[:, :, :3].astype(np.float32)
    check(np.isfinite(rgb).all() and rgb.min() >= 0, "invalid HDR readback")
    return rgba[4::8, 4::8, :3].tobytes(), float(rgb.max())


def disk(root):
    data, meta = {}, {}
    check({p.relative_to(root).as_posix() for p in root.rglob("*") if p.is_file()} == set(PLANES + LOGS),
          "raw inventory")
    for log in LOGS:
        data[log] = (root / log).read_text(encoding="ascii").encode()
    for name in PLANES:
        raw = (root / name).read_bytes()
        data[name], peak = grid(raw)
        meta[name] = dict(full=sha256(raw).hexdigest(), grid=sha256(data[name]).hexdigest(), peak=peak)
    data["manifest.json"] = json.dumps(meta, indent=2).encode()
    return data


def unpack(path):
    with zipfile.ZipFile(path) as z:
        check(sorted(z.namelist()) == sorted(PLANES + LOGS + ["manifest.json", "build.json"]), "archive inventory")
        check(json.loads(z.read("build.json")) == BUILD, "wrong captured build")
        return {name: z.read(name) for name in z.namelist() if name != "build.json"}


def validate(data):
    for r in FULL:
        for m in MODES:
            validate_log(r, m, data[f"{r}/{m}.log"].decode("ascii").splitlines())
    meta = json.loads(data["manifest.json"])
    check(sorted(meta) == sorted(PLANES), "manifest inventory")
    for name in PLANES:
        r, m, t = name.split("/")
        row = meta[name]
        rgb = np.frombuffer(data[name], "<f2").reshape(14400, 3)
        check(re.fullmatch("[a-f0-9]{64}", row["full"]) and sha256(data[name]).hexdigest() == row["grid"]
              and 0 <= rgb.min() <= rgb.max() <= row["peak"] <= 65504, "invalid grid or metadata")
        check((row["peak"] == 0) == dark(r, int(t[:3])), "dark or missing HDR")
    return meta


def visibility(scene, route, t):
    boxes = []
    for obj in scene["objects"]:
        p = np.array([v["p"] for v in obj["vertices"]], float) + obj["position"]
        if route == "door" and obj["name"] == "Partition" and not dark(route, t):
            p[:, 1] += 10
        boxes.append((p.min(axis=0), p.max(axis=0)))
    check(len(boxes) == 23, "geometry")
    keep, ref = linear.matte(scene, route, t)
    # Remove only the finish exclusion for the independent all-surface ray test.
    all_surfaces = dict(scene, objects=[dict(o, finish="Plaster") for o in scene["objects"]])
    hit, _, lamp, path = linear.matte(all_surfaces, route, t, geometry=True)
    clear = np.zeros_like(hit)
    clear[hit] = visible(lamp, -path, boxes, 1e-4)
    sensitive = int(np.sum(clear[hit] != visible(lamp, -path, boxes, 1e-7)))
    return keep, ref, hit, clear, sensitive


def increments(a, c, d, e):
    """Original off/on and corrected off/on. Evaluate every RGB channel in float64."""
    delta = (c - a) - (e - d)
    changed = a != d
    # For changed channels d is zero. Ask whether the intervals for c and a+e overlap
    # if each positive stored half x represents [x,next(x)). Also report a nearest bound.
    def step(v):
        return np.nextafter(v.astype("<f2"), np.float16(np.inf)).astype(float) - v
    ua, uc, ue = map(step, (a, c, e))
    outside = (delta <= -uc) | (delta >= ua + ue)
    return dict(masked=int(changed.sum()), unchanged_wrong=int(((c != e) & ~changed).sum()),
                residuals=int((delta != 0).sum()), peak_residual=float(abs(delta).max()),
                nearest_excess=int((abs(delta) > .5 * (ua + uc + ue)).sum()),
                interval_misses=int((outside & changed).sum()))


def score(data):
    meta = validate(data)
    for path, pin in PINS.items():
        check(sha256(path.read_bytes()).hexdigest() == pin, "control digest")
    with zipfile.ZipFile(U5) as base, zipfile.ZipFile(UNREAL) as u3, zipfile.ZipFile(CONTROL) as query:
        check(all(sha256(z.read("Gallery.json")).hexdigest() == SCENE for z in (base, u3, query)), "scene")
        scene = json.loads(u3.read("Gallery.json"))
        arms = [(u3, "light"), (query, "shadow_noquery")]
        for route in FULL:
            for z, arm in arms:
                for m in MODES:
                    inspect_log(z.read(f"{arm}/{route}/{m}.log").decode(), scene, arm, route, m)
            for t in ticks(route):
                keep, ref, hit, clear, sensitive = visibility(scene, route, t)
                keys = [f"{route}/{m}/{t:03}.rgba16" for m in MODES]
                a, c = (np.frombuffer(base.read("samples/kaiju/" + k.replace("/shared/", "/on/")),
                                      "<f2").reshape(14400, 4)[:, :3].astype(float) for k in keys)
                d, e = (np.frombuffer(data[k], "<f2").reshape(14400, 3).astype(float) for k in keys)
                direct, combined = d[keep] @ linear.Y, e[keep] @ linear.Y
                off = a[keep] @ linear.Y
                ok = clear[keep]
                wrong = np.any(d != a * clear[:, None], axis=1)
                energy, exposed = ref.sum(), ref[ok].sum()

                def error(y, denominator=energy):
                    return float(abs(y - direct).sum() / denominator) if denominator else None

                row = dict(pose=f"{route}/{t:03}", samples=len(ref), hits=int(hit.sum()),
                           blocked=int((hit & ~clear).sum()), sensitive=sensitive, wrong=int(wrong.sum()),
                           exact=error(off * ok), visible=int(ok.sum()), lit_wrong=int((wrong & clear).sum()),
                           blocked_wrong=int((wrong & hit & ~clear).sum()), reference=float(energy),
                           exposed=float(exposed), direct=float(direct.mean()), delta=float((combined-direct).mean()),
                           u5_delta=float(((c-a)[keep] @ linear.Y).mean()), peak=[meta[k]["peak"] for k in keys],
                           **increments(a, c, d, e))
                for (z, arm), name in zip(arms, ("native", "noquery"), strict=True):
                    x, y = (np.frombuffer(z.read(arm + "/" + k), "<f2").reshape(14400, 3)[keep] @ linear.Y
                            for k in keys)
                    check(energy or not x.any(), "nonzero UE blackout direct")
                    row[name] = error(x)
                    row[name + "_exposed"] = error(x, exposed)
                    row[name + "_direct"] = float(x.mean())
                    row[name + "_delta"] = float((y - x).mean())
                yield row


def verify(rows):
    check([r["pose"] for r in rows] == [f"{route}/{t:03}" for route in FULL for t in ticks(route)], "poses")
    check(not any(r["wrong"] or r["sensitive"] or r["unchanged_wrong"] or r["interval_misses"]
                  for r in rows), "visibility or isolated increment mismatch")
    # Only the shadowed U3 diagnostic with queries disabled is the declared direct gate.
    linear.check([r["noquery"] for r in rows if r["noquery"] is not None])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path, help="raw capture directory or compact ZIP to replay")
    options = parser.add_mutually_exclusive_group()
    options.add_argument("--archive", type=Path, help="write a fresh ZIP after scoring a raw capture")
    options.add_argument("--verify-source", type=Path, help="cross-check ZIP against raw directory")
    parser.add_argument("--build", type=Path, help="check corrected game.exe and game.dat")
    args = parser.parse_args()
    if args.archive and not (args.build and args.root.is_dir()):
        parser.error("--archive requires raw captures and --build")
    if args.build:
        for name, digest in BUILD.items():
            check(sha256((args.build / name).read_bytes()).hexdigest() == digest, "wrong build")
    data = disk(args.root) if args.root.is_dir() else unpack(args.root)
    if args.verify_source:
        check(args.root.is_file() and data == disk(args.verify_source), "raw source differs")
    rows = list(score(data))
    for row in rows:
        print(json.dumps(row, allow_nan=False))
    verify(rows)
    if args.archive:
        with zipfile.ZipFile(args.archive, "x") as out:
            out.writestr(zipfile.ZipInfo("build.json"), json.dumps(BUILD, indent=2).encode())
            for name, raw in sorted(data.items()):
                out.writestr(zipfile.ZipInfo(name), raw, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
        check(unpack(args.archive) == data, "archive differs")
