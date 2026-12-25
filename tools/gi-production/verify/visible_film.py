"""Offline 720p Gallery wall diagnostics on the paired display PNGs.

python -B tools/gi-production/verify/visible_film.py .cache/gi-vis1-gallery

Bind each frame to the separate digest tour. Project the original shared
diagonals of three flat plaster quads. Compare their jumps with parallel
lines and compare 16-pixel dispatch edges with offset pairs. Track fixed
world points over three consecutive powered views. Report 8-bit display
differences, never a claim of linear lighting error or perceived flicker.
The temporal statistic is |x(t)-(x(t-1)+x(t+1))/2|, taking the maximum
channel after differencing. Gain is live RGB minus off RGB. A moving source,
nearest-pixel sampling and quantization can all contribute to this residual.
"""
import argparse
from collections import defaultdict
from hashlib import sha256
import json
from pathlib import Path
import sys

import numpy as np
from PIL import Image

from chartcheck import gallery_obj, require
from point_shadows import cast, geometry

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "android"))
try:
    import visible_pixels as visible
finally:
    sys.path.pop(0)


WALLS = ("EastPier", "WestPier", "South")
FOCAL = 360/np.tan(np.pi/6)
CENTER = np.array([639.5, 359.5])
SIZE = np.array([1280, 720])


def camera(tick):
    # Same fixed public motion and pitch/yaw order as comparison/unity/linear.py.
    u = ((tick-1) % 360)/360
    eye = np.array([.8*np.sin(2*np.pi*u), 1.55, 2.7+.8*np.cos(2*np.pi*u)])
    pitch = np.radians(-8)
    yaw = np.radians(155)*(1-np.cos(4*np.pi*(u-.34)))/2 if .34 < u < .84 else 0
    forward = np.array([-np.sin(yaw), np.sin(pitch)*np.cos(yaw), -np.cos(pitch)*np.cos(yaw)])
    right = np.cross(forward, [0., 1., 0.])
    right /= np.linalg.norm(right)
    return eye, np.column_stack((right, np.cross(forward, right), forward))


def project(cam, points):
    eye, basis = cam
    xyz = (points-eye) @ basis
    depth = xyz[:, 2]
    return CENTER+FOCAL*xyz[:, :2]/np.where(depth != 0, depth, 1)[:, None], depth


def rays(cam, xy):
    return cam[1] @ np.vstack(((xy-CENTER).T/FOCAL, np.ones(len(xy))))


def on_face(cam, xy, boxes, owner):
    """Retain only the actual nearest original wall at sampled pixel centers."""
    if not len(xy):
        return np.zeros(0, bool)
    depth, obj, axis = cast(cam[0], rays(cam, xy), boxes)
    return (depth > .05) & (depth < 40) & (obj == owner) & (axis == 2)


def walls(project_dir):
    boxes, materials, _, _ = geometry(project_dir)
    content = project_dir / "Content"
    stage = json.loads((content/"Gallery.stage").read_bytes())
    entities = {e["Name"]: e for e in stage["Entities"]}
    route = entities["Visitor"]["Data"][1]["Fields"]
    require((route["period"], route["travel"], route["turn"]) == (360, .8, 155), "unexpected motion")
    source = gallery_obj((content/"Gallery.obj").read_bytes())
    result = {}
    for name in WALLS:
        mesh = source[name.lower()]
        xyz = np.array(mesh["positions"])+entities[name]["P"]
        lo, hi = boxes[name]
        z = lo[2] if name == "South" else hi[2]
        tris = np.array(mesh["indices"]).reshape(-1, 3)
        face = tris[(xyz[tris, 2] == z).all(axis=1)]
        require(len(face) == 2 and materials[name] == "Plaster", "expected original plaster quad")
        diagonal = xyz[np.intersect1d(*face)]
        require(len(diagonal) == 2 and np.allclose(np.ptp(diagonal, axis=0)[:2], (hi-lo)[:2]), "missing diagonal")
        # Lattice of fixed points, 8 cm spacing, at least 10 cm inside the quad.
        x, y = np.mgrid[lo[0]+.1:hi[0]-.1:.08, lo[1]+.1:hi[1]-.1:.08].reshape(2, -1)
        grid = np.column_stack((x, y, np.full(len(x), z)))
        result[name] = list(boxes).index(name), diagonal, grid
    return boxes, result


def paired_pixels(path, expected):
    with Image.open(path) as image:
        require(image.format == "PNG" and image.mode == "RGB" and image.size == (1280, 720), f"invalid frame {path}")
        pixels = np.asarray(image)
        require((sha256(pixels).hexdigest(), int(pixels.sum())) == expected, f"display digest mismatch {path}")
        return pixels


