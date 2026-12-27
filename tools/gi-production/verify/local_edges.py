"""Replay 720p R8 and local Gallery captures. Pixel coordinates are top left."""
import argparse
import json
from pathlib import Path
import sys
import zipfile

sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT

sys.path.insert(0, str(Path(__file__).resolve().parent/"comparison/unity"))
import walks
from walks import np, require
from borrow import geometry, project
from gallery_replay import MODES, MASKS, door_pose, check_log
import cv2 as cv

cv.setNumThreads(1)
CACHE = CACHE_ROOT
SPOTS = {("door", 41): [(523, 621, 0, 1), (523, 635, 1, 0), (63, 579, 0, 1), (72, 574, 0, 1)],
         ("tour", 10): [(762, 0, 1, 0)],
         ("tour", 160): [(1030, 495, 1, 0)], ("tour", 324): [(558, 136, 1, 0)],
         ("tour", 149): [(743, 112, 1, 0), (467, 2, 1, 0)], ("tour", 57): [(405, 384, 0, 1)],
         ("tour", 59): [(719, 491, 0, 1)], ("tour", 69): [(711, 497, 0, 1)],
         ("tour", 105): [(329, 409, 0, 1)], ("tour", 136): [(131, 166, 1, 0)],
         ("tour", 265): [(1130, 545, 0, 1)]}


def rgb(raw):
    im = cv.imdecode(np.frombuffer(raw, np.uint8), cv.IMREAD_UNCHANGED)
    require(im is not None and im.shape in ((720, 1280, 3), (720, 1280, 4))
            and im.dtype == np.uint8 and (im.shape[2] == 3 or cv.minMaxLoc(im[:, :, 3])[0] == 255),
            "not opaque RGB 720p")
    return cv.cvtColor(im, cv.COLOR_BGR2RGB)


def pairs(img, dx, dy):
    a, b = img[:720-dy, :1280-dx], img[dy:, dx:]
    r, g, b = cv.split(cv.absdiff(a, b))
    return cv.max(cv.max(r, g), b)


def report(scene, boxes, route, tick, x, y, dx, dy, images):
    pts = [(x, y), (x+dx, y+dy)]
    p, obj, axis, sign = project(scene, boxes, route, tick, pts)
    names = [scene["objects"][i]["name"]+"."+"-+"[int(s > 0)]+"xyz"[a]
             for i, a, s in zip(obj, axis, sign)]
    rows = [[im[v, u].tolist() for u, v in pts] for im in images]
    return dict(tick=tick, pixels=pts, surfaces=names, xyz=p.round(7).tolist(), rgb=rows)


def same_plane(top, scene, boxes, route, tick, now, dx, dy, images, indirect):
    # Replay all strong edges, excluding the separate zero-response case.
    y, x = np.nonzero(now > 10)
    keep = indirect[y, x].any(axis=1) & indirect[y+dy, x+dx].any(axis=1)
    y, x = y[keep], x[keep]
    if not len(x):
        return
    points = np.column_stack([x, y])
    _, obj, axis, sign = project(scene, boxes, route, tick, np.vstack([points, points+[dx, dy]]))
    face = 6*obj + 2*axis + (sign > 0)
    a, b = np.split(face, 2)
    for f in np.unique(a[a == b]):
        rows = np.flatnonzero((a == f) & (b == f))
        j = rows[now[y[rows], x[rows]].argmax()]
        gap = int(now[y[j], x[j]])
        if gap > top.get(int(f), {}).get("gap", 0):
            top[int(f)] = dict(gap=gap, **report(scene, boxes, route, tick, int(x[j]), int(y[j]),
                                                dx, dy, images))


