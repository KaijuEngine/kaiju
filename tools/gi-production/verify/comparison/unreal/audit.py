"""Offline, advisory Gallery PNG check. Requires NumPy and OpenCV.

python -B tools/gi-production/verify/comparison/unreal/audit.py CAPTURES [--sparse]
python -B tools/gi-production/verify/comparison/unreal/audit.py .cache/gi-bary8-images --self-test

CAPTURES/{tour,door}/{off,shared}/NNN.png are final display images. A clean
screen cannot establish common linear lighting, physical world scale, feature
activation, performance, or equivalent quality. A mirror or zoom is a clue to
investigate camera conventions, never a transform applied to the scored data.
"""
import argparse
from functools import lru_cache
from hashlib import sha256
import json
from pathlib import Path
import sys
import zipfile

import cv2
import numpy as np

sys.path.append(str(Path(__file__).resolve().parents[3]))
from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[5]
BASE = CACHE_ROOT / "gi-base-images"
ARCHIVE = ROOT/"docs/research/gi/p1/resume-contacts.zip"
MANIFEST = "e4776e655745616ee37e3ee9d2cdc53682d6b826aca3bdd2f5ff26e9ecda9908"
SPARSE = {"door": (10, 41, 81, 121, 160), "tour": (10, 133, 177, 221, 324, 325, 360, 361, 372)}
FULL = {r: tuple(range(10, ticks[-1]+1)) for r, ticks in SPARSE.items()}
MODES = ("off", "shared")
LAGS = (-1, 0, 1)
# Relative to the original center of projection. The 16:9 and 9:16 cases
# test a horizontal/vertical FOV mixup. Uniformly scaling world and camera
# together is indistinguishable in a screen-space geometry test.
SCALES = (9/16, .75, .9, .95, 1., 1.05, 1.1, 4/3, 16/9)
ORIENTATIONS = ("native", "mirror_x", "mirror_y", "rotate_180")
# Engineering alarms only. Do not promote these to acceptance criteria.
EDGE_MIN, MARGIN = .35, .03
CODE, SIGNAL = 2, .5


def require(test, message):
    if not test:
        raise ValueError(message)


def control_hashes():
    with zipfile.ZipFile(ARCHIVE) as archive:
        raw = archive.read("frames.sha256")
    require(sha256(raw).hexdigest() == MANIFEST, "unexpected original hash manifest")
    saved = {name: digest for digest, name in (line.split() for line in raw.decode().splitlines())}
    return {(r, t): saved[f"{r}/off/{t:03}.png"] for r in FULL for t in FULL[r]}


def read(path, expected=None):
    raw = path.read_bytes()
    digest = sha256(raw).digest()
    require(not expected or digest.hex() == expected, f"Kaiju original hash mismatch at {path}")
    # Accept RGB/RGBA only. UE screenshots can carry a non-display alpha.
    require(raw[:8] == b"\x89PNG\r\n\x1a\n" and raw[12:16] == b"IHDR"
            and raw[16:25] == bytes.fromhex("00000500000002d008") and raw[25] in (2, 6)
            and raw[-12:] == bytes.fromhex("0000000049454e44ae426082"), f"expected 1280x720 RGB8 PNG at {path}")
    im = cv2.imdecode(np.frombuffer(raw, np.uint8), cv2.IMREAD_COLOR)
    require(im is not None and im.shape == (720, 1280, 3), f"cannot decode {path}")
    return im, digest


def inventory(path, ticks, route, sparse):
    files = {p.name for p in path.iterdir() if p.suffix.lower() == ".png"}
    requested = {f"{t:03}.png" for t in ticks}
    allowed = {f"{t:03}.png" for t in FULL[route]} if sparse else requested
    require(requested <= files <= allowed,
            f"wrong sequence at {path}, missing {sorted(requested-files)[:5]}, unexpected {sorted(files-allowed)[:5]}")


def small(im):
    return cv2.cvtColor(cv2.resize(im, (320, 180), interpolation=cv2.INTER_AREA), cv2.COLOR_BGR2GRAY)


