"""Independent CPU replay of the Windows constrained Gallery calibration.

    python -B localgame_score.py CAPTURES --archive NEW.zip
    python -B localgame_score.py --replay NEW.zip

Add --snap on both commands for the footprint correction, or --flip for
the corrected sites with the interior edges flipped. Use --finite for
the same connectivity with finite blocker edges controlling the origins.
Use --display-joint for the publication-only correction on that solver.
Only readback diagnostics belong here. Never use these launches for timing.
"""
import argparse
import base64
import csv
import json
from pathlib import Path
import re
import zipfile

import contacts
import localmesh
import walks as w
from walks import np, require
import walks_score

STRICT = w.P1 / "resume-local.zip"
SNAP = w.P1 / "resume-snap.zip"
FLIP = w.P1 / "resume-flip.zip"
FINITE = w.P1 / "resume-finite.zip"
DISPLAY = w.P1 / "resume-display.zip"
HASHES = {STRICT: "ef9abc99a8825a1deaa2d11f765ac3ef835d1bd942405d55591c3eefae8d4f45",
          SNAP: "7c87e33d4bb7a88f9970210fd5224a3bc25c5b5ad7c234a7c27c6e0cef1f4504",
          FLIP: "d333264235a085441bf37e256a5db3d88758f9413eb636781f315056a6400548",
          FINITE: "1620f79ab134f89da5db39539cd0fb8e573e7526b9824a94e371890521234e88",
          DISPLAY: "739eca218eb427c1db99b491ab701121753582b674a0644c495698aabc765f1a",
          w.REFERENCE: "0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216",
          w.INPUT: "355842971d48248cf74ade128c640c14a8e23532fc425e3272c6951807a03160"}
CHARTS = {STRICT: ("72dae9b1362579f1785bbe810aecc5dd202aee8f0e8131611ca5d21574f3f72e",
                   "993a29fe39c53cfa6bd8fdd7dbc7fec486f37b98ad5cd4c6d364e8a4d153823d"),
          SNAP: ("f174d24f6eb9ed6333abad401fa5cab9abf23216dd6da53d3719efe093a57f75",
                 "d21285f96067da681b042f0b4f025f684910ca2f3e9993796c1da05e89df796d"),
          FLIP: ("f863e8ea3bc320057f68da58413f34290cb627c05be5d0efdddec72103b26b9f",
                 "bdac26909e59f1b73e8546582eab35d31b7f2bd2081758e1449ace914fc08222")}
CHARTS[FINITE] = CHARTS[FLIP]
CHARTS[DISPLAY] = ("7c1ccbd9bab567d11fc942761ff536ebe16953fb9c8f415215c8b3b2e4c1bf56",
                   "7666fe0371bc723cdddf8d4ba172ffd128d61c31d637642ddb143dcdeb80845b")
FORMATS = {STRICT: "localgame-linear-v1", SNAP: "localgame-snap-linear-v1",
           FLIP: "localgame-flip-linear-v1", FINITE: "localgame-finite-linear-v1",
           DISPLAY: "localgame-display-linear-v1"}
FIELDS = {STRICT: "gi-localstrict.jsonl", SNAP: "gi-localsnap.jsonl",
          FLIP: "gi-localflip.jsonl", FINITE: "gi-localfinite.jsonl", DISPLAY: "gi-localdisplay.jsonl"}
ARMS = ("off", "shared")
TICKS = {"tour": range(10, 373), "door": range(10, 161)}
COUNTS = {"tour": 11404, "door": 6498, "west": 56, "floor": 34}
# Full-frame samples outside the archived 8-pixel grid. Keep the failed wedge
# and two preceding edge pairs available without storing 400 MiB of images.
DETAIL = {("door", 41): [(62, 579), (63, 579), (64, 579), (523, 621), (523, 622), (523, 635), (524, 635)]
                        + [(x, 675) for x in (565, 620, 660, 725, 780, 830)],
          ("tour", 160): [(1030, 495), (1031, 495)]}
SEAM = ("tour", 10)
FINITE_DETAIL = {**DETAIL, SEAM: [(762, 0), (763, 0)]}
DISPLAY_DETAIL = {**DETAIL, SEAM: FINITE_DETAIL[SEAM] + [(489, 72), (490, 72)]}


