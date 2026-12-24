"""CPU diagnostic of shared, continuous tap weights. No cook or game required."""
import argparse
import base64
import csv
import io
import json
from pathlib import Path
import tempfile
import zipfile

import walks as w
from walks import np, require
import contacts
import walks_score

ARMS = ("original", "cell mask", "buried", "star with missing twins", "shared star")


def redistribute(weight, buried, eligible):
    require(not (buried & eligible).any(), "ambiguous vertex")
    d = (weight*buried).sum(axis=1, keepdims=True)
    s = (weight*eligible).sum(axis=1, keepdims=True)
    result = weight * (1 + (eligible*d-buried*s)/np.maximum(s, .25))
    require(result.min() >= -1e-12 and not ((weight == 0) & (result != 0)).any(), "lost coverage")
    np.testing.assert_allclose(result.sum(axis=1), 1, rtol=0, atol=1e-12)
    return result


def vertex_rules(triangles, masks, buried, twins):
    allowed = ~buried.copy()
    blocked = (masks[:, None] & [1, 2, 4]) != 0
    allowed[triangles[blocked]] = False
    # One decision over both stars of a duplicated quad diagonal.
    return buried | buried[twins], allowed & allowed[twins]


def estimate(weights, buried, initial, allowed, masks):
    kept = weights*((masks[:, None] & [1, 2, 4]) == 0)
    total = kept.sum(axis=1, keepdims=True)
    masked = np.where(total <= 1e-8, weights, kept/np.maximum(total, 1e-8))
    return np.stack([weights, masked, redistribute(weights, buried, ~buried), redistribute(weights, buried, initial),
                     redistribute(weights, buried, allowed)])


def crossings(bounds, owners, points, ends):
    """Independent slab clipping in FP64. Contact alone is not a crossing."""
    starts = points[:, None, :]
    d = ends - starts
    blocked = np.zeros(d.shape[:2], bool)
    for i, (lo, hi) in enumerate(bounds):
        low, high = np.zeros_like(blocked, float), np.ones_like(blocked, float)
        for axis in range(3):
            a = starts[:, :, axis]
            delta = d[:, :, axis]
            parallel = delta == 0
            inside = (lo[axis] < a) & (a < hi[axis])
            divisor = np.where(parallel, 1., delta)
            b, c = (lo[axis]-a)/divisor, (hi[axis]-a)/divisor
            low = np.maximum(low, np.where(parallel, 0, np.minimum(b, c)))
            high = np.minimum(high, np.where(parallel, inside, np.maximum(b, c)))
        blocked |= (owners[:, None] != i) & (low < high)
    return blocked


def buried_by(bounds, owners, points):
    buried = np.zeros(len(points), bool)
    for i, (lo, hi) in enumerate(bounds):
        buried |= (owners != i) & ((points >= lo) & (points <= hi)).all(axis=1)
    return buried


def plane_masks(cells, targets, owners, bounds):
    """Same chart positions and owner per cell, possibly different source origins."""
    drop = np.zeros(owners.shape, int)
    for i, (lo, hi) in enumerate(bounds):
        side = np.concatenate((lo-cells, cells-hi), axis=2)
        target = np.concatenate((lo-targets, targets-hi), axis=2)
        separated = ((side.min(axis=1) >= 0) & (target.min(axis=1) > 0)).any(axis=1)
        exits = side.max(axis=1) > 0
        rejected = ((target <= 0) & exits[:, None, :]).any(axis=2)
        rejected[~exits.any(axis=1)] = True
        drop |= np.where(separated | (owners == i), 0, rejected @ [1, 2, 4])
    return drop


