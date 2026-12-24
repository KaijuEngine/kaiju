"""CPU-only constrained triangulation screen on the frozen Gallery boxes."""
import argparse
import base64
from bisect import bisect_left, bisect_right
from collections import Counter, defaultdict
from contextlib import redirect_stdout
from fractions import Fraction as F
import io
from itertools import combinations, product
import json
import math
from pathlib import Path
import struct
import tempfile
import zipfile

import cuts
import knots
import walks as w
from walks import np, require


def determinant(a, b, c):
    return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])


def distance2(a, b):
    return (b[0]-a[0])**2 + (b[1]-a[1])**2


def fp32(x):
    return F(float(np.float32(float(x))))


def channels(xs, ys, cover, grid, convert):
    """Insert one centered row only where a blocker shadows the first grid line."""
    points, collapsed = set(), 0
    for k, (across, along, occupied) in enumerate(((xs, ys, cover), (ys, xs, cover.T))):
        normal = sorted({p[k] for p in grid})
        parallel = sorted({p[1-k] for p in grid})
        for side in (0, -1):
            limits = []
            for column in occupied.T:
                blocked = np.flatnonzero(column)
                limits.append(None if not len(blocked) else across[blocked[side]-side])
            start = 0
            for end in range(1, len(limits)+1):
                edge = limits[start]
                if end < len(limits) and limits[end] == edge:
                    continue
                lo, hi = along[start], along[end]
                start = end
                if edge is None or edge == across[side]:
                    continue
                a, b = sorted((edge, across[side]))
                if any(a < t < b for t in normal):
                    continue
                middle = convert((a+b)/2)
                if not a < middle < b:
                    # Adjacent FP32 endpoints have no encodable interior.
                    # Keep the existing strip and report it separately.
                    collapsed += 1
                    continue
                for t in parallel:
                    if lo < t < hi:
                        points.add((middle, t) if k == 0 else (t, middle))
    return points, collapsed


def snap_grid(domain, n, sites, edges, grid, medial):
    """Move only free regular sites with a unique unobstructed normal projection."""
    occupied = {a for a, _ in edges}
    proposals = defaultdict(list)
    for p in (grid.keys() & sites)-occupied-medial:
        for a, b in edges:
            k = int(a[1] == b[1])
            t = 1-k
            lo, hi = domain[k]
            if a[k] in (lo, hi) or not min(a[t], b[t]) < p[t] < max(a[t], b[t]):
                continue
            if determinant(a, b, p) <= 0 or abs(p[k]-a[k])*16*n >= hi-lo:
                continue
            # The side must be visible along this normal. A second blocker,
            # including a grazing corner, disqualifies the projection.
            l, r = sorted((p[k], a[k]))
            if any(box[t][0] <= p[t] <= box[t][1] and box[k][0] < r and box[k][1] > l
                   for box in domain[2]):
                continue
            q = (a[0], p[1]) if k == 0 else (p[0], a[1])
            proposals[p].append((a, b, q))
    targets = Counter(row[0][2] for row in proposals.values() if len(row) == 1)
    split = defaultdict(list)
    moved = {}
    for p, choices in proposals.items():
        if len(choices) == 1:
            a, b, q = choices[0]
            if targets[q] == 1 and q not in sites:
                moved[q] = p
                split[a, b].append(q)
    result = []
    for a, b in edges:
        points = [a, *sorted(split[a, b], key=lambda q: distance2(a, q)), b]
        for start, end in zip(points, points[1:]):
            require(start != end and determinant(a, b, end) == 0, "collapsed or displaced constraint")
            result.append((start, end))
    for q, p in moved.items():
        sites.remove(p)
        sites.add(q)
        grid[q] = grid.pop(p)
    return result, moved


