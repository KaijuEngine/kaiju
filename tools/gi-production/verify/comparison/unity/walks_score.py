"""Signed added-light comparisons on the frozen U5 sample grid. Run via walks.py."""
import csv
import io
import json
import math
import zipfile

from walks import INPUT, ORDERS, P1, REFERENCE, SEEDS, VIEWS, Y, cell, digest, np, require

ENGINES = ("kaiju", "unity")


def read_arrays(data, key, ids, power):
    if power == 0:
        return np.zeros((len(ids), 4, 3)), np.zeros((len(ids), 2, 4)), np.zeros((15, 32, 4))
    rgb, seeds, cells = (data[f"{key}_{name}"] for name in ("rgb", "seedY", "regions"))
    require(rgb.shape == (len(ids), 4, 3) and seeds.shape == (len(ids), 2, 4)
            and cells.shape == (15, 32, 4) and np.array_equal(data[f"{key}_ids"], ids), "Wrong samples")
    for a in (rgb.transpose(0, 2, 1), seeds, cells):
        require(np.isfinite(a).all() and a.min() >= 0 and (np.diff(a, axis=-1) >= 0).all(), "Bad reference")
    np.testing.assert_allclose(rgb @ Y, seeds.mean(axis=1), rtol=1e-12, atol=1e-16)
    for c in range(15):
        mask = cell(ids) == c
        if not mask.any():
            require(not cells[c].any(), "Unexpected cell")
        else:
            np.testing.assert_allclose(cells[c].reshape(2, 16, 4).mean(axis=1), seeds[mask].mean(axis=0),
                                       rtol=1e-12, atol=1e-16)
    return rgb, seeds, cells


def capture(z, engine, route, tick):
    def read(mode):
        plane = z.read(f"samples/{engine}/{route}/{mode}/{tick:03}.rgba16")
        a = np.frombuffer(plane, "<f2").reshape(14400, 4)[:, :3].astype(np.float64)
        require(np.isfinite(a).all() and a.min() >= 0, "Invalid capture")
        return a
    off = read("off")
    return off, read("on") - off


def precision(batches, n, index):
    samples = batches[:, index]
    y = samples.mean()
    a, b = samples.reshape(2, 16).mean(axis=1)
    band = 2.5 * samples.std(ddof=1) / math.sqrt(len(samples))
    drift = abs(batches[:, 3].mean()-y)
    reasons = []
    for reject, reason in [(n < 8, "sparse"), (y <= 0, "black"), (abs(a-b) > .05*y, "seed"),
                           (band > .05*y, "noise"), (index == 2 and drift > .02*y, "depth")]:
        if reject:
            reasons.append(reason)
    return dict(n=n, reference_y=y, seed_a=a, seed_b=b, band=band, change_to_24=drift,
                excluded="+".join(reasons))