def thin():
    # Two triangle charts on the same unit square. Only the first
    # incident triangle can see the added corner block at (0,0).
    taps = np.array([[0, .00001, 0], [1, .00001, 0], [0, .00001, 1], [1, .00001, 1]])
    tri = np.array([[0, 1, 2], [3, 2, 1]])
    # A 1 mm divider separates x=0 and x=1. Both cells have opposite
    # exits. A safe whole-cell certificate rejects all taps.
    wall = [[.4995, 0, -1], [.5005, .1, 2]]
    corner = [[-.1, 0, -.1], [.05, .1, .05]]
    x, z = (np.mgrid[0:100, 0:100].reshape(2, -1)+.5)/100
    for boxes in ([wall], [wall, corner], [corner]):
        bounds = np.array(boxes)
        points = np.column_stack([x, np.full_like(x, .00001), z])
        points = points[~buried_by(bounds, np.full(len(x), -1), points)]
        a, _, b = points.T
        top = a+b > 1
        ids = tri[top.astype(int)]
        weights = np.column_stack([abs(1-a-b), np.where(top, 1-a, a), np.where(top, 1-b, b)])
        masks = np.zeros(len(tri), int)
        for i, triangle in enumerate(taps[tri]):
            for lo, hi in bounds:
                outside = np.column_stack([triangle < lo, triangle > hi])
                if not outside.all(axis=0).any():
                    possible = outside.any(axis=0)
                    rejected = ~outside[:, possible].all(axis=1) if possible.any() else np.ones(3, bool)
                    masks[i] |= int(rejected @ [1, 2, 4])
        buried = buried_by(bounds, np.full(4, -1), taps)
        hidden, safe = vertex_rules(tri, masks, buried, np.arange(4))
        values = estimate(weights, hidden[ids], safe[ids], safe[ids], masks[top.astype(int)])
        blocked = crossings(bounds, np.full(len(points), -1), points, taps[ids])
        delta = np.where(blocked, values-weights, 0.)
        for arm in (2, 3):
            edge = np.column_stack([np.zeros(101), np.linspace(0, 1, 101), np.linspace(1, 0, 101)])
            ok = safe if arm == 3 else ~hidden
            left = redistribute(edge, hidden[tri[0]], ok[tri[0]])
            right = redistribute(edge[:, [0, 2, 1]], hidden[tri[1]], ok[tri[1]])
            np.testing.assert_allclose(left, right[:, [0, 2, 1]], atol=1e-13)
        print("fixture", "divider" if boxes != [corner] else "corner", "buried", buried.sum(),
              "exposed", len(ids), "crossings", blocked.sum(), "boost count", (delta > 1e-12).sum(axis=(1, 2)),
              "max", delta.max(axis=(1, 2)))
        if len(boxes) == 2:
            require(delta[2].max() > .01, "missed thin divider counterexample")
        require(delta[-1].max() <= 1e-12, "unsafe correction on divider")


