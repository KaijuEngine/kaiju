"""Evaluate a display-only nearest exposed replacement. Uses no engine or renderer."""
import argparse
import json
from pathlib import Path
import tempfile
import zipfile

import walks as w
from walks import np, require
import contacts
import continuous as cv
import walks_score
from PIL import Image

WITNESSES = np.array([[1/3]*3, [.98, .01, .01], [.01, .98, .01], [.01, .01, .98]])


def outside(p, boxes):
    return np.concatenate((boxes[:, 0]-p[..., None, :], p[..., None, :]-boxes[:, 1]), axis=-1)


def bits(flags):
    return np.packbits(flags, axis=-1, bitorder="little")[..., 0]


def support(cells, boxes, owners):
    # One bit per outer half-space. At a visible point one or more of
    # those bits must be positive for each foreign convex solid.
    side = outside(cells, boxes)
    low, high = side.min(axis=1), side.max(axis=1)
    foreign = owners[:, None] != np.arange(len(boxes))
    hidden = ((high <= 0).all(axis=2) & (low < 0).all(axis=2) & foreign).any(axis=1)
    sep, exits = bits(low >= 0), bits(high > 0)
    exits[~foreign] = 0
    return hidden, sep, exits


def certified(origins, sep, exits):
    # Each row is a candidate and all columns must be clear.
    limit = origins[:, None, :]
    common = (limit & sep) != 0
    every_exit = (limit & exits) == exits
    return (common | every_exit).all(axis=(1, 2))


def wall_test():
    # The first cell straddles a 1 mm x divider. The second lies left
    # of it, the third is wholly buried. The donor pair straddles it.
    box = np.array([[[.4995, 0, -1], [.5005, .1, 2]]])
    cells = np.array([[[.2, .001, 0], [.2, .001, 1], [1, .001, 1]],
                      [[.1, .001, 0], [.2, .001, 1], [.4997, .001, 1]],
                      [[.4996, .001, 0], [.5, .001, 1], [.5004, .001, 1]]])
    donors = np.array([[.1, .001, .3], [.9, .001, .2]])
    hidden, sep, exits = support(cells, box, np.full(3, -1))
    flags = bits(outside(donors, box) > 0)
    require(hidden.tolist() == [False, False, True], "wrong exposure on thin divider")
    require(not certified(flags, sep[:1], exits[:1]).any(), "cross-divider donor")
    safe = certified(flags, sep[1:2], exits[1:2])
    require(safe.tolist() == [True, False] and not (safe & safe[::-1]).any(), "unsafe diagonal copy")
    require(cv.crossings(box, np.array([-1]), donors[:1], donors[None])[0].tolist() == [False, True],
            "bad independent segment check")
    print("PASS thin wall, exposed and buried cells, both donor origins")


def face_witnesses(cells, boxes, owner, distance=1e-5):
    """Additional impossibility proof at 10 micrometres from crossed planes.

    Intersect the triangle with an offset plane and clip the line against
    the other four sides of the box. Keep an exposed interior point.
    """
    points = []
    for tri in cells:
        for k, (lo, hi) in enumerate(boxes):
            if k == owner or (lo > tri.max(axis=0)).any() or (hi < tri.min(axis=0)).any():
                continue
            for axis in range(3):
                for coord in (lo[axis]-distance, hi[axis]+distance):
                    h = tri[:, axis]-coord
                    if not h.min() < 0 < h.max():
                        continue
                    ends = []
                    for i, j in ((0, 1), (1, 2), (2, 0)):
                        if h[i] == 0:
                            ends.append(tri[i])
                        elif h[i]*h[j] < 0:
                            ends.append(tri[i]+(tri[j]-tri[i])*h[i]/(h[i]-h[j]))
                    a, b = ends
                    left, right = 0., 1.
                    for j in range(3):
                        if j == axis:
                            continue
                        if b[j] == a[j]:
                            if not lo[j] < a[j] < hi[j]:
                                right = -1
                            continue
                        x, y = (lo[j]-a[j])/(b[j]-a[j]), (hi[j]-a[j])/(b[j]-a[j])
                        left, right = max(left, min(x, y)), min(right, max(x, y))
                    if left < right:
                        points.append(a+(b-a)*((left+right)/2))
    return np.array(points).reshape(-1, 3)