def projected_line(cam, diagonal):
    eye, basis = cam
    # Homogeneous 2D line remains valid when an endpoint is behind the camera.
    p = (diagonal-eye) @ basis
    homogeneous = np.column_stack((p[:, :2]*FOCAL+p[:, 2:]*CENTER, p[:, 2]))
    line = np.cross(*homogeneous)
    k = np.argmax(np.abs(line[:2]))
    require(abs(line[k]) > 1e-7, "degenerate projected diagonal")
    return line / np.linalg.norm(line[:2])


def diagonal_pairs(line):
    """Adjacent integer pixel centers straddling the projected shared edge."""
    k = np.argmax(np.abs(line[:2]))
    xy = np.zeros((SIZE[1-k], 2), dtype=int)
    xy[:, 1-k] = np.arange(len(xy))
    cut = -(line[2]+line[1-k]*xy[:, 1-k])/line[k]
    xy[:, k] = np.floor(cut)
    # Avoid subpixel edge ties and 16 px boundaries at any of the three pairs.
    keep = (abs(cut-np.round(cut)) > .02) & ((xy[:, k]+1) % 8 != 0)
    return xy[keep], k


def jumps(off, live):
    # Shape N x 3 parallel pairs x 2 adjacent pixels x RGB.
    delta = live.astype(np.int16)-off
    return np.abs(delta[:, :, 1]-delta[:, :, 0]).max(axis=2)


def pair_samples(cam, boxes, wall, off, live, xy, k, shift):
    step = np.eye(2, dtype=int)[k]
    coords = xy[:, None, None, :] + step*(np.array([0, -shift, shift])[:, None, None]
                                          + np.array([0, 1])[:, None])
    coords = coords[((coords >= 0) & (coords < SIZE)).all(axis=(1, 2, 3))]
    keep = on_face(cam, coords.reshape(-1, 2), boxes, wall).reshape(-1, 6).all(axis=1)
    coords = coords[keep]
    x, y = coords[..., 0], coords[..., 1]
    base = off[y, x]
    # All six pixels must have similar disabled shading. This drops hard
    # shadows, occlusion edges and rapidly varying primary illumination.
    steady = np.ptp(base, axis=(1, 2)).max(axis=1) <= 3
    return coords[steady, 0, 0], jumps(base[steady], live[y[steady], x[steady]])


def tracked(cam, boxes, wall, grid, off, live):
    xy, depth = project(cam, grid)
    xy = np.rint(xy).astype(int)
    ids = np.flatnonzero((depth > .05) & ((xy >= 1) & (xy < SIZE-1)).all(axis=1))
    ids = ids[on_face(cam, xy[ids], boxes, wall)]
    x, y = xy[ids].T
    neighborhood = np.array([off[y+j, x+i] for i in (-1, 0, 1) for j in (-1, 0, 1)])
    ids = ids[np.ptp(neighborhood, axis=0).max(axis=1) <= 3]
    valid = np.zeros(len(grid), dtype=bool)
    valid[ids] = True
    x, y = np.where(valid[:, None], xy, 0).T
    return xy, valid, off[y, x].astype(np.int16), live[y, x].astype(np.int16)


def curvature(triplet):
    """Twice the deviation from adjacent-frame interpolation in display codes."""
    valid = np.logical_and.reduce([s[1] for s in triplet])
    off = np.array([s[2] for s in triplet])
    live = np.array([s[3] for s in triplet])
    valid &= np.ptp(off, axis=0).max(axis=1) <= 3
    def residual(samples):
        return np.abs(samples[0]-2*samples[1]+samples[2])[valid].max(axis=1)
    return valid, residual(live-off), residual(off), residual(live)


class Distribution:
    def __init__(self):
        self.hist = np.zeros(2041, dtype=np.int64)
        self.peak = None

    def add(self, values, tick, xy):
        if not len(values):
            return
        values = values.reshape(-1)
        self.hist += np.bincount(values, minlength=len(self.hist))
        i = np.argmax(values)
        if self.peak is None or self.peak[0] < values[i]:
            self.peak = int(values[i]), tick, xy[i].tolist()

    def result(self):
        require(self.peak is not None, "empty diagnostic")
        n = int(self.hist.sum())
        def percentile(p):
            return int(np.searchsorted(self.hist.cumsum(), p*n))/2
        return dict(samples=n, mean=float(np.arange(len(self.hist)) @ self.hist)/(2*n),
                    p95=percentile(.95), p99=percentile(.99),
                    ge4=int(self.hist[8:].sum()), ge8=int(self.hist[16:].sum()),
                    peak=self.peak[0]/2, peak_tick=self.peak[1], peak_xy=self.peak[2])


