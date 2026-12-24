"""Upper-bound test of geometric rejection at triangular receiver taps."""
import argparse
import base64
import json
from pathlib import Path
import runpy
import subprocess
import tempfile
import time
import zipfile

import walks as w
from walks import np
import walks_score

HERE = Path(__file__).resolve().parent
TRUTH = HERE.parents[1] / "truth"


def export(dest, masks):
    with tempfile.TemporaryDirectory() as temp:
        folder = Path(temp)
        for name in ("main.go", "candidate.go", "atlas.go", "reference.go", "floor.go"):
            src = (TRUTH/name).read_text(encoding="utf8")
            if name == "main.go":
                marker = "s.prepare(false)"
                where = src.index(marker, src.index("func main()")) + len(marker)
                src = src[:where]+"\n exportContacts(&s)\n return\n"+src[where:]
            (folder/name).write_text(src, encoding="utf8")
        code = (HERE/"contacts.go.txt").read_text()
        options = []
        if masks:
            code = code.replace('import (', 'import (\n"time"\n"slices"\n"fmt"').replace('// INSERT MASK EXPORT', """
            if tick == 1 {
                begin := time.Now()
                result.Masks, err = incident.ContactMasks(faces, levels)
                result.MaskNS = time.Since(begin).Nanoseconds()
                if err != nil { panic(err) }
                for i := range 3 {
                    for _, fast := range []bool{i != 1, i == 1} {
                        next := incident.ContactMasksControl
                        if fast { next = incident.ContactMasks }
                        start := time.Now()
                        masks, err := next(faces, levels)
                        elapsed := time.Since(start)
                        if err != nil || !slices.Equal(result.Masks, masks) { panic("changed masks") }
                        fmt.Fprintln(os.Stderr, key, i, fast, elapsed.Nanoseconds())
                    }
                }
            }""")
            files = {}
            for name in ("contact_mask", "contact_mask_test"):
                key = w.GAME.parents[1]/"src/rendering/gi/incident"/(name+".go")
                files[str(key)] = str(w.GAME/"testdata"/(name+".go.txt"))
            overlay = folder/"overlay.json"
            overlay.write_text(json.dumps(dict(Replace=files)))
            options = ["-overlay", overlay]
            subprocess.run(["go", "test", *options, "-count=1", "./rendering/gi/incident"],
                           cwd=w.GAME.parents[1]/"src", check=True)
        (folder/"contacts.go").write_text(code)
        subprocess.run(["gofmt", "-w", folder / "contacts.go"], check=True)
        data = runpy.run_path(str(TRUTH/"truth.py"))["scene"]()
        result = subprocess.run(["go", "run", *options, *folder.glob("*.go")], cwd=w.GAME.parents[1]/"src",
                                input=data, stdout=subprocess.PIPE, text=True, check=True)
        with dest.open("x") as f:
            f.write(result.stdout)