def boundary(domain, n, convert, medial, *, relocations=None):
    """Keep the union turns and exposed original sites, with no grid extensions."""
    x, y, blocks = domain
    xs, ys, cover = knots.union(x, y, blocks)
    visible = {(i, j) for i, j in np.ndindex(cover.shape) if not cover[i, j]}
    area = sum((xs[i+1]-xs[i])*(ys[j+1]-ys[j]) for i, j in visible)
    dx, dy = (x[1]-x[0])/n, (y[1]-y[0])/n
    diagonal = dx*dx+dy*dy
    grid = {(convert(x[0]+i*dx), convert(y[0]+j*dy)): (i, j) for i, j in product(range(n+1), repeat=2)}
    require(len(grid) == (n+1)**2, "coincident grid positions")
    sites, splits, flags = set(), set(), {}
    turns = 0
    for p in sorted(set(product(xs, ys)) | grid.keys()):
        u, v = p
        l, r = bisect_left(xs, u)-1, bisect_right(xs, u)-1
        b, t = bisect_left(ys, v)-1, bisect_right(ys, v)-1
        ne, nw, sw, se = q = [(i, j) in visible for i, j in ((r, t), (l, t), (l, b), (r, b))]
        if not any(q):
            continue
        split = sum(q) == 2 and ne == sw
        if split:
            splits.add(p)
        turns += (0, 1, int(split)*2, -1, 0)[sum(q)]
        if p in grid or split or sum(q) in (1, 3):
            sites.add(p)
            flags[p] = ne, nw, sw, se
    require(turns % 4 == 0, "nonintegral winding")
    edges = []
    steiner = 0
    for k in (0, 1):
        order = sorted(sites, key=lambda p: (p[1-k], p[k]))
        for p, q in zip(order, order[1:]):
            ne, nw, sw, se = flags[p]
            left, right = (ne, se) if k == 0 else (nw, ne)
            if left == right:
                continue
            require(q[1-k] == p[1-k], "broken boundary")
            a, b = (p, q) if left else (q, p)
            # A long footprint can hide every original sample along its
            # side. Subdivide only this constraint to satisfy the span bound.
            count = 1
            while distance2(a, b) > 4*diagonal*count*count:
                count += 1
            steiner += count-1
            prev = a
            for index in range(1, count+1):
                key = tuple(convert(i+(j-i)*index/count) for i, j in zip(a, b))
                edges.append((prev, key))
                prev = key
    sites.update(p for p, _ in edges)
    counts = Counter(spacing_sites=steiner)
    if medial:
        new, collapsed = channels(xs, ys, cover, grid, convert)
        counts.update(medial=len(new-sites), unrepresentable=collapsed)
        sites.update(new)
    if relocations is not None:
        require(medial, "snapping requires medial support")
        edges, moved = snap_grid(domain, n, sites, edges, grid, new)
        relocations.update(moved)
        counts["snapped"] = len(moved)
    return sorted(sites), splits, edges, turns//4, grid, area, diagonal, counts


def graph(points, boundary_edges, boxes, expected, stats):
    """Greedy planar visible chords in exact world-distance order."""
    edges = {tuple(sorted(edge)) for edge in boundary_edges}
    pairs = sorted((distance2(points[i], points[j]), i, j) for i, j in combinations(range(len(points)), 2))
    for _, i, j in pairs:
        if len(edges) == expected:
            break
        if (i, j) in edges:
            continue
        stats["chords"] += 1
        a, b = points[i], points[j]
        x, y = a[0]+b[0], a[1]+b[1]
        if any(2*l <= x <= 2*r and 2*d <= y <= 2*u for (l, r), (d, u) in boxes):
            continue
        # The lexicographic sort puts every possible intervening collinear
        # vertex between these endpoints, even on a vertical segment.
        if any(not determinant(a, b, p) for p in points[i+1:j]):
            continue
        left, right = sorted((a[1], b[1]))
        for h, k in edges:
            if h >= j or k <= i or h == i or k == j:
                continue
            c, d = points[h], points[k]
            if max(c[1], d[1]) < left or min(c[1], d[1]) > right:
                continue
            stats["cross_tests"] += 1
            if determinant(a, b, c)*determinant(a, b, d) < 0 and determinant(c, d, a)*determinant(c, d, b) < 0:
                break
        else:
            edges.add((i, j))
    require(len(edges) == expected, f"incomplete planar graph {len(edges)}/{expected}")
    return edges


def triangles(points, edges, boundary_edges):
    """Walk the left face of each half edge. Omit all covered faces."""
    around = defaultdict(list)
    for i, j in edges:
        around[i].append(j)
        around[j].append(i)
    for i, neighbors in around.items():
        x, y = points[i]
        neighbors.sort(key=lambda j: math.atan2(points[j][1]-y, points[j][0]-x))
    left = {(i, j) for i, group in around.items() for j in group if (j, i) not in boundary_edges}
    result = []
    for i, j in sorted(left):
        if (i, j) not in left:
            continue
        neighbors = around[j]
        k = neighbors[neighbors.index(i)-1]
        require((j, k) in left and (k, i) in left and determinant(points[i], points[j], points[k]) > 0,
                "unclosed or inverted face")
        left.difference_update(((i, j), (j, k), (k, i)))
        result.append((i, j, k))
    require(not left, "missing triangle")
    return result


