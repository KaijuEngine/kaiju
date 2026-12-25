"""Offline Gallery idle point-shadow comparison at all 1280x720 pixel centers.

python -B tools/gi-production/verify/point_shadows.py --control .cache/gi-resolve1-gallery --shadow .cache/gi-cube1-gallery

Each project requires its saved Content and adjacent -off-idle.log and
-off-idle/012.png. Both runs have GI disabled. A darker 8-bit channel is
evidence of shadow response. Unchanged pixels can conceal small GGX changes.
The exact open segment is the reference. The nearest-texel D16 model only
explains deviations, and has no authority to redefine correct visibility.
"""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import re

import numpy as np
from PIL import Image

from chartcheck import CACHE, gallery_obj, require, validate_mesh


def geometry(root):
    """Prove that each saved OBJ consists of the six complete faces of its box."""
    content = root / "Content"
    stage = json.loads((content / "Gallery.stage").read_bytes())
    objects = {o["Name"]: o for o in stage["Entities"]}
    require(len(objects) == len(stage["Entities"]) == 25, "unexpected Stage")
    meshes = gallery_obj((content / "Gallery.obj").read_bytes())
    asset = json.loads((content / ".kaiju.json").read_bytes())["files"]["Gallery.obj"]["id"]
    finishes = json.loads((content / "Finishes/.kaiju.json").read_bytes())["files"]
    by_id = {item["id"]: Path(name).stem for name, item in finishes.items()}
    boxes, materials = {}, {}
    for name, obj in objects.items():
        if name in ("Track lamp", "Visitor"):
            continue
        require(stage["Meshes"][obj["Mesh"]] == asset+"#mesh="+name.lower() and
                obj["R"] == [0, 0, 0] and obj["S"] == [1, 1, 1], name)
        materials[name] = by_id[stage["Materials"][obj["Mat"]]]
        mesh = meshes[name.lower()]
        validate_mesh(name, mesh)
        p = np.array(mesh["positions"]) + obj["P"]
        lo, hi = p.min(axis=0), p.max(axis=0)
        require((lo < hi).all() and ((p == lo) | (p == hi)).all(), name)
        sides = set()
        for i in range(0, len(p), 4):
            quad = p[i:i+4]
            k, = np.where(np.ptp(quad, axis=0) == 0)[0]
            sign = 1 if quad[0, k] == hi[k] else -1
            sides.add((k, sign))
            require(len(set(map(tuple, quad))) == 4 and
                    (quad[0] != quad[2]).sum() == 2 and
                    (np.array(mesh["normals"][i:i+4]) == np.eye(3)[k]*sign).all(), name)
        require(len(sides) == 6, f"incomplete solid {name}")
        boxes[name] = (lo, hi)
    require(len(boxes) == 23, "incomplete geometry")
    camera, lamp = objects["Visitor"], objects["Track lamp"]
    c, light = camera["Data"][0]["Fields"], lamp["Data"][0]["Fields"]
    require(camera["P"] == [0, 1.55, 3.5] and camera["R"] == [-8, 0, 0] and
            (c["FOV"], c["NearPlane"], c["FarPlane"]) == (60, .05, 40), "different camera")
    require(lamp["P"] == [-3, 2.35, 2.1] and light["Type"] == 1 and light["Intensity"] == 12,
            "different light")
    return boxes, materials, np.array(camera["P"]), np.array(lamp["P"])


def capture(root, shadow):
    stem = Path(f"{root}-off-idle")
    log = Path(f"{stem}.log").read_text(encoding="utf-8").splitlines()
    if shadow:
        require(len(log) == 2 and re.fullmatch(
            r"AFTERLIGHT_POINT_SHADOWS tick=10 \{Published:1 Faces:6 Overflow:0 Invalid:0 Bytes:3145728 Fallback:\}",
            log[0]), "missing complete 512² D16 cube")
        log = log[1:]
    require(len(log) == 1 and log[0].startswith(
        "Afterlight tick=10 mode=off route=idle receiver=charts GI={Faces:0 Sites:0 Lights:0 ") and
        "Skipped:0 Updates:0 Fallback: Donors:0" in log[0], "invalid GI-off idle control")
    file = stem / "012.png"
    with Image.open(file) as image:
        require(image.format == "PNG" and image.mode == "RGB" and image.size == (1280, 720),
                "expected RGB 720p capture")
        return np.array(image).reshape(-1, 3), sha256(file.read_bytes()).hexdigest()


