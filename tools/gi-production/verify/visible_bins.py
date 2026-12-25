"""Check projected 25 cm bin edges on paired Windows Gallery films.

python -B tools/gi-production/verify/visible_bins.py .cache/gi-req1-gallery --comparison .cache/gi-vis1-gallery

Each project needs its -tourA.json and -tour-{off,live}-a folders.
Measure the maximum absolute channel jump in (live minus off) RGB8 at
adjacent pixels. The two parallel controls stay in the same respective
bins. These are projected geometric boundaries, not GPU assignment IDs.
"""
import argparse
import json
from pathlib import Path

import numpy as np

from chartcheck import require
import visible_donor as donor
import visible_film as film


def coordinates(cam, xy, diagonal):
    """Project integer pixel centers onto either original wall triangle.

    Both triangles have the full diagonal as longest edge and face the
    camera. In the positive half-plane start at p along p->q, otherwise
    start at q and reverse both axes. This also handles the rear wall.
    """
    p, q = diagonal
    edge = q-p
    require(p[2] == q[2] and p[2] != cam[0][2] and np.linalg.norm(edge) > 0, "invalid wall plane")
    u = 4*edge/np.linalg.norm(edge)
    rays = film.rays(cam, xy).T
    with np.errstate(invalid="ignore", divide="ignore"):
        delta = cam[0]-p+rays*((p[2]-cam[0][2])/rays[:, 2:3])
        v = np.sign(cam[0][2]-p[2])*(delta[:, :2] @ np.array([-u[1], u[0]]))
        x = np.where(v > 0, delta @ u, (delta-edge) @ (-u))
    return np.column_stack((x, abs(v), np.sign(v)))


def crossings(uv):
    """Six UV/side triples per candidate, edge first then -4 and +4 pairs."""
    cell = np.floor(uv)
    return (np.isfinite(cell).all(axis=(1, 2)) & (cell[:, 0, 2] != 0) &
            (cell[:, :, 2] == cell[:, :1, 2]).all(axis=1) &
            (cell[:, 0] != cell[:, 1]).any(axis=1) &
            (cell[:, 2:4] == cell[:, :1]).all(axis=(1, 2)) &
            (cell[:, 4:6] == cell[:, 1:2]).all(axis=(1, 2)))


def pairs(cam, boxes, wall, diagonal, off, points, axis):
    step = np.eye(2, dtype=int)[axis]
    xy = points[:, None, :]+step*np.array([0, 1, -4, -3, 4, 5])[None, :, None]
    xy = xy[((xy >= 0) & (xy < film.SIZE)).all(axis=(1, 2))]
    uv = coordinates(cam, xy.reshape(-1, 2), diagonal).reshape(-1, 6, 3)
    xy = xy[crossings(uv)]
    xy = xy[film.on_face(cam, xy.reshape(-1, 2), boxes, wall).reshape(-1, 6).all(axis=1)]
    # Keep only the same steady primary shading as the film diagnostic.
    base = off[xy[..., 1], xy[..., 0]]
    return xy[np.ptp(base, axis=1).max(axis=1) <= 3]


def measure(project, comparison):
    roots = {"project": project, "comparison": comparison}
    records, result = {}, {}
    for label, root in roots.items():
        data, _, _, records[label] = donor.load(root)
        result[label] = {key: data[key] for key in ("archive", "executable", "rays", "material_texels")}
    for path in ("Content/Gallery.obj", "Content/Gallery.stage"):
        require((project/path).read_bytes() == (comparison/path).read_bytes(), f"different geometry or Stage: {path}")
    require(result["project"]["material_texels"] == result["comparison"]["material_texels"] and
            records["project"][0][:2] == records["comparison"][0][:2], "different poses or disabled film")
    boxes, walls = film.walls(project)
    stats = {name: {key: (film.Distribution(), film.Distribution()) for key in roots} for name in walls}
    blackouts = 0
    for tick in film.visible.TICKS:
        # Verify all four on-disk PNGs against their digest tours, including
        # the dark interval. Disabled digests already match across builds.
        frames = {key: donor.images(root, records[key], tick) for key, root in roots.items()}
        if 325 <= tick <= 360:
            require(all(np.array_equal(*pair) for pair in frames.values()), f"blackout mismatch {tick}")
            blackouts += 1
            continue
        cam = film.camera(tick)
        off, live = frames["project"]
        for name, (wall, diagonal, grid) in walls.items():
            xy, valid, *_ = film.tracked(cam, boxes, wall, grid, off, live)
            if not valid.any():
                continue
            for axis in (0, 1):
                coords = pairs(cam, boxes, wall, diagonal, off, xy[valid], axis)
                if not len(coords):
                    continue
                x, y = coords[..., 0], coords[..., 1]
                for key, (base, lit) in frames.items():
                    jump = film.jumps(base[y, x].reshape(-1, 3, 2, 3), lit[y, x].reshape(-1, 3, 2, 3))
                    edge, control = stats[name][key]
                    # Distribution consumes twice the reported units.
                    edge.add(2*jump[:, 0], tick, coords[:, 0])
                    control.add(2*jump[:, 1:], tick, coords[:, [2, 4]].reshape(-1, 2))
    result.update(matched_off=len(film.visible.TICKS), exact_blackouts=blackouts, bin_metres=.25,
                  walls={name: {key: dict(crossing=edge.result(), control=control.result())
                                for key, (edge, control) in entries.items()} for name, entries in stats.items()})
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("--comparison", type=Path, required=True)
    args = parser.parse_args()
    print(json.dumps(measure(args.project, args.comparison), indent=2, allow_nan=False))
