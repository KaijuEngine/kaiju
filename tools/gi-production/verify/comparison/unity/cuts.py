"""Geometry and storage screen for blocker-aligned Gallery rectangles."""
import base64
import json
from collections import Counter
from fractions import Fraction
from itertools import product
from pathlib import Path
import tempfile
import zipfile

import walks as w
from walks import np, require


def boxes(scene, opened, sdk):
    # Preserve the distinction between exact authored contacts and
    # separately converted vertex and placement data in the field.
    out = []
    for mesh in scene["objects"]:
        center = list(mesh["position"])
        if opened and mesh["name"] == "Partition":
            center[1] += 10
        points = [v["p"] for v in mesh["vertices"]]
        if sdk:
            v = np.asarray(points, np.float32) + np.asarray(center, np.float32)
            out.append([v.min(axis=0), v.max(axis=0)])
        else:
            out.append([[Fraction(str(f(p[i] for p in points)))+Fraction(str(center[i]))
                         for i in range(3)] for f in (min, max)])
    if sdk:
        v = np.asarray(out)
        v -= (v[:, 0].min(axis=0)+v[:, 1].max(axis=0))*.5
        # Use rationals after rebasing to avoid false ties between
        # different cut positions or splitting an exact grid endpoint.
        out = [[[Fraction(float(a)) for a in p] for p in box] for box in v]
    return out


def footprints(geometry, owner, axis, sign, sdk):
    lo, hi = geometry[owner]
    plane = hi[axis] if sign > 0 else lo[axis]
    u, v = (axis+1) % 3, (axis+2) % 3
    if sdk:
        a = np.float32(float(plane))
        lift = np.float32(max(1e-6, abs(a)*16*2**-23))
        plane = Fraction(float(a+sign*lift))
    obscured = []
    for k, (lower, upper) in enumerate(geometry):
        if k == owner:
            continue
        # The solid must occupy the outward side. Exclude tangent
        # coplanar neighbors and zero-area overlaps.
        if not (lower[axis] <= plane < upper[axis] if sign > 0 else lower[axis] < plane <= upper[axis]):
            continue
        x = (max(lower[u], lo[u]), min(upper[u], hi[u]))
        y = (max(lower[v], lo[v]), min(upper[v], hi[v]))
        if x[0] < x[1] and y[0] < y[1]:
            obscured.append((x, y))
    return (lo[u], hi[u]), (lo[v], hi[v]), obscured


def grid(domain, n, cuts):
    a, b = domain
    original = {a + (b-a)*i/n for i in range(n+1)}
    return sorted(original.union(*cuts)), original


def sweep_bound(x, y, blocked, n):
    # Independently enumerate the exposed union perimeter. Sweep along
    # each footprint edge, retaining only intervals whose two sides have
    # different coverage in the original rectangles. Merge collinear runs.
    def axis(interval):
        a, b = interval
        return {((n-i)*a+i*b)/n for i in range(n+1)}
    original = set(product(axis(x), axis(y)))
    vertices = set()
    for direction, (along, across) in enumerate(((x, y), (y, x))):
        segments = [(r[direction], r[1-direction]) for r in blocked]
        for k in sorted({p for s, _ in segments for p in s}):
            if k in along:
                continue
            cuts = sorted({p for s, e in segments if s[0] <= k <= s[1] for p in e})
            previous = 0
            for a, b in zip(cuts, cuts[1:]):
                middle = (a+b)/2
                left = any(u < k <= v and l < middle < r for (u, v), (l, r) in segments)
                right = any(u <= k < v and l < middle < r for (u, v), (l, r) in segments)
                side = int(left)-int(right)
                if side != previous:
                    vertices.add((a, k) if direction else (k, a))
                if side:
                    vertices.update((p, k) if direction else (k, p) for p in axis(across) if a <= p <= b)
                previous = side
            if previous:
                vertices.add((cuts[-1], k) if direction else (k, cuts[-1]))
    return len(vertices - original)