def edges(gray):
    # Unsigned gradients tolerate reversed material contrast. Clip bright
    # silhouettes so an emissive highlight cannot determine the entire fit.
    x = cv2.Sobel(gray, cv2.CV_32F, 1, 0)
    y = cv2.Sobel(gray, cv2.CV_32F, 0, 1)
    return np.minimum(cv2.magnitude(x, y), 64.)


def transform(edge, orientation, scale):
    if orientation != "native":
        edge = cv2.flip(edge, {"mirror_x": 1, "mirror_y": 0, "rotate_180": -1}[orientation])
    if scale != 1:
        h, w = edge.shape
        m = cv2.getRotationMatrix2D(((w-1)/2, (h-1)/2), 0, scale)
        edge = cv2.warpAffine(edge, m, (w, h), borderMode=cv2.BORDER_REPLICATE)
    return edge


def normalize(edge):
    centered = edge-float(edge.mean())
    return centered/max(1e-7, cv2.norm(centered))


def correlate(a, b):
    # Flat frames have no geometric evidence, including two flat images.
    return min(1., max(-1., float(cv2.sumElems(cv2.multiply(a, b))[0])))


def hypotheses(refs, observed):
    out = {}
    for lag, edge in zip(LAGS, refs, strict=True):
        for orientation in ORIENTATIONS:
            for scale in SCALES:
                ref = normalize(transform(edge, orientation, scale))
                out[lag, orientation, scale] = correlate(ref, observed)
    return out


def alignment(rows, ordinary):
    scores = {k: float(np.median([r[k] for r in rows])) for k in rows[0]}
    best = max(scores, key=lambda k: (scores[k], k == (0, "native", 1.)))
    nominal = scores[0, "native", 1.]
    lag, orientation, scale = best
    alarms = []
    if nominal < EDGE_MIN:
        alarms.append("weak geometric agreement")
    if scores[best] >= EDGE_MIN and scores[best]-nominal >= MARGIN:
        if lag:
            alarms.append(f"candidate resembles original tick {lag:+d}")
        if orientation != "native":
            alarms.append(orientation)
        if scale != 1:
            alarms.append(f"projected scale x{scale:.4g}")
    # Check all lit frames at native projection, even when the best sparse
    # fit looks good. Lighting transitions and black frames are handled below.
    native = np.asarray(list(ordinary.values()))
    worst = min(ordinary, key=lambda t: ordinary[t][1])
    drift = [t for t, v in ordinary.items() if max(v) >= EDGE_MIN and max(v)-v[1] >= MARGIN]
    if drift:
        alarms.append("individual off-by-one candidates")
    return dict(lit_frames=len(native), nominal_lag_scores=np.median(native, axis=0).tolist(),
                weakest_tick=worst, weakest_native=ordinary[worst][1],
                lag_outliers=len(drift), first_outliers=drift[:12],
                diagnostic_poses=len(rows), nominal=nominal, best=scores[best], lag=lag,
                orientation=orientation, projected_scale=scale, alarms=alarms)


def delta(a, b):
    """All 921,600 pixels, unmodified 8-bit display codes. Sign is b minus a."""
    d = cv2.absdiff(a, b)
    above = cv2.countNonZero(cv2.inRange(d, (0, 0, 0), (CODE, CODE, CODE)))
    return dict(mean_abs=sum(cv2.mean(d)[:3])/3, max_abs=int(d.max()),
                pixels_above=a.shape[0]*a.shape[1]-above,
                signed_mean=(sum(cv2.mean(b)[:3])-sum(cv2.mean(a)[:3]))/3)


def residuals(rows, ticks):
    keys = [t for t in ticks if t in rows]
    worst = max(keys, key=lambda t: rows[t]["mean_abs"])
    return dict(frames=len(keys), mean_abs=float(np.mean([rows[t]["mean_abs"] for t in keys])),
                max_abs=max(rows[t]["max_abs"] for t in keys),
                pixel_frames_above=sum(rows[t]["pixels_above"] for t in keys),
                worst_mean_tick=worst, worst_mean=rows[worst]["mean_abs"])


def opened(t):
    return 41 <= t <= 80 or 121 <= t <= 160