class Borrow:
    def __init__(self, chart):
        self.chart = chart
        c = chart
        cells = c.chart[c.tri]+c.lift[c.tri]
        count = len(c.owner)
        self.copy = np.arange(count)
        self.possible = np.zeros(count, int)
        self.four = np.zeros(count, int)
        self.candidates = np.zeros(count, int)
        self.valid = np.zeros(count, int)
        self.hit = np.zeros(count, bool)
        self.tested = 0
        canonical = np.minimum(np.arange(count), c.twins)
        hidden, sep, exits = support(cells, c.bounds, c.owner[c.tri[:, 0]])
        flags = bits(outside(c.origins, c.bounds) > 0)
        incident = [[] for _ in range(count)]
        for cell, tri in enumerate(canonical[c.tri]):
            if not hidden[cell]:
                for site in tri:
                    incident[site].append(cell)
        start = 0
        for n in c.levels[::2]:
            length = (n+1)*(n+2)
            require(length <= 210, "candidate cap exceeded")
            ids = np.arange(start, start+length)
            start += length
            # Both stored copies of any diagonal source have identical
            # RGB. Test both origins, retain the smaller candidate ID.
            pool = ids[~c.buried[ids] & (ids == canonical[ids])]
            for site in ids[c.buried[ids] & (ids == canonical[ids])]:
                star = incident[site]
                if not star or not len(pool):
                    continue
                target = [site, c.twins[site]]
                self.hit[target] = True
                ordered = pool[np.argsort(((c.chart[pool]-c.chart[site])**2).sum(axis=1), kind="stable")]
                self.tested += len(ordered)
                self.candidates[target] = len(ordered)
                # Both origins must work in all incident cells, including
                # the cells on the opposite side of a paired diagonal.
                safe = certified(flags[ordered], sep[star], exits[star])
                safe &= certified(flags[c.twins[ordered]], sep[star], exits[star])
                self.valid[target] = safe.sum()
                # Test an independent finite necessary condition. Reject
                # a candidate if even one actually exposed witness sees
                # an obstruction to either of its value's origins.
                points = (WITNESSES @ cells[star]).reshape(-1, 3)
                owners = np.full(len(points), c.owner[site])
                exposed = ~cv.buried_by(c.bounds, owners, points)
                ends = c.origins[np.r_[ordered, c.twins[ordered]]]
                crossed = cv.crossings(c.bounds, owners[exposed], points[exposed], ends[None])
                ruled_out = crossed.any(axis=0).reshape(2, -1).any(axis=0)
                self.four[target] = (~ruled_out).sum()
                if not safe.any() and not ruled_out.all():
                    points = face_witnesses(cells[star], c.bounds, c.owner[site])
                    owners = np.full(len(points), c.owner[site])
                    exposed = ~cv.buried_by(c.bounds, owners, points)
                    crossed = cv.crossings(c.bounds, owners[exposed], points[exposed], ends[None])
                    ruled_out |= crossed.any(axis=0).reshape(2, -1).any(axis=0)
                self.possible[target] = (~ruled_out).sum()
                require(not (safe & ruled_out).any(), f"blocked boost at {site}")
                if safe.any():
                    self.copy[target] = ordered[safe][0]
        require(start == count and count < 65536, "invalid source index")
        self.changed = self.copy != np.arange(count)
        require(not c.buried[self.copy[self.changed]].any(), "recursive or padded donor")
        require(np.array_equal(self.changed, self.changed[c.twins]), "split diagonal")
        require(np.array_equal(self.copy[self.changed], self.copy[c.twins[self.changed]]), "two sources on seam")
        require(2*count <= 65536, "index cap exceeded")
        print("buried / nonempty / chosen / four / with face witnesses / candidate tests",
              c.buried.sum(), self.hit.sum(), self.changed.sum(), (self.four > 0).sum(),
              (self.possible > 0).sum(), self.tested)
        print("index bytes", 2*count, "digest", w.digest(self.copy.astype("<u2").tobytes()))

    def probes(self, actual, layout, points, obj, axis, sign):
        c = self.chart
        weight, ids, _, _, _ = contacts.taps(actual[layout], c.levels, axis, sign, np.argsort(layout)[obj], points)
        targets = self.copy[ids]
        p = points-c.center+c.lift[ids[:, 0]]
        owner = c.owner[ids[:, 0]]
        affected = self.changed[ids] & (weight > 1e-12)
        for indices in (targets, c.twins[targets]):
            blocked = cv.crossings(c.bounds, owner, p, c.origins[indices])
            require(not (blocked & affected).any(), "blocked measured transfer")
        return ids, weight


