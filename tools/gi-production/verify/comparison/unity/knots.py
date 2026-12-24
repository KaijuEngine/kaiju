"""CPU admission screen for irregular chart axes. No transport construction."""
import base64
from collections import Counter
from fractions import Fraction
from itertools import product
import json
import math
from pathlib import Path
import tempfile
import zipfile

import cuts
from continuous import Chart, crossings
import walks as w
from walks import np, require


def union(x, y, blocks):
    # Keep actual union boundaries only. An edge fully behind another
    # solid does not introduce a visible knot.
    xs = sorted({*x, *(a for span, _ in blocks for a in span)})
    ys = sorted({*y, *(a for _, span in blocks for a in span)})
    occupied = np.array([[any(l <= a < r and b <= c < t for (l, r), (b, t) in blocks)
                          for c in ys[:-1]] for a in xs[:-1]])
    keep_x = np.r_[True, np.any(occupied[:-1] != occupied[1:], axis=1), True]
    keep_y = np.r_[True, np.any(occupied[:, :-1] != occupied[:, 1:], axis=0), True]
    reduced = occupied[keep_x[:-1]][:, keep_y[:-1]]
    return [v for v, k in zip(xs, keep_x) if k], [v for v, k in zip(ys, keep_y) if k], reduced


def redistribute(edges, exposed, n):
    width = [(b-a) for a, b in zip(edges, edges[1:])]
    ordinary = (edges[-1]-edges[0])/n
    # Even with perfect spacing, a visible interval longer than 2 dx
    # requires additional knots. A covered interval still needs one.
    minimum = sum(math.ceil(d/(2*ordinary)) if visible else 1 for d, visible in zip(width, exposed))
    if len(width) > n:
        return minimum, None, None
    # Independent lower bound on the largest possible exposed gap.
    # At the optimum at least one mandatory span is split into k parts.
    candidates = sorted({d/k for d, ok in zip(width, exposed) if ok for k in range(1, n+1)})
    best = next(t for t in candidates if sum(math.ceil(d/t) if ok else 1
                                            for d, ok in zip(width, exposed)) <= n)
    require((minimum <= n) == (best <= 2*ordinary), "gap lower bounds disagree")
    if minimum > n:
        print("  best maximum gap, ordinary, ratio", float(best), float(ordinary), float(best/ordinary))
    slots = [1]*len(width)
    for _ in range(n-len(width)):
        i = max(range(len(width)), key=lambda k: width[k]/slots[k])
        slots[i] += 1
    knots = [edges[i]+k*d/slots[i] for i, d in enumerate(width) for k in range(slots[i])]
    knots.append(edges[-1])
    parent = [i for i, count in enumerate(slots) for _ in range(count)]
    require(len(knots) == n+1 and set(edges) <= set(knots), "lost required cut")
    return minimum, knots, parent


def axis_map(knots):
    values = np.array(knots, np.float32)
    require((np.diff(values) > 0).all(), "FP32 knot alias")
    inverse = 1/np.diff(values)
    require(np.isfinite(inverse).all(), "nonfinite inverse mapping")
    # The midpoint of each cell must map back to the same interval.
    mid = (values.astype(float)[:-1]+values.astype(float)[1:])*.5
    i = np.searchsorted(values, mid, side="right")-1
    np.testing.assert_allclose((mid-values[i])*inverse[i], .5, atol=1e-6, rtol=0)
    return values.nbytes+inverse.nbytes


def intersections(xs, ys, blocks):
    # Test every cell independently. A blocker must cover the entire
    # open rectangle or none of it, allowing unions of adjacent solids.
    occupied = np.zeros((len(xs)-1, len(ys)-1), bool)
    for i, j in np.ndindex(occupied.shape):
        ux = {xs[i], xs[i+1]}
        uy = {ys[j], ys[j+1]}
        for x, y in blocks:
            ux.update(k for k in x if xs[i] < k < xs[i+1])
            uy.update(k for k in y if ys[j] < k < ys[j+1])
        cells = {any(a <= s < b and c <= t < d for (a, b), (c, d) in blocks)
                 for s, t in product(sorted(ux)[:-1], sorted(uy)[:-1])}
        require(len(cells) == 1, "blocker crosses a cell")
        occupied[i, j] = cells.pop()
    return occupied