def samples(variant):
    return {DISPLAY: DISPLAY_DETAIL, FINITE: FINITE_DETAIL}.get(variant, DETAIL)


def inputs(variant):
    for path in (w.INPUT, w.REFERENCE, variant):
        require(w.digest(path.read_bytes()) == HASHES[path], "Changed reference " + path.name)
    with zipfile.ZipFile(variant) as z:
        rows = [json.loads(s) for s in z.read(FIELDS[variant]).splitlines()]
        fields = {r["Key"]: r for r in rows}
    require(len(rows) == len(fields) == 19 and set(fields) == set(w.TICKS) | {1010, 1041},
            "Wrong field identities")
    return fields


def check_log(lines, route, mode, variant):
    require(not any(re.search(r"elapsed_ns=|AFTERLIGHT_(?:PASSES|LATE|REUSE|INVALID|DONE|MEASURE)|"
                              r'tick,ns,sequence|panic:|fatal error:|"level":"ERROR"', s)
                    for s in lines), "Invalid or timed readback")
    keep = [s for s in lines if s.startswith(("AFTERLIGHT_RGB ", "Afterlight tick="))
            or "directions=" in s]
    active = mode == "shared"
    sampler = "temporal16" if route == "tour" else "orders16"
    require([s for s in keep if "directions=" in s] == ([sampler+" directions=168"] if active else []),
            "Wrong capture sampler")
    states = [s for s in keep if s.startswith("Afterlight tick=")]
    ticks = ([10, 60, 180] if route == "tour" else
             [10, 39, 40, 41, 42, 60, 79, 80, 81, 82, 120, 121, 122, 150])
    require([s.split()[1] for s in states] == [f"tick={t}" for t in ticks], "Missing GI state")
    donors = (9290, 9838) if variant in (FINITE, DISPLAY) else (9284, 9832)
    for tick, state in zip(ticks, states):
        require(f" mode={mode} route={route} receiver=adaptive GI=" in state and
                " Skipped:0 " in state and " Fallback: Donors:" in state, "Invalid state")
        # This status may precede the render by one submission during a door switch.
        switching = route == "door" and tick in (41, 81, 121)
        expected = donors if switching else [donors[int(route == "door" and not dark(route, tick))]]
        require(("Faces:276 Sites:6228 Lights:1 " in state and " Orders:16 " in state and
                 any(f"Donors:{n} " in state for n in expected)) if active else
                "Faces:0 Sites:0 Lights:0 " in state, "Unexpected Gallery field")
    markers = [s.split() for s in keep if s.startswith("AFTERLIGHT_RGB ")]
    images = {}
    for tick, line in zip(TICKS[route], markers, strict=True):
        require(line[:6] == ["AFTERLIGHT_RGB", route, mode, str(tick), "1280x720", "1280x720"]
                and len(line) == 8 and re.fullmatch("[a-f0-9]{64}", line[6]) and line[7].isdecimal(),
                "Invalid display proof")
        images[tick] = line[6], int(line[7])
    if route == "tour":
        require(len(set(images.values())) == 325 and
                all(images[t] == images[t+360] for t in range(10, 13)), "Bad tour repeat")
    else:
        require(len(set(images.values())) == 2 and
                all(images[t] == images[10 if dark(route, t) else 41] for t in images), "Bad door repeat")
    return keep, images


def dark(route, tick):
    return 325 <= tick <= 360 if route == "tour" else (tick-1)//40 % 2 == 0


def collect(folder, variant=STRICT):
    require(not list(folder.rglob("*.csv")), "Keep timing runs separate from readbacks")
    files, records = {}, {}
    detail = samples(variant)
    for route in TICKS:
        for mode in ARMS:
            p = folder/route/mode
            lines = p.with_suffix(".log").read_text(encoding="utf8").splitlines()
            lines, _ = check_log(lines, route, mode, variant)
            files[f"{route}/{mode}.log"] = ("\n".join(lines)+"\n").encode()
            ticks = {i for r, i in w.VIEWS if r == route}
            require({f.name for f in p.glob("*.rgba16")} == {f"{i:03}.rgba16" for i in ticks},
                    "Missing or extra HDR file")
            for i in sorted(ticks):
                name = f"{route}/{mode}/{i:03}.rgba16"
                data = (folder/name).read_bytes()
                im = np.frombuffer(data, "<f2").reshape(720, 1280, 4)
                require(np.isfinite(im).all() and im.min() >= 0, f"Invalid full image {name}")
                files[name] = im[4::8, 4::8].tobytes()
                records[name] = dict(full=w.digest(data), grid=w.digest(files[name]),
                                     peak=float(im[:, :, :3].max()),
                                     details=[im[y, x, :3].tolist() for x, y in detail.get((route, i), [])])
    files["manifest.json"] = json.dumps(dict(format=FORMATS[variant], timing=False, frames=records),
                                         indent=2, allow_nan=False).encode()
    return files


