"""Gallery CPU geometry screen for shared, partially exposed coplanar edges."""
import base64
from collections import Counter, defaultdict
from dataclasses import dataclass, replace
from fractions import Fraction as F
from itertools import combinations, product

import cuts
import localmesh as lm
from localmesh_origins import origins
from walks import np, require


@dataclass(frozen=True)
class Joint:
    # The lower chart ends at its high side and the upper starts at its
    # low side. Across is a local UV axis. Knots vary on the other axis.
    lower: int
    upper: int
    across: int
    values: tuple

    def points(self):
        for side, face in ((1, self.lower), (0, self.upper)):
            yield face, side

    def uv(self, domain, side, value):
        edge = domain[self.across][side]
        return (value, edge) if self.across else (edge, value)


class Charts(dict):
    """Same face-number mapping as localmesh.charts, with publication certificates."""


def pairs(meshes):
    """Return sorted, disjoint transport slot pairs for post-solve publication."""
    require(isinstance(meshes, Charts) and meshes.approved, "uncertified joint geometry")
    return list(meshes.links)


def intervals(a, b, across):
    """Intersect the exposed parts of the two opposing chart boundaries."""
    t = 1-across
    lo, hi = max(a[t][0], b[t][0]), min(a[t][1], b[t][1])
    if hi <= lo:
        return []
    blockers = [r[t] for domain, side in ((a, 1), (b, 0)) for r in domain[2]
                if r[across][side] == domain[across][side]]
    result = []
    for x, y in sorted(blockers):
        if y <= lo or x >= hi:
            continue
        if x > lo:
            result.append((lo, x))
        lo = max(lo, y)
    if lo < hi:
        result.append((lo, hi))
    return result


def candidates(scene, field, opened, boxes):
    authored = cuts.boxes(scene, opened, False)
    levels = base64.b64decode(field["Levels"])
    objects = scene["objects"]
    order = list(dict.fromkeys(o["finish"] for o in objects))
    layout = sorted(range(len(boxes)), key=lambda i: order.index(objects[i]["finish"]))
    # An exact authored pair can overlap slightly after independent vertex
    # and transform conversion. Reject gaps and more than one scene-scale
    # FP32 epsilon of overlap. Keep both actual SDK boundaries.
    error = max(abs(v) for b in boxes for p in b for v in p)/2**23
    for i, j in combinations(range(len(boxes)), 2):
        if objects[i]["finish"] != objects[j]["finish"]:
            continue
        for axis, side, across in product(range(3), range(2), range(2)):
            k = (axis+1+across)%3
            t = 3-axis-k
            if authored[i][side][axis] != authored[j][side][axis]:
                continue
            if max(authored[i][0][t], authored[j][0][t]) >= min(authored[i][1][t], authored[j][1][t]):
                continue
            a, b = sorted((i, j), key=lambda o: authored[o][0][k])
            if authored[a][1][k] != authored[b][0][k]:
                continue
            sign = 2*side-1
            exact = [cuts.footprints(authored, o, axis, sign, False) for o in (a, b)]
            visible = intervals(*exact, across)
            if not visible:
                continue
            require(boxes[a][side][axis] == boxes[b][side][axis] and
                    0 <= boxes[a][1][k]-boxes[b][0][k] <= error, "unconfirmed SDK adjacency")
            domains = [cuts.footprints(boxes, o, axis, sign, True) for o in (a, b)]
            exposed = intervals(*domains, across)
            require(len(exposed) == len(visible), "SDK and authored exposure disagree")
            faces = [12*layout.index(o)+4*axis+2*side for o in (a, b)]
            for (lo, hi), (left, right) in zip(exposed, visible):
                shift = (min(bx[0][t] for bx in authored)+max(bx[1][t] for bx in authored))/2
                require(max(abs(lo+shift-left), abs(hi+shift-right)) <= 2*error, "unverified shared span")
                values = {lo, hi}
                for face, domain, edge in zip(faces, domains, (1, 0)):
                    sites = lm.boundary(domain, levels[face], lm.fp32, True, relocations={})[0]
                    values.update(p[1-across] for p in sites
                                  if p[across] == domain[across][edge] and lo < p[1-across] < hi)
                yield Joint(*faces, across, tuple(sorted(values)))