def support(xs, ys, side, blocks, occupied):
    # Optimistically allow the fragment to select either triangle of
    # its source quad. Warp the original slightly inset origins through
    # the same knots, using both copies along the shared diagonal.
    n = len(xs)-1
    u = np.array(xs if side else xs[::-1], float)
    v = np.array(ys, float)
    keys, taps, origins, triangles = {}, [], [], []
    for other in (False, True):
        index = {}
        for i in range(n+1):
            for j in range(n+1-i):
                x, y = (i, i+j) if other else (i+j, j)
                keys.setdefault((x, y), []).append(len(taps))
                index[i, j] = len(taps)
                taps.append([u[x], v[y], 0])
                a, b = float(i), float(j)
                if min(i, j, n-i-j) == 0:
                    a, b = (a+.01)*n/(n+.03), (b+.01)*n/(n+.03)
                sx, sy = (a, a+b) if other else (a+b, b)
                origins.append([np.interp(sx, np.arange(n+1), u),
                                np.interp(sy, np.arange(n+1), v), 0])
        for i in range(n):
            for j in range(n-i):
                for upper in range(min(2, n-i-j)):
                    triangles.append([index[i+upper, j+upper], index[i+1, j], index[i, j+1]])
    same = np.arange(len(taps))
    for group in keys.values():
        same[group] = group[::-1]
    taps, origins, triangles = np.array(taps), np.array(origins), np.array(triangles)
    points = taps[triangles].mean(axis=1)
    owners = np.full(len(points), -1)
    boxes = np.array([[[a, c, -1], [b, d, 1]] for (a, b), (c, d) in blocks], float)
    covered = np.zeros(len(points), bool)
    for lo, hi in boxes:
        covered |= ((points > lo) & (points < hi)).all(axis=1)
    require(covered.sum() == 2*occupied.sum(), "triangle and rectangle coverage disagree")
    own = crossings(boxes, owners, points, origins[triangles])
    twin = crossings(boxes, owners, points, origins[same[triangles]])
    smaller = boxes+np.array([1e-6, -1e-6])[None, :, None]
    smaller = smaller[(smaller[:, 1] > smaller[:, 0]).all(axis=1)]
    robust = crossings(smaller, owners, points, origins[triangles])
    robust |= crossings(smaller, owners, points, origins[same[triangles]])
    return Counter(triangles=int((~covered).sum()), crossed=int(own[~covered].sum()),
                   either=int((own | twin)[~covered].sum()), shrunk=int(robust[~covered].sum()))


def test():
    unit = (Fraction(0), Fraction(1))
    left = (Fraction(1995, 10000), Fraction(2005, 10000))
    right = (Fraction(7995, 10000), Fraction(8005, 10000))
    pair = [(left, unit), (right, unit)]
    x, y, covered = union(unit, unit, pair)
    require(len(x) == 6 and len(y) == 2, "lost one of two thin walls")
    eligible = (~covered).any(axis=1)
    count, knots, _ = redistribute(x, eligible, 4)
    require(count > 4 and knots is None, "thin walls silently merged")
    count, knots, _ = redistribute(x, eligible, 8)
    require(count <= 8 and set(x) <= set(knots), "admissible thin wall lost")
    axis_map(knots)
    require(intersections(knots, y, pair).sum() == 2, "divider erased")
    x, _, _ = union(unit, unit, pair + [((left[0], right[1]), unit)])
    require(len(x) == 4, "invisible internal boundary counted")
    print("PASS two 1 mm dividers, insufficient and sufficient levels, hidden cut removal")