def floor_proof(chart, blocker):
    # Post-screen disproof against Control alone. Back off 1 mm from its
    # surfaces, shrink its interior by 5 micrometres and retain only pairs
    # of strictly exposed witnesses with positive destination support.
    c = chart
    canonical = np.minimum(c.twins, np.arange(len(c.owner)))
    cells = c.chart[c.tri]+c.lift[c.tri]
    quad = np.arange(4448, 4504)
    pool = quad[(canonical[quad] == quad) & ~c.buried[quad]]
    require(len(pool) == 46, "unexpected floor chart")
    ends = c.origins[np.r_[pool, c.twins[pool]]]
    box = c.bounds[blocker]+np.array([5e-6, -5e-6])[:, None]
    for site in (4451, 4457, 4494, 4495):
        star = cells[(canonical[c.tri] == canonical[site]).any(axis=1)]
        points = np.vstack([(WITNESSES @ star).reshape(-1, 3),
                            face_witnesses(star, c.bounds, c.owner[site], .001)])
        points = points[~cv.buried_by(c.bounds, np.full(len(points), c.owner[site]), points)]
        blocked = cv.crossings(box[None], np.full(len(points), -1), points, ends[None])
        stop = blocked.reshape(len(points), 2, -1).any(axis=1)
        i, j = next((i, j) for i in range(len(points)) for j in range(i+1, len(points))
                    if (stop[i] | stop[j]).all())
        print("proof", site, "XZ", (points[[i, j]]+c.center)[:, [0, 2]], "counts", stop[[i, j]].sum(axis=1))


def geometry(scene, opened):
    boxes = []
    for mesh in scene["objects"]:
        p = np.array([v["p"] for v in mesh["vertices"]])+mesh["position"]
        if opened and mesh["name"] == "Partition":
            p[:, 1] += 10
        boxes.append([p.min(axis=0), p.max(axis=0)])
    return np.asarray(boxes)


def project(scene, boxes, route, tick, pixels):
    frame = scene["frames"][0 if route == "door" else (tick-1) % 360]
    eye = np.array([5.7, 1.55, 2.6] if route == "door" else frame["position"])
    pitch, yaw, _ = np.radians(frame["rotation"])
    forward = [-np.sin(yaw), np.sin(pitch)*np.cos(yaw), -np.cos(pitch)*np.cos(yaw)]
    right = np.cross(forward, [0, 1, 0])
    right /= np.linalg.norm(right)
    up = np.cross(right, forward)
    x, y = np.asarray(pixels).T
    rays = forward+(np.outer(x-639.5, right)+np.outer(359.5-y, up))*(np.tan(np.pi/6)/360)
    t = (boxes-eye)[None]/rays[:, None, None, :]
    enter, end = t.min(axis=2), t.max(axis=2).min(axis=2)
    depth = enter.max(axis=2)
    depth[(depth < .05) | (depth > end)] = np.inf
    obj = depth.argmin(axis=1)
    axis = enter[np.arange(len(x)), obj].argmax(axis=1)
    sign = -np.sign(rays[np.arange(len(x)), axis])
    p = eye + rays*depth.min(axis=1)[:, None]
    return p, obj, axis, sign


def compare(scene, layout, borrow, field, view, data):
    p, obj, axis, sign = data
    def shade(source):
        return cv.shade(scene, layout, borrow.chart, source, view, obj, axis, sign, p)[0]
    original = shade(field)
    new_field = dict(field, Light=np.asarray(field["Light"])[borrow.copy])
    replacement = shade(new_field)[0]
    return np.stack([original[0], original[-1], replacement]) @ w.Y


def contacts_check(scene, layout, charts, fields, proof):
    for route, tick, key, pixels in [
            ("door", 41, 1041, [(523, 621), (523, 622), (523, 635), (524, 635), (540, 644),
                                (660, 650), (720, 660), (760, 680)]),
            ("tour", 160, 160, [(1030, 495), (1031, 495)]),
            ("tour", 324, None, [(558, 136), (559, 136)]),
            ("tour", 149, None, [(743, 112), (744, 112)])]:
        opened = route == "door"
        boxes = geometry(scene, opened)
        borrow = charts[opened]
        data = project(scene, boxes, route, tick, pixels)
        ids, weights = borrow.probes(boxes, layout, *data)
        for i, px in enumerate(pixels):
            print(route, tick, px, scene["objects"][data[1][i]]["name"], "tap / copied / weight",
                  ids[i], borrow.copy[ids[i]], weights[i].round(5))
        if key is not None:
            print("predicted added Y", compare(scene, layout, borrow, fields[key], (route, tick), data))
        if proof:
            x, y = np.asarray(pixels).T
            for folder, mode in (("gi-bary8-images", "off"), ("gi-bary8-images", "shared"),
                                 ("gi-star2-proof", "shared")):
                with Image.open(proof/folder/route/mode/f"{tick:03}.png") as img:
                    rgb = np.asarray(img)[y, x].astype(int)
                print(folder, mode, rgb.tolist())