def lit(t):
    return t < 325 or t > 360


def transitions(rows, positive, ticks):
    # Estimate the response relative to the expected switch, without
    # shifting the input or excusing any residual. Sparse endpoints cannot
    # distinguish a one-tick lead from a response on the requested tick.
    return {t: dict(expected=positive(t), **rows[t]) for t in ticks if t in rows}


def event_steps(levels, switches):
    result = {}
    for t, sign in switches:
        # Test the signed temporal contrast, including both adjacent ticks.
        # In sparse mode report only measured bracketing pairs.
        steps = {j: sign*(levels[j]-levels[j-1]) for j in range(t-1, t+2)
                 if j in levels and j-1 in levels}
        best = max(steps, key=steps.get) if len(steps) == 3 else None
        result[t] = dict(steps=steps, strongest_tick=best if best and steps[best] >= SIGNAL else None)
    return result


def route_audit(base, folder, hashes, route, sparse):
    ticks = (SPARSE if sparse else FULL)[route]
    for arm in MODES:
        inventory(folder/route/arm, ticks, route, sparse)
    tour = route == "tour"
    positive = lit if tour else opened
    switches = [(325, -1), (361, 1)] if tour else [(41, 1), (81, -1), (121, 1)]
    rows, direct, original, ordinary, reseal = {}, {}, {}, {}, {}
    door_geometry = {arm: {} for arm in MODES}
    candidates, poses = {arm: [] for arm in MODES}, {arm: {} for arm in MODES}
    digests = {arm: sha256() for arm in (*MODES, "original")}
    door0 = {}

    @lru_cache(maxsize=6)
    def control(t):
        # The tour repeats after 360 ticks. Tick 009 is represented by
        # 369, and 373 by 013. Never wrap either internal light switch.
        if t < 10 or t > 372:
            require(tour and t in (9, 373), "invalid reference tick")
            t = t+360 if t == 9 else t-360
        im, digest = read(base/route/"original"/f"{t:03}.png", hashes[route, t])
        return im, digest, edges(small(im))

    for t in ticks:
        ref, digest, edge = control(t)
        digests["original"].update(digest)
        frames = {}
        for arm in MODES:
            frame, raw = read(folder/route/arm/f"{t:03}.png")
            digests[arm].update(raw)
            frames[arm] = frame
            poses[arm][t] = sum(cv2.mean(frame)[:3])/3
            if not tour:
                door_geometry[arm][t] = correlate(normalize(edge), normalize(edges(small(frame))))
                if t == 10:
                    door0[arm] = frame
                if t >= 81 and not opened(t):
                    reseal.setdefault(arm, {})[t] = delta(door0[arm], frame)
            if tour and lit(t):
                obs = normalize(edges(small(frame)))
                refs = [control(t+k)[2] for k in LAGS]
                if t in SPARSE[route]:
                    candidates[arm].append(hypotheses(refs, obs))
                ordinary.setdefault(arm, {})[t] = [correlate(normalize(r), obs) for r in refs]
        off, on = frames["off"], frames["shared"]
        rows[t] = delta(off, on)
        direct[t] = delta(ref, off)
        original[t] = sum(cv2.mean(ref)[:3])/3

    dark = residuals(rows, [t for t in ticks if not positive(t)])
    expected = residuals(rows, [t for t in ticks if positive(t)])
    alarms = []
    if dark["max_abs"] > CODE:
        alarms.append("off/shared residual in blackout or sealed room")
    for t, sign in switches:
        if sign > 0 and rows[t]["signed_mean"] < SIGNAL:
            alarms.append(f"no clear positive first response at {t}")
    observed = {arm: event_steps(vals, switches) for arm, vals in
                {"original": original, **poses, "shared_minus_off": {t: rows[t]["signed_mean"] for t in ticks}}.items()}
    if not sparse:
        for arm in (*MODES, "shared_minus_off"):
            for t, row in observed[arm].items():
                if row["strongest_tick"] != t:
                    alarms.append(f"{arm} weak or mistimed transition at {t}")
    selected = sorted({*SPARSE[route], *(t+k for t, _ in switches for k in LAGS)})
    selected_rows = transitions(rows, positive, selected)
    for t, row in selected_rows.items():
        row["code_means"] = dict(original=original[t], off=poses["off"][t], shared=poses["shared"][t])
    report = dict(frames=len(ticks), png_sequence_sha256={k: v.hexdigest() for k, v in digests.items()},
                  original_vs_off=residuals(direct, ticks), off_vs_shared_expected_positive=expected,
                  off_vs_shared_expected_dark=dark, switch_steps=observed,
                  selected=selected_rows, alarms=alarms)
    if tour:
        report["alignment"] = {arm: alignment(candidates[arm], ordinary[arm]) for arm in MODES}
    else:
        report["door_edge_correlations"] = {arm: {t: values[t] for t in selected_rows}
                                             for arm, values in door_geometry.items()}
        if any(min(values.values()) < EDGE_MIN for values in door_geometry.values()):
            alarms.append("weak door geometry agreement")
        report["reseal_vs_tick10"] = {arm: residuals(items, items) for arm, items in reseal.items()}
        if any(item["max_abs"] > CODE for item in report["reseal_vs_tick10"].values()):
            alarms.append("reseal differs from initial closed view")
    return report


