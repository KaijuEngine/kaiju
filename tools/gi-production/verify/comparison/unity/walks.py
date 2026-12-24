"""Build and replay the preregistered U5 independent Lambertian reference."""
import argparse
import concurrent.futures
import hashlib
import json
import math
import os
from pathlib import Path
import runpy
import subprocess
import tempfile
import time
import zipfile

for key in ("OPENBLAS_NUM_THREADS", "OMP_NUM_THREADS", "MKL_NUM_THREADS"):
    os.environ[key] = "1"
import numpy as np
from PIL import Image

import linear

HERE = Path(__file__).resolve().parent
GAME = HERE.parents[2]
P1 = GAME.parents[1] / "docs/research/gi/p1"
INPUT = P1 / "unity-linear.zip"
REFERENCE = P1 / "unity-walks.npz"
TICKS = (10, 40, 41, 44, 60, 80, 81, 84, 120, 121, 160, 221, 325, 328, 360, 361, 372)
VIEWS = [("tour", t) for t in TICKS] + [("door", t) for t in TICKS[:11]]
SEEDS = [20261223051, 20261223052]
ORDERS = [1, 4, 16, 24]
Y = np.array([.2126, .7152, .0722])


def require(condition, msg):
    if not condition:
        raise ValueError(msg)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def verify(folder):
    require(digest(INPUT.read_bytes()) == "355842971d48248cf74ade128c640c14a8e23532fc425e3272c6951807a03160",
            "Unexpected U5 archive")
    with zipfile.ZipFile(INPUT) as z:
        data = z.read("Gallery.json")
    with zipfile.ZipFile(P1 / "unity-replay.zip") as ledger:
        outputs = json.loads(ledger.read("inputs.json"))["outputs"]
    require(digest(data) == outputs["Gallery.json"] == "566c9a5c0d0f8bde8f68a92c5b75d08f75460aa24a18d625b6eb599f227e345d",
            "Unexpected scene")
    source = runpy.run_path(str(GAME / "gallery.py"))
    source["limestone"](folder)
    png = folder / "Stone.png"
    require(digest(png.read_bytes()) == outputs["Stone.png"] == "78f5b61552c78ec8cbfa8d4135de26280e9ca816592e294168dade6fb9ff52d6",
            "Missing or altered texture")
    with Image.open(png) as img:
        rgb = np.asarray(img)
        require(rgb.shape == (128, 128, 3) and (rgb == rgb[:, :, :1]).all(), "Unsupported texture")
        (folder / "stone.bin").write_bytes(rgb[:, :, 0].tobytes())
    scene = json.loads(data)
    require(len(scene["frames"]) == 360 and len(scene["objects"]) == 23, "Unexpected scene size")
    for i, frame in enumerate(scene["frames"]):
        require(frame["tick"] == i and frame["rotation"][2] == 0 and
                frame["power"] == (12 if i < 324 else 0), "Unsupported lighting or camera")
    palette = {f["name"]: (f["tint"], f["roughness"], f["metallic"]) for f in scene["finishes"]}
    require(palette == {
        "Limestone": ([.7, .65, .56], .72, 0), "Plaster": ([.76, .73, .68], .86, 0),
        "Vermilion": ([.91, .065, .022], .75, 0), "Gunmetal": ([.58, .66, .78], .24, 1)
    }, "Unsupported material")
    indices = [a + i for a in range(0, 24, 4) for i in (0, 1, 2, 0, 2, 3)]
    for mesh, (name, finish, center, size) in zip(scene["objects"], source["parts"], strict=True):
        require((mesh["name"], mesh["finish"], mesh["position"]) == (name, finish, list(center))
                and len(mesh["vertices"]) == 24 and mesh["indices"] == indices, "Unexpected mesh " + name)
        for face in range(6):
            axis, sign = face // 2, 2 * (face % 2) - 1
            u, v = (axis+1) % 3, (axis+2) % 3
            normal = np.eye(3)[axis] * sign
            corners = mesh["vertices"][4*face:4*face+4]
            for vert, (s, t) in zip(corners, [(0, 0), (1, 0), (1, 1), (0, 1)], strict=True):
                p = normal.copy()
                p[u], p[v] = (2*s-1)*sign, 2*t-1
                require(np.array_equal(vert["p"], p * size / 2) and np.array_equal(vert["n"], normal)
                        and vert["uv"] == [s*size[u], t*size[v]], "Invalid face or UV " + name)
            a, b, c, d = [np.array(x["p"]) for x in corners]
            require(np.cross(b-a, c-a) @ normal > 0 and np.cross(c-a, d-a) @ normal > 0, "Winding " + name)
    return scene