def cast(origin, rays, boxes):
    """Vectorized slabs, origins strictly outside the solids. Rays have shape 3 x N."""
    near = np.full(rays.shape[1], np.inf)
    owner = np.full(len(near), -1, dtype=int)
    axis = np.zeros(len(near), dtype=int)
    with np.errstate(divide="ignore"):
        inv = 1.0 / rays
    for i, (lo, hi) in enumerate(boxes.values()):
        require(((origin < lo) | (origin > hi)).any(), "origin inside solid")
        with np.errstate(invalid="ignore"):
            a, b = (lo-origin)[:, None]*inv, (hi-origin)[:, None]*inv
        entry, exit_ = np.minimum(a, b), np.maximum(a, b)
        for k in np.flatnonzero((lo == origin) | (hi == origin)):
            entry[k, rays[k] == 0] = -np.inf
            exit_[k, rays[k] == 0] = np.inf
        start, end = entry.max(axis=0), exit_.min(axis=0)
        hit = (start > 0) & (start <= end) & (start < near)
        near[hit], owner[hit] = start[hit], i
        axis[hit] = entry[:, hit].argmax(axis=0)
    return near, owner, axis


def camera_rays():
    # Same vertical FOV and pitch as comparison/unity/linear.py matte().
    y, x = np.mgrid[:720, :1280].reshape(2, -1)
    focal = 360/np.tan(np.pi/6)
    v = (359.5-y)/focal
    s, c = np.sin(np.radians(-8)), np.cos(np.radians(-8))
    return np.stack(((x-639.5)/focal, c*v+s, s*v-c))


def cube_centers(delta):
    """Nearest cube center in world coordinates, with unit major component.

    The paired Y reflections in caster and sampler cancel. Reversing both
    tangent axes or swapping them preserves this grid away from ties.
    """
    axis = np.abs(delta).argmax(axis=0)
    major = np.abs(delta).max(axis=0)
    require((major > 0).all(), "point coincides with lamp")
    cell = np.clip(np.floor((delta/major+1)*256), 0, 511)
    ray = (cell+.5)/256-1
    col = np.arange(len(major))
    ray[axis, col] = np.sign(delta[axis, col])
    return ray


def cube_prediction(lamp, delta, facing, boxes):
    # Current standard point camera and shader. Geometric normals suffice
    # for this authored fixture. Quantize only the stored depth.
    near, far = .01, 50
    scale = far/(far-near)
    major = np.abs(delta).max(axis=0)
    require(((major > near) & (major < far)).all(), "point camera range")
    slope = np.sqrt(np.maximum(0, 1-facing**2))/np.maximum(.15, facing)
    biased = major*(1-(.35+slope)/512)
    threshold = scale*(1-near/biased)-1.5/65535
    shift = major-near/(1-threshold/scale)
    depths, _, _ = cast(lamp, cube_centers(delta), boxes)
    stored = np.rint(65535*np.clip(scale*(1-near/depths), 0, 1))/65535
    return (facing > 0) & (threshold > stored), shift


def score(eligible, expected, observed):
    target, found = eligible & expected, eligible & observed
    return dict(pixels=int(eligible.sum()), exact=int(target.sum()), darkened=int(found.sum()),
                missing=int((target & ~found).sum()), excess=int((found & ~target).sum()))