def verify(files, source, variant=STRICT):
    manifest = json.loads(files["manifest.json"])
    require(manifest["format"] == FORMATS[variant] and manifest["timing"] is False,
            "Wrong readback or calibration variant")
    records = manifest["frames"]
    detail = samples(variant)
    wanted = {f"{r}/{m}/{i:03}.rgba16" for r, i in w.VIEWS for m in ARMS}
    logs = {f"{r}/{m}.log" for r in TICKS for m in ARMS}
    require(set(records) == wanted and set(files) == wanted | logs | {"manifest.json"}, "Wrong file set")
    reference = {(s["route"], int(s["tick"])): s["kaiju_off_sha"] for s in
                 csv.DictReader(source.read("measurements.csv").decode().splitlines())}
    for route, ticks in TICKS.items():
        off, on = [check_log(files[f"{route}/{m}.log"].decode().splitlines(), route, m, variant)[1]
                   for m in ARMS]
        for tick in ticks:
            a, b = off[tick], on[tick]
            require(a == b if dark(route, tick) else a[0] != b[0] and a[1] < b[1],
                    f"Display response mismatch {route} {tick}")
    for route, tick in w.VIEWS:
        off, on = [f"{route}/{m}/{tick:03}.rgba16" for m in ARMS]
        for name in (off, on):
            a = np.frombuffer(files[name], "<f2").reshape(14400, 4)
            meta = records[name]
            details = np.array(meta["details"], float).reshape(-1, 3)
            require(len(details) == len(detail.get((route, tick), [])) and
                    ((details >= 0) & (details <= meta["peak"])).all(), "Invalid extra samples")
            require(w.digest(files[name]) == meta["grid"] and re.fullmatch("[a-f0-9]{64}", meta["full"])
                    and np.isfinite(a).all() and 0 <= a.min() and
                    a[:, :3].max() <= meta["peak"] <= 65504, "Bad grid " + name)
        require(records[off]["full"] == reference[route, tick] and
                files[off] == source.read(f"samples/kaiju/{route}/off/{tick:03}.rgba16"),
                f"Direct control changed {route} {tick}")
        if dark(route, tick):
            require(records[off] == records[on] and files[off] == files[on], "Dark response")
        if route == "tour" and dark(route, tick):
            require(records[off]["peak"] == 0, "Blackout light")
    return records


def geometry(scene, fields, opened, variant):
    objects = scene["objects"]
    order = list(dict.fromkeys(m["finish"] for m in objects))
    layout = np.argsort([order.index(m["finish"]) for m in objects], kind="stable")
    boxes, packed = [], []
    for i in layout:
        m = objects[i]
        center = np.array(m["position"]) + [0, 10*int(opened and m["name"] == "Partition"), 0]
        vertices = [v["p"] for v in m["vertices"]]
        for dtype, result in ((float, boxes), (np.float32, packed)):
            v = np.asarray(vertices, dtype=dtype) + center.astype(dtype)
            result.append([v.min(axis=0), v.max(axis=0)])
    packed = np.array(packed)
    origin = (packed[:, 0].min(axis=0)+packed[:, 1].max(axis=0))*.5
    field = fields[1041 if opened else 1010]
    if variant == DISPLAY:
        import local_display
        charts = local_display.charts(scene, field, opened)
        require(w.digest(localmesh.directory(charts.transport)) == CHARTS[FINITE][opened],
                "Display changed transport")
    else:
        charts = localmesh.charts(scene, field, opened, True, medial=True, snap=variant != STRICT,
                                  flip=variant in (FLIP, FINITE))
    require(w.digest(localmesh.directory(charts)) == CHARTS[variant][opened], "Changed chart")
    return np.argsort(layout), np.array(boxes), origin, charts


