"""Check off-screen first-bounce attribution in the Windows Gallery.

python -B tools/gi-production/verify/visible_donor.py .cache/gi-vis1-gallery --black .cache/gi-vis1-blackB/idle-black

Prepare the second Stage with controls.py prepare --visible-black. Each
project needs its <project>-tourA.json digest tour and native RGB8 PNGs
in <project>-tour-{off,live}-a for the ten ticks below. Omit --black for
a projection preflight only. Display codes do not measure linear energy.
"""
import argparse
from hashlib import sha256
from itertools import product
import json
from pathlib import Path
import sys

import numpy as np

import visible_film as film
from chartcheck import require
from parity.inline import verified_assets
from point_shadows import cast, cube_prediction

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
try:
    from controls import check_edit
finally:
    sys.path.pop(0)


# Fixed from the public route and geometry alone. No image-selected pixels.
POWERED = (110, 120, 130, 140, 294, 304, 314, 324)
BLACKOUT, PANEL = 325, 212
PATCH = ((1.40, .98), (1.90, 1.54))
Z = -2.325


def hidden(cam, donor):
    """Strictly outside the left clip plane, including half-pixel margin."""
    corners = np.array(list(product(*zip(*donor))))
    xyz = (corners-cam[0]) @ cam[1]
    return bool(np.all(film.FOCAL*xyz[:, 0]+(film.CENTER[0]+1)*xyz[:, 2] < 0))


def panel_pixels(cam, boxes, name):
    # An independent check on projection orientation and panel identity.
    y, x = np.mgrid[4:720:8, 4:1280:8].reshape(2, -1)
    _, hit, axis = cast(cam[0], film.rays(cam, np.c_[x, y]), boxes)
    keep = (hit == list(boxes).index(name)) & (axis == (0 if name == "Vermilion" else 2))
    require(keep.sum() > 200, f"missing projected {name} face")
    return y[keep], x[keep]


def patch(tick, boxes):
    """Project all centers in a fixed world rectangle and certify both paths."""
    cam = film.camera(tick)
    require(hidden(cam, boxes["Vermilion"]), f"donor potentially on screen at {tick}")
    corners = np.array(list(product(*zip(*PATCH), [Z])))
    uv, depth = film.project(cam, corners)
    require((depth > .05).all() and ((uv > 1) & (uv < film.SIZE-2)).all(), "patch outside view")
    x0, y0 = np.floor(uv.min(axis=0)).astype(int)
    x1, y1 = np.ceil(uv.max(axis=0)).astype(int)
    y, x = np.mgrid[y0:y1+1, x0:x1+1].reshape(2, -1)
    rays = film.rays(cam, np.c_[x, y])
    pts = cam[0]+rays.T*((Z-cam[0][2])/rays[2])[:, None]
    inside = ((pts[:, :2] >= PATCH[0]) & (pts[:, :2] <= PATCH[1])).all(axis=1)
    pts = pts[inside]
    require(len(pts) > 3000, f"insufficient patch coverage at {tick}")
    donor = list(boxes).index("Vermilion")
    lamp = np.array([-3., 2.35, 2.1+1.25*np.sin(np.pi*(tick-1)/90)])
    # An interior, front-facing point on the broad red face. The donor
    # normal is +X and EastPier's receiving normal is +Z.
    q = np.array([-3.88, 3.40, 3.90])
    hit, owner, axis = cast(lamp, (q-lamp)[:, None], boxes)
    require(owner[0] == donor and axis[0] == 0 and abs(hit[0]-1) < 1e-8, "lamp cannot reach donor")
    # Segments leaving this convex box through its +X face cannot reenter
    # it. Omit only the source box to start exactly on its surface.
    others = {k: v for k, v in boxes.items() if k != "Vermilion"}
    require((pts[:, 0] > q[0]).all() and (pts[:, 2] < q[2]).all(), "backfacing transfer")
    for eye, scene in ((cam[0], boxes), (q, others)):
        hit, owner, axis = cast(eye, (pts-eye).T, scene)
        require(np.all((owner == list(scene).index("EastPier")) & (axis == 2) & (abs(hit-1) < 1e-8)),
                f"blocked receiver at {tick}")
    # Every direct segment must cross a solid core 45 mm inside Monolith.
    # Check the quantized cube separately, never accept shadow bias alone.
    delta = (pts-lamp).T
    lo, hi = boxes["Monolith"]
    near, _, _ = cast(lamp, delta, {"core": (lo+.045, hi-.045)})
    shadow, _ = cube_prediction(lamp, delta, -delta[2]/np.linalg.norm(delta, axis=0), boxes)
    require(np.all((near < 1) & shadow), f"direct illumination possible at {tick}")
    return (y[inside], x[inside]), float(lamp[2])


