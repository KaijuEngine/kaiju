"""Offline audit of the first local field donor diagnostics. No solver launch."""
import argparse
import base64
from collections import Counter
from fractions import Fraction as F
import json
from pathlib import Path
import runpy

import contacts
import cuts
import localmesh as lm
from localmesh_origins import origins
import walks as w
from walks import np, require


def classify(boxes, owner, p):
    boundary = False
    for k, (lo, hi) in enumerate(boxes):
        if k == owner:
            continue
        spans = tuple(zip(lo, p, hi))
        if all(a < t < b for a, t, b in spans):
            return "inside"
        if all(a <= t <= b for a, t, b in spans):
            boundary = True
    return "boundary" if boundary else "free"


def penetrate(boxes, owner, p, q):
    """Check the open segment against the open interior of each foreign box."""
    for k, (lo, hi) in enumerate(boxes):
        if k == owner:
            continue
        left, right = F(0), F(1)
        for a, b, x, y in zip(lo, hi, p, q):
            if x == y:
                if not a < x < b:
                    right = -1
                    break
                continue
            low, high = sorted(((a-x)/(y-x), (b-x)/(y-x)))
            left, right = max(left, low), min(right, high)
        if left < right:
            return True
    return False


def geometry(scene, parts, opened):
    # Independently replay candidate.go's grouped face order, FP32 center
    # and extent conversions and the rebase used by incident.sceneCenter.
    ids = {o["name"]: k for k, o in enumerate(scene["objects"])}
    bounds = []
    for p in parts:
        c = np.asarray(p["center"], float)
        if opened and p["name"] == "Partition":
            c[1] += 10
        r = np.asarray(p["size"], float)*.5
        bounds.append(c.astype(np.float32)+np.array([-r, r], np.float32))
    bounds = np.stack(bounds)
    bounds -= (bounds[:, 0].min(axis=0)+bounds[:, 1].max(axis=0))*.5
    boxes = cuts.boxes(scene, opened, True)
    for p, box in zip(parts, bounds, strict=True):
        require(np.array_equal(box, np.asarray(boxes[ids[p["name"]]], float)), "wrong box")
    return boxes


def point(m, boxes, uv):
    p = [F(0)]*3
    axis = m.axis
    box = np.asarray(boxes[m.owner], np.float32)
    a = box[m.side, axis]
    extent = box[1]-box[0]
    area = extent[(axis+1)%3]*extent[(axis+2)%3]
    normal = area*(np.float32(1)/np.sqrt(area*area))
    lift = normal*max(np.float32(1e-6), abs(a)*normal*np.float32(2**-19))
    p[axis] = F(float(a+(lift if m.side else -lift)))
    p[(axis+1)%3], p[(axis+2)%3] = uv
    return p