def taps(geometry, levels, axis, sign, obj, p):
    # Production face order follows material groups, keeping Stage order
    # within each group. Both charts originate on the same quad diagonal.
    i = np.arange(len(obj))
    lo, hi = geometry[obj, 0], geometry[obj, 1]
    u, v = (axis + 1) % 3, (axis + 2) % 3
    uvw = (p - lo) / (hi - lo)
    x = np.where(sign > 0, uvw[i, u], 1-uvw[i, u])
    y = uvw[i, v]
    other = x < y
    face = obj*12 + 4*axis + 2*(sign > 0) + other
    n = levels[face]
    a = n * np.where(other, x, x-y)
    b = n * np.where(other, y-x, y)
    ia, ib = np.floor(a).astype(int), np.floor(b).astype(int)
    edge = ia+ib >= n
    ib -= edge & (ia == 0)
    ia -= edge & (ia > 0)
    f, g = a-ia, b-ib
    upper = (ia+ib < n-1) & (f+g > 1)
    weights = np.column_stack([abs(1-f-g), np.where(upper, 1-g, f), np.where(upper, 1-f, g)])
    np.testing.assert_allclose(weights.sum(axis=1), 1, atol=1e-8)
    index = ia*(2*n-ia) + 2*ib + upper
    ia = ia[:, None] + np.column_stack([upper, np.ones_like(ia), np.zeros_like(ia)])
    ib = ib[:, None] + np.column_stack([upper, np.zeros_like(ib), np.ones_like(ib)])
    n = n[:, None]
    offsets = np.r_[0, np.cumsum((levels+1)*(levels+2)//2)]
    idx = offsets[face, None] + ia*(2*n+3-ia)//2 + ib
    x = np.where(other[:, None], ia, ia+ib)/n
    y = np.where(other[:, None], ia+ib, ib)/n
    q = np.broadcast_to(p[:, None, :], (len(i), 3, 3)).copy()
    q[i, :, u] = lo[i, u, None] + (hi-lo)[i, u, None]*np.where(sign[:, None] > 0, x, 1-x)
    q[i, :, v] = lo[i, v, None] + (hi-lo)[i, v, None]*y
    return weights, idx, q, face, index


def clear(geometry, obj, origin, taps, interior=False):
    # The conservative control treats endpoint and parallel contact as
    # blocking. The challenger requires a nonempty open interior interval.
    d = taps-origin[:, None, :]
    blocked = np.zeros(d.shape[:2], bool)
    for j, (lo, hi) in enumerate(geometry):
        with np.errstate(divide="ignore", invalid="ignore"):
            x = (lo-origin[:, None, :])/d
            y = (hi-origin[:, None, :])/d
        inside = (origin >= lo) & (origin <= hi)
        if interior:
            inside = (origin > lo) & (origin < hi)
        enter = np.where(d == 0, np.where(inside[:, None, :], -np.inf, np.inf), np.minimum(x, y))
        leave = np.where(d == 0, np.where(inside[:, None, :], np.inf, -np.inf), np.maximum(x, y))
        a, b = np.maximum(0, enter.max(axis=2)), np.minimum(1, leave.min(axis=2))
        blocked |= (obj[:, None] != j) & ((a < b) if interior else (a <= b))
    return ~blocked


def trial(path, interior=False, masks=False):
    measured = {}
    if zipfile.is_zipfile(path):
        with zipfile.ZipFile(path) as replay:
            w.require(replay.testzip() is None and len(replay.namelist()) == len(set(replay.namelist())),
                      "Damaged contact archive")
            data = replay.read("fields.jsonl")
            for route, tick in w.VIEWS:
                raw = replay.read(f"mask/{route}/{tick:03d}.rgba16")
                measured[route, tick] = np.frombuffer(raw, "<f2").reshape(14400, 4)[:, :3].astype(np.float64)
    else:
        data = path.read_bytes()
    rows = [json.loads(x) for x in data.splitlines()]
    fields = {r["Key"]: r for r in rows}
    with tempfile.TemporaryDirectory() as folder:
        poses, keys = w.prepare(Path(folder))
    w.require(set(fields) == set(poses) and len(rows) == len(poses), "incomplete export")
    totals = {}
    if masks:
        for k in (1010, 1041):
            w.require(len(fields[k]["Masks"]) == 276*22, "invalid mask count")
            print("mask", k, fields[k]["MaskNS"], "ns", 4*len(fields[k]["Masks"]), "bytes")
    fallbacks = removed = tests = points = 0
    seconds = 0
    with zipfile.ZipFile(w.INPUT) as archive, np.load(w.REFERENCE, allow_pickle=False) as saved:
        scene = json.loads(archive.read("Gallery.json"))
        names = np.array([o["name"] for o in scene["objects"]])
        order = list(dict.fromkeys(o["finish"] for o in scene["objects"]))
        layout = np.argsort([order.index(o["finish"]) for o in scene["objects"]], kind="stable")
        palette = {f["name"]: f for f in scene["finishes"]}
        material = [palette[o["finish"]] for o in scene["objects"]]
        for (route, tick), key in keys.items():
            ids, obj, _, power, text = poses[key]
            lines = text.splitlines()
            bounds = np.array([s.split()[:6] for s in lines[1:24]], float).reshape(23, 2, 3)
            cells = w.cell(ids)
            samples = np.array([s.split() for s in lines[25:]], float)
            axis, sign, p = samples[:, 2].astype(int), samples[:, 3], samples[:, 4:]
            r = fields[key]
            levels = np.frombuffer(base64.b64decode(r["Levels"]), np.uint8).astype(int)
            weight, idx, q, face, index = taps(bounds[layout], levels, axis, sign, np.argsort(layout)[obj], p)
            colors = np.asarray(r["Light"])[idx]
            normal = np.eye(3)[axis]*sign[:, None]
            lift = .0001*normal
            start = time.perf_counter()
            if masks:
                packed = np.asarray(fields[1041 if key == 1041 else 1010]["Masks"], dtype=np.int64)
                mask = (packed[face*22+index//8] >> ((index%8)*4)) & 15
                keep = (mask[:, None] & np.array([1, 2, 4])) == 0
            else:
                keep = clear(bounds, obj, p+lift, q+lift[:, None], interior)
            valid = weight * keep
            total = valid.sum(axis=1)
            valid = np.where(total[:, None] <= 1e-8, weight, valid / np.maximum(1e-8, total[:, None]))
            seconds += time.perf_counter()-start
            points += len(p)
            if not masks:
                tests += len(obj)*3*(len(bounds)-1)
            fallbacks += int((total <= 1e-8).sum())
            removed += int((~keep & (weight > 1e-8)).sum())
            eye = [5.7, 1.55, 2.6] if route == "door" else scene["frames"][(tick-1)%360]["position"]
            view = eye-p
            nv = (normal*view).sum(axis=1)/np.linalg.norm(view, axis=1)
            rough = np.array([m["roughness"] for m in material])[obj]
            a = np.minimum((1-rough)**2, np.exp2(-9.28*nv))*(1-rough) + .0425-.0275*rough
            spec = np.clip(.04*(-1.04*a+1.04-.572*rough)+(1.04*a+.022*rough-.04), 0, 1)
            scale = (1-spec[:, None])*np.array([m["tint"] for m in material])[obj]
            off, added = walks_score.capture(archive, "kaiju", route, tick)
            ref, _, batches = walks_score.read_arrays(saved, key, ids, power)
            estimated = [added[ids]@w.Y] + [(scale*(colors*arm[:, :, None]).sum(axis=1))@w.Y
                                           for arm in (weight, valid)]
            if measured:
                actual = measured[route, tick]
                w.require(np.isfinite(actual).all() and actual.min() >= 0, "Invalid captured RGB")
                if key == 1010 or not power:
                    w.require(np.array_equal(actual, off), "Unexpected energy on a dark control")
                estimated.append((actual[ids]-off[ids])@w.Y)
            truth = ref[:, 2]@w.Y
            if key == 1010 or not power:
                w.require(not truth.any() and not any(a.any() for a in estimated), "invalid dark response")
                continue
            good = np.array([not walks_score.precision(batches[c], (cells == c).sum(), 2)["excluded"]
                             for c in range(15)])[cells]
            def accumulate(label, mask):
                if mask.any():
                    totals.setdefault(label, []).append(np.stack([truth]+estimated)[:, mask])
            accumulate(route, good)
            if route == "door" and tick == 41:
                accumulate("floor", (names[obj] == "VaultFloor") & (cells == 12))
                accumulate("floor peak", ids == 80*160+67)
            if route == "tour" and tick == 221:
                accumulate("west", (names[obj] == "West") & (p[:, 2] > 4.4))
                accumulate("west peak", ids == 11*160+117)
    print("points", points, "removed", removed, "fallback", fallbacks, "box tests", tests, "seconds", seconds)
    for label, pieces in totals.items():
        y, *arms = np.concatenate(pieces, axis=1)
        actual, base = arms[:2]
        print(label, len(y), "ref", y.mean(), "capture replay gap", abs(actual-base).sum()/y.sum())
        if measured:
            print("  mask capture replay gap", abs(arms[-1]-arms[-2]).sum()/y.sum())
        for arm in arms:
            print("  Y", arm.mean(), "error", abs(arm-y).sum()/y.sum(), "energy", arm.sum()/y.sum())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("path", type=Path)
    parser.add_argument("--export", action="store_true")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--interior", action="store_true")
    mode.add_argument("--masks", action="store_true")
    args = parser.parse_args()
    if args.export and args.path.exists():
        parser.error("Choose a new file for the export")
    if args.export:
        export(args.path, args.masks)
    trial(args.path, args.interior, args.masks)
