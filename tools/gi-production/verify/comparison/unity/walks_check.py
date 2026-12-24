"""Post-measurement checks for two localized U5 residuals. No fitting or rescoring."""
import tempfile
import zipfile
from pathlib import Path

from walks import HERE, INPUT, REFERENCE, Y, cell, np, primary, require, verify
from walks_score import capture


def rectangles(scene, opened):
    # Each pair of indexed triangles is one rectangle with affine UVs.
    rgb = {f["name"]: np.array(f["tint"])*.96*(1-f["metallic"]) for f in scene["finishes"]}
    for i, mesh in enumerate(scene["objects"]):
        xyz = np.array([v["p"] for v in mesh["vertices"]]) + mesh["position"]
        if opened and mesh["name"] == "Partition":
            xyz[:, 1] += 10
        for ia, ib, ic, _, _, id_ in np.array(mesh["indices"]).reshape(-1, 6):
            a, b, c, d = xyz[[ia, ib, ic, id_]]
            u, v = b-a, d-a
            np.testing.assert_allclose(c, a+u+v, atol=1e-14)
            n = np.cross(u, v)
            n /= np.linalg.norm(n)
            yield i, a, u, v, n, rgb[mesh["finish"]], mesh["finish"] == "Limestone"


def visible(faces, origin, targets):
    # Direct plane intersections with each triangle pair. Reject either winding.
    d = targets - origin
    clear = np.ones(len(d), bool)
    for _, a, u, v, n, _, _ in faces:
        axis = abs(n).argmax()
        dist = a[axis] - origin[axis]
        if abs(dist) < 1e-12:
            continue
        with np.errstate(divide="ignore"):
            t = dist / d[:, axis]
        k = np.flatnonzero(clear & (t > 1e-9) & (t < 1-1e-9))
        if not k.size:
            continue
        b = origin - a + d[k]*t[k, None]
        x, y = b @ u / (u @ u), b @ v / (v @ v)
        clear[k[(x >= 0) & (x <= 1) & (y >= 0) & (y <= 1)]] = False
    return clear


def limestone(tex, x, y):
    def blend(s):
        i = np.floor(s).astype(int)
        return ((i % 128, 1-(s-i)), ((i+1) % 128, s-i))
    encoded = sum(tx * ty * tex[j, i] for i, tx in blend(128*x-.5) for j, ty in blend(128*y-.5)) / 255
    require((encoded > .04045).all(), "Dark texel")
    return ((encoded+.055)/1.055)**2.4


def area(faces, tex, p, normal, rho, light, power, step):
    # Independent midpoint integration over actual receiving area, with
    # two visible finite segments per source. No random hemisphere rays.
    total = 0
    for _, a, u, v, n, tint, mapped in faces:
        to_light = (light-a) @ n
        to_eye = (p-a) @ n
        if to_eye <= 1e-12 or to_light <= 0 or not tint.any():
            continue
        lengths = np.linalg.norm([u, v], axis=1)
        nx, ny = np.ceil(lengths/step).astype(int)
        x, y = np.meshgrid((np.arange(nx)+.5)/nx, (np.arange(ny)+.5)/ny)
        x, y = x.ravel(), y.ravel()
        points = a + np.outer(x, u) + np.outer(y, v)
        dot = (points-p) @ normal
        k = np.flatnonzero(dot > 0)
        k = k[visible(faces, p, points[k])]
        k = k[visible(faces, light, points[k])]
        if not len(k):
            continue
        emission = power * to_light / (np.pi * np.linalg.norm(points[k]-light, axis=1)**3)
        if mapped:
            emission *= limestone(tex, x[k]*lengths[0], y[k]*lengths[1])
        angular = dot[k]*to_eye / (np.pi * np.linalg.norm(points[k]-p, axis=1)**4)
        total += (rho * tint @ Y) * np.sum(emission*angular) * lengths.prod() / (nx*ny)
    return total


def inspect(scene, tex, archive, samples, route, tick, screen, region, target):
    key, (ids, obj, direct, power, text) = primary(scene, route, tick)
    door = route == "door"
    frame = scene["frames"][0 if door else tick-1]
    eye = np.array([5.7, 1.55, 2.6] if door else frame["position"])
    faces = list(rectangles(scene, door))
    hits = np.array([list(map(float, r.split())) for r in text.splitlines()[25:]])
    points = hits[:, 4:]
    require(visible(faces, eye, points).all(), "Obstructed camera hit")
    ref = samples[f"{key}_rgb"] @ Y
    seeds = samples[f"{key}_seedY"]
    off, added = capture(archive, "kaiju", route, tick)
    value = added[ids] @ Y
    mask = (cell(ids) == region) & (obj == [m["name"] for m in scene["objects"]].index(target))
    print(route, tick, target, mask.sum(), "seeds / truth / added / energy",
          seeds[mask, :, 2].mean(axis=0), ref[mask, 2].mean(), value[mask].mean(),
          value[mask].sum()/ref[mask, 2].sum())
    x, y = screen
    i, = np.flatnonzero((ids%160*8+4 == x) & (ids//160*8+4 == y))
    require(mask[i], "Wrong primary hit")
    p = points[i]
    matches = [(n, tint) for j, a, u, v, n, tint, _ in faces if j == obj[i] and
               abs((p-a) @ n) < 1e-12 and 0 <= (p-a) @ u <= u @ u and 0 <= (p-a) @ v <= v @ v]
    (normal, rho), = matches
    require(normal[int(hits[i, 2])] == hits[i, 3] and (eye-p) @ normal > 0, "Wrong normal")
    print(screen, p, "direct / off / added", direct[i] @ Y, off[ids[i]] @ Y, value[i])
    print("Walk orders", ref[i], "seeds", seeds[i])
    for step in (.06, .03):
        q = area(faces, tex, p, normal, rho, np.array(frame["lamp"]), power, step)
        print("First bounce, area step", step, q, "relative to walks", q/ref[i, 0])


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="walks-", dir=HERE) as folder:
        scene = verify(Path(folder))
        tex = np.fromfile(Path(folder)/"stone.bin", np.uint8).reshape(128, 128)
    with zipfile.ZipFile(INPUT) as archive, np.load(REFERENCE, allow_pickle=False) as saved:
        inspect(scene, tex, archive, saved, "door", 41, (540, 644), 12, "VaultFloor")
        inspect(scene, tex, archive, saved, "tour", 221, (940, 92), 3, "West")