def stable_peak(top, label, scene, boxes, route, tick, now, dx, dy, images, indirect):
    # Exclude uncertain visibility ties in the analytical attribution. This
    # additional ranking changes neither the two-code gate nor the raw peak.
    current = top.get(label, {}).get("gap", 2)
    y, x = np.nonzero(now > current)
    if not len(x):
        return
    keep = indirect[y, x].any(axis=1) & indirect[y+dy, x+dx].any(axis=1)
    y, x = y[keep], x[keep]
    order = np.argsort(-now[y, x])
    delta = np.array([(i, j) for i in (-1, 1) for j in (-1, 1)]+[(0, 0)])/32
    delta = np.vstack([delta, delta+[dx, dy]])
    for start in range(0, len(x), 64):
        ix = order[start:start+64]
        q = np.column_stack([x[ix], y[ix]])[:, None]+delta
        p, obj, axis, sign = project(scene, boxes, route, tick, q.reshape(-1, 2))
        face = (6*obj+2*axis+(sign>0)).reshape(len(ix), -1)
        ok = (face == face[:, :1]).all(axis=1) & np.isfinite(p).reshape(len(ix), -1).all(axis=1)
        if ok.any():
            j = ix[ok.argmax()]
            top[label] = dict(gap=int(now[y[j], x[j]]),
                              **report(scene, boxes, route, tick, int(x[j]), int(y[j]), dx, dy, images))
            break


def shared_planes(scene, boxes):
    """Group distinct co-oriented faces before visibility and pixel tests."""
    groups = {}
    for obj, mesh in enumerate(scene["objects"]):
        for a in range(3):
            for side in (0, 1):
                groups.setdefault((mesh["finish"], a, side, round(boxes[obj, side, a], 12)), []).append(obj)
    return [(a, side, coord, owners) for (_, a, side, coord), owners in groups.items() if len(owners) > 1]


def cross_plane(top, groups, scene, boxes, route, tick, now, dx, dy, images):
    """Rank different objects separately, retaining zero response on either side."""
    y, x = np.nonzero(now > 2)
    if not len(x):
        return
    frame = scene["frames"][0 if route == "door" else (tick-1) % 360]
    eye = np.array([5.7, 1.55, 2.6] if route == "door" else frame["position"])
    pitch, yaw, _ = np.radians(frame["rotation"])
    forward = [-np.sin(yaw), np.sin(pitch)*np.cos(yaw), -np.cos(pitch)*np.cos(yaw)]
    right = np.cross(forward, [0, 1, 0])
    right /= np.linalg.norm(right)
    up = np.cross(right, forward)
    scale = np.tan(np.pi/6)/360
    ray = forward+(np.outer(x-639.5, right)+np.outer(359.5-y, up))*scale
    other = ray+(dx*right-dy*up)*scale
    delta = np.array([(i, j) for i in (-1, 1) for j in (-1, 1)]+[(0, 0)])/32
    delta = np.vstack([delta, delta+[dx, dy]])
    for a, side, plane, owners in groups:
        if (eye[a]-plane)*(2*side-1) <= 0:
            continue
        # Broad phase uses analytic intersections with the common plane.
        # The small padding is only for rejecting impossible pairs. Test
        # each endpoint's actual nearest surface against all 23 objects.
        u, v = (a+1) % 3, (a+2) % 3
        possible = []
        for r in (ray, other):
            with np.errstate(divide="ignore", invalid="ignore"):
                t = (plane-eye[a])/r[:, a]
                pu, pv = eye[u]+t*r[:, u], eye[v]+t*r[:, v]
            sides = {}
            for i in owners:
                lo, hi = boxes[i]
                sides[i] = ((t > 0) & (pu >= lo[u]-1e-9) & (pu <= hi[u]+1e-9)
                            & (pv >= lo[v]-1e-9) & (pv <= hi[v]+1e-9))
            possible.append(sides)
        for i in owners:
            for j in owners:
                if i == j:
                    continue
                key = (min(i, j), max(i, j), a, side)
                best = top.get(key, {}).get("gap", 2)
                ix = np.flatnonzero(possible[0][i] & possible[1][j] & (now[y, x] > best))
                if not len(ix):
                    continue
                ix = ix[np.argsort(-now[y[ix], x[ix]])]
                for at in range(0, len(ix), 64):
                    ids = ix[at:at+64]
                    q = np.column_stack([x[ids], y[ids]])[:, None]+delta
                    p, obj, axis, sign = project(scene, boxes, route, tick, q.reshape(-1, 2))
                    faces = obj.reshape(len(ids), 2, 5)
                    ok = (faces == np.array([i, j])[:, None]).all(axis=(1, 2))
                    ok &= ((axis == a) & (sign == 2*side-1)).reshape(len(ids), -1).all(axis=1)
                    ok &= np.isfinite(p).reshape(len(ids), -1).all(axis=1)
                    if ok.any():
                        k = ids[ok.argmax()]
                        top[key] = dict(gap=int(now[y[k], x[k]]), finish=scene["objects"][i]["finish"],
                                        **report(scene, boxes, route, tick, int(x[k]), int(y[k]), dx, dy, images))
                        break