def incircle(a, b, c, d):
    """Positive iff d lies strictly inside the circumcircle of CCW abc."""
    return (distance2(a, d)*determinant(b, c, d)
            + distance2(b, d)*determinant(c, a, d)
            + distance2(c, d)*determinant(a, b, d))


def delaunay(points, edges, ring, cells, stats):
    """Exact constrained Lawson flips. Keep the initial diagonal on ties."""
    across = {(i, j): k for a, b, c in cells for i, j, k in ((a, b, c), (b, c, a), (c, a, b))}
    require(len(across) == 3*len(cells), "nonmanifold interior")
    fixed = {tuple(sorted(edge)) for edge in ring}
    pending = set(edges)-fixed
    while pending:
        i, j = min(pending)
        pending.remove((i, j))
        k, l = across[i, j], across[j, i]
        a, b, c, d = points[i], points[j], points[k], points[l]
        if determinant(c, d, b) <= 0 or determinant(d, c, a) <= 0:
            continue
        stats["incircle_tests"] += 1
        if incircle(a, b, c, d) <= 0:
            continue
        replacement = tuple(sorted((k, l)))
        require(replacement not in edges, "duplicate diagonal")
        stats["flips"] += 1
        edges.remove((i, j))
        edges.add(replacement)
        del across[i, j], across[j, i]
        for u, v, w in ((k, l, j), (l, k, i)):
            across[u, v], across[v, w], across[w, u] = w, u, v
            for adj in ((v, w), (w, u)):
                edge = tuple(sorted(adj))
                if edge not in fixed:
                    pending.add(edge)
    result = triangles(points, edges, ring)
    require(len(result) == len(cells) and fixed <= edges, "changed boundary or cell count")
    for a, b, c in result:
        for i, j, k in ((a, b, c), (b, c, a), (c, a, b)):
            require(across[i, j] == k, "flipped adjacency mismatch")
            if (j, i) in across:
                require(incircle(points[i], points[j], points[k], points[across[j, i]]) <= 0,
                        "remaining illegal edge")
    return result


def quality(points, cells, units):
    """Smallest angle in degrees and minimum altitude in millimetres."""
    angle, altitude = math.inf, math.inf
    for cell in cells:
        a, b, c = (points[i] for i in cell)
        twice = determinant(a, b, c)
        lengths = sorted((distance2(a, b), distance2(b, c), distance2(c, a)))
        # The smallest angle faces the shortest edge.
        dot2 = lengths[1]+lengths[2]-lengths[0]
        angle = min(angle, math.degrees(math.atan2(2*twice, dot2)))
        altitude = min(altitude, 1000*twice/(units*math.sqrt(lengths[2])))
    return angle, altitude


def overlap(a, b, c, box):
    # Independent separating-axis test against the open rectangle. Touching
    # its boundary is allowed. Strictly positive overlap is never allowed.
    for k, (lo, hi) in enumerate(box):
        if max(a[k], b[k], c[k]) <= lo or min(a[k], b[k], c[k]) >= hi:
            return False
    for p, q in ((a, b), (b, c), (c, a)):
        if all(determinant(p, q, v) <= 0 for v in product(*box)):
            return False
    return True


