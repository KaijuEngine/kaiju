"""Compare untonemapped 720p samples on common matte surfaces, without ranking engines."""
import argparse
import csv
import hashlib
import io
import json
import math
import zipfile
from pathlib import Path

import numpy as np

Y = np.array([.2126, .7152, .0722])
TICKS = (10, 40, 41, 44, 60, 80, 81, 84, 120, 121, 160, 221, 325, 328, 360, 361, 372)
ROWS, COLS = np.mgrid[4:720:8, 4:1280:8].reshape(2, -1)


def matte(gallery, route, tick, *, geometry=False):
    """Ray/box reference for the unshadowed point control on untextured dielectrics."""
    door = route == "door"
    pose = gallery["frames"][0 if door else (tick - 1) % 360]
    pitch, yaw, _ = np.radians(pose["rotation"])
    forward = np.array([-math.sin(yaw), math.sin(pitch)*math.cos(yaw), -math.cos(pitch)*math.cos(yaw)])
    right = np.cross(forward, [0, 1, 0])
    right /= np.linalg.norm(right)
    up = np.cross(right, forward)
    eye = np.array([5.7, 1.55, 2.6] if door else pose["position"])
    focal = 360 / math.tan(math.pi/6)
    rays = (forward + np.outer((COLS-639.5)/focal, right) + np.outer((359.5-ROWS)/focal, up))
    palette = {f["name"]: np.array(f["tint"]) for f in gallery["finishes"]}
    nearest = np.full(len(rays), np.inf)
    normal = np.zeros_like(rays)
    albedo = np.zeros_like(rays)
    keep = np.zeros(len(rays), bool)
    for mesh in gallery["objects"]:
        vertices = np.array([v["p"] for v in mesh["vertices"]]) + mesh["position"]
        if door and mesh["name"] == "Partition" and ((tick - 1)//40) % 2:
            vertices[:, 1] += 10
        with np.errstate(divide="ignore"):
            lo = (vertices.min(axis=0) - eye) / rays
            hi = (vertices.max(axis=0) - eye) / rays
        entry = np.minimum(lo, hi)
        near = entry.max(axis=1)
        far = np.maximum(lo, hi).min(axis=1)
        match = (near >= .05) & (near <= 40) & (near <= far) & (near < nearest)
        nearest[match] = near[match]
        axis = entry[match].argmax(axis=1)
        normal[match] = -np.sign(rays[match]) * np.eye(3)[axis]
        albedo[match] = palette[mesh["finish"]]
        keep[match] = mesh["finish"] in ("Plaster", "Vermilion")
    to_light = np.array(pose["lamp"]) - eye - rays[keep] * nearest[keep, None]
    d = np.linalg.norm(to_light, axis=1)
    nl = np.maximum(0, np.sum(normal[keep] * to_light, axis=1) / d)
    # Pure diffuse reference excludes view Fresnel, GGX and all GI. The two
    # off images still include those engines' native specular responses.
    ref = (albedo[keep] @ Y) * .96 * pose["power"] * nl / (math.pi * d*d)
    if geometry:
        return keep, ref, np.asarray(pose['lamp']), to_light
    return keep, ref


def read(path, flip):
    raw = path.read_bytes()
    img = np.frombuffer(raw, "<f2").reshape(720, 1280, 4)
    if flip:
        img = img[::-1]
    rgb = img[:, :, :3].astype(np.float32)
    if not np.isfinite(rgb).all() or rgb.min() < 0:
        raise ValueError("Invalid linear radiance in " + str(path))
    return rgb[ROWS, COLS] @ Y, float(rgb.max()), hashlib.sha256(raw).hexdigest()


def direct(ref, a, c):
    if (ref.size == 0 or ref.shape != a.shape or ref.shape != c.shape or
            any(not np.isfinite(v).all() or v.min() < 0 for v in (ref, a, c))):
        raise ValueError("Invalid reference or control")
    if not ref.any():
        if a.any() or c.any():
            raise ValueError("Nonblack control at blackout")
        return "", ""
    if not a.any() or not c.any():
        raise ValueError("Missing positive direct response")
    return c.sum()/a.sum(), abs(a-c).sum()/ref.sum()


def check(gaps):
    if len(gaps) != 25 or max(gaps) > .05:
        raise ValueError("Direct-light screen missed")


def compare(scene, kaiju, unity, output):
    gallery = json.loads(scene.read_bytes())
    gaps = []
    with output.open("x", newline="", encoding="utf8") as file:
        table = csv.writer(file)
        table.writerow(["route", "tick", "matte_count", "reference_y", "kaiju_y", "unity_y",
                        "ratio", "absolute_gap_over_ref", "kaiju_max", "unity_max",
                        "kaiju_added_y", "unity_added_y", "kaiju_off_sha", "kaiju_on_sha", "unity_off_sha", "unity_on_sha"])
        for route in ("tour", "door"):
            for tick in TICKS:
                if route == "door" and tick > 160:
                    continue
                keep, ref = matte(gallery, route, tick)
                name = f"{tick:03}.rgba16"
                a, peak, ka = read(kaiju / route / "off" / name, False)
                b, _, kb = read(kaiju / route / "shared" / name, False)
                c, other, uc = read(unity / (route + "-off") / name, True)
                d, _, ud = read(unity / (route + "-on") / name, True)
                x, y = a[keep], c[keep]
                ratio, gap = direct(ref, x, y)
                if gap != "":
                    gaps.append(gap)
                elif peak or other:
                    raise ValueError("Nonblack full-frame control at blackout")
                table.writerow([route, tick, keep.sum(), ref.mean(), x.mean(), y.mean(), ratio, gap,
                                peak, other, (b-a)[keep].mean(), (d-c)[keep].mean(), ka, kb, uc, ud])
                print(route, tick, "off means", x.mean(), y.mean(), "absolute gap", gap)
    check(gaps)


def replay(path):
    """Reconstruct all matte measurements from the archived, top-down 160x90 grids."""
    with zipfile.ZipFile(path) as archive:
        if archive.testzip() or len(set(archive.namelist())) != len(archive.namelist()):
            raise ValueError("Invalid comparison archive")
        scene = json.loads(archive.read("Gallery.json"))
        rows = list(csv.DictReader(io.StringIO(archive.read("measurements.csv").decode())))
        expected = [(route, t) for route in ("tour", "door") for t in TICKS if route == "tour" or t <= 160]
        if [(r["route"], int(r["tick"])) for r in rows] != expected:
            raise ValueError("Unexpected capture order")
        gaps = []
        for r, (route, tick) in zip(rows, expected, strict=True):
            keep, ref = matte(scene, route, tick)
            def sample(engine, mode):
                raw = archive.read(f"samples/{engine}/{route}/{mode}/{tick:03}.rgba16")
                v = np.frombuffer(raw, "<f2").reshape(90 * 160, 4)[:, :3].astype(np.float32)
                if not np.isfinite(v).all() or v.min() < 0:
                    raise ValueError("Invalid RGB")
                return (v @ Y)[keep]
            a, b, c, d = (sample(engine, mode) for engine in ("kaiju", "unity") for mode in ("off", "on"))
            fields = dict(matte_count=keep.sum(), reference_y=ref.mean(), kaiju_y=a.mean(), unity_y=c.mean(),
                          kaiju_added_y=(b-a).mean(), unity_added_y=(d-c).mean())
            ratio, gap = direct(ref, a, c)
            if gap != "":
                fields.update(ratio=ratio, absolute_gap_over_ref=gap)
                gaps.append(gap)
            elif r["ratio"] or r["absolute_gap_over_ref"] or float(r["kaiju_max"]) or float(r["unity_max"]):
                raise ValueError("Inconsistent blackout metadata")
            for key, value in fields.items():
                if not math.isclose(float(r[key]), value, abs_tol=1e-12, rel_tol=1e-9):
                    raise ValueError(f"{route} {tick} {key} mismatch")
        print(len(rows), "poses,", len(gaps), "lit, maximum normalized absolute gap", max(gaps))
        check(gaps)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--replay", type=Path)
    ap.add_argument("paths", nargs="*", type=Path, metavar="PATH")
    a = ap.parse_args()
    if a.replay and not a.paths:
        replay(a.replay)
    elif len(a.paths) == 4 and not a.replay:
        compare(*a.paths)
    else:
        ap.error("Provide SCENE KAIJU UNITY OUTPUT or --replay ARCHIVE")