def rectangle_count(x, y, blocked, n):
    if not blocked:
        return Counter()
    xs, original_x = grid(x, n, [p for p, _ in blocked])
    ys, original_y = grid(y, n, [p for _, p in blocked])
    nx, ny = len(xs)-1, len(ys)-1
    occupied = {}
    for i, j in product(range(nx), range(ny)):
        occupied[i, j] = any(a <= xs[i] < b and c <= ys[j] < d for (a, b), (c, d) in blocked)
    if all(occupied.values()):
        return Counter(hidden=1)
    # Dense per-patch four-corner addressing, with a sentinel for
    # covered cells. All coordinates are stored once per cut direction.
    report = Counter(charts=1, rectangles=nx*ny-sum(occupied.values()), cuts=nx+ny-2*n,
                     footprints=len(blocked), table=4+4*(nx+ny+2)+8*nx*ny,
                     original=(n+1)**2, old_slots=(n+1)*(n+2))
    for coordinates in (xs, ys):
        report["fp32_aliases"] += len(coordinates)-len(set(np.asarray(coordinates, np.float32)))
    for i, j in product(range(nx+1), range(ny+1)):
        # Faces adjacent at a corner, counter-clockwise. None is
        # outside the chart, True covered and False exposed.
        quadrants = [occupied.get(p) for p in [(i-1, j-1), (i, j-1), (i, j), (i-1, j)]]
        if False not in quadrants:
            continue
        a, b, c, d = quadrants
        split = a == c and b == d and a != b and None not in quadrants
        old_x, old_y = xs[i] in original_x, ys[j] in original_y
        copies = 1 + int(split)
        added = copies-int(old_x and old_y)
        report["vertices"] += copies
        report["added"] += added
        report["split"] += int(split)
        def changes(l, r):
            return l is not None and r is not None and l != r
        vertical = changes(a, b) or changes(d, c)
        horizontal = changes(a, d) or changes(b, c)
        if vertical and horizontal:
            report["corners"] += added
        elif (vertical and old_y) or (horizontal and old_x):
            report["grid_hits"] += added
    report["minimum"] = report["corners"]+report["grid_hits"]
    require(report["minimum"] == sweep_bound(x, y, blocked, n)+report["split"],
            "union perimeter disagrees with grid count")
    return report


def check():
    # Unit chart with one vertical 1 mm divider. Each of its two
    # boundaries crosses three preserved horizontal lines.
    unit = (Fraction(0), Fraction(1))
    slab = (Fraction(499, 1000), Fraction(1, 2))
    r = rectangle_count(unit, unit, [(slab, unit)], 2)
    require(r["minimum"] == 3 and r["added"] == 3, "grid-aligned divider")
    small = (Fraction(4995, 10000), Fraction(5005, 10000))
    r = rectangle_count(unit, unit, [(small, unit)], 2)
    require(r["minimum"] == 6 and r["added"] == 6, "thin divider")
    left, right = (Fraction(0), Fraction(1, 2)), (Fraction(1, 2), Fraction(1))
    r = rectangle_count(unit, unit, [(left, left), (right, right)], 2)
    require(r["split"] == 1 and r["added"] == 1 and r["minimum"] == 1, "point contact")
    r = rectangle_count(unit, unit, [(small, unit), (small, unit)], 2)
    require(r["minimum"] == 6 and r["added"] == 6, "coincident footprints")
    print("PASS aligned and nonaligned thin dividers, disconnected corner, overlapping footprints")


def count(scene, fields, opened, sdk):
    geometry = boxes(scene, opened, sdk)
    order = list(dict.fromkeys(m["finish"] for m in scene["objects"]))
    layout = sorted(range(len(geometry)), key=lambda i: order.index(scene["objects"][i]["finish"]))
    levels = base64.b64decode(fields[1041 if opened else 1010]["Levels"])
    require(len(levels) == 276, "invalid level count")
    print("open" if opened else "closed", "SDK" if sdk else "authored")
    total, diffuse = Counter(table=4*138), Counter(table=4*138)
    for pos, owner in enumerate(layout):
        mesh = scene["objects"][owner]
        for axis, side in product(range(3), range(2)):
            face = 12*pos+4*axis+2*side
            n = levels[face]
            require(n == levels[face+1] and 0 < n <= 13, "invalid chart levels")
            box = footprints(geometry, owner, axis, 2*side-1, sdk)
            result = rectangle_count(*box, n)
            if result["charts"]:
                print(f"{mesh['name']:14} {'-+'[side]}{'xyz'[axis]} n={n:2} "
                      f"added={result['added']:3} min={result['minimum']:3} cuts={result['cuts']:2}")
            total.update(result)
            if mesh["finish"] != "Gunmetal":
                diffuse.update(result)
    print("all", total)
    print("diffuse", diffuse)
    return diffuse


def main():
    check()
    path = w.P1/"resume-contacts.zip"
    require(w.digest(path.read_bytes()) == "aae0dfb3fc25d0cae09060d7b76e17d54d9d9adaaf70a6ac457b09f8979c7b62",
            "wrong contact archive")
    with zipfile.ZipFile(path) as z:
        fields = {r["Key"]: r for r in map(json.loads, z.read("fields.jsonl").splitlines())}
    with tempfile.TemporaryDirectory(dir=w.HERE, prefix="cuts-") as scratch:
        scene = w.verify(Path(scratch))
    for sdk in (False, True):
        states = [count(scene, fields, opened, sdk) for opened in (False, True)]
        for report in states:
            print("net over old distinct sites / all old slots",
                  report["vertices"]-report["original"], report["vertices"]-report["old_slots"])
        retained = states[0]+states[1]
        print("two states added / boundary minimum / table bytes", retained["added"], retained["minimum"],
              retained["table"])
        if any(s["minimum"] > 256 for s in states):
            print("REJECT before lighting: sealed or open site bound exceeds 256")


if __name__ == "__main__":
    main()
