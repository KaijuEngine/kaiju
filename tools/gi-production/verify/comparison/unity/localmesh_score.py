"""U5 local chart ceiling. Fresh site estimates are never runtime lighting."""
import argparse
import subprocess
import tempfile
from pathlib import Path

import walks as w
from walks import np, require
import walks_score
import continuous
import localmesh
import cuts

SEEDS = (20261223061, 20261223062)


def response(scene, view, obj, axis, sign, points):
    route, tick = view
    eye = np.array([5.7, 1.55, 2.6] if route == "door" else scene["frames"][(tick-1)%360]["position"])
    delta = eye-points
    nv = sign*delta[np.arange(len(axis)), axis]/np.linalg.norm(delta, axis=1)
    palette = {m["name"]: m["roughness"] for m in scene["finishes"]}
    rough = np.array([palette[m["finish"]] for m in scene["objects"]])[obj]
    a = np.minimum((1-rough)**2, np.exp2(-9.28*nv))*(1-rough)+.0425-.0275*rough
    spec = np.clip(.04*(-1.04*a+1.04-.572*rough)+(1.04*a+.022*rough-.04), 0, 1)
    # The fresh Lambertian estimator includes .96*tint at the primary.
    return (1-spec)/.96


def inward(m, index):
    cells = np.array([c for c in m.cells if index in c])
    sites = np.asarray(m.sites, float)
    a, b, c = sites[cells].transpose(1, 0, 2)
    area = abs((b-a)[:, 0]*(c-a)[:, 1]-(b-a)[:, 1]*(c-a)[:, 0])
    center = sites[cells[area.argmax()]].mean(axis=0)
    return sites[index]+(center-sites[index])*1e-5


def certified(m, index):
    """A single common exterior origin sees every point of every incident triangle."""
    root = m.sites[index]
    cells = [c for c in m.cells if index in c]
    x, y, boxes = m.domain
    on = [r for r in boxes if all(lo <= p <= hi for p, (lo, hi) in zip(root, r))]
    if not on and all(lo < p < hi for p, (lo, hi) in zip(root, (x, y))):
        return np.asarray(root, float)
    # A convex hull can add only triangles joining the new origin
    # to the three existing edges. Test these without a rounding band.
    edges = {(i, j) for c in cells for i, j in zip(c, (*c[1:], c[0]))}
    def clean(q):
        for i, j in edges:
            a, b = m.sites[i], m.sites[j]
            det = localmesh.determinant(a, b, q)
            if not det:
                continue
            if det < 0:
                a, b = b, a
            if any(localmesh.overlap(a, b, q, box) for box in boxes):
                return False
        return True
    # Test all corners of a tiny square, then edge normals. Stay within
    # the nearest local constraint. Only actual exterior points qualify.
    distances = [abs(p-e) for p, span in zip(root, (x, y)) for e in span if e != p]
    distances += [abs(p-e) for r in boxes for p, span in zip(root, r) for e in span if e != p]
    lengths = [max(abs(a-b) for a, b in zip(root, m.sites[j])) for c in cells for j in c if j != index]
    step = min(min(distances)/4, min(lengths)/100000)
    for dx, dy in ((1, 1), (-1, 1), (1, -1), (-1, -1), (1, 0), (0, 1), (-1, 0), (0, -1)):
        q = root[0]+dx*step, root[1]+dy*step
        if not all(lo < p < hi for p, (lo, hi) in zip(q, (x, y))):
            continue
        if any(all(lo <= p <= hi for p, (lo, hi) in zip(q, r)) for r in boxes):
            continue
        if clean(q):
            return np.asarray(q, float)
    raise ValueError(f"unsupported corner {m.name} {index} {root}")


def support(m, indices, origins, probe):
    # Intersect the open segment with each open occupied rectangle.
    for x, y in m.domain[2]:
        low, high = np.asarray([x, y], float).T
        for i in indices:
            end = origins[i]
            a, b = 0., 1.
            for lo, hi, p, d in zip(low, high, probe, end-probe):
                if d == 0:
                    if p <= lo or p >= hi:
                        b = -1
                    continue
                left, right = sorted(((lo-p)/d, (hi-p)/d))
                a, b = max(a, left), min(b, right)
            if a < b:
                return False
    return True


def sample(folder, key, text, rows):
    lights = []
    counts = np.zeros(5, dtype=np.int64)
    for offset in range(0, len(rows), 1200):
        pack = rows[offset:offset+1200]
        raw = text.splitlines()[:24]+[str(len(pack))]+[" ".join(map(str, r)) for r in pack]
        (folder/"sites.txt").write_text("\n".join(raw)+"\n", encoding="ascii")
        pair = []
        for seed in SEEDS:
            result = subprocess.check_output([folder/"walks.exe", "sites.txt", "stone.bin", "grid.bin",
                                              str(seed), str(key)], cwd=folder, timeout=180)
            count = np.array(result.split(), dtype=np.int64)
            require(count.shape == (5,) and count[0] == len(pack), "incomplete fresh site batch")
            counts += count
            rgb = np.fromfile(folder/"grid.bin", "<f8").reshape(len(pack), 16, 4, 3)
            require(np.isfinite(rgb).all() and rgb.min() >= 0 and (np.diff(rgb, axis=2) >= 0).all(),
                    "invalid site reference")
            pair.append(rgb[:, :, 2].mean(axis=1))
        lights.append(np.stack(pair, axis=1))
    return counts, np.concatenate(lights)