class Chart:
    def __init__(self, scene, layout, field, opened):
        self.levels = levels = np.frombuffer(base64.b64decode(field["Levels"]), np.uint8).astype(int)
        meshes = [scene["objects"][i] for i in layout]
        xyz, faces = [], []
        for mesh in meshes:
            center = np.array(mesh["position"], np.float32)
            if opened and mesh["name"] == "Partition":
                center[1] += 10
            vertices = np.array([v["p"] for v in mesh["vertices"]], np.float32) + center
            xyz.append([vertices.min(axis=0), vertices.max(axis=0)])
            faces.extend(vertices[np.array(mesh["indices"]).reshape(-1, 3)])
        xyz = np.array(xyz)
        self.center = (xyz[:, 0].min(axis=0)+xyz[:, 1].max(axis=0))*.5
        self.bounds = (xyz-self.center).astype(float)
        packed = np.array(field["Masks"], dtype=np.uint32)
        start, origins, chart, owners, lifted, twin = 0, [], [], [], [], []
        triangles, masks = [], []
        self.lookup = np.zeros((len(faces), 169), int)
        for face, (n, (a, b, c)) in enumerate(zip(levels, np.array(faces)-self.center, strict=True)):
            axis = face % 12 // 4
            lift = np.zeros(3, np.float32)
            lift[axis] = (1 if face % 4 >= 2 else -1)*max(1e-6, abs(a[axis])*16*2**-23)
            def index(i, j):
                return start+i*(2*n+3-i)//2+j
            for i in range(n+1):
                for j in range(n+1-i):
                    x, y, size = np.float32([i, j, n])
                    chart.append(a+(b-a)*(x/size)+(c-a)*(y/size))
                    if i == 0 or j == 0 or i+j == n:
                        x += .01
                        y += .01
                        size += .03
                    origins.append(a+(b-a)*(x/size)+(c-a)*(y/size)+lift)
                    lifted.append(lift)
                    owners.append(face//12)
                    twin.append(index(i, j))
                    if face % 2 and j == 0:
                        require(levels[face-1] == n, "split chart")
                        other = start-(n+1)*(n+2)//2+i
                        twin[other], twin[-1] = index(i, j), other
            for i in range(n):
                for j in range(n-i):
                    for upper in range(min(2, n-i-j)):
                        cell = i*(2*n-i)+2*j+upper
                        self.lookup[face, cell] = len(masks)
                        triangles.append([index(i+upper, j+upper), index(i+1, j), index(i, j+1)])
                        masks.append((int(packed[face*22+cell//8]) >> (4*(cell%8))) & 15)
            start += (n+1)*(n+2)//2
        self.tri = np.array(triangles)
        self.masks = np.array(masks)
        self.lift = np.array(lifted, float)
        self.chart = np.array(chart, float)
        self.origins = np.array(origins, float)
        self.owner = np.array(owners)
        self.twins = np.array(twin)
        require(np.array_equal(self.twins[self.twins], np.arange(start)), "unpaired vertices")
        np.testing.assert_allclose(self.chart, self.chart[self.twins], atol=2e-6)
        buried = buried_by(self.bounds, self.owner, self.origins)
        self.buried, self.initial = vertex_rules(self.tri, self.masks, buried, self.twins)
        # A vertex on a diagonal can hold a mean of two incident origins.
        # Check the sibling's origin against these same cell vertices too.
        owner = self.owner[self.tri[:, 0]]
        def classify(origins):
            return plane_masks(self.chart[self.tri], origins[self.tri], owner, self.bounds)
        require(np.array_equal(classify(self.origins), self.masks), "archived contact mask mismatch")
        masks = self.masks | classify(self.origins[self.twins])
        _, self.allowed = vertex_rules(self.tri, masks, buried, self.twins)
        # buildPadding requires an interior site and an occupied point
        # lifted by 4 epsilon. Expand boxes by epsilon and include all
        # interior orientations as a conservative superset of destinations.
        eps = max(1e-6, 32 * 2**-23 * abs(self.bounds+self.center).max())
        bounds = self.bounds + np.array([-eps, eps])[None, :, None]
        interior = np.array([n >= 7 and min(i, j, n-i-j) >= 2 for n in levels
                             for i in range(n+1) for j in range(n-i+1)])
        normal = self.lift/np.linalg.norm(self.lift, axis=1)[:, None]
        possible = interior & buried_by(bounds, self.owner, self.chart+4*eps*normal)
        require(not (possible & ~self.buried).any(), "possible boost to padded tap")
        for rule in (self.buried, self.allowed):
            require(np.array_equal(rule, rule[self.twins]), "inconsistent diagonal classification")
        state = self.buried.astype(np.uint8)+2*self.allowed.astype(np.uint8)
        padded = np.pad(state, (0, -len(state) % 16)).reshape(-1, 16).astype(np.uint32)
        words = (padded << (2*np.arange(16, dtype=np.uint32))).sum(axis=1, dtype=np.uint32)
        print("packed SHA-256", w.digest(words.astype("<u4").tobytes()),
              "removed boosts", np.flatnonzero(self.initial & ~self.allowed))
        print("open" if opened else "closed", "sites", start, "buried", self.buried.sum(),
              "eligible", self.initial.sum(), self.allowed.sum(), "possible pads", possible.sum(),
              "twins", np.sum(self.twins != np.arange(start))//2,
              "packed bytes", 4*((start+15)//16))

    def edges(self):
        # Match each shared edge, in increasing canonical endpoint order.
        # Its third tap vanishes. Exercise both limits including zero gain.
        links = {}
        for tri in self.tri:
            for i in range(3):
                a, b, c = tri[i], tri[(i+1)%3], tri[(i+2)%3]
                x, y = min(a, self.twins[a]), min(b, self.twins[b])
                if x > y:
                    x, y, a, b = y, x, b, a
                links.setdefault((x, y), []).append([a, b, c])
        require(all(len(pair) <= 2 for pair in links.values()), "nonmanifold chart edge")
        pairs = np.array([pair for pair in links.values() if len(pair) == 2])
        for t in (0., .01, .25, .5, .75, .99, 1.):
            weight = np.broadcast_to([t, 1-t, 0.], (len(pairs), 3))
            left, right = [redistribute(weight, self.buried[ids], self.allowed[ids])
                           for ids in pairs.transpose(1, 0, 2)]
            require(np.array_equal(left, right), "discontinuous edge weights")
        print("shared edge limits", len(pairs), "pairs at seven points each")

    def coverage(self):
        # Probe all triangles independently of the camera. Include
        # near-corner samples, where renormalization can be strongest.
        valid = np.array([[1/3]*3, [.98, .01, .01], [.01, .98, .01], [.01, .01, .98]])
        ids = np.repeat(self.tri, len(valid), axis=0)
        weights = np.tile(valid, (len(self.tri), 1))
        points = (self.chart[ids]*weights[:, :, None]).sum(axis=1)+self.lift[ids[:, 0]]
        owner = self.owner[ids[:, 0]]
        keep = ~buried_by(self.bounds, owner, points)
        ids, weights = ids[keep], weights[keep]
        blocked = crossings(self.bounds, owner[keep], points[keep], self.origins[ids])
        opposite = crossings(self.bounds, owner[keep], points[keep], self.origins[self.twins[ids]])
        result = estimate(weights, self.buried[ids], self.initial[ids], self.allowed[ids],
                          np.repeat(self.masks, len(valid))[keep])
        boosts = (blocked | opposite) & (result > weights+1e-12)
        print("chart exposed / all", len(ids), "/", len(keep), "crossings, own / either",
              blocked.sum(), (blocked | opposite).sum(),
              "boosts", boosts.sum(axis=(1, 2)), "changed", (abs(result-weights) > 1e-12).any(axis=2).sum(axis=1))
        return boosts[-1].sum()


def shade(scene, layout, chart, field, view, obj, axis, sign, points):
    route, tick = view
    eye = np.array([5.7, 1.55, 2.6] if route == "door" else scene["frames"][(tick-1)%360]["position"])
    # Use the previous diagnostic's projected receiver lookup in ideal
    # world space. Use rebased FP32 geometry for the segment audit.
    boxes = []
    for i in layout:
        mesh = scene["objects"][i]
        v = np.array([x["p"] for x in mesh["vertices"]]) + mesh["position"]
        if field["Key"] == 1041 and mesh["name"] == "Partition":
            v[:, 1] += 10
        boxes.append([v.min(axis=0), v.max(axis=0)])
    weights, ids, _, face, index = contacts.taps(np.array(boxes), chart.levels, axis, sign, np.argsort(layout)[obj], points)
    triangle = chart.lookup[face, index]
    require(np.array_equal(chart.tri[triangle], ids), "tap packing mismatch")
    result = estimate(weights, chart.buried[ids], chart.initial[ids], chart.allowed[ids], chart.masks[triangle])
    blocked = crossings(chart.bounds, chart.owner[ids[:, 0]], points-chart.center+chart.lift[ids[:, 0]],
                        chart.origins[ids])
    blocked |= crossings(chart.bounds, chart.owner[ids[:, 0]], points-chart.center+chart.lift[ids[:, 0]],
                         chart.origins[chart.twins[ids]])
    light = np.asarray(field["Light"])
    require(light.shape == (len(chart.buried), 3) and np.isfinite(light).all() and light.min() >= 0,
            "invalid incident field")
    # Some diagonal pairs may already have different transported colors.
    # Never hide an existing discontinuity by averaging unrelated sites.
    viewdir = eye-points
    normal = np.eye(3)[axis]*sign[:, None]
    nv = (normal*viewdir).sum(axis=1)/np.linalg.norm(viewdir, axis=1)
    palette = {f["name"]: f for f in scene["finishes"]}
    mat = [palette[m["finish"]] for m in scene["objects"]]
    rough = np.array([m["roughness"] for m in mat])[obj]
    a = np.minimum((1-rough)**2, np.exp2(-9.28*nv))*(1-rough)+.0425-.0275*rough
    spec = np.clip(.04*(-1.04*a+1.04-.572*rough)+(1.04*a+.022*rough-.04), 0, 1)
    scale = (1-spec[:, None])*np.array([m["tint"] for m in mat])[obj]
    rgb = scale*(result[:, :, :, None]*light[ids]).sum(axis=2)
    return rgb, result, blocked


def pairs(scene, layout, charts, fields, source):
    # Adjacent full-resolution positions from the independent mask audit.
    # These are never added to the frozen sparse scoring set.
    # Six RGB half-float bit patterns copied from hash-checked U5 off
    # planes. The sparse archive does not include these specific pixels.
    for route, tick, key, mesh, pixels, bits in [
            ("door", 41, 1041, "VaultFloor", [(523, 621), (523, 622), (523, 635), (524, 635)],
             [[8469, 8419, 8336], [8469, 8420, 8337], [8471, 8422, 8338], [8470, 8420, 8337]]),
            ("tour", 160, 160, "Plinth", [(1030, 495), (1031, 495)],
             [[12318, 12269, 12134], [12315, 12263, 12129]])]:
        frame = scene["frames"][0 if route == "door" else tick-1]
        eye = np.array([5.7, 1.55, 2.6] if route == "door" else frame["position"])
        pitch, yaw, _ = np.radians(frame["rotation"])
        forward = [-np.sin(yaw), np.sin(pitch)*np.cos(yaw), -np.cos(pitch)*np.cos(yaw)]
        right = np.cross(forward, [0, 1, 0])
        right /= np.linalg.norm(right)
        up = np.cross(right, forward)
        x, y = np.array(pixels).T
        rays = forward+(np.outer(x-639.5, right)+np.outer(359.5-y, up))*(np.tan(np.pi/6)/360)
        chart = charts[key == 1041]
        t = (chart.bounds+chart.center-eye)[None, :, :, :]/rays[:, None, None, :]
        enter, end = t.min(axis=2), t.max(axis=2).min(axis=2)
        depth = enter.max(axis=2)
        depth[(depth < .05) | (depth > end)] = np.inf
        nearest = depth.argmin(axis=1)
        obj = layout[nearest]
        require(all(scene["objects"][m]["name"] == mesh for m in obj), "wedge on different geometry")
        axis = enter[np.arange(len(x)), nearest].argmax(axis=1)
        sign = -np.sign(rays[np.arange(len(x)), axis])
        p = eye + rays*depth.min(axis=1)[:, None]
        rgb, _, _ = shade(scene, layout, chart, fields[key], (route, tick), obj, axis, sign, p)
        print(route, tick, mesh, "predicted added Y", rgb @ w.Y)
        base = np.array(bits, dtype="<u2").view("<f2").astype(float)
        if source:
            raw = (source/route/"off"/f"{tick:03}.rgba16").read_bytes()
            with zipfile.ZipFile(w.INPUT) as z:
                rows = csv.DictReader(io.StringIO(z.read("measurements.csv").decode()))
                row, = [v for v in rows if v["route"] == route and int(v["tick"]) == tick]
                require(w.digest(raw) == row["kaiju_off_sha"], "unverified full-resolution off capture")
            require(np.array_equal(base, np.frombuffer(raw, "<f2").reshape(720, 1280, 4)[y, x, :3]),
                    "wrong wedge off samples")
        c = base+rgb
        aces = np.clip(c*(2.51*c+.03)/(c*(2.43*c+.59)+.14), 0, 1)
        srgb = np.where(aces <= .0031308, 12.92*aces, 1.055*aces**(1/2.4)-.055)
        codes = np.rint(srgb*255)
        print("U5 ACES/sRGB estimate, max code difference", abs(codes[:, ::2]-codes[:, 1::2]).max(axis=2))


def run(source, captured=None):
    path = w.P1/"resume-contacts.zip"
    require(w.digest(path.read_bytes()) == "aae0dfb3fc25d0cae09060d7b76e17d54d9d9adaaf70a6ac457b09f8979c7b62",
            "wrong contact capture")
    require(w.digest(w.REFERENCE.read_bytes()) == "0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216",
            "wrong walks")
    with zipfile.ZipFile(path) as z:
        fields = {r["Key"]: r for r in map(json.loads, z.read("fields.jsonl").splitlines())}
    with tempfile.TemporaryDirectory(prefix="continuous-", dir=w.HERE) as scratch:
        poses, keys = w.prepare(Path(scratch))
    with zipfile.ZipFile(w.INPUT) as z:
        scene = json.loads(z.read("Gallery.json"))
        measured = {}
        if captured:
            with zipfile.ZipFile(captured) as player:
                require(player.testzip() is None and len(set(player.namelist())) == len(player.namelist()),
                        "invalid continuous capture")
                for route, tick in keys:
                    off, _ = walks_score.capture(z, "kaiju", route, tick)
                    current, extra = walks_score.capture(player, "kaiju", route, tick)
                    require(np.array_equal(current, off), "changed direct control")
                    measured[route, tick] = extra
    names = np.array([m["name"] for m in scene["objects"]])
    order = list(dict.fromkeys(m["finish"] for m in scene["objects"]))
    layout = np.argsort([order.index(m["finish"]) for m in scene["objects"]], kind="stable")
    print("arm order", ARMS, "then captured" if measured else "")
    thin()
    charts = {opened: Chart(scene, layout, fields[k], opened) for opened, k in [(False, 1010), (True, 1041)]}
    for chart in charts.values():
        chart.edges()
    violations = sum(c.coverage() for c in charts.values())
    groups, records = {}, []
    pairs(scene, layout, charts, fields, source)
    with np.load(w.REFERENCE, allow_pickle=False) as saved:
        for view, key in keys.items():
            route, tick = view
            ids, obj, _, power, text = poses[key]
            samples = np.array([s.split() for s in text.splitlines()[25:]], float)
            axis, sign, points = samples[:, 2].astype(int), samples[:, 3], samples[:, 4:]
            chart, field = charts[key == 1041], fields[key]
            require(np.array_equal(chart.levels, np.frombuffer(base64.b64decode(field["Levels"]), np.uint8)),
                    "wrong field layout")
            rgb, weights, blocked = shade(scene, layout, chart, field, view, obj, axis, sign, points)
            if measured:
                extra = measured[route, tick]
                if key == 1010 or not power:
                    require(not extra.any(), "captured sealed or blackout energy")
                rgb = np.concatenate((rgb, extra[ids][None]), axis=0)
            boosts = blocked & (weights > weights[0]+1e-12)
            differences = abs(weights-weights[0]).max(axis=2) > 1e-12
            residual = np.maximum(0, weights-weights[0])*blocked
            light = np.array(field["Light"])
            changed_seams = (light != light[chart.twins]).any(axis=1).sum()//2
            records.append((len(ids), (blocked & (weights[0] > 1e-12)).sum(), changed_seams,
                            boosts.sum(axis=(1, 2)), differences.sum(axis=1), residual.max(axis=(1, 2))))
            if key == 1010 or not power:
                require(not rgb.any(), "dark response")
                continue
            refs, _, batches = walks_score.read_arrays(saved, key, ids, power)
            cells = w.cell(ids)
            good = np.array([not walks_score.precision(batches[c], (cells == c).sum(), 2)["excluded"]
                             for c in range(15)])[cells]
            truth = refs[:, 2] @ w.Y
            y = rgb @ w.Y
            def accumulate(label, mask):
                groups.setdefault(label, []).append(np.vstack([truth, y])[:, mask])
            accumulate(route, good)
            if route == "door" and tick == 41:
                accumulate("floor", (names[obj] == "VaultFloor") & (cells == 12))
            if route == "tour" and tick == 221:
                accumulate("west", (names[obj] == "West") & (points[:, 2] > 4.4))
    count, crossing, seams, boosts, changed, peak = zip(*records)
    print("sample records / positive crossings / max unequal seams", sum(count), sum(crossing), max(seams))
    print("boosted blocked", sum(boosts), "changed points", sum(changed), "peak boosts", np.max(peak, axis=0))
    require(violations+sum(boosts)[-1] == 0, "unsafe shared-star weight gain")
    for label, pieces in groups.items():
        all_rows = np.concatenate(pieces, axis=1)
        target, values = all_rows[0], all_rows[1:]
        delta = abs(values-target)
        error = delta.sum(axis=1)/target.sum()
        energy = values.sum(axis=1)/target.sum()
        print(label, len(target), "error", error, "energy", energy, "better", (delta < delta[0]-1e-12).sum(axis=1),
              "worse", (delta > delta[0]+1e-12).sum(axis=1))
        print("  worst per view", np.max([abs(row[1:]-row[0]).sum(axis=1)/row[0].sum() for row in pieces], axis=0))
        require(error[-1] < error[0], f"no aggregate improvement for {label}")
        if measured:
            print("  measured to predicted absolute gap / truth", abs(values[-1]-values[-2]).sum()/target.sum())
            require(error[-2] < error[0], f"no predicted improvement for {label}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--linear", type=Path, help="optional U5 full-resolution off captures for ACES estimates")
    parser.add_argument("--captured", type=Path, help="U5 continuous off and on sample archive")
    args = parser.parse_args()
    run(args.linear, args.captured)
