"""Independent CPU audit of the two frozen partial-joint Gallery layouts."""
import argparse
import base64
from collections import Counter, defaultdict
from fractions import Fraction as F
from itertools import combinations, product
import json
import struct
import zipfile
from pathlib import Path

import walks as w
from walks import np, require


def boxes(scene, opened):
    meshes = scene["objects"]
    finishes = list(dict.fromkeys(m["finish"] for m in meshes))
    order = sorted(meshes, key=lambda m: finishes.index(m["finish"]))
    real, placed = [], []
    for m in order:
        p = list(m["position"])
        if opened and m["name"] == "Partition":
            p[1] += 10
        points = [v["p"] for v in m["vertices"]]
        real.append(tuple(tuple(F(str(fn(column)))+F(str(t)) for fn in (min, max))
                          for column, t in zip(zip(*points), p)))
        placed.append(np.array(points, np.float32)+np.array(p, np.float32))
    xyz = np.stack(placed)
    center = (xyz.min((0, 1))+xyz.max((0, 1)))*np.float32(.5)

    def bounds(arr):
        return [tuple(tuple(F(float(fn(values))) for fn in (min, max))
                      for values in m.T) for m in arr]

    return order, real, bounds(xyz), bounds(xyz-center)


def domain(layout, face, lift):
    index, axis, side = face//12, face%12//4, face//2%2
    a = layout[index][axis][side]
    if lift:
        a = F(float(np.float32(float(a)+(2*side-1)*max(1e-6, abs(float(a))*2**-19))))
    u, v = (axis+1)%3, (axis+2)%3
    blocks = []
    for box in layout:
        lo, hi = box[axis]
        inside = lo <= a < hi if side else lo < a <= hi
        if inside:
            blocks.append((box[u], box[v]))
    return (layout[index][u], layout[index][v]), blocks


def exposed(layout, left, right, across, lift):
    """Intersect the two one-sided open edge traces, including any overlap strip."""
    along = 1-across
    a, obstacles = domain(layout, left, lift)
    b, _ = domain(layout, right, lift)
    start, end = max(a[along][0], b[along][0]), min(a[along][1], b[along][1])
    x, y = a[across][1], b[across][0]
    if x < y or start >= end:
        return []
    spans = [(start, end)]
    for box in obstacles:
        if box[across][1] < y or box[across][0] > x:
            continue
        l, r = box[along]
        spans = [(i, j) for p, q in spans for i, j in
                 ((p, min(l, q)), (max(p, r), q)) if i < j]
    return spans


def joints(scene, opened):
    order, real, raw, sdk = boxes(scene, opened)
    result = {}
    for (i, j), axis, side, across in product(combinations(range(len(order)), 2),
                                              range(3), range(2), range(2)):
        if order[i]["finish"] != order[j]["finish"] or real[i][axis][side] != real[j][axis][side]:
            continue
        k = (axis+1+across)%3
        if real[i][k][0] == real[j][k][1]:
            i, j = j, i
        if real[i][k][1] != real[j][k][0]:
            continue
        left, right = (index*12+axis*4+side*2 for index in (i, j))
        key = left, right, across
        authored = exposed(real, *key, False)
        if not authored:
            continue
        for layout in (raw, sdk):
            require(layout[i][axis][side] == layout[j][axis][side], f"lost plane {key}")
            require(layout[i][k][1] >= layout[j][k][0], f"positive gap {key}")
        spans = exposed(sdk, *key, True)
        print("joint", key, "authored", [(float(a), float(b)) for a, b in authored],
              "SDK", [(float(a), float(b)) for a, b in spans],
              "overlap um", float(sdk[i][k][1]-sdk[j][k][0])*1e6)
        require(len(spans) == len(authored) and spans == exposed(sdk, *key, False),
                f"exposure changed {key}")
        result[key] = spans
    return sdk, result


def cross(a, b, p):
    return (b[0]-a[0])*(p[1]-a[1])-(b[1]-a[1])*(p[0]-a[0])


def edges(pts):
    return zip(pts, (*pts[1:], pts[0]))


