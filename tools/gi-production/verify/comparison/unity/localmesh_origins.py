"""Strictly exterior, cell-visible FP32 trace origins for the SDK box screen."""
from collections import Counter
from fractions import Fraction as F
from itertools import product

import localmesh as lm
from walks import np, require


def exterior(m, p):
    x, y, boxes = m.domain
    return (all(lo < v < hi for v, (lo, hi) in zip(p, (x, y))) and
            not any(all(lo <= v <= hi for v, (lo, hi) in zip(p, r)) for r in boxes))


def visible(m, edges, q):
    # A point joined to a cell sweeps its convex hull with that cell.
    # The cell is already clear. Test each possibly added edge triangle
    # with integer-ratio arithmetic on the final, rounded coordinates.
    for i, j in edges:
        a, b = m.sites[i], m.sites[j]
        area = lm.determinant(a, b, q)
        if not area:
            continue
        if area < 0:
            a, b = b, a
        if any(lm.overlap(a, b, q, box) for box in m.domain[2]):
            return False
    return True


def step(p, displacement):
    q = lm.fp32(p+displacement)
    if q == p and displacement:
        # Nearest rounding can put a one-sided origin back on the blocker.
        target = np.float32(np.inf if displacement > 0 else -np.inf)
        q = lm.fp32(np.nextafter(np.float32(float(p)), target))
    return q


def local_gap(p, rectangle):
    """Nearest positive distance to a finite edge in the step's max norm."""
    # The projection on an infinite supporting line may be far outside the
    # edge. Include the tangential distance to that edge's interval. When
    # p is on a side or corner, keep the other sides of the same rectangle.
    distances = []
    for axis in (0, 1):
        lo, hi = rectangle[1-axis]
        along = max(0, lo-p[1-axis], p[1-axis]-hi)
        for edge in rectangle[axis]:
            gap = max(abs(p[axis]-edge), along)
            if gap:
                distances.append(gap)
    return min(distances)


def choose(m, k, edges, local=False):
    p = m.sites[k]
    if exterior(m, p):
        return p
    x, y, boxes = m.domain
    # Keep the small reference offset where possible. Try all four
    # quadrants then each axis. A one-ULP step can exceed this nominal
    # radius, so certify the rounded geometry before using the candidate.
    if local:
        gaps = [local_gap(p, r) for r in [(x, y), *boxes]]
    else:
        gaps = [abs(v-e) for r in [(x, y), *boxes] for v, span in zip(p, r) for e in span if v != e]
    shortest = min(max(abs(v-u) for v, u in zip(p, m.sites[j])) for i, j in edges if i == k)
    radius = min(min(gaps)/4, shortest/100000)
    for dx, dy in ((1, 1), (-1, 1), (1, -1), (-1, -1), (1, 0), (0, 1), (-1, 0), (0, -1)):
        q = step(p[0], dx*radius), step(p[1], dy*radius)
        if exterior(m, q) and visible(m, edges, q):
            return q
    raise ValueError(f"no common FP32 origin at vertex {k} {p}")


def origins(m, local=False):
    """One FP32 pair per SDK vertex, in m.sites order, or fail closed."""
    x, y, boxes = m.domain
    require(all(lm.fp32(v) == v for pair in [*m.sites, x, y, *(s for b in boxes for s in b)] for v in pair),
            "expected SDK geometry")
    incident = [set() for _ in m.sites]
    for cell in m.cells:
        for k in cell:
            incident[k].update(zip(cell, (*cell[1:], cell[0])))
    out = np.empty((len(m.sites), 2), np.float32)
    for k, edges in enumerate(incident):
        require(edges, "unused vertex")
        out[k] = choose(m, k, edges, local=local)
        q = tuple(F(float(v)) for v in out[k])
        require(exterior(m, q) and visible(m, edges, q), "uncertified FP32 output")
    return out


def check_local():
    unit = F(0), F(1)
    sliver = (F(0), F(1, 2**23)), (F(0), F(1, 8))
    require(local_gap((F(0), F(1)), sliver) == F(7, 8), "remote footprint limited the top corner")
    require(local_gap((F(0), F(0)), sliver) == F(1, 2**23), "incident opposite edge disappeared")
    require(local_gap((F(1, 4), F(0)), (unit, unit)) == F(1, 4), "zero gap at chart boundary")
    mesh = lm.Mesh((unit, unit, [sliver]), 4)
    k = mesh.sites.index((F(0), F(1)))
    before, after = origins(mesh), origins(mesh, local=True)
    plain = lm.Mesh((unit, unit, []), 4)
    target = origins(plain)[plain.sites.index((F(0), F(1)))]
    require(before[k, 0] < after[k, 0] and np.array_equal(after[k], target),
            "remote sliver changed the local inset")
    print("PASS distant sliver and incident boundary distances")


def main():
    check_local()
    unit = (F(0), F(1))
    walls = [((F(i-5, 10000), F(i+5, 10000)), unit) for i in (2000, 8000)]
    for n, medial in product((4, 8), (False, True)):
        mesh = lm.Mesh((unit, unit, walls), n, medial=medial)
        origins(mesh)
        origins(mesh, local=True)
    left, right = (F(0), F(1, 2)), (F(1, 2), F(1))
    split = lm.Mesh((unit, unit, [(left, left), (right, right)]), 4)
    for local in (False, True):
        origins_at_corner = origins(split, local=local)[[p in split.split for p in split.sites]]
        require(origins_at_corner.shape == (2, 2) and
                np.all((origins_at_corner[0]-.5)*(origins_at_corner[1]-.5) < 0), "merged corner origins")
    print("PASS paired 1 mm walls and distinct point-contact origins")
    a, b = F(1, 2), lm.fp32(np.nextafter(np.float32(.5), np.float32(1)))
    # There is no representable FP32 coordinate between these two walls.
    tiny = lm.Mesh((unit, unit, [((F(0), a), unit), ((b, F(1)), unit)]), 4)
    for local in (False, True):
        try:
            origins(tiny, local=local)
        except ValueError as error:
            require("no common FP32 origin" in str(error), "unexpected rejection")
        else:
            raise AssertionError("accepted a gap without a representable interior")
    print("PASS unrepresentable channel rejected")
    scene, fields = lm.inputs()
    for medial, opened in product((False, True), repeat=2):
        meshes = lm.charts(scene, fields[1041 if opened else 1010], opened, True, medial)
        report, data = Counter(), bytearray()
        for m in meshes.values():
            uv = origins(m)
            require(uv.dtype == np.float32 and uv.shape == (len(m.sites), 2), "invalid origin array")
            delta = abs(uv.astype(float)-np.asarray(m.sites, float))
            report.update(total=len(uv), shifted=int(np.any(delta, axis=1).sum()))
            data.extend(uv.astype("<f4").tobytes())
        print("medial", medial, "open", opened, report, "sha256", lm.w.digest(data))


if __name__ == "__main__":
    main()