def census(scene, field, opened, sdk):
    levels = base64.b64decode(field["Levels"])
    geometry = cuts.boxes(scene, opened, sdk)
    order = list(dict.fromkeys(m["finish"] for m in scene["objects"]))
    layout = sorted(range(len(geometry)), key=lambda i: order.index(scene["objects"][i]["finish"]))
    if sdk:
        chart = Chart(scene, layout, field, opened)
    print("SDK" if sdk else "authored", "open" if opened else "sealed")
    total = Counter(bytes=4*138)
    worst_aspect, thinnest, widest = 0., 1., 1.
    for pos, owner in enumerate(layout):
        for axis, side in product(range(3), range(2)):
            name = scene["objects"][owner]["name"]+"."+"-+"[side]+"xyz"[axis]
            face = pos*12+axis*4+side*2
            n = levels[face]
            require(n == levels[face+1], "unequal paired levels")
            total["bytes"] += 8+16*n
            x, y, blocks = cuts.footprints(geometry, owner, axis, 2*side-1, sdk)
            if not blocks:
                continue
            a, b, cover = union(x, y, blocks)
            if cover.all():
                continue
            total["affected"] += 1
            total["cuts"] += len(a)+len(b)-4
            mx, xs, i = redistribute(a, (~cover).any(axis=1), n)
            my, ys, j = redistribute(b, (~cover).any(axis=0), n)
            if xs is None or ys is None:
                total["missing"] += 1
            if max(mx, my) > n:
                total["impossible"] += 1
                total["minimum_deficit"] += max(0, mx-n)+max(0, my-n)
                print(name, "n", n, "mandatory", len(a)-1, len(b)-1, "min including spacing", mx, my)
                print("  edges", [[round(float(p), 8) for p in line] for line in (a, b)])
            if xs is None or ys is None:
                continue
            total["mapped"] += 1
            require(axis_map(xs)+axis_map(ys) == 8+16*n, "unexpected byte count")
            exact = intersections(xs, ys, blocks)
            require(np.array_equal(exact, cover[np.ix_(i, j)]), "incorrect cut lookup")
            audit = support(xs, ys, side, blocks, exact)
            total.update(audit)
            dx, dy = (x[1]-x[0])/n, (y[1]-y[0])/n
            ix, iy = [r-l for l, r in zip(xs, xs[1:])], [r-l for l, r in zip(ys, ys[1:])]
            spacing = [h/dx for h, ok in zip(ix, (~exact).any(axis=1)) if ok]
            spacing += [h/dy for h, ok in zip(iy, (~exact).any(axis=0)) if ok]
            thinnest = min(thinnest, float(min(spacing)))
            widest = max(widest, float(max(spacing)))
            total["slivers"] += sum(t < Fraction(1, 8) for t in spacing)
            if min(spacing) < Fraction(1, 8):
                print(name, "slivers in metres", [float(t) for t in ix if t < dx/8],
                      [float(t) for t in iy if t < dy/8])
            total["wide"] += sum(t > 2 for t in spacing)
            # A common source diagonal requires identical normalized
            # coordinates on paired axes after orientation reversal.
            normal_x = [(t-x[0])/(x[1]-x[0]) for t in xs]
            normal_y = [(t-y[0])/(y[1]-y[0]) for t in ys]
            if not side:
                normal_x = [1-v for v in normal_x[::-1]]
            total["different_diagonal"] += int(normal_x != normal_y)
            # Count each distinct original grid location once. Points
            # strictly inside an occupied footprint need no old estimate.
            grid = {(x[0]+u*dx, y[0]+v*dy) for u, v in product(range(n+1), repeat=2)}
            visible = {(u, v) for u, v in grid if not any(l < u < r and p < v < q for (l, r), (p, q) in blocks)}
            lost = len(visible-set(product(xs, ys)))
            total["old_exposed"] += len(visible)
            total["lost"] += lost
            total["moved_quarter"] += sum(min(abs(u-a) for a in xs) > dx/4 or
                                          min(abs(v-b) for b in ys) > dy/4 for u, v in visible)
            if sdk:
                # Separately count canonical, unburied transport sites,
                # respecting the actual inset and both seam origins.
                offset = sum((k+1)*(k+2)//2 for k in levels[:face])
                for u, v in product(range(n+1), repeat=2):
                    coordinate = u if side else n-u
                    if coordinate >= v:
                        row, col = coordinate-v, v
                        begin = offset
                    else:
                        row, col = coordinate, v-coordinate
                        begin = offset+(n+1)*(n+2)//2
                    if chart.buried[begin+row*(2*n+3-row)//2+col]:
                        continue
                    shift = max(min(abs(x[0]+u*dx-q) for q in xs)/dx, min(abs(y[0]+v*dy-q) for q in ys)/dy)
                    total["unburied"] += 1
                    total["displaced"] += int(shift > Fraction(1, 1000000))
                    total["displaced_quarter"] += int(shift > Fraction(1, 4))
            total["exposed"] += int((~exact).sum())
            # A buried tap cannot be justified by its old position just
            # because a cell boundary now coincides with a footprint.
            shared = set()
            for r, t in zip(*np.where(~exact)):
                worst_aspect = max(worst_aspect, float(ix[r]/iy[t]), float(iy[t]/ix[r]))
                for u in (xs[r], xs[r+1]):
                    for v in (ys[t], ys[t+1]):
                        if any(l <= u <= h and p <= v <= q for (l, h), (p, q) in blocks):
                            shared.add((u, v))
            total["touching"] += len(shared)
            print(name, "n", n, "new cuts", len(a)-2, len(b)-2, "lost", lost,
                  "crossings", audit["either"], "max spacing", float(max(spacing)))
    print(total)
    print("exposed min/max normalized spacing, worst aspect", thinnest, widest, worst_aspect)
    return total


def main():
    test()
    path = w.P1/"resume-contacts.zip"
    require(w.digest(path.read_bytes()) == "aae0dfb3fc25d0cae09060d7b76e17d54d9d9adaaf70a6ac457b09f8979c7b62",
            "unexpected archive")
    with zipfile.ZipFile(path) as z:
        fields = {r["Key"]: r for r in map(json.loads, z.read("fields.jsonl").splitlines())}
    with tempfile.TemporaryDirectory(dir=w.HERE, prefix="knots-") as scratch:
        scene = w.verify(Path(scratch))
    for sdk in (False, True):
        for key in (1010, 1041):
            data = census(scene, fields[key], key == 1041, sdk)
            if data["impossible"] or data["wide"] or data["bytes"] > 65536:
                print("REJECT before lighting")


if __name__ == "__main__":
    main()