def cuts_hull(points, box):
    """Clip a convex hull to the closed box. Only positive area is a leak."""
    if any(max(p[k] for p in points) <= a or min(p[k] for p in points) >= b
           for k, (a, b) in enumerate(box)):
        return False

    def chain(order):
        path = []
        for p in order:
            while len(path) >= 2 and cross(*path[-2:], p) <= 0:
                path.pop()
            path.append(p)
        return path[:-1]

    points = sorted(set(points))
    poly = chain(points)+chain(reversed(points))
    for k, (lo, hi) in enumerate(box):
        for t, sign in ((lo, 1), (hi, -1)):
            clipped = []
            for a, b in edges(poly):
                if sign*(a[k]-t) >= 0:
                    clipped.append(a)
                if (a[k]-t)*(b[k]-t) < 0:
                    s = (t-a[k])/(b[k]-a[k])
                    clipped.append(tuple(x+s*(y-x) for x, y in zip(a, b)))
            if len(clipped) < 3:
                return False
            poly = clipped
    return any(cross(poly[0], a, b) != 0 for a, b in edges(poly))


def outline(tally, polygon, sign):
    # Directed axis-aligned segments cancel even at different subdivisions.
    # All other mesh edges must have an identical opposite copy.
    for a, b in edges(polygon):
        for k in (0, 1):
            if a[k] == b[k]:
                tally[k, a] += sign
                tally[k, b] -= sign
                break
        else:
            tally[min(a, b), max(a, b)] += sign if a < b else -sign


def coverage(domain_uv, blocks, cells):
    tally = Counter()
    for cell in cells:
        require(cross(*cell) > 0, "inverted or collapsed triangle")
        outline(tally, cell, 1)
    axes = []
    for k, (lo, hi) in enumerate(domain_uv):
        vals = sorted({lo, hi} | {p for b in blocks for p in b[k] if lo < p < hi})
        axes.append(list(zip(vals, vals[1:])))
    for (x, y), (s, t) in product(*axes):
        if not any(a <= x < b and c <= s < d for (a, b), (c, d) in blocks):
            outline(tally, ((x, s), (y, s), (y, t), (x, t)), -1)
    require(not any(tally.values()), "coverage winding mismatch")