def run(proof):
    path = w.P1/"resume-contacts.zip"
    require(w.digest(path.read_bytes()) == "aae0dfb3fc25d0cae09060d7b76e17d54d9d9adaaf70a6ac457b09f8979c7b62",
            "wrong field archive")
    require(w.digest(w.REFERENCE.read_bytes()) == "0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216",
            "wrong reference")
    with zipfile.ZipFile(path) as archive:
        fields = {r["Key"]: r for r in map(json.loads, archive.read("fields.jsonl").splitlines())}
    with tempfile.TemporaryDirectory(dir=w.HERE, prefix="borrow-") as scratch:
        poses, keys = w.prepare(Path(scratch))
    with zipfile.ZipFile(w.INPUT) as archive:
        scene = json.loads(archive.read("Gallery.json"))
    wall_test()
    names = np.array([m["name"] for m in scene["objects"]])
    order = list(dict.fromkeys(m["finish"] for m in scene["objects"]))
    layout = np.argsort([order.index(m["finish"]) for m in scene["objects"]], kind="stable")
    charts = {opened: Borrow(cv.Chart(scene, layout, fields[k], opened)) for opened, k in [(False, 1010), (True, 1041)]}
    floor_proof(charts[True].chart, np.flatnonzero(names[layout] == "Control")[0])
    print("arm order: original / star / replacement")
    contacts_check(scene, layout, charts, fields, proof)
    totals, records = {}, []
    with np.load(w.REFERENCE, allow_pickle=False) as saved:
        for view, key in keys.items():
            ids, obj, _, power, text = poses[key]
            points = np.array([s.split() for s in text.splitlines()[25:]], float)
            data = points[:, 4:], obj, points[:, 2].astype(int), points[:, 3]
            borrow = charts[key == 1041]
            field = fields[key]
            light = np.asarray(field["Light"])
            require(np.array_equal(light, light[borrow.chart.twins]), "unequal seam value")
            taps, weight = borrow.probes(geometry(scene, key == 1041), layout, *data)
            affected = (borrow.changed[taps] & (weight > 1e-12)).any(axis=1)
            impossible = ((borrow.possible[taps] == 0) | (weight <= 1e-12)).all(axis=1)
            predicted = compare(scene, layout, borrow, field, view, data)
            records.append((len(ids), affected.sum(), impossible.sum()))
            if key == 1010 or not power:
                require(not predicted.any(), "unexpected dark energy")
                continue
            cells = w.cell(ids)
            refs, _, batches = walks_score.read_arrays(saved, key, ids, power)
            good = np.array([not walks_score.precision(batches[c], (cells == c).sum(), 2)["excluded"]
                             for c in range(15)])[cells]
            truth = refs[:, 2] @ w.Y
            def group(name, mask):
                require(mask.any(), f"empty sample group {name}")
                totals.setdefault(name, []).append(np.vstack([truth, predicted, affected, impossible])[:, mask])
                if name in ("floor", "west"):
                    for i in np.unique(taps[mask]):
                        if borrow.chart.buried[i]:
                            print(name, i, "candidate / four / extra / chosen",
                                  borrow.candidates[i], borrow.four[i], borrow.possible[i], borrow.copy[i])
            group(view[0], good)
            if view == ("door", 41):
                group("floor", (names[obj] == "VaultFloor") & (cells == 12))
            if view == ("tour", 221):
                group("west", (names[obj] == "West") & (data[0][:, 2] > 4.4))
    print("records / adjusted / no feasible source", np.sum(records, axis=0))
    for label, rows in totals.items():
        combined = np.concatenate(rows, axis=1)
        truth, estimated = combined[0], combined[1:4]
        fixed = combined[5].astype(bool)
        errors = abs(estimated-truth)
        print(label, "n / changed / fixed", truth.size, int(combined[4].sum()), fixed.sum(),
              "error", errors.sum(axis=1)/truth.sum(), "energy", estimated.sum(axis=1)/truth.sum(),
              "optimistic error floor", errors[0, fixed].sum()/truth.sum(),
              "better / worse", (errors[2] < errors[0]-1e-12).sum(), (errors[2] > errors[0]+1e-12).sum())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--proof", type=Path, help="optional local cache root with regular R8 and star2 frames")
    run(parser.parse_args().proof)