def load(root):
    data = json.loads(Path(f"{root}-tourA.json").read_bytes())
    require(data["format"] == film.visible.FORMAT and data["platform"] == "windows" and
            data["scene"] == "gallery" and data["rays"] == 32, "expected Windows Gallery live tour")
    film.visible.verify(data)
    require(film.visible.sha(root/"build/game.exe") == data["executable"], "player changed")
    assets = verified_assets(root/"build/game.dat", data["archive"])
    entries = {name: sha256(blob).hexdigest() for name, blob in assets.items()}
    paths = json.loads(assets[".content-paths"])
    stage = json.loads((root/"Content/Gallery.stage").read_bytes())
    require(paths["Content/Gallery.stage"] == stage["Id"], "unexpected packaged Stage")
    records = [film.visible.launch(data, mode, lines)
               for mode, lines in zip(film.visible.MODES, data["launches"], strict=True)]
    return data, entries, stage["Id"], records


def images(root, records, tick):
    return [film.paired_pixels(Path(f"{root}-tour-{mode}-a/{tick:03d}.png"), arm[1][tick])
            for mode, arm in zip(film.visible.MODES, records, strict=True)]


def difference(red, black, tick):
    """Signed RGB8 increments on the same patch, with both off arms removed."""
    def gain(pair):
        return pair[1].astype(np.int16)-pair[0]
    values = gain(red)
    row = dict(pixels=len(values), red_gain=values.mean(axis=0).tolist())
    if tick == BLACKOUT:
        require(not values.any(), "red residual at blackout")
    if black is None:
        return row
    require(np.array_equal(red[0], black[0]), f"disabled receiver mismatch at {tick}")
    delta = values-gain(black)
    mean = delta.mean(axis=0)
    row.update(black_gain=gain(black).mean(axis=0).tolist(), attributed=mean.tolist(),
               red_excess=float(mean[0]-max(mean[1:])), red_positive=int((delta[:, 0] > 0).sum()))
    if tick == BLACKOUT:
        require(not delta.any(), "black residual at blackout")
    else:
        require(mean[0] > 1 and row["red_excess"] > 1, f"no verified red transfer at {tick}: {row}")
    return row


def measure(red, black=None):
    boxes, finishes, _, _ = film.geometry(red)
    require(finishes["EastPier"] == "Plaster" and boxes["EastPier"][1][2] == Z and
            finishes["Recess"] == finishes["Vermilion"] == "Vermilion" and
            boxes["Vermilion"][1][0] == -3.88, "wrong wall or panel")
    film.walls(red)  # validate original quads, camera travel, period and turn
    data, entries, stage, records = load(red)
    hidden_ticks = [t for t in film.visible.TICKS if hidden(film.camera(t), boxes["Vermilion"])]
    require(hidden_ticks == [*range(10, 148), *range(291, 373)], "unexpected frustum coverage")
    result = dict(executable=data["executable"], red_archive=data["archive"], receiver="EastPier",
                  patch_xy=PATCH, z=Z, hidden=len(hidden_ticks), preflight_only=black is None, frames={})
    if black is not None:
        check_edit(red, black, "idle-black")
        other, changed, other_stage, control = load(black)
        require(data["executable"] == other["executable"] and data["material_texels"] == other["material_texels"]
                and stage == other_stage, "player, Stage or material settings changed")
        diff = sorted(k for k in entries.keys() | changed.keys() if entries.get(k) != changed.get(k))
        require(diff == [stage], f"expected only the Stage to change, found {diff}")
        require(records[0][0] == control[0][0], "camera, lights, shadows or material reads changed")
        require(all(records[0][1][t] == control[0][1][t] for t in hidden_ticks), "hidden direct controls differ")
        result.update(black_archive=other["archive"], changed_entries=diff, identical_entries=len(entries)-1,
                      hidden_off_equal=len(hidden_ticks))
    for tick in (PANEL, *POWERED, BLACKOUT):
        cam = film.camera(tick)
        pair = images(red, records, tick)
        variant = images(black, control, tick) if black is not None else None
        # When the donor is hidden the separate red panel in the recess
        # remains visible. It must keep its color in both disabled arms.
        sample = panel_pixels(cam, boxes, "Vermilion" if tick == PANEL else "Recess")
        direct = pair[0][sample].astype(float)
        require(np.mean(direct[:, 0]-direct[:, 1]) > 20, f"unexpected panel projection at {tick}")
        if tick == PANEL:
            result["visible_panel"] = dict(tick=tick, samples=len(direct), original=direct.mean(axis=0).tolist())
            if variant:
                dark = variant[0][sample].astype(float)
                require((direct[:, 0]-dark[:, 0]).mean() > 20, "black control did not darken the panel")
                result["visible_panel"]["black"] = dark.mean(axis=0).tolist()
            continue
        where, lamp_z = patch(tick, boxes)
        row = difference([rgb[where] for rgb in pair], [rgb[where] for rgb in variant] if variant else None, tick)
        result["frames"][tick] = dict(lamp_z=lamp_z, **row)
    if black is not None:
        rows = [result["frames"][tick] for tick in POWERED]
        weights = [r["pixels"] for r in rows]
        result["powered"] = dict(pixels=sum(weights), red_positive=sum(r["red_positive"] for r in rows),
                                 mean_rgb8=np.average([r["attributed"] for r in rows], axis=0, weights=weights).tolist())
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("--black", type=Path)
    args = parser.parse_args()
    print(json.dumps(measure(args.project, args.black), indent=2, allow_nan=False))