def read_cells(m, extent, blocks, stats):
    data = m.table
    x, y, s, t, nv, nt, n, count = struct.unpack_from("<4f4H", data)
    require(((x, y), (s, t)) == extent and n == m.n, "bad chart extent")
    rows = list(struct.iter_unpack("<ffHH", data[24:24+12*nv]))
    pts = [(F(a), F(b)) for a, b, _, _ in rows]
    slots = [r[2] for r in rows]
    base = 24+12*nv
    end = base+4*nt
    tris = list(struct.iter_unpack("<BBBx", data[base:end]))
    csr = struct.unpack_from(f"<{n*n+1}H", data, end)
    refs = struct.unpack_from(f"<{count}H", data, end+2*len(csr))
    require(csr[0] == 0 and csr[-1] == count, "incorrect bin bounds")
    bins = []
    for a, b in zip(csr, csr[1:]):
        require(0 <= b-a <= 19 and all(i < nt for i in refs[a:b]), "invalid bin")
        stats["peak"] = max(stats["peak"], b-a)
        bins.append(set(refs[a:b]))
    cells = [tuple(pts[i] for i in ids) for ids in tris]
    coverage(extent, blocks, cells)
    for i, cell in enumerate(cells):
        expected = []
        for k, (lo, hi) in enumerate(extent):
            buckets = [min(n-1, (p[k]-lo)*n//(hi-lo)) for p in cell]
            expected.append(range(min(buckets), max(buckets)+1))
        require(all(i in bins[a*n+b] for a, b in product(*expected)), "incomplete bin")
    stars = defaultdict(list)
    for ids, cell in zip(tris, cells):
        for i in ids:
            stars[slots[i]].append(cell)
    stats.update(triangles=nt, vertices=nv, table=len(data))
    return pts, slots, stars, cells


def decode(m, extent, blocks, stats):
    from localmesh_origins import origins
    pts, slots, stars, _ = read_cells(m, extent, blocks, stats)
    uv = [tuple(F(float(v)) for v in row) for row in origins(m, local=True)]
    require(len(uv) == len(pts) and slots == m.slots and pts == m.sites, "route mismatch")
    require(all(all(l < p[k] < h for k, (l, h) in enumerate(extent)) and
                not any(all(l <= p[k] <= h for k, (l, h) in enumerate(b)) for b in blocks)
                for p in uv), "origin outside exposed domain")
    escapes = sum(abs(a-b) > 127 for p, q in zip(pts, uv) for a, b in
                  zip(*(struct.unpack("<II", struct.pack("<ff", *r)) for r in (p, q))))
    stats.update(uv=2*len(pts)+4*escapes, shifted=sum(a != b for a, b in zip(pts, uv)))
    return dict(zip(pts, slots)), dict(zip(slots, uv)), stars


def blocked(a, b, blocks):
    for rect in blocks:
        ts = {F(0), F(1)}
        for i, limits in enumerate(rect):
            if a[i] == b[i]:
                continue
            for c in limits:
                t = (c-a[i])/(b[i]-a[i])
                if 0 < t < 1:
                    ts.add(t)
        ordered = sorted(ts)
        for start, end in zip(ordered, ordered[1:]):
            t = (start+end)/2
            if all(lo < (1-t)*a[k]+t*b[k] < hi for k, (lo, hi) in enumerate(rect)):
                return True
    return False


def lighting(paths):
    for path in paths:
        data = {}
        if path.suffix == ".zip":
            with zipfile.ZipFile(path) as archive:
                name, = (p for p in archive.namelist() if p.endswith(".jsonl"))
                raw = archive.read(name)
        else:
            raw = path.read_bytes()
        for row in map(json.loads, raw.splitlines()):
            key = row["Key"]
            light = np.array(row["Light"], np.float32)
            require(key not in data and light.shape == (6228, 3) and
                    np.isfinite(light).all() and light.min() >= 0, "invalid light")
            data[key] = light
        yield data


def owner_map(levels, meshes):
    mapping = np.repeat(np.arange(len(levels)), [(n+1)*(n+2)//2 for n in levels])
    mapping[np.isin(mapping//2*2, list(meshes))] = -2
    for f, m in meshes.items():
        mapping[m.slots] = f
    return mapping


def compare_original(scene, field, opened, meshes, pairs, lamps):
    import localmesh
    baseline, joined = lamps
    finite = localmesh.charts(scene, field, opened, True, medial=True, snap=True, flip=True)
    levels = base64.b64decode(field["Levels"])
    owners = owner_map(levels, meshes)
    old = owner_map(levels, finite)
    excluded = np.unique(owners[np.asarray(pairs).ravel()]//12)
    for f, m in finite.items():
        require(f//12 in excluded or meshes[f].table == m.table, "unrelated chart changed")
    mask = (owners >= 0) & ~np.isin(owners//12, excluded)
    require(np.array_equal(owners[mask], old[mask]), "unrelated owners moved")
    require(baseline.keys() == joined.keys() and len(joined) == 19, "missing controls")
    for key in joined:
        if opened != (key == 1041):
            continue
        require(all(np.array_equal(joined[key][a], joined[key][b]) for a, b in pairs),
                "publication failed")
        delta = abs(joined[key].astype(float)-baseline[key]).max(1)
        index = np.argmax(delta*mask)
        print("finite control", key, "changed", np.count_nonzero(delta),
              "outside joined objects", np.count_nonzero(delta[mask]), "/", mask.sum(),
              "max", (delta*mask)[index], "slot", index, "face", owners[index])
        require(bool(delta[mask].max()) == (key not in (325, 328, 360)),
                "changed negative control")


def check(scene, field, opened, sdk, expected, folder, lamps):
    import local_joint
    meshes = local_joint.charts(scene, field, opened)
    pairs = local_joint.pairs(meshes)
    levels = base64.b64decode(field["Levels"])
    stats = Counter(table=4*138, sites=6228)
    reserved = set()
    offset = 0
    for face, n in enumerate(levels):
        size = (n+1)*(n+2)//2
        if face//2*2 not in meshes:
            reserved.update(range(offset, offset+size))
        else:
            stats["sites"] -= size
        offset += size
    require(offset == 6228, "unexpected slot count")
    rows = [(-1 if i in reserved else -2, 0, 0, 0) for i in range(offset)]
    directory = bytearray(4*138)
    lookup, positions, stars = {}, {}, {}
    for f, m in sorted(meshes.items()):
        extent, blocks = domain(sdk, f, True)
        lookup[f], origins, support = decode(m, extent, blocks, stats)
        struct.pack_into("<I", directory, 2*f, len(directory))
        directory.extend(m.table)
        axis = f%12//4
        for slot, p in origins.items():
            xyz = [sdk[f//12][axis][f//2%2], *p]
            rows[slot] = (f, *xyz[-axis:], *xyz[:-axis])
        require(not reserved.intersection(origins) and len(origins) == len(m.sites)
                and all(0 <= x < 6228 for x in origins), "slot collision")
        reserved.update(origins)
        positions.update(origins)
        stars.update(support)
    require(len(reserved) == stats["sites"]+stats["vertices"] <= 6228, "site budget")
    total = stats["table"]+stats["uv"]+32+10*len(pairs)
    print("geometry", stats, "used", len(reserved), "total", total)
    require(total <= 65536, "storage ceiling")
    payload = (directory, b"".join(struct.pack("<hfff", *row) for row in rows),
               b"".join(struct.pack("<HH", *pair) for pair in pairs))
    digest = w.digest(struct.pack("<III", *map(len, payload))+b"".join(payload))
    print("payload", digest)
    require(digest == ("c2cf6d8c60e86346a701c071539bafc177186f3144761b892614dfcd165fd5a5" if opened else
                       "d4d0c9856c52a400f977a8b0e86ca61275f41d602853c55213a31bb18fdf4f3c"),
            "verified geometry changed")
    if folder:
        for ext, target in zip(("bin", "rows", "pairs"), payload):
            require((folder/f"{str(opened).lower()}.{ext}").read_bytes() == target,
                    f"changed stored layout {ext}")
    claimed = {tuple(sorted(row)) for row in pairs}
    require(len({x for row in pairs for x in row}) == 2*len(pairs), "multiple partners")
    omitted = set()
    for (a, b, k), intervals in expected.items():
        if a not in meshes or b not in meshes:
            omitted.add((a, b, k))
            print("unsupported", a, b)
            continue
        for lo, hi in intervals:
            traces = []
            for f, side in ((a, 1), (b, 0)):
                extent, _ = domain(sdk, f, True)
                edge = extent[k][side]
                trace = {p[1-k]: slot for p, slot in lookup[f].items()
                         if p[k] == edge and lo <= p[1-k] <= hi}
                require(lo in trace and hi in trace, "missing interval endpoint")
                for u, v in zip(sorted(trace), sorted(trace)[1:]):
                    p, q = trace[u], trace[v]
                    require(len(set(stars[p]) & set(stars[q])) == 1, "broken trace edge")
                traces.append(trace)
            left, right = traces
            require(left.keys() == right.keys(), "different traces")
            for z in sorted(left):
                src, dest = left[z], right[z]
                row = tuple(sorted((src, dest)))
                require(row in claimed, "unpaired knot")
                claimed.remove(row)
                require(positions[src] != positions[dest] and
                        not blocked(positions[src], positions[dest], domain(sdk, a, True)[1]),
                        "unverified direct path")
                for f, local, other in ((a, src, dest), (b, dest, src)):
                    for cell in stars[local]:
                        for slot in (local, other):
                            hull = (*cell, positions[slot])
                            for lift in (True, False):
                                _, blocks = domain(sdk, f, lift)
                                require(not any(cuts_hull(hull, box) for box in blocks),
                                        f"blocked {f} slot {slot} at {float(z)}")
                            stats["foreign" if other == slot else "own"] += 1
            print("supported", a, b, "paired knots", len(left))
    require(not claimed, f"unapproved pairs {claimed}")
    print("swept cells", stats["own"], stats["foreign"])
    if lamps:
        compare_original(scene, field, opened, meshes, pairs, lamps)
    require(len(omitted) == (0 if opened else 4), "changed supported domain")
    if omitted:
        from localmesh_origins import origins
        all_meshes = local_joint.charts(scene, field, opened, include_all=True)
        try:
            local_joint.pairs(all_meshes)
        except (ValueError, AssertionError, RuntimeError):
            pass
        else:
            raise AssertionError("negative control admitted")
        for a, b, k in sorted(omitted):
            count = Counter()
            for f, g in ((a, b), (b, a)):
                m, other = all_meshes[f], all_meshes[g]
                source, blocks = domain(sdk, f, True)
                target, _ = domain(sdk, g, True)
                x = source[k][int(f == a)]
                y = target[k][int(g == a)]
                other_uv = origins(other, local=True)
                remote = {p[1-k]: tuple(map(F, map(float, uv)))
                          for p, uv in zip(other.sites, other_uv) if p[k] == y}
                for i, p in enumerate(m.sites):
                    z = p[1-k]
                    if p[k] != x or not any(l <= z <= r for l, r in expected[a, b, k]):
                        continue
                    for ids in m.cells:
                        if i in ids:
                            hull = [remote[z], *(m.sites[j] for j in ids)]
                            if any(cuts_hull(hull, box) for box in blocks):
                                count[f, float(z)] += 1
            require(count, "unsupported join needs re-evaluation")
            print("rejected", a, b, "blocked stars", count)


def old_surface(f, finite, levels, extent):
    """Recover every old incident origin and triangle, including the quad diagonal."""
    if f in finite:
        from localmesh_origins import origins
        m = finite[f]
        uv = [tuple(map(F, map(float, p))) for p in origins(m, local=True)]
        return ({p: [slot] for p, slot in zip(m.sites, m.slots)}, dict(zip(m.slots, uv)),
                {frozenset(m.sites[i] for i in ids) for ids in m.cells})
    n = levels[f]
    require(n < 7 and n == levels[f+1], "regular padding or unequal levels")
    base = sum((i+1)*(i+2)//2 for i in levels[:f])
    pts, origins, cells = defaultdict(list), {}, set()
    (l, r), (s, t) = extent
    if not f & 2:
        l, r = r, l
    for other in (False, True):
        corners = [(l, s), (r, t), (l, t)] if other else [(l, s), (r, s), (r, t)]
        a, b, c = np.array(corners, np.float32)
        grid = {}
        for i in range(n+1):
            for j in range(n+1-i):
                u, v = (i, i+j) if other else (i+j, j)
                p = grid[i, j] = tuple(F(float(np.float32(x))) for x in
                                       (l+(r-l)*u/n, s+(t-s)*v/n))
                x, y, d = np.float32([i, j, n])
                if not min(i, j, n-i-j):
                    x, y, d = np.float32([x+.01, y+.01, d+.03])
                origins[base] = tuple(map(F, map(float, a+(b-a)*(x/d)+(c-a)*(y/d))))
                pts[p].append(base)
                base += 1
        for i in range(n):
            for j in range(n-i):
                for last in ((i, j), (i+1, j+1)):
                    if last in grid:
                        cells.add(frozenset((grid[i+1, j], grid[i, j+1], grid[last])))
    return pts, origins, cells


def bracket(source, k, edge, z):
    axis = {p[1-k]: ids for p, ids in source.items() if p[k] == edge}
    a, b = max(u for u in axis if u <= z), min(v for v in axis if v >= z)
    weight = (z-a)/(b-a) if a != b else F(0)
    return axis[a], axis[b], weight


def valid_taps(taps, spec):
    i, j, weight = taps
    left, right, target = spec
    if left == right:
        return i == j and i in left and weight == 0
    return (i in left and j in right and np.float32(weight) == np.float32(target) or
            j in left and i in right and np.float32(weight) == np.float32(1-target))


def display_files(folder, opened, finite, display):
    def read(ext):
        return (folder/f"{str(opened).lower()}.{ext}").read_bytes()
    import localmesh
    before = localmesh.directory(finite)
    payload = localmesh.directory(display)
    require(w.digest(payload) == ("7666fe0371bc723cdddf8d4ba172ffd128d61c31d637642ddb143dcdeb80845b" if opened else
                                  "7c1ccbd9bab567d11fc942761ff536ebe16953fb9c8f415215c8b3b2e4c1bf56"),
            "display directory changed")
    require(read("key").hex() == ("404837066e2943caeb7710988d49a5e83c9d55bc842820ba6209b644a12eb4aa" if opened else
                                  "807018d2e6cea7ae45a8bd7a973e1e71f2509dd476006791c4f281fd7a8c129d"),
            "geometry identity changed")
    records = b"".join(struct.pack("<5Hff", *row) for row in display.rows)
    require(before == read("bin") and payload == read("display") and records == read("map"),
            "stored display inputs changed")
    rows, patch = read("rows"), read("patch")
    require(w.digest(rows) == ("13f8ade6b18f2536840c24073d25f56d3fda211722d44c3de92eb692294ab69c" if opened else
                               "e1b86f22f9986e2573f0ce1f8554bc9ad667dcecf9e523481691041441be5986"),
            "changed finite transport origins")
    restored = bytearray()
    require(struct.unpack_from("<H", patch)[0] == len(payload), "wrong destination size")
    pos = 2
    while pos < len(patch):
        offset, n = struct.unpack_from("<HH", patch, pos)
        pos += 4
        if offset == 65535:
            piece = patch[pos:pos+n]
            pos += n
        else:
            piece = before[offset:offset+n]
        require(n > 0 and len(piece) == n, "invalid patch span")
        restored.extend(piece)
    require(restored == payload, "incorrect display reconstruction")
    uv_bytes = 0
    for face, m in finite.items():
        axis = face%12//4
        for i, slot in enumerate(m.slots):
            f, *xyz = struct.unpack_from("<hIII", rows, 14*slot)
            require(face == f, "unexpected packed owner")
            for k, start in enumerate(struct.unpack_from("<II", m.table, 24+12*i)):
                uv_bytes += 1 if abs(xyz[(axis+k+1)%3]-start) <= 127 else 5
    total = len(before)+uv_bytes+len(patch)+len(records)+32+16
    require(total <= 65536, "display geometry exceeded cap")
    print("stored", len(before), uv_bytes, len(patch), len(records), "total", total)


def display_light(lamps, opened, pub, twins):
    old, current = lamps
    require(old.keys() == current.keys() and len(old) == 19, "missing display pose")
    for k, data in old.items():
        if opened != (k == 1041):
            continue
        for i, j in twins:
            require(np.array_equal(data[i], data[j]), f"different diagonal values at {k}")
        expected = data.copy()
        for dst, pair in pub.items():
            def interp(spec):
                i, j, t = spec
                t = np.float32(t)
                return data[i]*(np.float32(1)-t)+data[j]*t
            expected[dst] = (interp(pair[0])+interp(pair[1]))*np.float32(.5)
        mismatch = np.flatnonzero(np.any(current[k].view(np.uint32) != expected.view(np.uint32), axis=1))
        require(not len(mismatch), f"unexpected displayed values at {k} slots {mismatch}")
        count = np.count_nonzero(np.any(data != current[k], axis=1))
        print("display key", k, "changed", count, "outside", len(mismatch))


def display_images(scene, opened, display, pub, roots):
    """Locate changed RGB pixels on the nominal physical surfaces."""
    import cv2
    from borrow import project
    cv2.setNumThreads(1)
    order, _, raw, _ = boxes(scene, opened)
    placed = np.array(raw, np.float32).transpose(0, 2, 1)
    center = (placed[:, 0].min(0)+placed[:, 1].max(0))*np.float32(.5)
    exposed = {}
    for f, m in display.items():
        triangles = [tuple(m.sites[j] for j in tri) for tri in m.cells
                     if any(m.slots[i] in pub for i in tri)]
        if triangles:
            exposed[f] = np.asarray(triangles, float)
    route = "door" if opened else "tour"

    def covered(t, pixels):
        ok = np.zeros(len(pixels), bool)
        for start in range(0, len(ok), 4096):
            p, obj, axis, sign = project(scene, placed.astype(float), route, t, pixels[start:start+4096])
            face = 12*obj+4*axis+2*(sign > 0)
            for f in np.unique(face):
                if f not in exposed:
                    continue
                uv = [(f//4+1)%3, (f//4+2)%3]
                ids = np.flatnonzero(face == f)
                points = (p[ids]-center)[:, uv].T
                for tri in exposed[f]:
                    ok[start+ids] |= np.logical_and.reduce(
                        [cross(a, b, points) >= 0 for a, b in edges(tri)])
        return ok

    for mode in ("off", "shared", "shared-indirect"):
        stats = Counter()
        worst = []
        for tick in range(10, 161 if opened else 373):
            names = [root/route/mode/f"{tick:03}.png" for root in roots]
            raw = [p.read_bytes() for p in names]
            if raw[0] == raw[1]:
                stats["identical"] += 1
                continue
            require(mode != "off", "off changed")
            before, after = (cv2.imdecode(np.frombuffer(data, np.uint8), 1) for data in raw)
            require(before.shape == after.shape == (720, 1280, 3), "bad image")
            b, g, r = cv2.split(cv2.absdiff(before, after))
            diff = cv2.max(cv2.max(r, g), b)
            if not opened:
                for frame, x, y in ((10, 762, 0), (10, 489, 72), (294, 938, 2)):
                    if tick == frame:
                        print("seam", mode, tick, x, y, "before/after",
                              [int(abs(im[y, x].astype(int)-im[y, x+1]).max()) for im in (before, after)])
            y, x = np.nonzero(diff)
            pixels = np.column_stack((x, y))
            outside = ~covered(tick, pixels)
            stats.update(changed=len(x), outside=outside.sum().item())
            stats["peak"] = max(stats["peak"], int(diff.max()))
            if outside.any():
                remaining = pixels[outside]
                values = diff[y[outside], x[outside]]
                stats["outside_max"] = max(stats["outside_max"], int(values.max()))
                probes = np.array(list(product((-1, 1), repeat=2)))/32
                near = covered(tick, (remaining[:, None]+probes).reshape(-1, 2)).reshape(-1, 4).any(1)
                stats.update(near=int(near.sum()), stable=int((~near).sum()))
                if not near.all():
                    index = np.argmax(values*(~near))
                    worst.append((int(values[index]), tick, *map(int, remaining[index])))
        print("comparison", route, mode, stats, sorted(worst, reverse=True)[:4], flush=True)


def check_display(scene, field, opened, sdk, expected, folder, lamps, roots):
    import local_display
    import localmesh
    finite = localmesh.charts(scene, field, opened, True, medial=True, snap=True, flip=True)
    display = local_display.charts(scene, field, opened)
    levels = base64.b64decode(field["Levels"])
    owners = owner_map(levels, finite)
    pub = {dst: ((a, b, u), (c, d, v)) for dst, a, b, c, d, u, v in display.rows}
    require(len(pub) == len(display.rows) and all(0 <= k < 6228 and owners[k] == -2 for k in pub),
            "active publication destination")
    for a, b in pub.values():
        require(all(0 <= i < 6228 and owners[i] >= 0 for i in (*a[:2], *b[:2])), "invalid source")
    expected = {key: spans for key, spans in expected.items() if key[0] not in (136, 138)}
    changed = {f for a, b, _ in expected for f in (a, b)}
    require(set(display) == changed | set(finite), "wrong display face set")
    old, lookup, stars, origins, twins = {}, {}, {}, {}, []
    stats = Counter(table=4*138)
    for face, m in display.items():
        extent, blocks = domain(sdk, face, True)
        pts, slots, support, cells = read_cells(m, extent, blocks, stats)
        if face not in changed:
            require(m.table == finite[face].table, "unrelated chart changed")
            continue
        require(len(set(pts)) == len(pts) and len(set(slots)) == len(slots), "ambiguous display")
        source, uv, original = old_surface(face, finite, levels, extent)
        lookup[face] = dict(zip(pts, slots))
        old[face], stars[face] = source, support
        twins.extend(ids for ids in source.values() if len(ids) > 1)
        origins.update(uv)
        require(source.keys() <= set(pts), "lost finite vertex")
        for p, slot in zip(pts, slots):
            require(slot in pub or slot in source[p], "moved active sample")
        for cell in cells:
            stats["affected"] += int(any(lookup[face][p] in pub for p in cell))
            if frozenset(cell) in original:
                stats["identical"] += 1
                continue
            # A boundary split can only introduce new vertices on an
            # original edge. All children must stay within one parent.
            require(any(p not in source and lookup[face][p] in pub for p in cell),
                    "changed interior diagonal")
            def inside(parent):
                return all(cross(a, b, c)*cross(a, b, p) >= 0
                           for a, b in edges(parent) for c in parent if c != a and c != b for p in cell)
            require(any(inside(tuple(parent)) for parent in original if set(cell) & parent),
                    "triangle escaped its parent")
            stats["split"] += 1
    matched = set()
    for (a, b, k), spans in expected.items():
        edge_a, edge_b = (domain(sdk, f, True)[0][k][s] for f, s in ((a, 1), (b, 0)))
        for lo, hi in spans:
            def trace(face, edge):
                return {p[1-k]: slot for p, slot in lookup[face].items()
                        if p[k] == edge and lo <= p[1-k] <= hi}
            line = trace(a, edge_a)
            require(line == trace(b, edge_b) and lo in line and hi in line, "unequal trace")
            for x, y in zip(sorted(line), sorted(line)[1:]):
                for f in (a, b):
                    require(len(set(stars[f][line[x]]) & set(stars[f][line[y]])) == 1,
                            "broken display segment")
            for z, dst in line.items():
                require(dst in pub and dst not in matched, "nonunique display knot")
                matched.add(dst)
                sa, sb = bracket(old[a], k, edge_a, z), bracket(old[b], k, edge_b, z)
                require(any(valid_taps(one, sa) and valid_taps(two, sb)
                            for one, two in (pub[dst], pub[dst][::-1])), "wrong knot interpolation")
                taps = {i for ids in (*sa[:2], *sb[:2]) for i in ids}
                for lift in (False, True):
                    blocks = domain(sdk, a, lift)[1]
                    for i, j in combinations(taps, 2):
                        require(origins[i] != origins[j] and not blocked(origins[i], origins[j], blocks),
                                "ambiguous or blocked source pair")
                    for cell, slot in product(stars[a][dst]+stars[b][dst], taps):
                        require(not any(cuts_hull((*cell, origins[slot]), box) for box in blocks),
                                "blocked source in display triangle")
                        stats["sweeps"] += int(lift)
    require(matched == pub.keys(), "unvalidated display modification")
    for f in changed:
        for p, slot in lookup[f].items():
            if slot in pub:
                require(sum(slot in lookup[g].values() for g in changed) == 2, "extra slot use")
    print("display", len(pub), stats)
    if folder:
        display_files(folder, opened, finite, display)
    if lamps:
        display_light(lamps, opened, pub, twins)
    if roots:
        display_images(scene, opened, display, pub, roots)


def controls():
    zero, one, thin = F(0), F(1), F(1, 1000)
    box = ((zero, thin), (zero, one))
    cell = ((-one, zero), (zero, zero), (zero, one))
    require(not cuts_hull((*cell, (-thin, one)), box), "tangency rejected")
    require(cuts_hull((*cell, (2*thin, one)), box), "1 mm divider leaked")
    require(blocked((-thin, one/2), (2*thin, one/2), [box]), "divider path missed")
    # A pair of samples can see each other just beyond the end of the wall.
    # The remote sample cannot see all points of the neighboring triangle.
    require(cuts_hull((*cell, (thin, one+thin)), box), "terminal wedge missed")
    require(not blocked((-thin, one+thin), (thin, one+thin), [box]), "clear path rejected")
    unit = ((zero, one), (zero, one))
    tri = ((zero, zero), (one, zero), (one, one))
    coverage(unit, [], [tri, ((zero, zero), (one, one), (zero, one))])
    try:
        coverage(unit, [], [tri, tri])
    except (ValueError, AssertionError, RuntimeError):
        pass
    else:
        raise AssertionError("equal-area gap and overlap accepted")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--domains", action="store_true")
    parser.add_argument("--display", action="store_true")
    parser.add_argument("--assets", type=Path)
    parser.add_argument("--lights", nargs=2, type=Path, metavar=("FINITE", "CANDIDATE"))
    parser.add_argument("--images", nargs=2, type=Path, metavar=("FINITE", "DISPLAY"))
    args = parser.parse_args()
    if args.images and not args.display:
        parser.error("--images requires --display")
    controls()
    with zipfile.ZipFile(w.INPUT) as z:
        scene = json.loads(z.read("Gallery.json"))
    with zipfile.ZipFile(w.P1/"resume-contacts.zip") as z:
        fields = {row["Key"]: row for row in map(json.loads, z.read("fields.jsonl").splitlines())}
    lamps = tuple(lighting(args.lights or []))
    for opened in (False, True):
        print("open" if opened else "sealed")
        sdk, expected = joints(scene, opened)
        if not args.domains:
            field = fields[1041 if opened else 1010]
            if args.display:
                check_display(scene, field, opened, sdk, expected, args.assets, lamps, args.images)
            else:
                check(scene, field, opened, sdk, expected, args.assets, lamps)


if __name__ == "__main__":
    main()