def scan(root, base, route, scene):
    door = route == "door"
    ticks = range(10, 161 if door else 373)
    modes = MODES[1:]
    boxes = geometry(scene, door)
    groups, across = shared_planes(scene, boxes), {m: {} for m in modes}
    states, spots, peak, losses, same, stable, lost_pixels = {}, {}, {}, {}, {}, {}, {}
    totals = dict.fromkeys(("files", "off_identical", "dark", "lit", "metal", "matte"), 0)
    stats = {m: dict(changed=0, pairs_gt2=0, frames_gt2=0, pairs_gt10=0, frames_gt10=0) for m in modes}
    for folder in (root, base):
        for m in MODES:
            check_log((folder/route/(m+".log")).read_bytes(), m, route, m, capture=True)
            require({p.name for p in (folder/route/m).glob("*.png")} ==
                    {f"{t:03}.png" for t in ticks}, f"{folder}/{route}/{m} frame set")
    for t in ticks:
        raw, old = [[(folder/route/m/f"{t:03}.png").read_bytes() for m in MODES] for folder in (root, base)]
        totals["files"] += 3
        require(raw[0] == old[0], f"off change {route} {t}")
        totals["off_identical"] += 1
        state = door_pose(t) if door else "blackout" if 325 <= t <= 360 else "lit"
        lit = state in ("open", "lit")
        totals["lit" if lit else "dark"] += 1
        for j, m in enumerate(modes, 1):
            stats[m]["changed"] += raw[j] != old[j]
        # Each recurring door pose has the exact same encoded PNGs in
        # both captures. Charge the edge counts once per captured frame.
        if door:
            if state in states:
                stored, counts = states[state]
                require(stored == (raw, old), f"door image drift {t}")
                for m, d in counts.items():
                    for k, v in d.items():
                        stats[m][k] += v
                if lit:
                    totals["metal"] += 46*24
                    totals["matte"] += 180*140
                continue
            states[state] = ((raw, old), {})
        elif t <= 12:
            states[t] = raw, old
        elif t >= 370:
            require(states[t-360] == (raw, old), f"loop return {t}")
        off, shared, indirect = map(rgb, raw)
        if not lit:
            require(np.array_equal(off, shared) and not indirect.any() and np.array_equal(off, rgb(old[1]))
                    and not rgb(old[2]).any(), f"dark frame changed {route} {t}")
            continue
        regions = [(550, 460, 730, 600), (86, 513, 132, 537)] if door else MASKS.get(t, ())
        for i, (l, u, r, d) in enumerate(regions):
            box = np.s_[u:d, l:r]
            diff = cv.absdiff(shared[box], off[box])
            if i == 0:
                require((shared[box][:, :, 0] > off[box][:, :, 0]).all() and
                        indirect[box].any(axis=2).all(), f"missing matte {route} {t}")
            else:
                require(diff.max() <= 1 and not indirect[box].any(), f"metal change {route} {t}")
            totals["metal" if i else "matte"] += (r-l)*(d-u)
        for j, (m, img) in enumerate(zip(modes, (shared, indirect)), 1):
            before = rgb(old[j])
            images = (off, before, img)
            if (route, t) in SPOTS:
                spots[str(t)+m] = [report(scene, boxes, route, t, *a, images) for a in SPOTS[route, t]]
            if door:
                spots["row"+m] = [im[675, [565, 620, 660, 725, 780, 830], 0].tolist() for im in images]
            if j == 2:
                black = cv.inRange(img, (0, 0, 0), (0, 0, 0))
                lost = cv.bitwise_and(black, cv.bitwise_not(cv.inRange(before, (0, 0, 0), (2, 2, 2))))
                if cv.countNonZero(lost):
                    losses[t] = cv.countNonZero(lost)
                    y, x = np.nonzero(lost)
                    lost_pixels[t] = np.column_stack((x, y, off[y, x], before[y, x], shared[y, x])).tolist()
            n2, n10 = 0, 0
            for dx, dy in ((1, 0), (0, 1)):
                previous, now = pairs(before, dx, dy), pairs(img, dx, dy)
                now[previous > 2] = 0
                n2 += cv.countNonZero(cv.compare(now, 2, cv.CMP_GT))
                n10 += cv.countNonZero(cv.compare(now, 10, cv.CMP_GT))
                # Also require smooth direct input for a second ranking.
                for label in (m, m+"+off"):
                    if label != m:
                        now[pairs(off, dx, dy) > 2] = 0
                        stable_peak(stable, m, scene, boxes, route, t, now, dx, dy, images, indirect)
                        cross_plane(across[m], groups, scene, boxes, route, t, now, dx, dy, images)
                    same_plane(same.setdefault(label, {}), scene, boxes, route, t, now, dx, dy,
                               images, indirect)
                    _, gap, _, (x, y) = cv.minMaxLoc(now)
                    if gap > peak.get(label, {}).get("gap", 0):
                        peak[label] = dict(gap=int(gap), **report(scene, boxes, route, t, x, y, dx, dy, images))
            counts = dict(pairs_gt2=n2, pairs_gt10=n10, frames_gt2=int(n2>0), frames_gt10=int(n10>0))
            for k, v in counts.items():
                stats[m][k] += v
            if door:
                states[state][1][m] = counts
    same = {k: sorted(v.values(), key=lambda row: -row["gap"]) for k, v in same.items()}
    across = {k: sorted(v.values(), key=lambda row: -row["gap"]) for k, v in across.items()}
    return dict(totals=totals, stats=stats, peak=peak, new_black=losses, controls=spots, planes=same,
                stable=stable, coplanar=across, black_xy_off_beforeisolated_shared=lost_pixels)


