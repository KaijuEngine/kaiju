"""Offline feasibility screen for the fixed Display receiver, without light samples.

python -B tools/gi-production/verify/rectangle_screen.py --units
python -B tools/gi-production/verify/rectangle_screen.py --assets .cache/gi-hints/assets
python -B tools/gi-production/verify/rectangle_screen.py --repair --assets .cache/gi-hints/assets

Positive area uses integer separating axes on the actual FP32 coordinates.
Endpoint replay emulates the ordered local_cook.py fragment with explicit FP32
multiply/subtract and separate dot products. It is a falsifier, not a proof
over all shader rounding modes. A rejected layout exits nonzero after reporting
both poses. No game, GPU, or device is needed.
"""
import argparse
from bisect import bisect_right
from collections import Counter
from dataclasses import dataclass, field
from fractions import Fraction
from hashlib import sha256
from itertools import product
import json
import math
from pathlib import Path
import sys
import struct

import numpy as np

sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[3]
PINS = {
    "false": "7c1ccbd9bab567d11fc942761ff536ebe16953fb9c8f415215c8b3b2e4c1bf56",
    "true": "7666fe0371bc723cdddf8d4ba172ffd128d61c31d637642ddb143dcdeb80845b",
}
F = np.float32
SNAP = F(.0001)
R2 = F(1e-8)


def require(ok, why):
    if not ok:
        raise ValueError(why)