def measure(project, report, off_path, live_path):
    data = json.loads(report.read_bytes())
    audit = visible.verify(data)
    require((data["scene"], data["platform"]) == ("gallery", "windows"), "expected Windows Gallery")
    require(visible.sha(project/"build/game.dat") == data["archive"] and
            visible.sha(project/"build/game.exe") == data["executable"], "different project build")
    records = [dict((t, (rgb, total)) for t, _, rgb, total in visible.samples(data, mode, lines))
               for mode, lines in zip(visible.MODES, data["launches"])]
    boxes, targets = walls(project)
    phases = defaultdict(lambda: defaultdict(Distribution))
    history = defaultdict(list)
    coverage = defaultdict(list)
    witness = {}
    for tick in visible.TICKS:
        off, live = [paired_pixels(path/f"{tick:03d}.png", saved[tick])
                     for path, saved in zip((off_path, live_path), records)]
        if 325 <= tick <= 360:
            require(np.array_equal(off, live), f"residual in blackout {tick}")
            history.clear()
            continue
        cam = camera(tick)
        for name, (wall, diagonal, grid) in targets.items():
            sample = tracked(cam, boxes, wall, grid, off, live)
            xy, valid = sample[:2]
            hist = history[name]
            hist.append(sample)
            if len(hist) > 3:
                hist.pop(0)
            if not valid.any():
                continue
            coverage[name].append(tick)
            stats = phases[name]
            if len(hist) == 3:
                keep, *values = curvature(hist)
                loc = hist[1][0][keep]
                if len(loc) and (name not in witness or values[0].max() > witness[name]["double_peak"]):
                    idx = np.flatnonzero(keep)[values[0].argmax()]
                    witness[name] = dict(ticks=[tick-2, tick-1, tick], world=grid[idx].round(6).tolist(),
                                         double_peak=int(values[0].max()), xy=[s[0][idx].tolist() for s in hist],
                                         off=[s[2][idx].tolist() for s in hist], live=[s[3][idx].tolist() for s in hist])
                for label, val in zip(("temporal_gain", "temporal_off", "temporal_live"), values):
                    stats[label].add(val, tick-1, loc)
                if name != "South":
                    period = "outbound" if tick < 213 else "return" if tick < 325 else "restored"
                    stats["gain_"+period].add(values[0], tick-1, loc)
            line = projected_line(cam, diagonal)
            edge, k = diagonal_pairs(line)
            # All six tile-pair endpoints must lie on one original triangle.
            # The furthest endpoint lies five pixels from the sample center.
            tile = valid & (np.abs(xy @ line[:2] + line[2]) > 5.1)
            for label, points, axis, shift in (
                    ("diagonal", edge, k, 8),
                    ("tile", xy[tile & (xy[:, 0] % 16 == 15)], 0, 4),
                    ("tile", xy[tile & (xy[:, 1] % 16 == 15)], 1, 4)):
                loc, values = pair_samples(cam, boxes, wall, off, live, points, axis, shift)
                stats[label].add(2*values[:, 0], tick, loc)
                stats[label+"_control"].add(2*values[:, 1:], tick, loc.repeat(2, axis=0))
    results = {}
    for name in WALLS:
        ticks = coverage[name]
        require(ticks and (213 in ticks if name == "South" else
                           10 in ticks and 213 not in ticks and 324 in ticks and 361 in ticks),
                f"missing turn coverage for {name}")
        bands = [[a, b] for a, b in zip([t for t in ticks if t-1 not in ticks],
                                         [t for t in ticks if t+1 not in ticks])]
        witness[name].pop("double_peak")
        results[name] = dict(powered_ranges=bands, worst_temporal=witness[name],
                             **{k: v.result() for k, v in phases[name].items()})
    return dict(archive=audit["archive"], executable=audit["executable"], rays=audit["rays"],
                paired_pngs=len(visible.TICKS), exact_blackouts=audit["blackout_equal"], walls=results)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("--report", type=Path)
    parser.add_argument("--off", type=Path)
    parser.add_argument("--live", type=Path)
    args = parser.parse_args(argv)
    root = args.project
    print(json.dumps(measure(root, args.report or Path(f"{root}-tourA.json"),
                             args.off or Path(f"{root}-tour-off-a"), args.live or Path(f"{root}-tour-live-a")), indent=2))


if __name__ == "__main__":
    main()