def predict(scene, geometry_data, field, view, pose):
    # Reconstruct unchanged and cut quads directly from the exported incident
    # slots. The reference walks and captured image never supply interpolation.
    ids, obj, _, _, text = pose
    rows = np.asarray([s.split() for s in text.splitlines()[25:]], float)
    require(np.array_equal(rows[:, 0], ids) and np.array_equal(rows[:, 1], obj), "Wrong primary IDs")
    axis, sign, points = rows[:, 2].astype(int), rows[:, 3], rows[:, 4:]
    return shade(scene, geometry_data, field, view, points, obj, axis, sign), points


def shade(scene, geometry_data, field, view, points, obj, axis, sign):
    inverse, boxes, origin, charts = geometry_data
    levels = np.frombuffer(base64.b64decode(field["Levels"]), np.uint8).astype(int)
    light = np.array(field["Light"])
    require(light.shape == (6228, 3) and np.isfinite(light).all() and light.min() >= 0,
            "Invalid strict field")
    weights, taps, _, face, _ = contacts.taps(boxes, levels, axis, sign, inverse[obj], points)
    for j, f in enumerate(face):
        mesh = charts.get(f - f % 2)
        if mesh is not None:
            a = axis[j]
            hit = mesh.locate((points[j]-origin)[[(a+1)%3, (a+2)%3]])
            require(hit is not None, f"Uncovered local sample {view} {points[j]}")
            tri, weights[j] = hit
            taps[j] = [mesh.slots[v] for v in tri]
    incident = (weights[:, :, None]*light[taps]).sum(axis=1)
    palette = {m["name"]: m for m in scene["finishes"]}
    material = [palette[m["finish"]] for m in scene["objects"]]
    rough = np.array([m["roughness"] for m in material])[obj]
    tint = np.array([m["tint"] for m in material])[obj]
    route, tick = view
    eye = [5.7, 1.55, 2.6] if route == "door" else scene["frames"][(tick-1)%360]["position"]
    delta = eye - points
    cosine = sign*delta[np.arange(len(obj)), axis]/np.linalg.norm(delta, axis=1)
    a = np.minimum((1-rough)**2, np.exp2(-9.28*cosine))*(1-rough)+.0425-.0275*rough
    spec = np.clip(.04*(1.04-1.04*a-.572*rough)+1.04*a+.022*rough-.04, 0, 1)
    return tint*incident*(1-spec[:, None])


def measures(columns):
    ref, *variants = np.concatenate(columns, axis=1)
    result = {"samples": len(ref)}
    for name, vals in zip(("original", "prediction", "captured"), variants, strict=True):
        result[name] = {"error": abs(ref-vals).sum()/ref.sum(), "energy": vals.sum()/ref.sum()}
    return result