def old_ids(ij, base, n, side):
    if ij is None:
        return ()
    x, y = ij
    if not side:
        x = n-x
    def row(i, j):
        return i*(2*n+3-i)//2+j
    first = (base+row(x-y, y),) if x >= y else ()
    second = (base+(n+1)*(n+2)//2+row(x, y-x),) if x <= y else ()
    return first+second


def bin_id(value, lo, hi, n):
    return min(n-1, max(0, math.floor((value-lo)*n/(hi-lo))))


def split_constraints(sites, perimeter, extra):
    """Split existing visible constraints only. Do not extend across a blocker."""
    pending = set(extra)-{a for a, _ in perimeter}
    require(not pending.intersection(sites), "joint at unconstrained vertex")
    result = []
    for a, b in perimeter:
        k = int(a[0] == b[0])
        cuts = {p for p in pending if p[1-k] == a[1-k] and min(a[k], b[k]) < p[k] < max(a[k], b[k])}
        seq = [a, *sorted(cuts, key=lambda p: distance2(a, p)), b]
        result.extend(zip(seq, seq[1:]))
        pending.difference_update(cuts)
    require(not pending, "joint outside exposed perimeter")
    return sorted(set(sites).union(extra)), result


class Mesh:
    def __init__(self, domain, n, base=0, side=1, packed=True, medial=False, snap=False, flip=False, extra=()):
        # The SDK's cut coordinates are already FP32. Round the grid before
        # forming the graph, so no straight run turns into a zero-area face
        # on upload. The separate authored control retains exact decimals.
        convert = fp32 if packed else F
        if packed:
            x, y, blocks = domain
            def span(e):
                a, b = map(fp32, e)
                require(a < b, "a thin interval disappeared")
                return a, b
            domain = span(x), span(y), [(span(u), span(v)) for u, v in blocks]
        self.moved = {}
        sites, split, perimeter, winding, grid, area, diagonal, counts = boundary(
            domain, n, convert, medial, relocations=self.moved if snap else None)
        if extra:
            sites, perimeter = split_constraints(sites, perimeter, extra)
        require(sites, "fully covered")
        lookup = {p: i for i, p in enumerate(sites)}
        ring = {(lookup[p], lookup[q]) for p, q in perimeter}
        require(len(ring) == len(perimeter) and all(i != j for i, j in ring), "collapsed constraint")
        scale = math.lcm(*(a.denominator for p in sites for a in p),
                         *(a.denominator for b in domain[2] for span in b for a in span))
        points = [(int(x*scale), int(y*scale)) for x, y in sites]
        boxes = [tuple(tuple(int(x*scale) for x in span) for span in b) for b in domain[2]]
        count = len(sites)+len(split)
        exposed = len(grid.keys() & lookup.keys())
        stats = self.stats = Counter(sites=count, original=(n+1)*(n+2), exposed=exposed,
                                     extra=count-exposed, splits=len(split), **counts,
                                     redundant=n+1, buried=(n+1)**2-exposed)
        expected = 3*(count-winding)-len(ring)
        edges = graph(points, ring, boxes, expected, stats)
        cells = triangles(points, edges, ring)
        if flip:
            require(snap, "edge flips require snapped support")
            self.before = quality(points, cells, scale)
            cells = delaunay(points, edges, ring, cells, stats)
            self.after = quality(points, cells, scale)
            require(self.after[0] >= self.before[0]-1e-10, "angle regression after flips")
        stats["triangles"] = len(cells)
        stats["constraints"] = len(ring)
        require(sum(determinant(*(points[i] for i in tri)) for tri in cells) == 2*area*scale*scale,
                "exact area mismatch")
        require(not any(overlap(*(points[i] for i in tri), b) for tri in cells for b in boxes),
                "triangle entered footprint")
        self.span = math.sqrt(float(max(distance2(points[i], points[j]) for i, j in edges)/(scale*scale*diagonal)))
        # At a diagonal point contact, the visible wedges are disconnected.
        # Give the two sides independent IDs despite identical positions.
        for p in sorted(split):
            i = lookup[p]
            copy = len(sites)
            sites.append(p)
            cells = [tuple(copy if k == i else k for k in tri)
                     if i in tri and sum(points[j][0] for j in tri) > 3*points[i][0] else tri for tri in cells]
        self.sites = sites
        self.aliases = [old_ids(grid.get(p), base, n, side) if i < len(lookup) else ()
                        for i, p in enumerate(sites)]
        self.cells = cells
        self.domain = domain
        self.n = n
        self.base = base
        self.split = split
        self.pack()
        if snap:
            require(self.worst <= 19 and self.span <= 2, "snapped chart exceeds lookup or span bound")

    def pack(self):
        # Read-only little-endian runtime data. A state's directory (138
        # u32 offsets) identifies the chart for each original pair. The two
        # trailing fields hold the destination and the optional old twin.
        n = self.n
        x, y, blocks = self.domain
        bounds = tuple(map(float, map(fp32, (*x, *y))))
        vertices = [tuple(map(float, map(fp32, p))) for p in self.sites]
        require(len(vertices)-len(self.split) == len(set(vertices)) and len(vertices) <= 256,
                "aliased vertex or index overflow")
        bins = [[] for _ in range(n*n)]
        packed_boxes = [tuple(tuple(map(float, map(fp32, span))) for span in b) for b in blocks]
        for k, tri in enumerate(self.cells):
            points = [vertices[i] for i in tri]
            require(determinant(*points) > 0, "collapsed FP32 cell")
            require(not any(overlap(*points, b) for b in packed_boxes), "FP32 triangle entered footprint")
            ranges = []
            for axis in range(2):
                a, b = bounds[2*axis:2*axis+2]
                values = [bin_id(p[axis], a, b, n) for p in points]
                ranges.append(range(min(values), max(values)+1))
            for i, j in product(*ranges):
                bins[i*n+j].append(k)
        count = sum(map(len, bins))
        header = struct.pack("<4f4H", *bounds, len(vertices), len(self.cells), n, count)
        rows = b"".join(struct.pack("<ffHH", *p, *(ids+(65535,)*(2-len(ids))))
                        for p, ids in zip(vertices, self.aliases, strict=True))
        triangles = b"".join(struct.pack("<BBBx", *cell) for cell in self.cells)
        offsets, indices = [0], []
        for group in bins:
            indices.extend(group)
            offsets.append(len(indices))
        csr = struct.pack(f"<{len(offsets)+count}H", *offsets, *indices)
        data = header+rows+triangles+csr
        self.table = data + bytes(-len(data) % 4)
        self.worst = max(map(len, bins))
        self.stats.update(table=len(self.table), refs=count, bins=len(bins))

    def locate(self, point, *, exact=False, work=None):
        """Read the packed chart. Return (vertex IDs, barycentrics) or None."""
        data = self.table
        a, b, c, d, vertices, count, n, _ = struct.unpack_from("<4f4H", data)
        x, y = map(float, point)
        if not (a <= x <= b and c <= y <= d):
            return None
        if work is not None:
            work["queries"] += 1
        k = bin_id(x, a, b, n)*n+bin_id(y, c, d, n)
        triangles = 24 + 12*vertices
        bins = triangles + 4*count
        first, end = struct.unpack_from("<HH", data, bins+2*k)
        refs = bins + 2*(n*n+1)
        target = tuple(map(F, point)) if exact else (x, y)
        for pos in range(first, end):
            if work is not None:
                work["tested"] += 1
            index, = struct.unpack_from("<H", data, refs+2*pos)
            cell = struct.unpack_from("<BBB", data, triangles+4*index)
            p = [struct.unpack_from("<ff", data, 24+12*i) for i in cell]
            if exact:
                p = [tuple(map(F, q)) for q in p]
            # Canonical edge direction gives identical tests on either side.
            weights = [determinant(p[i], p[j], target) if cell[i] < cell[j] else
                       -determinant(p[j], p[i], target) for i, j in ((1, 2), (2, 0), (0, 1))]
            if min(weights) >= 0:
                total = sum(weights)
                require(total > 0, "zero interpolation area")
                return cell, tuple(wt/total for wt in weights)
        return None


def assign(meshes, previous=None):
    """Reuse one primary slot per retained vertex, then dormant IDs locally first."""
    # Adding a chart must not change the sample rotation at an unrelated
    # borrowed slot. Reserve the previous routing before any local choices.
    prior = {face: dict(zip(m.sites, m.slots, strict=True)) for face, m in (previous or {}).items()}
    reserved = {slot for rows in prior.values() for slot in rows.values()}
    spare, pending = set(), []
    for face, m in meshes.items():
        local = range(m.base, m.base+m.stats["original"])
        slots = set(local)-reserved
        keep = prior.get(face, {})
        require(keep.keys() <= set(m.sites), "lost original site")
        m.slots = [keep.get(p, ids[0] if ids else None) for p, ids in zip(m.sites, m.aliases, strict=True)]
        for i in m.slots:
            if i in reserved:
                if i not in local:
                    m.stats["borrowed"] += 1
            elif i is not None:
                slots.remove(i)
        for i, slot in enumerate(m.slots):
            if slot is not None:
                continue
            if slots:
                m.slots[i] = min(slots)
                slots.remove(m.slots[i])
            else:
                pending.append((m, i))
        spare.update(slots)
    require(len(spare) >= len(pending), "insufficient dormant slots")
    for (m, i), slot in zip(pending, sorted(spare)):
        m.slots[i] = slot
        m.stats["borrowed"] += 1
    unique = set()
    for m in meshes.values():
        buf = bytearray(m.table)
        for k, slot in enumerate(m.slots):
            require(slot not in unique and 0 <= slot < 6228, "duplicate transport slot")
            unique.add(slot)
            # 0xfffe denotes a repurposed slot, 0xffff no diagonal twin.
            if not m.aliases[k]:
                struct.pack_into("<HH", buf, 24+12*k+8, slot, 65534)
        m.table = bytes(buf)


def charts(scene, field, opened, sdk, medial=False, snap=False, flip=False, constraints=None, previous=None):
    constraints = constraints or {}
    levels = base64.b64decode(field["Levels"])
    geometry = cuts.boxes(scene, opened, sdk)
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    layout = sorted(range(len(geometry)), key=lambda i: order.index(scene["objects"][i]["finish"]))
    base, result = 0, {}
    for pos, owner in enumerate(layout):
        for axis, side in product(range(3), range(2)):
            face = pos*12+axis*4+side*2
            n = levels[face]
            require(n == levels[face+1], "inconsistent levels")
            domain = cuts.footprints(geometry, owner, axis, 2*side-1, sdk)
            if face in constraints or domain[2] and not knots.union(*domain)[2].all():
                m = result[face] = Mesh(domain, n, base, side, packed=sdk, medial=medial, snap=snap, flip=flip,
                                        extra=constraints.get(face, ()))
                m.name = scene["objects"][owner]["name"]+"."+"-+"[side]+"xyz"[axis]
                m.owner, m.axis, m.side = owner, axis, side
            base += (n+1)*(n+2)
    require(base == 6228, "wrong original slot count")
    assign(result, previous)
    return result


def inputs():
    archive = w.P1/"resume-contacts.zip"
    require(w.digest(archive.read_bytes()) == "aae0dfb3fc25d0cae09060d7b76e17d54d9d9adaaf70a6ac457b09f8979c7b62",
            "wrong contact archive")
    with zipfile.ZipFile(archive) as z:
        fields = {r["Key"]: r for r in map(json.loads, z.read("fields.jsonl").splitlines())}
    with tempfile.TemporaryDirectory() as tmp:
        scene = w.verify(Path(tmp))
    return scene, fields


def directory(meshes):
    table = bytearray(4*138)
    for face, m in sorted(meshes.items()):
        struct.pack_into("<I", table, 4*(face//2), len(table))
        table.extend(m.table)
    return bytes(table)


def check_aliases(scene, field, opened, meshes):
    """Validate the nominal IDs against the earlier rebased FP32 reconstruction."""
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    layout = sorted(range(len(scene["objects"])), key=lambda i: order.index(scene["objects"][i]["finish"]))
    with redirect_stdout(io.StringIO()):
        chart = knots.Chart(scene, layout, field, opened)
    differences, buried = [], []
    for face, m in meshes.items():
        uv = [(m.axis+1)%3, (m.axis+2)%3]
        for k, ids in enumerate(m.aliases):
            slot, twin = struct.unpack_from("<HH", m.table, 24+12*k+8)
            require(slot == m.slots[k] and twin == (ids[1] if len(ids) == 2 else 65535 if ids else 65534),
                    "corrupt route")
            for ix in ids:
                require(chart.owner[ix] == face//12 and chart.twins[ix] in ids, "incorrect old site")
                nominal = m.moved.get(m.sites[k], m.sites[k])
                differences.append(abs(chart.chart[ix, uv]-np.array(nominal, float)).max())
                if chart.buried[ix]:
                    buried.append(ix)
    require(max(differences) < 1e-6, "nominal site mismatch")
    print("source IDs", len(differences), "maximum drift", max(differences), "buried origins", buried)


def check_lookup(m):
    """Independently recover every shared edge and all three weights."""
    report = Counter()
    points = [struct.unpack_from("<ff", m.table, 24+12*i) for i in range(len(m.sites))]
    lo, hi, bottom, top = struct.unpack_from("<4f", m.table)
    neighbors = defaultdict(list)
    for ids in m.cells:
        a, b, c = (points[i] for i in ids)
        p = tuple((x+y+z)/3 for x, y, z in zip(a, b, c))
        cell, weights = m.locate(p, work=report)
        require(cell == ids and max(abs(v-1/3) for v in weights) < 1e-7, "bad centroid")
        for k in range(3):
            i, j, other = ids[k], ids[(k+1)%3], ids[(k+2)%3]
            neighbors[tuple(sorted((i, j)))].append(other)
    for i, p in enumerate(points):
        cell, weights = m.locate(p, work=report)
        require(weights.count(1.) == 1 and points[cell[weights.index(1.)]] == p, "missing vertex")
    for (i, j), opposite in neighbors.items():
        mid = tuple((x+y)/2 for x, y in zip(points[i], points[j]))
        cell, weights = m.locate(mid, work=report)
        require(dict((k, v) for k, v in zip(cell, weights) if v) == {i: .5, j: .5}, "edge mismatch")
        require(len(opposite) in (1, 2), "nonmanifold edge")
        if len(opposite) == 1:
            report["boundary"] += 1
            continue
        report["shared"] += 1
        # Probe one chart pixel horizontally and vertically about the seam.
        # Test an affine signal. Real lighting may have much steeper slopes.
        def ramp(p):
            return 127.5*((p[0]-lo)/(hi-lo)+(p[1]-bottom)/(top-bottom))
        for dx, dy in (((hi-lo)/2560, 0), (0, (top-bottom)/1440)):
            rgb = []
            for sign in (-1, 1):
                q = mid[0]+sign*dx, mid[1]+sign*dy
                sample = m.locate(q, work=report)
                if sample is not None:
                    value = sum(v*ramp(points[k]) for k, v in zip(*sample))
                    require(abs(value-ramp(q)) <= 1e-6, "linear reproduction failure")
                    rgb.append(round(value))
            if len(rgb) == 2:
                require(abs(rgb[1]-rgb[0]) <= 1, "affine signal discontinuity")
                report["smooth"] += 1
    require(report["boundary"] == m.stats["constraints"], "crack in interior")
    for (x, y) in m.domain[2]:
        p = (float(sum(x)/2), float(sum(y)/2))
        require(m.locate(p, work=report) is None, "exposed solid")
    return report


def check_controls(medial=False, snap=False, flip=False):
    unit = (F(0), F(1))
    walls = [((F(i-5, 10000), F(i+5, 10000)), unit) for i in (2000, 8000)]
    for n in (4, 8):
        m = Mesh((unit, unit, walls), n, medial=medial, snap=snap, flip=flip)
        if medial:
            require(m.stats["medial"] == (6 if n == 4 else 0), "incorrect medial support")
        check_lookup(m)
        for slab, _ in m.domain[2]:
            l, r = slab
            for k in range(1, 64):
                y = F(k, 64)
                require(m.locate(((l+r)/2, y)) is None, "divider erased")
                for u, low in ((l-F(1, 100000), True), (r+F(1, 100000), False)):
                    cell, weights = m.locate((u, y), exact=True)
                    require(all((m.sites[v][0] <= l if low else m.sites[v][0] >= r) for v in cell),
                            "sample crossed a divider")
                    require(sum(weights) == 1 and sum(m.sites[v][0]*w for v, w in zip(cell, weights)) == u,
                            "inexact weights")
    left, right = (F(0), F(1, 2)), (F(1, 2), F(1))
    m = Mesh((unit, unit, [(left, left), (right, right)]), 4, medial=medial, snap=snap, flip=flip)
    check_lookup(m)
    lower = {i for tri in m.cells if sum(m.sites[k][1] for k in tri) < F(3, 2) for i in tri}
    upper = {i for tri in m.cells if sum(m.sites[k][1] for k in tri) > F(3, 2) for i in tri}
    require(lower and upper and not lower & upper and len(m.split) == 1, "shared point-contact ID")
    print("PASS paired 1 mm walls at n=4/8, exact weights and independent point-contact IDs")
    if snap:
        from localmesh_origins import origins
        slab = F(251, 1000), F(252, 1000)
        for cross in (False, True):
            blocks = [(slab, unit)] + ([(unit, slab)] if cross else [])
            m = Mesh((unit, unit, blocks), 4, medial=True, snap=True, flip=flip)
            check_lookup(m)
            origins(m)
            corner = F(1, 4), F(1, 4)
            require(len(m.moved) == (4 if cross else 2) and (corner in m.sites) == cross,
                    "ambiguous corner, missed snap or merged support")
            l, r = m.domain[2][0][0]
            for edge, direction in ((l, -1), (r, 1)):
                probe = edge+direction*F(1, 100000), F(3, 4)
                cell, _ = m.locate(probe, exact=True)
                require(all((m.sites[k][0]-edge)*direction >= 0 for k in cell), "snap crossed thin wall")
        print("PASS snapped 1 mm divider, ambiguous corner and strict exterior origins")
    if flip:
        a, b, c = (0, 0), (10, 0), (10, 10)
        require(incircle(a, b, c, (0, 9)) > 0 and incircle(a, b, c, (0, 10)) == 0
                and incircle(a, b, c, (0, 11)) < 0, "incorrect incircle signs")
        control = Mesh((unit, unit, []), 4, medial=True, snap=True)
        tied = Mesh((unit, unit, []), 4, medial=True, snap=True, flip=True)
        require(tied.table == control.table and not tied.stats["flips"], "changed cocircular tie")
        print("PASS exact incircle signs and unchanged cocircular grid")


def check_probes(scene, meshes, opened, original):
    """Audit the packed reader after construction, without accessing reference light."""
    owners = {(m.owner, m.axis, 2*m.side-1): face for face, m in meshes.items()}
    added = {face: set(m.sites)-set(original[face].sites) for face, m in meshes.items()}
    count, worst, west, new = 0, 0., 0, 0.
    seen = set()
    for view in w.VIEWS:
        key, (_, objects, _, power, text) = w.primary(scene, *view)
        if key in seen or (key == 1041) != opened or not power:
            continue
        seen.add(key)
        for owner, line in zip(objects, text.splitlines()[25:], strict=True):
            row = line.split()
            axis, sign = map(int, row[2:4])
            face = owners.get((owner, axis, sign))
            if face is None:
                continue
            m = meshes[face]
            xyz = tuple(map(float, row[4:]))
            point = xyz[(axis+1)%3], xyz[(axis+2)%3]
            sample = m.locate(point)
            require(sample is not None, "missing exposed probe")
            ids, weights = sample
            a, b, c = (m.sites[i] for i in ids)
            q = tuple(map(F, point))
            exact = [determinant(u, v, q)/determinant(a, b, c) for u, v in ((b, c), (c, a), (a, b))]
            require(min(exact) >= 0 and sum(exact) == 1, "packed lookup moved probe across edge")
            worst = max(worst, *(abs(v-float(e)) for v, e in zip(weights, exact)))
            count += 1
            # Report the archived West subgroup only after all positions
            # and weights have been fixed by chart geometry.
            if key == 221 and scene["objects"][owner]["name"] == "West" and xyz[2] > 4.4:
                west += 1
                new += sum(v for i, v in zip(ids, weights) if m.sites[i] in added[face])
    require((count, west) == ((196, 0) if opened else (4293, 56)), "changed U5 sample set")
    print("U5 probes", count, "max weight delta", worst, "West added weight", new, "of", west)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--medial", action="store_true")
    parser.add_argument("--snap", action="store_true")
    parser.add_argument("--flip", action="store_true")
    args = parser.parse_args()
    if args.snap and not args.medial:
        parser.error("--snap requires --medial")
    if args.flip and not args.snap:
        parser.error("--flip requires --snap")
    check_controls(args.medial, args.snap, args.flip)
    scene, fields = inputs()
    for sdk, opened in product((True, False), (False, True)):
        field = fields[1041 if opened else 1010]
        meshes = charts(scene, field, opened, sdk, medial=args.medial, snap=args.snap, flip=args.flip)
        if args.flip:
            baseline = charts(scene, field, opened, sdk, medial=True, snap=True)
            for face, m in meshes.items():
                old = baseline[face]
                require(m.sites == old.sites and m.domain == old.domain and m.slots == old.slots,
                        "changed site geometry or ownership")
                if m.stats["flips"]:
                    print(m.name, m.stats["flips"], "flips, degrees / mm", m.before, "to", m.after)
        print("SDK" if sdk else "authored", "open" if opened else "sealed")
        if sdk:
            check_aliases(scene, field, opened, meshes)
            if args.snap:
                from localmesh_origins import origins
                uv = b"".join(origins(m).astype("<f4").tobytes() for m in meshes.values())
                require(len(uv)+len(directory(meshes)) <= 65536, "origin and index cap")
                print("strict origin bytes", len(uv), "sha256", w.digest(uv))
        else:
            original = charts(scene, field, opened, sdk) if args.medial else meshes
            check_probes(scene, meshes, opened, original)
        total = Counter(table=4*138)
        for face, m in meshes.items():
            total.update(m.stats)
            total.update(check_lookup(m))
            print(face, m.name, m.n, m.stats["sites"], m.stats["triangles"], round(m.span, 6))
        table = directory(meshes)
        require(total["table"] == len(table) <= 65536, "index cap")
        sites = 6228-total["original"]+total["sites"]
        require(sites == 6228+total["extra"]-total["redundant"]-total["buried"] and sites*168 <= 1048576,
                "ray budget")
        require(max(m.span for m in meshes.values()) <= 2, "span budget")
        print(total)
        print("sites", sites, "rays", sites*168, "max candidates", max(m.worst for m in meshes.values()),
              "sha256", w.digest(table), flush=True)


if __name__ == "__main__":
    main()