def build(scene, field, opened, previous, boxes, joins):
    constraints = defaultdict(set)
    for join in joins:
        for face, side in join.points():
            axis = face%12//4
            # Only the chart bounds are needed for the across coordinate.
            box = boxes[previous.owners[face//12]]
            bounds = tuple((box[0][k], box[1][k]) for k in ((axis+1)%3, (axis+2)%3))
            constraints[face].update(join.uv(bounds, side, t) for t in join.values)
    meshes = Charts(lm.charts(scene, field, opened, True, medial=True, snap=True, flip=True,
                              constraints=constraints, previous=previous))
    for face, m in previous.items():
        if face not in constraints:
            require(m.table == meshes[face].table, "unrelated mesh changed")
    return meshes


def projections(m, boxes):
    """All lifted-plane footprints, deliberately not clipped to this chart."""
    axis = m.axis
    plane = boxes[m.owner][m.side][axis]
    lift = lm.fp32(max(1e-6, float(abs(plane))*2**-19))
    h = lm.fp32(plane+(2*m.side-1)*lift)
    uv = (axis+1)%3, (axis+2)%3
    return [tuple((lo[k], hi[k]) for k in uv) for lo, hi in boxes if lo[axis] < h < hi[axis]]


def clear(m, index, q, blockers):
    # Every point of every incident triangle being shaded must see both
    # origins. Certify the extra area swept by joining q to each cell edge.
    if any(all(lo <= x <= hi for x, (lo, hi) in zip(q, r)) for r in blockers):
        return False
    for cell in m.cells:
        if index not in cell:
            continue
        for i, j in zip(cell, (*cell[1:], cell[0])):
            a, b = m.sites[i], m.sites[j]
            orientation = lm.determinant(a, b, q)
            if not orientation:
                continue
            if orientation < 0:
                a, b = b, a
            if any(lm.overlap(a, b, q, r) for r in blockers):
                return False
    return True


def unobstructed(a, b, blockers):
    for rect in blockers:
        first, end = F(0), F(1)
        for x, y, (lo, hi) in zip(a, b, rect):
            if x == y:
                if not lo < x < hi:
                    end = -1
                    break
                continue
            l, r = sorted(((lo-x)/(y-x), (hi-x)/(y-x)))
            first, end = max(first, l), min(end, r)
        if first < end:
            return False
    return True


def certify(meshes, joins, boxes):
    uv = {face: [tuple(map(lm.fp32, q)) for q in origins(meshes[face], local=True)]
          for face in {face for j in joins for face, _ in j.points()}}
    failed, pairs = {}, []
    for join in joins:
        left, right = meshes[join.lower], meshes[join.upper]
        blockers = projections(left, boxes)
        require(left.axis == right.axis and left.side == right.side and
                blockers == projections(right, boxes), "incompatible projected solids")
        hits = []
        for face, side in join.points():
            m = meshes[face]
            k = join.across
            actual = sorted(p[1-k] for p in m.sites if p[k] == m.domain[k][side]
                            and join.values[0] <= p[1-k] <= join.values[-1])
            require(tuple(actual) == join.values, "nonconforming knot sequence")
        for value in join.values:
            ids, points, slots = [], [], []
            for face, side in join.points():
                m = meshes[face]
                p = join.uv(m.domain, side, value)
                require(m.sites.count(p) == 1, "ambiguous edge vertex")
                i = m.sites.index(p)
                ids.append(i)
                points.append(uv[face][i])
                slots.append(m.slots[i])
            valid = (points[0] != points[1] and unobstructed(*points, blockers)
                     and all(clear(m, i, q, blockers) for m, i in zip((left, right), ids) for q in points))
            if not valid:
                failed.setdefault(join, []).append(value)
            hits.append(tuple(sorted(slots)))
        if join not in failed:
            pairs.extend(hits)
    require(len({k for pair in pairs for k in pair}) == 2*len(pairs), "non-disjoint publication")
    return failed, sorted(pairs)


def usage(meshes):
    # Independently size the SDK stream. Every bit-pattern delta occupies
    # one signed byte, except the -128 escape followed by a full FP32.
    result = Counter(table=len(lm.directory(meshes)), active=6228, key=32,
                     immutable_pairs=4*len(meshes.links), retained_pairs=6*len(meshes.links))
    for m in meshes.values():
        p = np.asarray(m.sites, np.float32)
        uv = origins(m, local=True)
        delta = uv.view(np.uint32).astype(np.int64)-p.view(np.uint32).astype(np.int64)
        escapes = int((abs(delta) > 127).sum())
        result.update(active=len(m.sites)-m.stats["original"], sites=len(m.sites),
                      escapes=escapes, uv=delta.size+4*escapes)
    result["bytes"] = sum(result[k] for k in ("key", "table", "uv", "immutable_pairs", "retained_pairs"))
    result["rays"] = 168*result["active"]
    result["bin"] = max(m.worst for m in meshes.values())
    return result


def charts(scene, field, opened, *, include_all=False):
    """Only complete two-way verified intervals may change the field topology."""
    boxes = cuts.boxes(scene, opened, True)
    previous = Charts(lm.charts(scene, field, opened, True, medial=True, snap=True, flip=True))
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    previous.owners = sorted(range(len(boxes)), key=lambda i: order.index(scene["objects"][i]["finish"]))
    joins = list(candidates(scene, field, opened, boxes))
    meshes = build(scene, field, opened, previous, boxes, joins)
    failed, links = certify(meshes, joins, boxes)
    if failed and not include_all:
        joins = [j for j in joins if j not in failed]
        meshes = build(scene, field, opened, previous, boxes, joins)
        remaining, links = certify(meshes, joins, boxes)
        require(not remaining, "changed support after rejection")
    meshes.approved = not include_all
    meshes.joints, meshes.rejected, meshes.links = joins, failed, links
    if meshes.approved:
        old = 6228+sum(len(m.sites)-m.stats["original"] for m in previous.values())
        cost = usage(meshes)
        require(cost["active"] <= old <= 6228 and cost["bytes"] <= 65536 and cost["bin"] <= 19,
                "joint admission budget")
    return meshes


def split_test(scene, field):
    """Negative control. Leave every rejected interval out of the candidate."""
    diagnostic = charts(scene, field, False, include_all=True)
    boxes = cuts.boxes(scene, False, True)
    require(len(diagnostic.rejected) == 4, "missing blocked end controls")
    trimmed = []
    for joint, unsupported in diagnostic.rejected.items():
        require(len(unsupported) == 1 and unsupported[0] in (joint.values[0], joint.values[-1]),
                "unexpected extent of obstruction")
        trimmed.append(replace(joint, values=tuple(x for x in joint.values if x not in unsupported)))
    failed, links = certify(diagnostic, trimmed, boxes)
    require(not failed and len(links) == 16, "unpaired endpoint failed to isolate continuing edge")
    earlier = Charts(lm.charts(scene, field, False, True, True, True, True))
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    earlier.owners = sorted(range(len(boxes)), key=lambda i: order.index(scene["objects"][i]["finish"]))
    shortened = build(scene, field, False, earlier, boxes, trimmed)
    failed, links = certify(shortened, trimmed, boxes)
    require(len(failed) == 4 and not links, "dropping endpoint should expose next knot to blocker")
    print("PASS 4 blocked endpoints. Holding them as unpaired splits certifies 16 other knots.")
    print("Removing the endpoint constraints exposes all 4 following knots to the same obstruction.")


def check_knots(meshes):
    """Prove exact coefficients on paired traces, independent of their colors."""
    links = dict(pairs(meshes))
    links.update({second: first for first, second in pairs(meshes)})
    checks = 0
    for joint in meshes.joints:
        lo, hi = joint.values[0], joint.values[-1]
        samples = set(joint.values)
        samples.update(a+(b-a)*i/8 for a, b in zip(joint.values, joint.values[1:]) for i in range(1, 8))
        for value in samples:
            limits = []
            for face, side in joint.points():
                m = meshes[face]
                cell, weights = m.locate(joint.uv(m.domain, side, value), exact=True)
                require(sum(weights) == 1 and min(weights) >= 0, "invalid trace weights")
                limits.append({m.slots[i]: v for i, v in zip(cell, weights) if v})
            require({links[i]: v for i, v in limits[0].items()} == limits[1], "unequal edge traces")
            checks += 1
        print("pair", joint.lower, joint.upper, "knots", len(joint.values), "length", float(hi-lo))
    return checks


def main():
    # A 1 mm occluder interrupting an otherwise common edge must split
    # both domains even if it appears on just one side of the line.
    unit = F(0), F(1)
    wall = F(4995, 10000), F(5005, 10000)
    runs = intervals((unit, unit, [((F(1, 2), F(1)), wall)]), ((F(1), F(2)), unit, []), 0)
    require(runs == [(F(0), wall[0]), (wall[1], F(1))], "joint bridged a thin divider")
    scene, fields = lm.inputs()
    split_test(scene, fields[1010])
    for opened, key in ((False, 1010), (True, 1041)):
        field = fields[key]
        meshes = charts(scene, field, opened)
        print("open" if opened else "sealed", "accepted", len(meshes.joints), "rejected", len(meshes.rejected))
        require(len(meshes.joints) == (5 if opened else 4) and len(pairs(meshes)) == (29 if opened else 24),
                "unexpected coverage")
        lm.check_aliases(scene, field, opened, meshes)
        print("equal knot and interval queries", check_knots(meshes))
        print("coverage", sum((lm.check_lookup(m) for m in meshes.values()), Counter()))
        print("geometry", usage(meshes), "sha256", lm.w.digest(lm.directory(meshes)))


if __name__ == "__main__":
    main()
