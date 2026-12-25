"""Compare two public Gallery motion witnesses at ticks 307 through 313.

python -B tools/gi-production/verify/visible_pulses.py .cache/gi-field1-gallery --comparison .cache/gi-req1-gallery

Requires the Windows digest tours and seven off/live PNGs per project.
Report mean display RGB8 on a 9x9 screen patch and on a fixed 6 cm square
with bilinear reprojection. Gain is live minus off. Curvature is deviation
from the average of adjacent frames, which can include real motion of light.
"""
import argparse
import json
from pathlib import Path

import numpy as np

from chartcheck import require
from point_shadows import cast
import visible_donor as donor
import visible_film as film


TICKS = tuple(range(307, 314))
POINTS = {"Atrium": (.22, 0., -1.20), "Bench": (1.92, .65, -1.09)}


def footprint(tick, name, boxes):
    """Certify the original flat receiver and direct path at every input tap."""
    center = POINTS[name]
    cam = film.camera(tick)
    dx, dz = np.mgrid[-.03:.03:7j, -.03:.03:7j].reshape(2, -1)
    grid = center+np.column_stack((dx, np.zeros_like(dx), dz))
    xy, depth = film.project(cam, grid)
    require((depth > .05).all(), "patch behind camera")
    pixel = np.rint(xy[len(xy)//2]).astype(int)
    screen = pixel+np.mgrid[-4:5, -4:5].reshape(2, -1).T
    lo = np.floor(xy).astype(int)
    taps = lo[:, None, :]+np.array([[0, 0], [1, 0], [0, 1], [1, 1]])
    coords = np.vstack((screen, taps.reshape(-1, 2)))
    require(((coords >= 0) & (coords < film.SIZE)).all(), "cropped witness")
    rays = film.rays(cam, coords)
    distance, obj, axis = cast(cam[0], rays, boxes)
    require(((obj == list(boxes).index(name)) & (axis == 1) & (distance > .05) & (distance < 40)).all(),
            f"lost {name} top coverage at {tick}")
    surface = cam[0]+rays.T*distance[:, None]
    require((abs(surface[:, 1]-center[1]) < 1e-8).all(), f"moved {name} plane at {tick}")
    lamp = np.array([-3., 2.35, 2.1+1.25*np.sin(np.pi*(tick-1)/90)])
    hit, owner, _ = cast(lamp, (surface-lamp).T, boxes)
    if name == "Atrium":
        require(((owner == list(boxes).index("Monolith")) & (hit < 1)).all(), f"floor shadow changed at {tick}")
    else:
        require(((owner == list(boxes).index(name)) & (abs(hit-1) < 1e-8)).all(), f"bench shadow changed at {tick}")
    u, v = (xy-lo).T
    weights = np.column_stack(((1-u)*(1-v), u*(1-v), (1-u)*v, u*v))
    return pixel, screen, taps, weights


def sample(image, screen, taps, weights):
    box = image[screen[:, 1], screen[:, 0]].mean(axis=0)
    texels = image[taps[..., 1], taps[..., 0]]
    fixed = (texels*weights[..., None]).sum(axis=1).mean(axis=0)
    return box, fixed


def summary(off, live):
    gain = live-off
    residual = np.abs(gain[1:-1]-(gain[:-2]+gain[2:])/2).max(axis=1)
    return dict(off_rgb=off.tolist(), live_rgb=live.tolist(), gain_rgb=gain.tolist(),
                gain_curvature=residual.tolist(), peak=float(residual.max()),
                peak_tick=TICKS[1+int(residual.argmax())])


def load(root):
    data = json.loads(Path(f"{root}-tourA.json").read_bytes())
    require(data["format"] == film.visible.FORMAT and data["platform"] == "windows"
            and data["scene"] == "gallery", "expected Windows Gallery live tour")
    film.visible.verify(data)
    for file, key in (("game.exe", "executable"), ("game.dat", "archive")):
        require(film.visible.sha(root/"build"/file) == data[key], f"different build {root}/{file}")
    records = [film.visible.launch(data, mode, lines)
               for mode, lines in zip(film.visible.MODES, data["launches"], strict=True)]
    return {key: data[key] for key in ("archive", "executable", "rays", "material_texels")}, records


def measure(project, comparison):
    builds = {"project": project, "comparison": comparison}
    records, result = {}, {}
    for key, root in builds.items():
        result[key], records[key] = load(root)
    for path in ("Content/Gallery.obj", "Content/Gallery.stage"):
        require((project/path).read_bytes() == (comparison/path).read_bytes(), f"different source {path}")
    require(result["project"]["material_texels"] == result["comparison"]["material_texels"] and
            records["project"][0][:2] == records["comparison"][0][:2], "different poses or disabled film")
    boxes, _ = film.walls(project)
    samples = {name: {key: [] for key in builds} for name in POINTS}
    pixels = {name: [] for name in POINTS}
    for tick in TICKS:
        frames = {key: donor.images(root, records[key], tick) for key, root in builds.items()}
        for name in POINTS:
            pixel, *patch = footprint(tick, name, boxes)
            pixels[name].append(pixel.tolist())
            for key, pair in frames.items():
                samples[name][key].append([sample(image, *patch) for image in pair])
    result.update(ticks=TICKS, matched_off=len(film.visible.TICKS), witnesses={})
    for name, point in POINTS.items():
        row = dict(world=point, pixels=pixels[name])
        for key, values in samples[name].items():
            off, live = np.array(values).transpose(1, 2, 0, 3)
            row[key] = dict(screen=summary(off[0], live[0]), fixed=summary(off[1], live[1]))
        result["witnesses"][name] = row
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("--comparison", type=Path, required=True)
    args = parser.parse_args()
    print(json.dumps(measure(args.project, args.comparison), indent=2, allow_nan=False))