def interior(labels, radius):
    """Require the entire square to agree on object, normal and exact visibility."""
    require(radius > 0, "positive comparison radius required")
    size = 2*radius+1
    columns = np.lib.stride_tricks.sliding_window_view(labels, size, axis=0)
    vertical = columns.min(axis=-1) == columns.max(axis=-1)
    rows = np.lib.stride_tricks.sliding_window_view(labels[radius:-radius], size, axis=1)
    whole = np.lib.stride_tricks.sliding_window_view(vertical, size, axis=1).all(axis=-1)
    return np.pad(whole & (rows.min(axis=-1) == rows.max(axis=-1)), radius)


def compare(control, shadow):
    boxes, materials, eye, lamp = geometry(shadow)
    other, finishes, _, _ = geometry(control)
    require(materials == finishes and all(np.array_equal(other[k], v) for k, v in boxes.items()),
            "different saved scenes")
    base, before = capture(control, False)
    image, after = capture(shadow, True)
    dark = (image < base).any(axis=1)
    brighter = (image > base).any(axis=1)
    rays = camera_rays()
    depth, owner, axis = cast(eye, rays, boxes)
    require(((depth >= .05) & (depth <= 40)).all(), "missing camera coverage")
    delta = (eye-lamp)[:, None]+rays*depth
    distance = np.linalg.norm(delta, axis=0)
    col = np.arange(len(depth))
    facing = np.sign(rays[axis, col])*delta[axis, col]/distance
    front = facing > 0
    # Open lamp-to-hit segment used by comparison/unreal/shadow_ceiling.py.
    hit, _, _ = cast(lamp, delta, boxes)
    gap = (1-hit)*distance
    expected = gap > 1e-7
    predicted, shift = cube_prediction(lamp, delta, facing, boxes)
    flipped, _ = cube_prediction(lamp, delta*np.array([[1], [-1], [1]]), facing, boxes)
    material = np.asarray(list(materials.values()))[owner]
    groups = {"all_front": front, "matte": front & np.isin(material, ["Plaster", "Vermilion"]),
              "stone": front & (material == "Limestone"), "metal": front & (material == "Gunmetal")}
    labels = ((owner*3 + axis)*2 + expected).reshape(720, 1280)
    groups["interior_11x11"] = front & interior(labels, 5).ravel()
    groups["nonmetal_interior_11x11"] = groups["interior_11x11"] & ~groups["metal"]
    # Signed major direction in world coordinates, before the Y reflection.
    major = np.abs(delta).argmax(axis=0)
    groups.update({sign+label: front & (major == k) & (delta[k]*direction > 0)
                   for k, label in enumerate("XYZ") for sign, direction in [("+", 1), ("-", -1)]})
    result = dict(control_sha256=before, shadow_sha256=after,
                  brightened=int(brighter.sum()), backfacing=int((~front).sum()),
                  backfacing_changed=int((~front & dark).sum()),
                  endpoint_sensitive=int((front & expected & (gap <= 1e-4)).sum()),
                  bias_major_metres_median_p95_max=np.quantile(shift[front], [.5, .95, 1]).tolist(),
                  y_flip_disagreements=int((flipped != dark).sum()), groups={})
    for name, mask in groups.items():
        row = score(mask, expected, dark)
        row["model_disagreements"] = int((mask & (predicted != dark)).sum())
        result["groups"][name] = row
    result["ideal_vs_cube_model"] = score(front, expected, predicted)
    result["surfaces"] = {name: score(front & (owner == i), expected, dark)
                          for i, name in enumerate(boxes) if (owner == i).any()}
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--control", type=Path, default=CACHE / "gi-resolve1-gallery")
    parser.add_argument("--shadow", type=Path, default=CACHE / "gi-cube1-gallery")
    args = parser.parse_args()
    report = compare(args.control, args.shadow)
    print(json.dumps(report, indent=2))
    require(report["groups"]["all_front"]["darkened"] > 0 and not report["brightened"] and
            not report["backfacing_changed"], "invalid shadow presence or negative control")