def slots(parts, meshes, field, data, opened):
    levels = np.frombuffer(base64.b64decode(field["Levels"]), np.uint8).astype(int)
    offsets = np.r_[0, np.cumsum((levels+1)*(levels+2)//2)]
    active, cut = set(), set()
    seeds = Counter()
    for face, m in meshes.items():
        part = parts[face//12]
        require(m.name == part["name"]+"."+"-+"[face%4//2]+"xyz"[face%12//4], "wrong chart")
        require(m.base == offsets[face] and face%2 == 0, "wrong base")
        cut.update(range(m.base, offsets[face+2]))
        for slot in m.slots:
            require(slot not in active, "aliased slot")
            active.add(slot)
            src = int(np.searchsorted(offsets, slot, side="right"))-1
            stride = offsets[src+1]-offsets[src]
            # Initial overlay changed face before evaluating the seed.
            seeds[face, face*stride+slot-offsets[src]] += 1
    inactive = sorted(cut-active)
    require(active <= cut and offsets[-1] == 6228, "invalid routing")
    for key, row in data.items():
        if (key == 1041) != opened:
            continue
        light = np.asarray(row["Light"])
        require(light.shape == (6228, 3) and np.isfinite(light).all() and light.min() >= 0, "invalid field")
        require(not light[inactive].any(), "inactive slots lit")
        if key in (325, 328, 360):
            require(not light.any(), "blackout leak")
    print("inactive", len(inactive), "reused seeds within pairs", sum(n-1 for n in seeds.values()))


def audit(scene, fields, parts, data, log, opened):
    key, sites = (1041, 6100) if opened else (1010, 6096)
    boxes = geometry(scene, parts, opened)
    meshes = lm.charts(scene, fields[key], opened, True)
    require(w.digest(lm.directory(meshes)) in log, "changed directory")
    samples = {face: origins(m) for face, m in meshes.items()}
    print("open" if opened else "sealed", "sites", sites)
    slots(parts, meshes, fields[key], data, opened)
    counts, starts, ends, projections, dropped = Counter(), Counter(), Counter(), Counter(), Counter()
    largest = F(0)
    for line in log.splitlines():
        if not line.startswith("miss ") or int(line.split()[2]) != sites:
            continue
        _, kind, _, rawface, x, y, *rest = line.split()
        face = int(rawface)&~1
        m = meshes[face]
        u, v, blocks = m.domain
        require(tuple(map(float, rest[:4])) == (*u, *v), "bounds mismatch")
        counts[kind] += 1
        uv = (F(float(x)), F(float(y)))
        hit = m.locate(uv, exact=True)
        p = point(m, boxes, uv)
        start = classify(boxes, m.owner, p)
        starts[kind, start] += 1
        if kind == "Outside":
            # The log contains no original U,V. A bounded hull projection
            # estimates coverage only. Full recomputation can change cells.
            adjusted = tuple(min(max(t, lo), hi) for t, (lo, hi) in zip(uv, (u, v)))
            require(hit is None and adjusted != uv, "not outside")
            largest = max(largest, *(abs(a-b) for a, b in zip(uv, adjusted)))
            cls = classify(boxes, m.owner, point(m, boxes, adjusted))
            projections[m.name, cls, bool(m.locate(adjusted, exact=True))] += 1
            continue
        if kind == "Uncovered":
            require(hit is None and start == "inside" and
                    any(all(a < t < b for t, (a, b) in zip(uv, rect)) for rect in blocks),
                    "missed uncovered donor")
            continue
        require(hit is not None, "missing lookup for blocked donor")
        cell, weights = hit
        support = {m.slots[i] for i, weight in zip(cell, weights) if weight > 0}
        dropped_key = face, uv
        if kind == "Empty":
            require(all(dropped[dropped_key, slot] > 0 for slot in support), "missing rejected leg")
            for slot in support:
                dropped[dropped_key, slot] -= 1
            continue
        require(kind == "Blocked" and len(rest) == 7, "unexpected row")
        slot = int(rest[4])
        require(slot in support, "wrong source ID")
        dropped[dropped_key, slot] += 1
        q_uv = np.asarray(rest[5:], np.float32)
        require(np.array_equal(q_uv, samples[face][m.slots.index(slot)]), "wrong trace endpoint")
        q = point(m, boxes, tuple(F(float(e)) for e in q_uv))
        rounded = [a+lm.fp32(b-a) for a, b in zip(p, q)]
        ends[classify(boxes, m.owner, q), penetrate(boxes, m.owner, p, q),
             penetrate(boxes, m.owner, p, rounded)] += 1
        if start == "free":
            print("free start rejected by BVH", line)
    expected = (14, 126, 102, 51) if opened else (8, 190, 165, 83)
    require(tuple(counts[k] for k in ("Outside", "Uncovered", "Blocked", "Empty")) == expected, "missing rows")
    require(ends["free", False, False] == counts["Blocked"], "blocked leg penetrates a box")
    require(starts["Empty", "boundary"] == counts["Empty"] and
            starts["Blocked", "boundary"]+opened == counts["Blocked"] and
            sum(dropped.values()) == int(opened), "changed support classification")
    require(sum(n for (_, _, found), n in projections.items() if found) == (12 if opened else 8) and
            largest == F(1, 2**21), "changed projection estimate")
    print("start", starts)
    print("end / exact penetration / FP32 direction penetration", ends)
    print("rejected legs outside Empty", sum(dropped.values()))
    print("hull projection / start / lookup", projections, "max displacement", float(largest))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="folder with gi-local0 and gi-localdiag files")
    folder = parser.parse_args().folder
    log = (folder/"gi-localdiag.log").read_text(encoding="utf8")
    # Build timings vary. Pin all the diagnostic rows in their original
    # order and both field payloads independently of time and log newlines.
    rows = "".join(s+"\n" for s in log.splitlines() if s.startswith("miss "))
    require(w.digest(rows.encode()) == "a702583e4bce3274863b81105106862cfb3f905756e2fcb0fd5a4a297a99e245",
            "different donor diagnostics")
    raw = (folder/"gi-localdiag.jsonl").read_bytes()
    require(raw == (folder/"gi-local0.jsonl").read_bytes() and
            w.digest(raw) == "f8235cf923d1b2e6f38e2d0ce3422fab255f744df0570bb1ad268d20819c04f3", "changed run")
    scene, fields = lm.inputs()
    rows = list(map(json.loads, raw.splitlines()))
    data = {r["Key"]: r for r in rows}
    require(len(rows) == len(data) and fields.keys() == data.keys() and
            all(fields[k]["Levels"] == data[k]["Levels"] for k in fields), "wrong pose or levels")
    parts = json.loads(runpy.run_path(str(contacts.TRUTH/"truth.py"))["scene"]())["parts"]
    for opened in (False, True):
        audit(scene, fields, parts, data, log, opened)


if __name__ == "__main__":
    main()
