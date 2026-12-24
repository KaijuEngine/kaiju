"""Display-only subdivision of Gallery contact edges after finite transport."""
import argparse
from collections import Counter, defaultdict
from contextlib import redirect_stdout
from copy import deepcopy
from itertools import combinations
import io
import json
from pathlib import Path
import runpy
import struct
import zipfile

import cuts
import local_joint as joint
import localmesh as lm
from localmesh_origins import origins
from walks import np, require


class Display(dict):
    """Shader charts. The finite transport charts remain in .transport."""


def regular(scene, boxes, layout, chart, face):
    """Map the actual two regular triangular lattices to one display chart."""
    axis, side = face%12//4, face%4//2
    owner = layout[face//12]
    n = int(chart.levels[face])
    base = sum((int(i)+1)*(int(i)+2) for i in chart.levels[:face:2])
    domain = cuts.footprints(boxes, owner, axis, 2*side-1, True)
    require(not domain[2], "expected unobstructed regular quad")
    m = lm.Mesh(domain, n, base, side)
    m.owner, m.axis, m.side = owner, axis, side
    m.name = scene["objects"][owner]["name"]+"."+"-+"[side]+"xyz"[axis]
    m.slots = [ids[0] for ids in m.aliases]
    local = {slot: i for i, ids in enumerate(m.aliases) for slot in ids}
    m.cells = []
    for tri in chart.tri:
        if tri[0] in local:
            a, b, c = (local[t] for t in tri)
            if lm.determinant(m.sites[a], m.sites[b], m.sites[c]) < 0:
                b, c = c, b
            m.cells.append((a, b, c))
    require(len(m.cells) == 2*n*n, "lost original regular cell")
    return m


def source(m, p):
    """The original trace at p, from a unique vertex or one boundary edge."""
    if p in m.sites:
        require(m.sites.count(p) == 1, "ambiguous joint site")
        i = m.sites.index(p)
        return m.slots[i], m.slots[i], 0.
    edges = []
    for tri in m.cells:
        for i, j in zip(tri, (*tri[1:], tri[0])):
            a, b = m.sites[i], m.sites[j]
            if lm.determinant(a, b, p) == 0:
                k = int(a[0] == b[0])
                t = (p[k]-a[k])/(b[k]-a[k])
                if 0 < t < 1:
                    require(a[1-k] == b[1-k], "not on perimeter")
                    edges.append((m.slots[i], m.slots[j], float(lm.fp32(t))))
    require(len(edges) == 1 and 0 < edges[0][2] < 1, "ambiguous or missing source")
    return edges[0]


def split(old, mapping):
    """Insert boundary vertices in existing cells. Never retriangulate an interior."""
    m = deepcopy(old)
    m.parents = list(range(len(m.cells)))
    for p, dst in mapping.items():
        if p in m.sites:
            i = m.sites.index(p)
            m.slots[i], m.aliases[i] = dst, ()
            continue
        a, b, _ = source(m, p)
        i, j = m.slots.index(a), m.slots.index(b)
        tri, = [cell for cell in m.cells if i in cell and j in cell]
        k = tri[(tri.index(i)+2)%3]
        require(k != j, "perimeter winding")
        index = len(m.sites)
        m.sites.append(p)
        m.aliases.append(())
        m.slots.append(dst)
        position = m.cells.index(tri)
        m.cells[position] = (i, index, k)
        m.parents.append(m.parents[position])
        m.cells.append((index, j, k))
        m.stats.update(sites=1, triangles=1, constraints=1)
    for k in ("table", "refs", "bins"):
        del m.stats[k]
    m.pack()
    buf = bytearray(m.table)
    for i, ids in enumerate(m.aliases):
        if not ids:
            struct.pack_into("<HH", buf, 24+12*i+8, m.slots[i], 65534)
    m.table = bytes(buf)
    return m


def supports(m, chart, cut):
    if cut:
        return {slot: (tuple(map(lm.fp32, p)),)
                for slot, p in zip(m.slots, origins(m, local=True), strict=True)}
    uv = [(m.axis+1)%3, (m.axis+2)%3]
    result = {}
    for ids in m.aliases:
        require({chart.twins[i] for i in ids} == set(ids), "unexpected old diagonal")
        require(all(not chart.buried[i] for i in ids), "buried regular sample")
        result[ids[0]] = tuple(tuple(map(lm.fp32, chart.origins[i, uv])) for i in ids)
    return result


def certify(maps, display, boxes, samples):
    for seam in display.joints:
        left, right = display[seam.lower], display[seam.upper]
        blockers = joint.projections(left, boxes)
        require(left.axis == right.axis and left.side == right.side
                and blockers == joint.projections(right, boxes), "incompatible planes")
        for face, side in seam.points():
            m = display[face]
            k = seam.across
            trace = sorted(p[1-k] for p in m.sites if p[k] == m.domain[k][side]
                           and seam.values[0] <= p[1-k] <= seam.values[-1])
            require(tuple(trace) == seam.values, "nonconforming traces")
        for t in seam.values:
            knots = [(face, seam.uv(display[face].domain, side, t)) for face, side in seam.points()]
            dst, = {maps[face][p] for face, p in knots}
            points = samples[dst]
            require(all(a != b and joint.unobstructed(a, b, blockers) for a, b in combinations(points, 2)),
                    f"ambiguous or blocked source pair at {knots}")
            for face, p in knots:
                m = display[face]
                i = m.sites.index(p)
                require(m.slots[i] == dst and all(joint.clear(m, i, q, blockers) for q in points),
                        f"blocked display support at {face} {p}")


def charts(scene, field, opened):
    """Return display meshes and dormant publication recipes (dst,a,b,c,d,t,u)."""
    boxes = cuts.boxes(scene, opened, True)
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    layout = sorted(range(len(boxes)), key=lambda i: order.index(scene["objects"][i]["finish"]))
    if "Masks" not in field:
        reference = lm.inputs()[1][1041 if opened else 1010]
        require(field["Levels"] == reference["Levels"], "wrong lattice identity")
        field = reference
    with redirect_stdout(io.StringIO()):
        chart = lm.knots.Chart(scene, layout, field, opened)
    transport = lm.charts(scene, field, opened, True, medial=True, snap=True, flip=True)
    display = Display(transport)
    display.transport = transport
    control = joint.charts(scene, field, opened)
    display.joints, display.rejected = control.joints, control.rejected
    spare = {i for m in transport.values() for i in range(m.base, m.base+m.stats["original"])}
    spare.difference_update(slot for m in transport.values() for slot in m.slots)
    require(len(spare) >= sum(len(j.values) for j in display.joints), "insufficient dormant sites")
    free = iter(sorted(spare))
    original = display.original = {}
    samples = {}
    for face in sorted({face for j in display.joints for face, _ in j.points()}):
        m = original[face] = transport.get(face) or regular(scene, boxes, layout, chart, face)
        samples.update(supports(m, chart, face in transport))
    rows, maps = [], defaultdict(dict)
    for seam in display.joints:
        for t in seam.values:
            dst = next(free)
            sides = []
            for face, side in seam.points():
                m = original[face]
                p = seam.uv(m.domain, side, t)
                require(p not in maps[face], "ambiguous joint")
                maps[face][p] = dst
                sides.append(source(m, p))
            (a, b, x), (c, d, y) = sides
            require({a, b}.isdisjoint({c, d}) and dst not in samples, "overlapping display inputs")
            samples[dst] = tuple(q for i in sorted({a, b, c, d}) for q in samples[i])
            rows.append((dst, a, b, c, d, x, y))
    display.rows = tuple(rows)
    for face in original:
        display[face] = split(original[face], maps[face])
    certify(maps, display, boxes, samples)
    require(max(m.worst for m in display.values()) <= 19 and len(lm.directory(display)) <= 65536,
            "excessive display chart cost")
    return display


def check_cells(display):
    """Exact partition by original cell, plus identical indices away from the joint."""
    counts = Counter()
    targets = {row[0] for row in display.rows}
    for face, old in display.original.items():
        m = display[face]
        require(old.sites == m.sites[:len(old.sites)], "old site moved")
        children = defaultdict(list)
        for parent, cell in zip(m.parents, m.cells, strict=True):
            children[parent].append(cell)
        for index, cell in enumerate(old.cells):
            a, b, c = [old.sites[i] for i in cell]
            area = 0
            touched = False
            for sub in children[index]:
                for i in sub:
                    p = m.sites[i]
                    require(min(lm.determinant(u, v, p) for u, v in ((a, b), (b, c), (c, a))) >= 0,
                            "subdivision escaped its parent")
                    if m.slots[i] in targets:
                        touched = True
                    else:
                        require(i in cell and old.slots[i] == m.slots[i], "unexpected new route")
                area += lm.determinant(*(m.sites[i] for i in sub))
            require(area == lm.determinant(a, b, c), "lost parent area")
            if not touched:
                require(children[index] == [cell], "unrelated triangle changed")
            counts["affected" if touched else "untouched"] += 1
            counts["subdivisions"] += len(children[index])-1
    for face, m in display.transport.items():
        require(face in display.original or m.table == display[face].table, "changed finite chart")
    return counts


def check_traces(display):
    checks = 0
    for seam in display.joints:
        points = set(seam.values)
        points.update(a+(b-a)*i/8 for a, b in zip(seam.values, seam.values[1:]) for i in range(1, 8))
        for x in points:
            traces = []
            for face, side in seam.points():
                m = display[face]
                cell, weights = m.locate(seam.uv(m.domain, side, x), exact=True)
                traces.append({m.slots[i]: w for i, w in zip(cell, weights) if w})
            require(traces[0] == traces[1] and sum(traces[0].values()) == 1, "inconsistent seam")
            checks += 1
    return checks


def cost(display):
    """Static charge. Shader upload bytes are separate and transient."""
    base = joint.Charts(display.transport)
    base.links = ()
    usage = joint.usage(base)
    table = lm.directory(display)
    sdk = runpy.run_path(str(lm.w.GAME/"local_incident.py"))
    patch = sdk["display_patch"](lm.directory(base), table)
    records = b"".join(struct.pack("<5Hff", *row) for row in display.rows)
    total = usage["bytes"]+len(patch)+len(records)+16
    require(total <= 65536, "combined immutable and publication bytes")
    print("transport", usage, "display", len(table), "patch", len(patch), "records", len(records),
          "bytes", total, "bin", max(m.worst for m in display.values()), "sha256", lm.w.digest(table))


def replay(meshes, finite, published):
    def load(path):
        fields = {}
        if path.suffix == ".zip":
            with zipfile.ZipFile(path) as archive:
                name, = [f for f in archive.namelist() if f.endswith(".jsonl")]
                data = archive.read(name)
        else:
            data = path.read_bytes()
        print(path.name, "JSONL sha256", lm.w.digest(data))
        for row in map(json.loads, data.splitlines()):
            require(row["Key"] not in fields, "duplicate replay key")
            light = np.asarray(row["Light"], np.float32)
            require(light.shape == (6228, 3) and np.isfinite(light).all() and light.min() >= 0, "bad light")
            fields[row["Key"]] = row["Levels"], light
        return fields
    inputs = load(finite)
    require(inputs.keys() == {1010, 10, 40, 41, 44, 60, 80, 81, 84, 120, 121, 160,
                              221, 325, 328, 360, 361, 372, 1041}, "incomplete replay")
    outputs = load(published) if published else None
    if outputs is not None:
        require(outputs.keys() == inputs.keys(), "incomplete publication")
    for tick, (levels, old) in inputs.items():
        m = meshes[tick == 1041]
        for face, original in m.original.items():
            if face not in m.transport:
                for ids in original.aliases:
                    require(np.array_equal(old[ids[0]], old[ids[-1]]), "unresolved diagonal")
        expected = old.copy()
        def lerp(a, b, t):
            t = np.float32(t)
            return old[a]*(np.float32(1)-t)+old[b]*t
        for dst, a, b, c, d, t, u in m.rows:
            require(not old[dst].any(), "new value would replace published energy")
            expected[dst] = (lerp(a, b, t)+lerp(c, d, u))*np.float32(.5)
        if outputs is not None:
            current, light = outputs[tick]
            require(current == levels, "wrong published levels")
            np.testing.assert_array_equal(expected.view(np.uint32), light.view(np.uint32))
        print("key", tick, "changed dormant", int((expected != old).any(axis=1).sum()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--finite", type=Path, help="optional finite solver JSONL or ZIP")
    parser.add_argument("--published", type=Path, help="actual display JSONL or ZIP, requires --finite")
    args = parser.parse_args()
    require(args.finite or not args.published, "missing finite reference")
    scene, fields = lm.inputs()
    meshes = {}
    for opened, key in ((False, 1010), (True, 1041)):
        m = meshes[opened] = charts(scene, fields[key], opened)
        require(len(m.rows) == (29 if opened else 24), "unexpected joint coverage")
        lm.check_aliases(scene, fields[key], opened, m)
        print("open" if opened else "sealed", "rows", len(m.rows), "equal traces", check_traces(m))
        print("parents", check_cells(m), "coverage", sum((lm.check_lookup(v) for v in m.values()), Counter()))
        cost(m)
    if args.finite:
        replay(meshes, args.finite, args.published)


if __name__ == "__main__":
    main()