def errors(rgb, estimate, ids):
    ref, y = rgb @ Y, estimate @ Y
    diff = y-ref
    abs_y = abs(diff)
    err = abs(estimate-rgb)
    worst = ids[abs_y.argmax()]
    e = dict(n=len(ids), reference_y=ref.mean(), added_y=y.mean(), mean_abs_y=abs_y.mean(),
             rgb_mae=err.mean(), rgb_peak=err.max(), residual_r=(estimate-rgb)[:, 0].mean(),
             residual_g=(estimate-rgb)[:, 1].mean(), residual_b=(estimate-rgb)[:, 2].mean(),
             p50=np.median(abs_y), p95=np.percentile(abs_y, 95), p99=np.percentile(abs_y, 99),
             peak=abs_y.max(), worst_x=8*(worst % 160)+4, worst_y=8*(worst // 160)+4,
             nonpositive=np.sum((y <= 0) & (ref > 0)), negative_y=np.sum(y < 0))
    if ref.sum() > 0:
        e.update(error=abs_y.sum()/ref.sum(), energy=y.sum()/ref.sum(),
                 deficit=np.maximum(-diff, 0).sum()/ref.sum(), excess=np.maximum(diff, 0).sum()/ref.sum())
        e["screen"] = "pass" if e["error"] <= .15 and .95 <= e["energy"] <= 1.05 else "miss"
    else:
        e.update(error="", energy="", deficit="", excess="", screen="black")
    return e


def tables(views, cells, zeros, write):
    path = P1 / "unity-walks-tables.zip"
    if not write:
        require(digest(path.read_bytes()) == "9c98dc60f1c936f7a7acbcdfbec22c352637c69120d92137c7628a4822e73800",
                "Unexpected archived tables")
    with zipfile.ZipFile(path, "x" if write else "r") as z:
        for name, rows in (("views", views), ("cells", cells), ("zero", zeros)):
            if write:
                stream = io.StringIO()
                writer = csv.DictWriter(stream, fieldnames=list(rows[0]))
                writer.writeheader()
                writer.writerows(rows)
                z.writestr(zipfile.ZipInfo(name + ".csv"), stream.getvalue(), compress_type=zipfile.ZIP_DEFLATED)
                continue
            saved = csv.DictReader(io.StringIO(z.read(name + ".csv").decode("ascii")))
            for i, (old, new) in enumerate(zip(saved, rows, strict=True)):
                require(old.keys() == new.keys(), "Table columns changed")
                for k, actual in new.items():
                    if isinstance(actual, str):
                        equal = actual == old[k]
                    else:
                        equal = math.isclose(actual, float(old[k]), rel_tol=1e-10, abs_tol=1e-14)
                    require(equal, f"{name} row {i} mismatch for {k}")
    print("Wrote" if write else "Verified", path, digest(path.read_bytes()))


def report(path, poses, keys, write):
    views, regions, zeros = [], [], []
    means, groups = {}, {}
    sha = digest(path.read_bytes())
    print("Reference SHA-256", sha)
    if path.resolve() == REFERENCE:
        require(sha == "0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216",
                "Unexpected U5 reference")
    with np.load(path, allow_pickle=False) as saved, zipfile.ZipFile(INPUT) as z:
        require(np.array_equal(saved["seeds"], SEEDS) and np.array_equal(saved["orders"], ORDERS),
                "Wrong seeds or orders")
        counts = sum(saved[f"{k}_counts"] for k, v in poses.items() if v[3] > 0)
        print("Per stream, points / bounce segments / shadow rays / visible sources / contact stops", counts)
        scene = json.loads(z.read("Gallery.json"))
        for route, tick in VIEWS:
            key = keys[route, tick]
            ids, objects, direct, power, _ = poses[key]
            rgb, seeds, batches = read_arrays(saved, key, ids, power)
            black = key == 1010 or power == 0
            require(bool(rgb.any()) != black, "Unexpected zero or nonzero reference")
            off, added = {}, {}
            for engine in ENGINES:
                control, change = capture(z, engine, route, tick)
                off[engine], added[engine] = control[ids], change[ids]
                if black:
                    for mode, sample in [("added", change)] + ([("off", control)] if not power else []):
                        peak = abs(sample).max()
                        zeros.append(dict(route=route, tick=tick, engine=engine, mode=mode,
                                          full_mean_y=(sample @ Y).mean(), full_peak_channel=peak,
                                          failing_pixels=np.sum(abs(sample).max(axis=1) > 1e-7),
                                          matte_mean_y=(sample[ids] @ Y).mean()))
            truth = (rgb[:, 2] @ Y).mean()
            means[route, tick] = np.array([truth, *((added[e] @ Y).mean() for e in ENGINES)])
            print(f"{route} {tick:3} {len(ids):4}  16th Y reference and added", means[route, tick])
            for j, order in enumerate(ORDERS):
                ref = rgb[:, j]
                reliable = np.zeros(len(ids), bool)
                meta = dict(route=route, tick=tick, order=order)
                for c in range(15):
                    mask = cell(ids) == c
                    q = precision(batches[c], mask.sum(), j)
                    if not q["excluded"]:
                        reliable |= mask
                    row = dict(**meta, cell=c, **q)
                    for engine in ENGINES:
                        fields = ("added_y", "mean_abs_y", "rgb_mae", "p95", "peak", "error", "energy")
                        e = errors(ref[mask], added[engine][mask], ids[mask]) if mask.any() else {}
                        row.update({engine+"_"+field: e.get(field, "") for field in fields})
                    regions.append(row)
                for subset, mask in (("all", np.ones(len(ids), bool)), ("reliable", reliable)):
                    if not mask.any():
                        continue
                    for engine in ENGINES:
                        est = added[engine][mask]
                        r = ref[mask]
                        e = errors(r, est, ids[mask])
                        pair = seeds[mask, :, j]
                        direct_sum = (direct[mask] @ Y).sum()
                        other = abs((off["kaiju"][mask]-off["unity"][mask]) @ Y).sum()
                        views.append(dict(**meta, subset=subset, engine=engine, **e,
                                          seed_a=pair[:, 0].mean(), seed_b=pair[:, 1].mean(),
                                          seed_point_mae=abs(pair[:, 0]-pair[:, 1]).mean(),
                                          off_gap=other/direct_sum if direct_sum else ""))
                        if not black:
                            item = (r, est, ids[mask], pair, e["screen"])
                            groups.setdefault((route, subset, order, engine), []).append(item)
                        if j == 2 and subset == "reliable" and route == "tour" and e["peak"] >= .12:
                            worst = np.argmax(abs((est-r) @ Y))
                            print("  peak", engine, scene["objects"][objects[mask][worst]]["name"],
                                  e["worst_x"], e["worst_y"], "Y", r[worst] @ Y, est[worst] @ Y)
    for k, items in groups.items():
        ref, est, ids, pair = (np.concatenate([a[j] for a in items]) for j in range(4))
        e = errors(ref, est, ids)
        print(*k, e["n"], "Y / error / energy / deficit / excess / RGB MAE / p95 / peak / seed MAE ratio",
              *(f"{e[name]:.6g}" for name in ("reference_y", "error", "energy", "deficit", "excess",
                                             "rgb_mae", "p95", "peak")),
              f"{abs(pair[:,0]-pair[:,1]).mean()/e['reference_y']:.6g}",
              "pass", sum(a[-1] == "pass" for a in items), "/", len(items))
    for start, ticks in [(40, [41, 44, 80]), (80, [81, 84, 120]), (120, [121, 160]), (360, [361, 372])]:
        route = "tour" if start == 360 else "door"
        for tick in ticks:
            delta = means[route, tick] - means[route, start]
            print(route, start, "to", tick, "delta", delta, "residual", abs(delta[1:]-delta[0])/abs(delta[0]))
    for r in zeros:
        print("zero", *r.values())
    if write or path.resolve() == REFERENCE:
        tables(views, regions, zeros, write)