def as_int(x):
    # Every finite binary32 number is an integer multiple of 2^-149.
    a, b = float(x).as_integer_ratio()
    return a * ((1 << 149) // b)


def edges(tri):
    a, b, c = tri
    return ((a, b), (b, c), (c, a))


def face(points):
    xs, ys = zip(*points)
    axes = []
    for (u, v), (a, b) in edges(points):
        dx, dy = v-b, a-u
        axes.append((dx, dy, dx*u + dy*v))
        require(max(dx*i+dy*j for i, j in points) > axes[-1][2], "degenerate or reversed cell")
    return (min(xs), min(ys), max(xs), max(ys)), axes


def positive_area(triangle, rect):
    # For a convex CCW triangle and a rectangle the two coordinate axes
    # and three triangle normals suffice. Equality admits a line or point
    # only. No absolute or relative epsilon enters this test.
    (x, y, s, t), axes = triangle
    left, bottom, right, top = rect
    if s <= left or t <= bottom or right <= x or top <= y:
        return False
    return all(dx*(right if dx > 0 else left)+dy*(top if dy > 0 else bottom) > limit
               for dx, dy, limit in axes)


def rectangles(x, y):
    for i, j in product(range(len(x)-1), range(len(y)-1)):
        yield x[i], y[j], x[i+1], y[j+1]


def grid(xs, low, high, n):
    # Match localChart's float64 cut calculation, rounded upward for
    # inclusive FP32 comparisons. The new cut proposal is geometric only.
    old, modal = [], []
    for i in range(n+1):
        v = low+(high-low)*i/n
        cut = F(v)
        old.append(float(np.nextafter(cut, F(np.inf))) if float(cut) < v else float(cut))
        candidates = Counter(x for x in xs if abs(x-v) <= 5e-6)
        modal.append(candidates.most_common(1)[0][0] if candidates and 0 < i < n else float(F(v)))
    for axis in (old, modal):
        require(axis[0] == low and axis[-1] == high and all(a < b for a, b in zip(axis, axis[1:])),
                "invalid axis knots")
    return old, modal


@dataclass
class Chart:
    index: int
    n: int
    bounds: tuple
    points: list
    slots: list
    cells: list
    csr: list | None = None

    def __post_init__(self):
        require(1 <= self.n <= 13 and 3 <= len(self.points) <= 256 and 0 < len(self.cells) <= 512,
                "chart size")
        require(len(self.slots) == len(self.points) and all(0 <= s < 6228 for s in self.slots), "site IDs")
        require(all(len(set(t)) == 3 and min(t) >= 0 and max(t) < len(self.points) for t in self.cells),
                "triangle indices")
        axes = [grid([p[k] for p in self.points], *self.bounds[2*k:2*k+2], self.n) for k in range(2)]
        self.old, self.modal = zip(*axes)
        bins = [[] for _ in range(self.n**2)]
        for i, tri in enumerate(self.cells):
            ranges = []
            for axis, cuts in enumerate(self.old):
                values = [self.points[j][axis] for j in tri]
                require(min(values) >= cuts[0] and max(values) <= cuts[-1], "outside vertex")
                lower, upper = [min(self.n-1, bisect_right(cuts, v)-1) for v in (min(values), max(values))]
                ranges.append(range(lower, upper+1))
            for x, y in product(*ranges):
                bins[x*self.n+y].append(i)
        require(max(map(len, bins)) <= 19, "old traversal overflow")
        if self.csr is not None:
            require(bins == self.csr, "changed CSR membership or candidate order")
        self.csr = bins


def charts(data):
    directory = struct.unpack_from("<138I", data)
    cursor = 552
    for q, pos in enumerate(directory):
        if not pos:
            continue
        require(pos == cursor, "chart extent")
        *bounds, nv, nt, n, nr = struct.unpack_from("<4f4H", data, pos)
        rows = [struct.unpack_from("<ffHH", data, pos+24+12*k) for k in range(nv)]
        start = pos+24+12*nv
        cells = [struct.unpack_from("<BBB", data, start+4*k) for k in range(nt)]
        offsets = struct.unpack_from(f"<{n*n+1}H", data, start+4*nt)
        ref = start+4*nt+2*len(offsets)
        indices = struct.unpack_from(f"<{nr}H", data, ref)
        require(offsets[0] == 0 and offsets[-1] == nr and sorted(offsets) == list(offsets), "CSR offsets")
        cursor = (ref+2*nr+3) & ~3
        yield Chart(q, n, tuple(bounds), [s[:2] for s in rows], [s[2] for s in rows], cells,
                    [list(indices[a:b]) for a, b in zip(offsets, offsets[1:])])
    require(cursor == len(data), "trailing data")


def regular(c, ids, rect):
    if len(ids) != 2:
        return False
    left, bottom, right, top = rect
    a, b = (set(c.cells[i]) for i in ids)
    common = [c.points[k] for k in a & b]
    return (len(a | b) == 4 and {c.points[k] for k in a | b} == set(product((left, right), (bottom, top)))
            and all(x != y for x, y in zip(*common)))


@dataclass
class Layout:
    # A regular 64-bit record uses four 13-bit slots, tag, diagonal,
    # five-bit ID ordering, two triangle rotations and one priority bit.
    # The host screen uses the equivalent pair of triangle IDs directly.
    # An irregular page uses cut/leaf offsets and x/y counts. Within one
    # chart both offsets fit 16 bits. A leaf holds four 9-bit triangle IDs
    # or five 11-bit directed edge IDs with a type and count. Empty parent
    # bins may directly store such a leaf. The 4+276 atlas words used
    # by R8 are common and are accounted separately, as in localWords.
    chart: Chart
    counts: Counter = field(default_factory=Counter)
    interior: Counter = field(default_factory=Counter)
    exterior: Counter = field(default_factory=Counter)
    pages: list = field(default_factory=list)
    leaves: list = field(default_factory=list)
    rects: list = field(default_factory=list)

    def __post_init__(self):
        c = self.chart
        vertices = [tuple(map(as_int, p)) for p in c.points]
        triangles = [face([vertices[v] for v in tri]) for tri in c.cells]
        incident = Counter(tuple(sorted(edge)) for tri in c.cells for edge in edges(tri))
        require(max(incident.values()) <= 2, "nonmanifold mesh")
        boundary = [(3*i+j, a, b) for i, tri in enumerate(c.cells) for j, (a, b) in enumerate(edges(tri))
                    if incident[tuple(sorted((a, b)))] == 1]

        def leaf(rect, ids):
            candidates = []
            if ids:
                self.interior[len(ids)] += 1
            else:
                # Expand against the larger of the binary32 threshold and
                # the exact decimal distance. Test AABBs conservatively.
                l, b, r, t = (Fraction(x) for x in rect)
                band = max(Fraction(float(SNAP)), Fraction(1, 10000))
                for code, a, z in boundary:
                    (x, y), (s, u) = c.points[a], c.points[z]
                    if min(x, s) <= r+band and max(x, s) >= l-band and min(y, u) <= t+band and max(y, u) >= b-band:
                        candidates.append(code)
                self.exterior[len(candidates)] += 1
            self.rects.append(rect)
            self.leaves.append((ids, candidates))

        def intersects(rect, group):
            scaled = tuple(map(as_int, rect))
            return [i for i in group if positive_area(triangles[i], scaled)]

        for rect in rectangles(*c.modal):
            ids = intersects(rect, range(len(c.cells)))
            start = len(self.leaves)
            xs = ys = []
            if not ids or regular(c, ids, rect):
                self.counts["regular" if ids else "buried"] += 1
                leaf(rect, ids)
            else:
                self.counts["irregular"] += 1
                cuts = [sorted({c.points[v][j] for i in ids for v in c.cells[i]
                                if rect[j] < c.points[v][j] < rect[j+2]}) for j in range(2)]
                xs, ys = cuts
                self.counts["cuts"] += len(xs)+len(ys)
                self.counts["max_cuts"] = max(self.counts["max_cuts"], len(xs), len(ys))
                for sub in rectangles([rect[0], *xs, rect[2]], [rect[1], *ys, rect[3]]):
                    leaf(sub, intersects(sub, ids))
                    self.counts["subrecords"] += 1
            self.pages.append((start, xs, ys))
        self.counts["bytes"] = (24 + 12*len(c.points) + 4*len(c.cells) + 8*(c.n+1)
                                + 8*len(self.pages) + 4*self.counts["cuts"] + 8*self.counts["subrecords"])


def key(points, axes):
    return (np.searchsorted(axes[0][1:-1], points[:, 0], side="right") * (len(axes[1])-1)
            + np.searchsorted(axes[1][1:-1], points[:, 1], side="right"))


def new_keys(layout, p):
    parent = key(p, layout.chart.modal)
    rows = np.zeros(len(p), dtype=int)
    for i, (start, xs, ys) in enumerate(layout.pages):
        ix = np.flatnonzero(parent == i)
        a = np.searchsorted(xs, p[ix, 0], side="right")
        b = np.searchsorted(ys, p[ix, 1], side="right")
        rows[ix] = start + a*(len(ys)+1) + b
    return rows


def columns(rows):
    result = np.full((len(rows), max(map(len, rows))), -1, dtype=int)
    for i, row in enumerate(rows):
        result[i, :len(row)] = row
    return result


def dot(a, b):
    return a[:, 0]*b[:, 0] + a[:, 1]*b[:, 1]


def trace(c, p, keys, leaves):
    """Return first chosen cell or directed edge with its ordered FP32 weights."""
    candidates = columns([row[0] for row in leaves])
    tri = np.array(c.cells)
    vertices = np.array(c.points, dtype="f")
    kind = np.full(len(p), -1, dtype=int)
    slots = np.full((len(p), 3), -1, dtype=int)
    weights = np.zeros((len(p), 3), dtype="f")
    for refs in candidates.T:
        ids = refs[keys]
        ix = np.flatnonzero((kind < 0) & (ids >= 0))
        cell = tri[ids[ix]]
        a = np.roll(cell, -1, axis=1)
        b = np.roll(cell, 1, axis=1)
        u = vertices[np.minimum(a, b)]
        d = vertices[np.maximum(a, b)] - u
        q = p[ix, None, :] - u
        det = d[:, :, 0]*q[:, :, 1] - d[:, :, 1]*q[:, :, 0]
        w = np.where(a < b, det, -det)
        area = w[:, 0]+w[:, 1]+w[:, 2]
        good = (w.min(axis=1) >= 0) & (area > 0)
        ix = ix[good]
        kind[ix], slots[ix] = ids[ix], cell[good]
        weights[ix] = w[good] / area[good, None]

    # Replay giNearest only on misses. In an empty new region the stored
    # exterior list is in original triangle and local edge order. Checking
    # the source triangle's AABB before the distance reproduces the shader.
    miss = np.flatnonzero(kind < 0)
    if len(miss):
        edge_codes = [[3*i+j for i in cells for j in range(3)] if cells else outer for cells, outer in leaves]
        best = np.full(len(p), 1, dtype="f")
        for refs in columns(edge_codes).T:
            code = refs[keys[miss]]
            valid = code >= 0
            if not valid.any():
                continue
            ix = miss[valid]
            which = code[valid]
            ids = tri[which//3]
            xyz = vertices[ids]
            near = np.maximum(xyz.min(axis=1)-p[ix], p[ix]-xyz.max(axis=1)).max(axis=1) <= SNAP
            ix, which = ix[near], which[near]
            if not len(ix):
                continue
            ends = np.stack((which % 3, (which+1) % 3), axis=1)
            uv = np.take_along_axis(ids[near], ends, axis=1)
            a, b = vertices[uv[:, 0]], vertices[uv[:, 1]]
            q, d = p[ix]-a, b-a
            t = np.clip(dot(q, d)/dot(d, d), F(0), F(1))
            delta = q-t[:, None]*d
            dist = dot(delta, delta)
            use = (dist < best[ix]) & (dist <= R2)
            ix = ix[use]
            best[ix] = dist[use]
            kind[ix] = len(c.cells)+which[use]
            slots[ix, :2] = uv[use]
            weights[ix, :2] = np.stack((1-t[use], t[use]), axis=1)
    return kind, np.where(slots < 0, -1, np.asarray(c.slots)[slots]), weights


def probes(layout):
    """Stencil corners, edges, chart knots, snap thresholds and adjacent floats."""
    c = layout.chart
    points = list(c.points)
    for box in [*layout.rects, *rectangles(*c.old)]:
        a, b, x, y = box
        points.extend(product((a, (a+x)*.5, x), (b, (b+y)*.5, y)))
    counts = Counter(tuple(sorted(edge)) for tri in c.cells for edge in edges(tri))
    for tri in c.cells:
        points.append(tuple(sum(v)/3 for v in zip(*(c.points[i] for i in tri))))
    for (i, j), count in counts.items():
        (a, b), (x, y) = c.points[i], c.points[j]
        length = math.hypot(x-a, y-b)
        for t in (.25, .5, .75):
            u, v = a+t*(x-a), b+t*(y-b)
            points.append((u, v))
            if count == 1:
                for d in (-101, -100, -99, -5, 5, 99, 100, 101):
                    points.append((u+(y-b)*d*1e-6/length, v-(x-a)*d*1e-6/length))
    p = np.unique(np.asarray(points, dtype="f"), axis=0)
    q = [np.nextafter(p, F(-np.inf)), p, np.nextafter(p, F(np.inf))]
    samples = np.concatenate([np.column_stack((x[:, 0], y[:, 1])) for x, y in product(q, q)])
    a, x, b, y = c.bounds
    return np.unique(samples[((a <= samples[:, 0]) & (samples[:, 0] <= x)
                              & (b <= samples[:, 1]) & (samples[:, 1] <= y))], axis=0)


def terms(slots, weights, *, ordered):
    # A zero-weight lane contributes no light. Keep differences in active
    # arithmetic order distinct from changes in the coefficient at any slot.
    active = weights != 0
    key = ~active if ordered else np.where(active, slots, 65535)
    sort = np.argsort(key, axis=1, kind="stable")
    return np.take_along_axis(np.where(active, slots, -1), sort, axis=1), np.take_along_axis(weights, sort, axis=1)


def mismatches(a, b):
    return (a[0] != b[0]).any(axis=1) | (a[1] != b[1]).any(axis=1)


def side_table(c):
    """Encode and decode the old row order, including point and line contacts.

    Place this after the ordinary chart header. Three arrays with lengths
    derived from n and nr suffice, then the existing geometry and records.
    Keep FP32 x/y, store the active site as a separate padded u16 column.
    Only the private GPU lookup omits the unused high half containing the
    transport alias. No change to any CPU input or published lighting slot.
    """
    def aligned(data):
        return data + bytes(-len(data) % 4)

    slots = aligned(struct.pack(f"<{len(c.slots)}H", *c.slots))
    require(list(struct.unpack_from(f"<{len(c.slots)}H", slots)) == c.slots, "slot packing")
    cuts = b"".join(struct.pack("<ff", *p) for p in zip(*(v[1:-1] for v in c.old)))
    offsets = bytearray()
    packed = count = 0
    for cells in c.csr:
        require(count < 2048 and len(cells) <= 19, "side offset or length")
        offsets.extend(struct.pack("<H", count | len(cells) << 11))
        for cell in cells:
            require(0 <= cell < 512, "side ID")
            packed |= cell << (9*count)
            count += 1
    offsets = aligned(bytes(offsets))
    # Two adjacent full-word reads per ID are safe including the last word.
    refs = aligned(packed.to_bytes((9*count+7)//8, "little")) + bytes(4)
    raw = cuts + offsets + refs
    axes = [[c.bounds[2*k]] + [struct.unpack_from("<f", raw, 8*j+4*k)[0] for j in range(c.n-1)]
            + [c.bounds[2*k+1]] for k in range(2)]
    rows = []
    for i in range(c.n*c.n):
        word, = struct.unpack_from("<H", raw, 8*(c.n-1)+2*i)
        row = []
        for j in range(word >> 11):
            bit = ((word & 2047)+j)*9
            off = 8*(c.n-1)+4*((c.n*c.n+1)//2 + bit//32)
            pair, = struct.unpack_from("<Q", raw, off)
            row.append((pair >> (bit % 32)) & 511)
        rows.append(row)
    require(tuple(axes) == c.old and rows == c.csr, "side lookup changed the old rows")
    charges = dict(side_cuts=len(cuts), side_offsets=len(offsets), side_refs=len(refs),
                   slot_savings=4*len(c.slots)-len(slots))
    return axes, rows, charges


def compare(layout, p, totals, examples, *, repair=None):
    c = layout.chart
    before = key(p, c.old)
    after = new_keys(layout, p)
    old = trace(c, p, before, [(row, []) for row in c.csr])
    if repair is None:
        new = trace(c, p, after, layout.leaves)
    else:
        # The decision sees only this rectangle and point. Route either
        # side of an edge identically, even for empty cells and exact
        # corners. Never fall back based on a discrepancy with the oracle.
        box = np.asarray(layout.rects, dtype="f")[after]
        inset = np.minimum(p-box[:, :2], box[:, 2:]-p).min(axis=1)
        require(inset.min() >= 0, "bad rectangle selection")
        near = inset <= SNAP
        axes, rows, _ = repair
        hit = key(p[near], axes)
        new = tuple(np.empty_like(v) for v in old)
        for mask, keys, leaves in ((near, hit, [(row, []) for row in rows]),
                                   (~near, after[~near], layout.leaves)):
            if mask.any():
                for out, result in zip(new, trace(c, p[mask], keys, leaves), strict=True):
                    out[mask] = result
        totals.update(boundary=int(near.sum()), fixed=int((~near).sum()),
                      boundary_refs=int(np.array(list(map(len, rows)))[hit].sum()))
    o, a, b = old
    n, x, y = new
    support = mismatches(terms(a, b, ordered=False), terms(x, y, ordered=False))
    order = mismatches(terms(a, b, ordered=True), terms(x, y, ordered=True))
    totals.update(samples=len(p), old_inside=int(((o >= 0) & (o < len(c.cells))).sum()),
                  old_snapped=int((o >= len(c.cells)).sum()), old_black=int((o < 0).sum()))
    changed = {
        "different_winner": o != n,
        "changed_active_order_or_weight": order,
        "changed_slot_or_weight": support,
        "new_leak": (o < 0) & (n >= 0),
        "lost_support": (o >= 0) & (n < 0),
        "inside_mismatch": (o >= 0) & (o < len(c.cells)) & support,
        "snap_mismatch": (o >= len(c.cells)) & support,
    }
    for label, mask in changed.items():
        totals[label] += int(mask.sum())
        if mask.any() and label not in examples:
            i = int(mask.argmax())

            def record(result):
                k, slots, weights = result
                v = int(k[i])
                choice = "miss" if v < 0 else v if v < len(c.cells) else list(divmod(v-len(c.cells), 3))
                return dict(winner=choice, slots=slots[i].tolist(), weights=weights[i].tolist())

            examples[label] = dict(quad=c.index, p=p[i].tolist(), old=record(old), proposed=record(new),
                                   csr=c.csr[before[i]], leaf=layout.leaves[after[i]], box=layout.rects[after[i]])
    return old, new


def units(repair=False):
    tri = face([(0, 0), (4, 0), (0, 4)])
    require(positive_area(tri, (1, 1, 2, 2)) and not positive_area(tri, (2, 2, 3, 3))
            and not positive_area(tri, (1, -2, 2, 0)), "point or line contact")
    square = Chart(0, 1, (0., 1., 0., 1.), [(0., 0.), (1., 0.), (1., 1.), (0., 1.)],
                   list(range(4)), [(0, 1, 2), (0, 2, 3)])
    page = Layout(square)
    require(page.counts["regular"] == 1, "regular record")
    pts = np.asarray([(0, 0), (1, 1), (.5, .5), (.25, .75)], dtype="f")
    totals, cases = Counter(), {}
    result, _ = compare(page, pts, totals, cases)
    require(not cases and result[0].tolist() == [0, 0, 0, 1], "diagonal priority")
    try:
        Chart(0, 1, square.bounds, square.points, square.slots, square.cells, [[1, 0]])
    except ValueError as exc:
        require(str(exc) == "changed CSR membership or candidate order", "wrong order check")
    else:
        raise ValueError("accepted changed CSR order")

    # At a shared vertical cut the original row contains a left-side cell
    # touching only at the line. A positive-area-only page may omit it.
    points = [(x, y) for x in (0., .5, 1.) for y in (0., 1.)]
    chart = Chart(1, 2, square.bounds, points, list(range(6)), [(0, 2, 3), (0, 3, 1), (2, 4, 5), (2, 5, 3)])
    old, new = compare(Layout(chart), np.asarray([(.5, .25)], dtype="f"), Counter(), {})
    require(old[0][0] == 0 and new[0][0] == 3, "missing tie counterexample")
    if repair:
        corrected = Counter()
        compare(Layout(chart), np.asarray([(.5, .25)], dtype="f"), corrected, {}, repair=side_table(chart))
        require(not corrected["different_winner"], "tie was not restored")

    # A 1 mm obstruction. The two sides have entirely disjoint slots.
    # All samples use only geometry. No colors enter the test.
    stats, examples = Counter(), {}
    for n, center in product((4, 8), (.2, .8)):
        x0, x1 = (float(F(center+offset)) for offset in (-.0005, .0005))
        points = [(x, y) for x in (0., x0, x1, 1.) for y in (0., 1.)]
        c = Chart(2, n, square.bounds, points, list(range(8)), [(0, 2, 3), (0, 3, 1), (4, 6, 7), (4, 7, 5)])
        layout = Layout(c)
        for side, x in enumerate((x0, x1)):
            depths = (-5, 0, 5, 99, 100, 101, 499)
            cases = [(x+(1-2*side)*d*1e-6, j/64) for d in depths for j in range(1, 64)]
            p = np.asarray(cases, dtype="f")
            old, new = compare(layout, p, stats, examples, repair=side_table(c) if repair else None)
            for kind, slots, weights in (old, new):
                require(np.all((slots[weights > 0]//4) == side), "crossed 1 mm blocker")
                have = (kind >= 0).reshape(len(depths), -1)
                require(have[:4].all() and not have[-2:].any(), "wrong snap depth")
    if not repair:
        require(stats["inside_mismatch"] > 0, "lost the triangle-to-edge negative control")
    return dict(probes=dict(stats), counterexamples=examples)


def screen(data, repair=False):
    counts, totals = Counter(), Counter()
    interior, exterior, examples = Counter(), Counter(), {}
    max_cuts = 0
    for c in charts(data):
        layout = Layout(c)
        counts["charts"] += 1
        max_cuts = max(max_cuts, layout.counts.pop("max_cuts", 0))
        counts.update(layout.counts)
        interior.update(layout.interior)
        exterior.update(layout.exterior)
        side = side_table(c) if repair else None
        if side:
            counts.update(side[2])
        compare(layout, probes(layout), totals, examples, repair=side)
    require(counts["charts"] == 21, "missing Display chart")
    counts["max_cuts"] = max_cuts
    if repair:
        counts["original_bytes"] = counts["bytes"]
        counts["bytes"] += counts["side_cuts"]+counts["side_offsets"]+counts["side_refs"]-counts["slot_savings"]
    issues = []
    for condition, label in ((max_cuts > 3, "cuts"), (max(interior) > 4, "inner capacity"),
                             (max(exterior, default=0) > 5, "outer capacity"),
                             (counts["bytes"] > 65536, "directory bytes"),
                             (totals["different_winner"] > 0, "ordered winner"),
                             (totals["changed_active_order_or_weight"] > 0, "active arithmetic"),
                             (totals["changed_slot_or_weight"] > 0, "support")):
        if condition:
            issues.append(label)
    return dict(layout=dict(counts), positive_candidates=dict(sorted(interior.items())),
                empty_edges=dict(sorted(exterior.items())), probes=dict(totals), failures=issues,
                counterexamples=examples)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--units", action="store_true", help="small synthetic cases including expected rejection")
    parser.add_argument("--repair", action="store_true", help="recover original CSR in a 0.1 mm boundary strip")
    parser.add_argument("--assets", type=Path, default=CACHE_ROOT / "gi-hints/assets")
    args = parser.parse_args()
    result = dict(divider=units(args.repair))
    failed = bool(result["divider"]["probes"]["different_winner"] or
                  result["divider"]["probes"]["changed_active_order_or_weight"])
    if args.units and not args.repair:
        result["negative_control_detected"] = failed
    elif not args.units:
        for name, digest in PINS.items():
            raw = (args.assets / (name+".display")).read_bytes()
            require(sha256(raw).hexdigest() == digest, "wrong Display geometry")
            report = screen(raw, args.repair)
            result["open" if name == "true" else "sealed"] = report
            failed |= bool(report["failures"])
    print(json.dumps(result, indent=2, allow_nan=False))
    if failed and (args.repair or not args.units):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