def score(files, variant=STRICT):
    fields = inputs(variant)
    detail = samples(variant)
    groups, views, details, full = {}, {}, {}, {}
    with zipfile.ZipFile(w.INPUT) as source, np.load(w.REFERENCE, allow_pickle=False) as saved:
        records = verify(files, source, variant)
        scene = json.loads(source.read("Gallery.json"))
        geometry_data = [geometry(scene, fields, opened, variant) for opened in (False, True)]
        if variant == DISPLAY:
            import localfield
            localfield.check_display([g[3] for g in geometry_data], fields, report=False)
        for route, tick in w.VIEWS:
            view = route, tick
            key, pose = w.primary(scene, *view)
            ids, obj, _, power, _ = pose
            rgb, points = predict(scene, geometry_data[key == 1041], fields[key], view, pose)
            paths = [f"{route}/{arm}/{tick:03}.rgba16" for arm in ARMS]
            frames = [files[name] for name in paths]
            frames.append(source.read(f"samples/kaiju/{route}/on/{tick:03}.rgba16"))
            off, shared, old = [np.frombuffer(b, "<f2").reshape(14400, 4)[ids, :3].astype(float)
                                for b in frames]
            actual = shared - off
            label = f"{route}/{tick:03}"
            if dark(route, tick):
                require(not actual.any() and not rgb.any(), "Unexpected illumination " + label)
                continue
            # A diagnostic bound for the difference of two independently rounded
            # binary16 values, plus a small interpolation allowance.
            gap = abs(actual-rgb)
            ratio = gap.sum()/rgb.sum()
            budget = gap/(np.maximum(shared, off)/1024 + 1e-5)
            require(ratio < .001 and budget.max() <= 1, "Prediction mismatch " + label)
            refs, _, batches = walks_score.read_arrays(saved, key, ids, power)
            values = np.vstack([v @ w.Y for v in (refs[:, 2], old-off, rgb, actual)])
            cells = w.cell(ids)
            exclusions = {c: walks_score.precision(batches[c], (cells == c).sum(), 2)["excluded"]
                          for c in range(15)}
            accepted = np.array([not exclusions[c] for c in range(15)])[cells]
            groups.setdefault(route, []).append(values[:, accepted])
            full.setdefault(route, []).append(values)
            item = measures([values[:, accepted]])
            item.update(rgb_error=ratio, peak_budget=budget.max(), primaries=len(ids))
            item["all"] = measures([values])
            item["excluded"] = {c: reason for c, reason in exclusions.items() if reason}
            views[label] = item
            names = np.array([o["name"] for o in scene["objects"]])[obj]
            if view == ("tour", 221):
                groups["west"] = [values[:, (names == "West") & (points[:, 2] > 4.4)]]
            if view == ("door", 41):
                groups["floor"] = [values[:, (names == "VaultFloor") & (cells == 12)]]
            if view in detail:
                before, after = [np.array(records[p]["details"]) for p in paths]
                details[label] = [{"xy": xy, "added_rgb": v.tolist()}
                                  for xy, v in zip(detail[view], after-before, strict=True)]
                if view == SEAM:
                    from borrow import geometry as bounds, project
                    hits = project(scene, bounds(scene, False), route, tick, detail[view])
                    owners = ["Lintel", "EastPier"]
                    if variant == DISPLAY:
                        owners.extend(["WestPier", "Lintel"])
                    require([scene["objects"][i]["name"] for i in hits[1]] == owners,
                            "Changed seam geometry")
                    prediction = shade(scene, geometry_data[0], fields[key], view, *hits)
                    require((abs(after-before-prediction) <= np.maximum(before, after)/1024 + 1e-5).all(),
                            "Seam prediction mismatch")
                    for sample, value in zip(details[label], prediction, strict=True):
                        sample["predicted_rgb"] = value.tolist()
    groups = {name: measures(cols) for name, cols in groups.items()}
    require(len(views) == 20 and {n: v["samples"] for n, v in groups.items()} == COUNTS, "Wrong coverage")
    for name, item in {**views, **groups}.items():
        v = item["captured"]
        require(v["error"] <= .15 and .95 <= v["energy"] <= 1.05, "Failed screen " + name)
        if name in groups:
            require(v["error"] < item["original"]["error"], "No improvement " + name)
    return dict(variant=variant.name, groups=groups, lit=views, details=details, dark=len(w.VIEWS)-len(views),
                all_points={k: measures(v) for k, v in full.items()}, timing=False)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, nargs="?")
    parser.add_argument("--archive", type=Path)
    parser.add_argument("--replay", type=Path)
    parser.add_argument("--snap", action="store_true", help="Use the snapped chart and corrected field")
    parser.add_argument("--flip", action="store_true", help="Use the flipped chart and field (implies --snap)")
    parser.add_argument("--finite", action="store_true", help="Finite blocker edge distances (implies --flip)")
    parser.add_argument("--display-joint", action="store_true", help="Display-only joins on the finite field")
    args = parser.parse_args()
    if bool(args.folder) == bool(args.replay) or (args.replay and args.archive):
        parser.error("Pass a capture directory [--archive NEW.zip] or --replay ZIP")
    variant = next(v for enabled, v in ((args.display_joint, DISPLAY), (args.finite, FINITE),
                                        (args.flip, FLIP), (args.snap, SNAP), (True, STRICT)) if enabled)
    if args.folder:
        files = collect(args.folder, variant)
    else:
        with zipfile.ZipFile(args.replay) as archive:
            require(len(set(archive.namelist())) == len(archive.namelist()), "Duplicate member")
            files = {name: archive.read(name) for name in archive.namelist()}
    result = json.dumps(score(files, variant), indent=2, allow_nan=False)
    if args.archive:
        with zipfile.ZipFile(args.archive, "x") as archive:
            for name, data in sorted(files.items()):
                archive.writestr(zipfile.ZipInfo(name), data, compress_type=zipfile.ZIP_DEFLATED)
    print(result)


if __name__ == "__main__":
    main()