def score(scene, layout, meshes, chart, field, view, pose, folder, references, initial):
    ids, obj, _, power, text = pose
    samples = np.array([s.split() for s in text.splitlines()[25:]], float)
    points, axis, sign = samples[:, 4:], samples[:, 2].astype(int), samples[:, 3]
    old = continuous.shade(scene, layout, chart, field, view, obj, axis, sign, points)[0][0] @ w.Y
    key = field["Key"]
    boxes = np.asarray(cuts.boxes(scene, key == 1041, False), float)
    faces = np.argsort(layout)[obj]*12+axis*4+2*(sign > 0)
    site_ids, origins, rows, probes = {}, {}, [], []
    blocked = 0
    for j, face in enumerate(faces):
        if face not in meshes:
            continue
        m = meshes[face]
        a = axis[j]
        uv = [(a+1)%3, (a+2)%3]
        probe = points[j, uv]
        located = m.locate(probe)
        require(located is not None, f"uncovered {view} {j} {m.name} {probe}")
        cell, weights = located
        require(min(weights) >= -1e-6 and abs(sum(weights)-1) < 1e-6, "outside triangle")
        cols = []
        for i in cell:
            label = face, i
            if label not in site_ids:
                site_ids[label] = len(rows)
                v = np.zeros(3)
                v[a] = boxes[obj[j], int(sign[j] > 0), a]
                v[uv] = origins.setdefault(face, {})[i] = inward(m, i) if initial else certified(m, i)
                rows.append((len(rows), obj[j], a, int(sign[j]), *v))
            cols.append(site_ids[label])
        if not support(m, cell, origins[face], probe):
            blocked += 1
            print("blocked", view, j, m.name, probe, cell, weights, [origins[face][i].tolist() for i in cell])
        probes.append((j, cols, weights))
    counts, fresh = sample(folder, key, text, rows)
    scale = response(scene, view, obj, axis, sign, points)
    test = np.tile(old, (2, 1))
    for j, cols, weights in probes:
        test[:, j] = np.asarray(weights) @ (fresh[cols] @ w.Y)*scale[j]
    print(view, "points, sites, blocked, segments, shadows", len(probes), len(rows), blocked, *counts[1:3], flush=True)
    if key == 1010:
        require(not test.any(), "sealed control leak")
        return {}
    cells = w.cell(ids)
    refs, _, regions = walks_score.read_arrays(references, key, ids, power)
    good = np.array([not walks_score.precision(regions[c], (cells == c).sum(), 2)["excluded"]
                     for c in range(15)])[cells]
    names = np.array([m["name"] for m in scene["objects"]])[obj]
    groups = {view[0]: good}
    if key == 1041:
        groups["floor"] = (names == "VaultFloor") & (cells == 12)
    if key == 221:
        groups["west"] = (names == "West") & (points[:, 2] > 4.4)
    return {name: np.vstack([refs[:, 2] @ w.Y, old, test.mean(axis=0), test])[:, mask] for name, mask in groups.items()}


def run(all_views, initial, medial):
    scene, fields = localmesh.inputs()
    order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
    layout = np.argsort([order.index(o["finish"]) for o in scene["objects"]], kind="stable")
    charts = {}
    for opened, key in [(False, 1010), (True, 1041)]:
        charts[opened] = (localmesh.charts(scene, fields[key], opened, False, medial=medial),
                          continuous.Chart(scene, layout, fields[key], opened))
    require(w.digest(w.REFERENCE.read_bytes()) == "0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216",
            "reference hash")
    with tempfile.TemporaryDirectory(dir=w.HERE) as tmp, np.load(w.REFERENCE, allow_pickle=False) as ref:
        folder = Path(tmp)
        poses, keys = w.prepare(folder)
        w.compile_and_check(folder)
        totals, cache = {}, {}
        for view, key in keys.items():
            if not all_views and key not in (1041, 221, 1010):
                continue
            if not poses[key][3]:
                require(not np.asarray(fields[key]["Light"]).any(), "blackout")
                continue
            if key not in cache:
                cache[key] = score(scene, layout, *charts[key == 1041], fields[key], view, poses[key], folder, ref, initial)
            for label, rows in cache[key].items():
                if label == "floor" and view != ("door", 41):
                    continue
                totals.setdefault(label, []).append(rows)
        for label, items in totals.items():
            combined = np.concatenate(items, axis=1)
            y, arms = combined[0], combined[1:]
            print(label, len(y), "original / fresh / seed A / seed B",
                  "error", abs(arms-y).sum(axis=1)/y.sum(), "energy", arms.sum(axis=1)/y.sum())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--all", action="store_true")
    parser.add_argument("--initial", action="store_true", help="Replay the rejected one-cell inset")
    parser.add_argument("--medial", action="store_true", help="Add narrow-channel sites")
    args = parser.parse_args()
    run(args.all, args.initial, args.medial)