def tests(base, hashes):
    # Perturb downsampled, in-memory controls before extracting gradients.
    # No new captures or fitted correction factors.
    frames = [small(read(base/"tour/original"/f"{133+k:03}.png", hashes["tour", 133+k])[0]) for k in LAGS]
    refs = [edges(f) for f in frames]
    for lag, orientation, scale in ((0, "native", 1.), (-1, "native", 1.), (1, "native", 1.),
                                    (0, "mirror_x", 1.), (0, "mirror_y", 1.), (0, "native", 16/9),
                                    (0, "native", .75), (1, "mirror_x", 1.1)):
        probe = normalize(edges(transform(frames[lag+1], orientation, scale)))
        scores = hypotheses(refs, probe)
        report = alignment([scores], {133: [scores[k, "native", 1.] for k in LAGS]})
        require((report["lag"], report["orientation"], report["projected_scale"]) ==
                (lag, orientation, scale), "wrong transformed control")
        require(bool(report["alarms"]) == bool(lag or orientation != "native" or scale != 1.), "missed alarm")
    a = np.zeros((8, 8, 3), np.uint8)
    b = a.copy()
    b[0, 0, :] = 2
    require(delta(a, b)["pixels_above"] == 0, "inclusive code threshold")
    b[1, 1, 2] = 3
    require(delta(a, b)["pixels_above"] == 1 and delta(b, a)["signed_mean"] < 0, "residual sign")
    for lag in LAGS:
        seq = {t: int(lit(t-lag))*10 for t in FULL["tour"]}
        require(all(row["strongest_tick"] == t+lag for t, row in
                    event_steps(seq, [(325, -1), (361, 1)]).items()), "wrong blackout step")
        door = {t: int(opened(t-lag))*10 for t in FULL["door"]}
        require(all(row["strongest_tick"] == t+lag for t, row in
                    event_steps(door, [(41, 1), (81, -1), (121, 1)]).items()), "wrong door step")
    require(event_steps({40: 0, 41: 1}, [(41, 1)])[41]["strongest_tick"] is None, "ambiguous sparse timing")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("captures", type=Path)
    parser.add_argument("--base", type=Path, default=BASE)
    parser.add_argument("--sparse", action="store_true", help="Check only the fixed 14 poses")
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    cv2.setNumThreads(1)
    hashes = control_hashes()
    if args.self_test:
        tests(args.base, hashes)
    report = dict(scope="advisory display codes only", sparse=args.sparse,
                  self_test="passed" if args.self_test else "not run",
                  thresholds=dict(min_edge_correlation=EDGE_MIN, alternate_margin=MARGIN,
                                  dark_max_channel=CODE, min_mean_signal_codes=SIGNAL))
    for route in SPARSE:
        report[route] = route_audit(args.base, args.captures, hashes, route, args.sparse)
    print(json.dumps(report, indent=2, allow_nan=False))


if __name__ == "__main__":
    main()