def seam_probe(scene, tables, fields, center, raw, finite=False):
    """Check the apparently continuous plaster seam at the top of the portal."""
    import base64
    import contacts
    from localmesh_origins import origins

    order = list(dict.fromkeys(m["finish"] for m in scene["objects"]))
    layout = np.argsort([order.index(m["finish"]) for m in scene["objects"]], kind="stable")
    levels = np.frombuffer(base64.b64decode(fields[10]["Levels"]), np.uint8).astype(int)
    with zipfile.ZipFile(walks.P1/"resume-contacts.zip") as archive:
        old = next(r for r in map(json.loads, archive.read("fields.jsonl").splitlines()) if r["Key"] == 10)
    require(old["Levels"] == fields[10]["Levels"] and levels[94] == 6 and levels[106] == 4
            and 106 not in tables and tables[94].name == "EastPier.+z", "changed chart ordering")
    uv = {face: origins(m, local=finite) for face, m in tables.items()}
    digest = walks.digest(b"".join(uv[i].astype("<f4").tobytes() for i in sorted(uv)))
    expected = ("c2cea097eba468554665d088c90252efe09c4a3b48e9e6fdde59d4c72a219462" if finite else
                "9958f3b37fcb4196798ea9ee87ebbff9ce30417c1d733dae9bdbd60b7403d9ab")
    require(digest == expected, "different packed origins")
    m = tables[94]
    def corners(face):
        i = layout[face//12]
        return raw[i, np.array(scene["objects"][i]["indices"]).reshape(-1, 3)[face%12]]
    pier = corners(95)[[0, 2]]
    lintel = corners(106)[[1, 2]]
    require((pier[:, 2] == lintel[:, 2]).all() and not np.array_equal(lintel, pier),
            "changed edge identity")
    k = m.slots.index(3338)
    site = np.asarray(m.sites[k], float)
    require(np.array_equal(site, (pier[1]-center)[:2]), "wrong corner site")
    gap = min(abs(float(v-edge)) for box in m.domain[2]
              for v, span in zip(m.sites[k], box) for edge in span if v != edge)
    offsets = np.r_[0, np.cumsum((levels+1)*(levels+2)//2)]
    def regular(face, i, j, slot):
        n = levels[face]
        require(offsets[face]+i*(2*n+3-i)//2+j == slot, "changed regular site ID")
        a, b, c = corners(face)-center
        x, y = np.array([i+.01, j+.01], "f")/np.float32(n+.03)
        return (a+(b-a)*x+(c-a)*y)[:2]
    origins_xy = [regular(106, 0, 4, 3478), regular(107, 4, 0, 3503),
                  regular(95, 0, 6, 3338), uv[94][k]]
    light = np.asarray(fields[10]["Light"])
    require(np.array_equal(light[3478], light[3503]), "separated diagonal twins")
    p, obj, axis, sign = project(scene, geometry(scene, False), "tour", 10, [(762, 0), (763, 0)])
    boxes = np.stack([raw.min(axis=1), raw.max(axis=1)], axis=1)[layout]
    weights, ids, _, face, _ = contacts.taps(boxes, levels, axis, sign, np.argsort(layout)[obj], p)
    require(list(face) == [106, 95], "seam selected different triangles")
    cell, weights[1] = m.locate((p[1]-center)[:2])
    ids[1] = [m.slots[i] for i in cell]
    return dict(lintel=lintel.tolist(), pier=pier.tolist(), site=site.tolist(), min_gap=gap,
                rebased_xy_3478_3503_old3338_3338=np.array(origins_xy).tolist(),
                red_old_new={i: [old["Light"][i][0], light[i, 0]] for i in (3478, 3503, 3482, 3337, 3338)},
                probes=p.tolist(), slots=ids.tolist(), weights=weights.tolist(),
                incident=(weights[:, :, None]*light[ids]).sum(axis=1).tolist())


def chart_weights(scene, path, snap, flip=False, finite=False):
    """Reconstruct chart taps at the disputed pixel centers in either trial."""
    import localmesh as lm
    with path.open() as f:
        fields = {d["Key"]: d for d in map(json.loads, f)}
    result = {}
    for opened, key, samples, digest in (
        (True, 1041, [(41, 63, 579), (41, 72, 574), (41, 93, 581), (41, 69, 581)],
         "993a29fe39c53cfa6bd8fdd7dbc7fec486f37b98ad5cd4c6d364e8a4d153823d"),
        (False, 1010, [(57, 405, 384), (59, 719, 491), (69, 711, 497), (105, 329, 409), (160, 1030, 494)],
         "72dae9b1362579f1785bbe810aecc5dd202aee8f0e8131611ca5d21574f3f72e"),
    ):
        if flip:
            digest = ("bdac26909e59f1b73e8546582eab35d31b7f2bd2081758e1449ace914fc08222" if opened else
                      "f863e8ea3bc320057f68da58413f34290cb627c05be5d0efdddec72103b26b9f")
        elif snap:
            digest = ("d21285f96067da681b042f0b4f025f684910ca2f3e9993796c1da05e89df796d" if opened else
                      "f174d24f6eb9ed6333abad401fa5cab9abf23216dd6da53d3719efe093a57f75")
        tables = lm.charts(scene, fields[key], opened, True, medial=True, snap=snap, flip=flip)
        require(walks.digest(lm.directory(tables)) == digest, "chart mismatch")
        boxes = geometry(scene, opened)
        raw = np.array([np.array([v["p"] for v in m["vertices"]], np.float32)
                        + np.array(m["position"], np.float32) for m in scene["objects"]])
        if opened:
            i, = [i for i, m in enumerate(scene["objects"]) if m["name"] == "Partition"]
            raw[i, :, 1] += 10
        center = (raw.min(axis=(0, 1))+raw.max(axis=(0, 1)))*np.float32(.5)
        if flip and not opened:
            result["seam"] = seam_probe(scene, tables, fields, center, raw, finite)
        if finite:
            from localmesh_origins import origins
            uv = [origins(m, local=True) for m in tables.values()]
            digest = walks.digest(b"".join(a.astype("<f4").tobytes() for a in uv))
            expected = ("45d39e43a8527d5c2313455a96b086346c9d88ff81ace040af45279bb87173fe" if opened else
                        "c2cea097eba468554665d088c90252efe09c4a3b48e9e6fdde59d4c72a219462")
            require(digest == expected, "wrong finite origins")
            result["open" if opened else "sealed"] = dict(
                digest=digest, changed={m.name: int((a != origins(m)).any(axis=1).sum())
                                        for a, m in zip(uv, tables.values(), strict=True)})
        for t, x, y in samples:
            route = "door" if opened else "tour"
            rows = result[f"{route}/{t}/{x},{y}"] = []
            data = project(scene, boxes, route, t, [(x, y), (x, y+1)])
            for point, owner, axis, sign in zip(*data):
                m, = [m for m in tables.values()
                      if m.owner == owner and m.axis == axis and m.side == (sign > 0)]
                uv = [(axis+1) % 3, (axis+2) % 3]
                cell, weights = m.locate((point-center)[uv])
                slots = [m.slots[j] for j in cell]
                coords = np.array([m.sites[j] for j in cell], float) + center[uv]
                row = dict(name=m.name, sites=slots, coords=coords.round(7).tolist(),
                           weights=np.round(weights, 6).tolist())
                if opened:
                    row["incident_red"] = float(np.asarray(fields[key]["Light"])[slots, 0] @ weights)
                rows.append(row)
    return result


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--base", type=Path, default=CACHE/"gi-bary8-images")
    cli.add_argument("--root", type=Path, default=CACHE/"gi-local-proof")
    weights = cli.add_mutually_exclusive_group()
    weights.add_argument("--first-weights", type=Path, metavar="FIELD",
                         help="Only inspect original medial taps with the strict CPU field export")
    weights.add_argument("--snap-weights", type=Path, metavar="FIELD",
                         help="Only inspect corrected taps with the corresponding CPU field export")
    weights.add_argument("--flip-weights", type=Path, metavar="FIELD",
                         help="Only inspect flipped taps with the corresponding CPU field export")
    weights.add_argument("--finite-weights", type=Path, metavar="FIELD",
                         help="Inspect finite footprint origins with the corresponding CPU field export")
    args = cli.parse_args()
    with zipfile.ZipFile(walks.INPUT) as z:
        scene = json.loads(z.read("Gallery.json"))
    field = args.first_weights or args.snap_weights or args.flip_weights or args.finite_weights
    if field:
        print(json.dumps(chart_weights(scene, field, not args.first_weights,
                                       bool(args.flip_weights or args.finite_weights), bool(args.finite_weights))))
        return
    for route in ("door", "tour"):
        print(json.dumps({route: scan(args.root, args.base, route, scene)}), flush=True)


if __name__ == "__main__":
    main()
