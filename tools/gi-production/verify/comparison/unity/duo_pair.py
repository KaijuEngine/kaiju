"""Compare calibrated Duo 2 matte receivers with both archived U5 reference seeds."""
import argparse
from contextlib import redirect_stdout
import json
from pathlib import Path
import sys
import tempfile
import zipfile

import numpy as np

import android
from android import require
import kaiju_phone
import linear
import walks
import walks_score


def read(archive, route, tick):
    def image(mode):
        raw = archive.read(f"linear-{route}-{mode}/{tick:03}.rgba16")
        rgb = np.frombuffer(raw, "<f2").reshape(14400, 4)[:, :3].astype(float)
        require(np.isfinite(rgb).all() and rgb.min() >= 0, "Bad camera data")
        return rgb
    a = image("off")
    return a, image("on")-a


def score(kaiju, unity):
    require(android.digest(unity) == "c4f8d136902cfda4fb77b24e8c25b42ba0547d704f5578756587915237ba00bf",
            "Changed Unity phone reference")
    require(android.digest(walks.REFERENCE) == "0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216",
            "Changed U5 walks")
    kaiju_phone.replay(kaiju)
    with tempfile.TemporaryDirectory(prefix="duo-", dir=walks.HERE) as folder, redirect_stdout(sys.stderr):
        poses, keys = walks.prepare(Path(folder))
    rows, groups, gaps = [], {}, []
    with zipfile.ZipFile(kaiju) as a, zipfile.ZipFile(unity) as b, np.load(walks.REFERENCE, allow_pickle=False) as ref:
        scene = json.loads(a.read("Gallery.json"))
        require(scene == json.loads(b.read("Gallery.json")), "Different Gallery inputs")
        for (route, tick), key in keys.items():
            keep, expected = linear.matte(scene, route, tick)
            ids, _, _, power, _ = poses[key]
            probes = walks.grid()
            require(np.array_equal(ids, probes[keep[probes]]), "Mismatched matte grid")
            k, u = read(a, route, tick), read(b, route, tick)
            _, gap = linear.direct(expected, k[0][keep] @ linear.Y, u[0][keep] @ linear.Y)
            if gap != "":
                gaps.append(gap)
            rgb, _, batches = walks_score.read_arrays(ref, key, ids, power)
            cells = walks.cell(ids)
            black = key == 1010 or not power
            require(black != bool(rgb.any()), "Bad reference energy")
            mask = np.ones(len(ids), bool) if black else np.array([
                not walks_score.precision(batches[c], int((cells == c).sum()), 2)["excluded"]
                for c in range(15)])[cells]
            truth = rgb[mask, 2] @ linear.Y
            row = dict(route=route, tick=tick, direct_gap=gap, n=int(mask.sum()), excluded=int((~mask).sum()))
            for name, (_, added) in (("kaiju", k), ("unity", u)):
                y = added[ids[mask]] @ linear.Y
                if black:
                    row[name] = dict(added=float(y.mean()), peak_full_grid=float(abs(added).max()))
                    if name == "kaiju":
                        require(not added.any(), "Unexpected Kaiju dark response")
                else:
                    row[name] = quality(truth, y)
                    groups.setdefault(f"{route}_{name}", []).append((truth, y))
            rows.append(row)
    require(len(rows) == 28 and len(gaps) == 25, "Incomplete comparison")
    result = dict(kaiju_sha256=android.digest(kaiju), max_direct_gap=max(gaps),
                  reliable={arm: quality(*[np.concatenate(s) for s in zip(*pairs)])
                            for arm, pairs in groups.items()}, views=rows)
    print(json.dumps(result, indent=2, allow_nan=False))
    linear.check(gaps)


def quality(truth, observed):
    require(truth.sum() > 0, "Missing positive reference")
    return dict(n=len(truth), error=float(abs(observed-truth).sum()/truth.sum()),
                energy=float(observed.sum()/truth.sum()))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("kaiju", type=Path)
    cli.add_argument("--unity", type=Path, default=walks.P1/"unity-duo-linear.zip")
    args = cli.parse_args()
    score(args.kaiju, args.unity)