def grid():
    k = np.arange(1200)
    jitter = np.random.Generator(np.random.PCG64(2026122305)).integers(0, 12, size=1200)
    return (k // 40 * 3 + jitter // 4) * 160 + k % 40 * 4 + jitter % 4


def cell(ids):
    return ((ids // 160 * 8 + 4) // 240) * 5 + (ids % 160 * 8 + 4) // 256


def primary(scene, route, tick):
    door = route == "door"
    opened = door and (41 <= tick <= 80 or 121 <= tick <= 160)
    key = 1041 if opened else 1010 if door else tick
    pose = scene["frames"][0 if door else (tick-1) % 360]
    eye = np.array([5.7, 1.55, 2.6] if door else pose["position"])
    pitch, yaw, _ = np.radians(pose["rotation"])
    forward = [-math.sin(yaw), math.sin(pitch)*math.cos(yaw), -math.cos(pitch)*math.cos(yaw)]
    right = np.cross(forward, [0, 1, 0])
    right /= np.linalg.norm(right)
    up = np.cross(right, forward)
    ids = grid()
    x, y = ids % 160 * 8 + 4, ids // 160 * 8 + 4
    rays = forward + (np.outer(x-639.5, right) + np.outer(359.5-y, up)) * (math.tan(math.pi/6)/360)
    palette = {f["name"]: .96*(1-f["metallic"])*np.array(f["tint"]) for f in scene["finishes"]}
    bounds, rho, textured, matte = [], [], [], []
    for mesh in scene["objects"]:
        vertices = np.array([v["p"] for v in mesh["vertices"]]) + mesh["position"]
        if opened and mesh["name"] == "Partition":
            vertices[:, 1] += 10
        bounds.append([vertices.min(axis=0), vertices.max(axis=0)])
        rho.append(palette[mesh["finish"]])
        textured.append(int(mesh["finish"] == "Limestone"))
        matte.append(mesh["finish"] in ("Plaster", "Vermilion"))
    bounds, rho = np.array(bounds), np.array(rho)
    with np.errstate(divide="ignore"):
        t = (bounds[None, :, :, :] - eye) / rays[:, None, None, :]
    near, far = t.min(axis=2), t.max(axis=2).min(axis=2)
    depth = near.max(axis=2)
    depth[(depth > far) | (depth < .05) | (depth > 40)] = np.inf
    obj = depth.argmin(axis=1)
    mask = np.isfinite(depth.min(axis=1)) & np.array(matte)[obj]
    selected = np.flatnonzero(mask)
    obj = obj[mask]
    axis = near[selected, obj].argmax(axis=1)
    sign = -np.sign(rays[selected, axis]).astype(int)
    p = eye + rays[mask] * depth[selected, obj, None]
    entry = np.arange(len(selected)), axis
    p[entry] = bounds[obj, (sign > 0).astype(int), axis]
    light = pose["lamp"] - p
    direct = rho[obj] * (pose["power"] * np.maximum(0, light[entry]*sign)
                         / (math.pi * np.linalg.norm(light, axis=1)**3))[:, None]
    # Check against U5's independently generated full-grid primary mask and direct term.
    keep, direct_y = linear.matte(scene, route, tick)
    full = np.zeros(len(keep))
    full[keep] = direct_y
    require(np.array_equal(mask, keep[ids]) and np.allclose(direct @ Y, full[ids[mask]], rtol=1e-12, atol=1e-14),
            f"U5 projection mismatch {route} {tick}")
    lines = [[*pose["lamp"], pose["power"], len(bounds)]]
    lines.extend([*b.ravel(), *r, tex] for b, r, tex in zip(bounds, rho, textured, strict=True))
    lines.append([len(obj)])
    lines.extend([i, o, a, s, *v] for i, o, a, s, v in zip(ids[mask], obj, axis, sign, p, strict=True))
    text = "".join(" ".join(map(str, row)) + "\n" for row in lines)
    return key, (ids[mask], obj, direct, pose["power"], text)


def prepare(folder):
    scene = verify(folder)
    poses, keys = {}, {}
    for view in VIEWS:
        key, pose = primary(scene, *view)
        require(key not in poses or poses[key][-1] == pose[-1], "Invalid duplicate pose")
        poses[key] = pose
        keys[view] = key
    require(len(poses) == 19 and np.all(np.bincount(cell(grid())) == 80), "Invalid sample matrix")
    print("PASS hashes, Stone, 23 meshes, 276 triangles, UVs, finishes and 28 primary/direct masks", flush=True)
    return poses, keys


def compile_and_check(folder):
    exe = folder / "walks.exe"
    subprocess.run(["g++", "-std=c++17", "-O3", "-march=native", "-ffp-contract=off", "-fno-fast-math",
                    HERE / "walks.cpp", "-o", exe], check=True, cwd=folder)
    subprocess.run([exe], check=True, cwd=folder)


def generate(folder, poses, path):
    require(not path.exists(), "Output exists")
    start = time.monotonic()
    arrays = dict(seeds=SEEDS, orders=ORDERS)
    for key, (ids, _, _, power, text) in poses.items():
        if power == 0:
            continue
        (folder / "scene.txt").write_text(text, encoding="ascii")

        def compute(seed):
            out = folder / f"{seed}.bin"
            run = subprocess.run([folder / "walks.exe", "scene.txt", "stone.bin", out, str(seed), str(key)],
                                 check=True, stdout=subprocess.PIPE, cwd=folder, timeout=start + 1800 - time.monotonic())
            counts = np.array(run.stdout.split(), dtype=np.int64)
            batches = np.fromfile(out, dtype="<f8").reshape(len(ids), 16, 4, 3)
            require(counts.shape == (5,) and counts[0] == len(ids) and np.isfinite(batches).all() and
                    batches.min() >= 0 and np.all(np.diff(batches, axis=2) >= 0), "Invalid walk")
            return counts, batches

        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            counts, batches = zip(*pool.map(compute, SEEDS))
        rgb = np.concatenate(batches, axis=1)
        regions = np.zeros((15, 32, 4))
        for c in np.unique(cell(ids)):
            regions[c] = rgb[cell(ids) == c].mean(axis=0) @ Y
        for name, value in dict(ids=ids, rgb=rgb.mean(axis=1), regions=regions, counts=counts,
                                seedY=np.stack([b.mean(axis=1) @ Y for b in batches], axis=1)).items():
            arrays[f"{key}_{name}"] = value
        print(f"{key:4} {len(ids):4} points, means {rgb.mean(axis=(0,1)) @ Y}, "
              f"{time.monotonic()-start:.2f}s elapsed", flush=True)
    with path.open("xb") as out:
        np.savez_compressed(out, **arrays)
    print(f"Wrote {path} after {time.monotonic()-start:.2f}s", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true")
    mode.add_argument("--generate", type=Path, metavar="NEW_NPZ")
    mode.add_argument("--replay", type=Path, nargs="?", const=REFERENCE, metavar="NPZ")
    parser.add_argument("--tables", action="store_true", help="also write new per-view and per-cell archives")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="walks-", dir=HERE) as scratch:
        folder = Path(scratch)
        poses, keys = prepare(folder)
        if args.check or args.generate:
            compile_and_check(folder)
        if args.generate:
            generate(folder, poses, args.generate)
        elif args.replay:
            from walks_score import report
            report(args.replay, poses, keys, args.tables)


if __name__ == "__main__":
    main()
