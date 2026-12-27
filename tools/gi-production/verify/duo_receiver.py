"""Independent offline Surface Duo 2 replay. No device or collector dependencies.

python -B tools/gi-production/verify/duo_receiver.py display --source docs/research/gi/p1/resume-display-duo.zip
python -B tools/gi-production/verify/duo_receiver.py hints [--source .cache] [--apk FILE] [--only tour|pixels|short]
python -B tools/gi-production/verify/duo_receiver.py proven [--source DIR_OR_ZIP] [--apk FILE]
The proven and stamped paired captures require the receiver_witness.py sidecar.
"""
import argparse
from collections import Counter
import csv
from hashlib import sha256
import json
import math
from pathlib import Path
import sys
import re
import statistics
import zipfile

sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[3]
P1 = ROOT / "docs/research/gi/p1"
DISPLAY = P1 / "resume-display-duo.zip"
R8 = P1 / "resume-triangle-duo.zip"
PINS = {
    DISPLAY: "f2aadda864a1a732d3acf68347a88bab3b90c34f6274516b6cb94f2d8f82b35e",
    R8: "0cf6ab55a2b2ae836952c639b0db6b9b1d65cdf09b27fbc5f06cfe7fbd5974c9",
}
BUILDS = {
    "stamped": ("324e872dfc214263922b9897ca159739",
                "916f9df6e402d33ea1de8c12e0248da1f50333a5f5096d280b7a4a36fbccf763",
                "ca66b1f4e1fb0126be179902d1a23da9b5425dd7b3a98a1abdc43524b2a00c25"),
    "hints": ("247a2bc403c14425a0a1dac3a5cba753",
              "bd9f9d2e92611ceb8d7ae5b619d39ac81889b153433bca597be96ea065294621",
              "167a35b94bdc58d03b5cae8e53fe39e09a7a4c4caaa9ffd01dc1ab5f22658a4c"),
    "proven": ("705b10f7c7c44daaa5bffa9b947e7590",
               "d925a0e1071c80a94793abc5d11eccf2846679c8162f2bd619ec64021017d72a",
               "ca66b1f4e1fb0126be179902d1a23da9b5425dd7b3a98a1abdc43524b2a00c25"),
}
# Donors, shared CPU bytes and GPU bytes including all five occupied slots.
STORAGE = {"display": (9290, 8007926, 750916), "hints": (9290, 8013422, 778396),
           "proven": (10048, 7967990, 472016), "r8": (10048, 7967990, 472016)}
MODES = ["off", "lookup", "shared"]
IDLE = [*range(60, 70), 90, 120]
DIMS = "size=1280x720 raster=1280x720"
COLUMNS = "tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns"
HEX = r"[0-9a-f]{64}"


def check(ok, message):
    if not ok:
        raise ValueError(message)


def unique(items):
    obj = dict(items)
    check(len(items) == len(obj), "duplicate key")
    return obj


def parse(raw):
    return json.loads(raw, object_pairs_hook=unique)


def sha(raw):
    return sha256(raw).hexdigest()


def lines(raw):
    return raw.decode("utf-8-sig").replace("\r", "").splitlines()


def claim(tokens, token):
    check(re.fullmatch("[a-f0-9]{16}", token) and token not in tokens, "launch identity")
    tokens.add(token)


def launch(log, meta, action, mode, route, tokens):
    token = log[0].split(":")[-1]
    claim(tokens, token)
    view = "AFTERLIGHT_VIEW 720p " + DIMS
    check(log.count(view) == 1, "one 720p view")
    log = [s for s in log if s != view]
    check(log[:3] == [f"AFTERLIGHT_SESSION {action}:{mode}:{route}:temporal16:6:{token}",
                      "AFTERLIGHT_DIAGNOSTIC temporal16 " + token,
                      f"AFTERLIGHT_BUILD {meta['version']} {token}"],
          "launch headers")
    return token, log[3:]


def state(text, build, mode, tick, *, moving, snapshot=False):
    """Distinguish host snapshots from submitted pixel records. Point and GI update independently."""
    main, _, applied = text.partition(" Applied:")
    check(main.startswith("{") and applied ==
          "{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}", "artist profile")
    actual = unique([s.split(":", 1) for s in main[1:].split(" ")])
    lit = not 325 <= tick <= 360
    rev = tick - max(0, min(tick, 360) - 325)
    allowed = {rev - 1, rev} if snapshot and moving else {rev} if moving else {1}
    enabled = mode != "off"
    updates = int(actual["Updates"])
    check(updates in (allowed if mode == "shared" else {int(enabled)}), f"GI revision at {tick}")
    donors, cpu, gpu = STORAGE[build]
    # Five in-flight slots must each receive the zero field once after blackout.
    uploaded = moving and mode == "shared" and (lit or tick <= 329)
    expected = dict(Faces=276, Sites=6228, Lights=int(lit), CPUBytes=cpu-44216*(mode == "lookup"),
                    GPUBytes=gpu, UploadedBytes=74736 if uploaded else 0,
                    Skipped=0, Updates=updates, Donors=donors, RelativeError=0, Orders=16,
                    FeedbackAge=max(0, updates-1) if tick <= 324 else max(0, tick-361))
    expected = {k: str(v if enabled else 0) for k, v in expected.items()}
    expected.update(Fallback="", Restored="false")
    if build == "proven":
        count, timer = int(actual["PointUpdates"]), int(actual["PointRasterNS"])
        check(count in allowed and count >= updates and timer >= 0, f"point revision at {tick}")
        # The blackout clears the image once. Unchanged dark ticks issue no new writes.
        expected.update(PointUpdates=str(count), PointFaces="276", PointCPUBytes="20256", PointGPUBytes="6912",
                        PointUploadedBytes="6912" if moving and (lit or tick == 325) else "0",
                        PointRingBytes="40960" if moving else "8192",
                        PointRasterNS=str(timer), PointActive=str(lit).lower())
    check(expected == actual, f"{build} {mode} tick {tick} unexpected fields " +
          str(sorted(k for k in actual.keys() | expected.keys() if actual.get(k) != expected.get(k))))
    return int(actual.get("PointRasterNS", 0))


def motion(data, meta, build, tokens):
    check(data["format"] == "afterlight-tour-v1" and all(data[k] == meta[k] for k in
          ("model", "package", "archive", "version", "apk_sha256")), "tour identity")
    poses, images = {}, {}
    for mode, log in zip(("off", "shared", "shared", "off"), data["launches"], strict=True):
        token, body = launch(log, meta, "pixels", mode, "tour", tokens)
        rows = body[:-1]
        digest = sha(("\n".join(rows)+"\n").encode())
        check(len(rows) == 363 and log[-1] == f"AFTERLIGHT_TOUR_END {token} {digest}", "tour digest")
        current, prev = {}, 0
        for tick, row in enumerate(rows, 10):
            head, body = row.split(" GI=")
            check(head.startswith(f"AFTERLIGHT_TOUR {token} tick={tick} mode={mode} "), "tour order")
            values = unique([s.split("=", 1) for s in head.split()[2:]])
            check(all(re.fullmatch(HEX, values[k]) for k in ("view", "projection", "rgb")), "image or pose hash")
            frame = values["rgb"], int(values["sum"])
            phase = (tick-1) % 360
            angle = math.radians(phase)
            target = (.8*math.sin(angle), 1.55, 2.7+.8*math.cos(angle), -3, 2.35,
                      2.10+1.25*math.sin(2*angle), 0 if 325 <= tick <= 360 else 12)
            pose = tuple(values[k] for k in ("view", "projection", "eye", "lamp"))
            check(poses.setdefault(phase, pose) == pose and
                  all(abs(float(a)-b) <= 1e-5 for a, b in zip((pose[2]+","+pose[3]).split(","), target, strict=True)),
                  "camera or lamp")
            check(0 < frame[1] <= 1280*720*765 and (tick < 370 or frame == current[tick-360]), "loop or sum")
            current[tick] = frame
            timer = state(body, build, mode, tick, moving=True)
            check(timer >= prev and (not 326 <= tick <= 360 or timer == prev), "point timer")
            prev = timer
        check(images.setdefault(mode, current) == current and len(set(f[0] for f in current.values())) == 360,
              "motion repeat")
    check(len(set(p[0] for p in poses.values())) == 360 and len(set(p[1] for p in poses.values())) == 1, "poses")
    for t, (h, value) in images["off"].items():
        active = images["shared"][t]
        check(active == (h, value) if 325 <= t <= 360 else active[0] != h and active[1] > value, f"GI at {t}")
    return poses, images


def paired(read, meta, build, tokens, images):
    data = lines(read("paired.log"))
    start = data.index("{")
    obj = parse("\n".join(data[start:]))
    check(obj["apk"] == meta["apk_sha256"] and all(obj[k] == meta[k] for k in ("archive", "version", "receiver")),
          "paired metadata")
    modes = obj["modes"]
    check(list(modes) == ["off", "shared", "lookup", "repeat_off"] and modes["off"] == modes["repeat_off"]
          and modes["shared"] == modes["lookup"] and modes["off"]["changed"] == 0
          and modes["off"]["sha256"] != modes["shared"]["sha256"]
          and modes["off"]["max_delta"] == modes["off"]["above_one"] == 0
          and 2 <= modes["shared"]["max_delta"] <= 255
          and 0 < modes["shared"]["above_one"] <= modes["shared"]["changed"] <= 1280*720, "idle controls")
    deltas, retries = {}, 0
    for s in data[:start]:
        if re.fullmatch(r"Rejected (off|shared|lookup) missing launch identity", s):
            retries += 1
            continue
        m = re.fullmatch(r"(off|shared|lookup) AFTERLIGHT_DELTA ([a-f0-9]{16}) tick=(\d+) "
                         r"changed=0 peak=0 bounds=1280,720,-1,-1", s)
        check(m, "bad idle delta")
        deltas.setdefault((m[1], m[2]), []).append(int(m[3]))
    try:
        witness = parse(read("witness.json"))
    except (FileNotFoundError, KeyError):
        check(build != "proven", "missing point witness")
        witness = [None] * 4
    if build == "proven":
        check(all(witness), "empty point witness")
    for key, ((mode, token), ticks), log in zip(modes, deltas.items(), witness, strict=True):
        rec = modes[key]
        arm = "off" if mode == "off" else "shared"
        check(mode == key.removeprefix("repeat_") and ticks == IDLE[1:], "idle order")
        check(re.fullmatch(HEX, rec["sha256"]) and rec["display"] == [rec["sha256"]]*3 and
              rec["renderer"] == {str(t): images[arm][361][0] for t in IDLE}, "idle vs moving first relight")
        if log is None:
            claim(tokens, token)
            continue
        tag, rows = launch(log, meta, "play", mode, "idle", tokens)
        check(tag == token, "idle witness token")
        timers = set()
        for tick, row in zip(IDLE, rows, strict=True):
            head, body = row.split(" GI=")
            digest = rec["renderer"][str(tick)]
            check(head == f"AFTERLIGHT_PIXELS {token} tick={tick} rgb={digest} mode={mode}", "idle witness")
            timers.add(state(body, build, mode, tick, moving=False))
        check(len(timers) == 1, "idle reraster")
    return modes, retries, sum(len(log)-4 for log in witness if log)


def check_points(rows, route, build):
    expected = [] if build != "proven" else [
        f"AFTERLIGHT_POINT {i} {i if route == 'tour' else 1}" for i in range(33, 153)]
    check(rows == expected, "point witness count or sequence")


def block(read, meta, build, name, mode, route, tokens):
    token, body = launch(lines(read(name+".log")), meta, "short", mode, route, tokens)
    timers = []
    for tick, line in zip((10, 60), body[:2], strict=True):
        head, text = line.split(" GI=")
        check(head == f"Afterlight tick={tick} mode={mode} route={route} receiver=temporal16", "host snapshot")
        timers.append(state(text, build, mode, tick, moving=route == "tour", snapshot=True))
    check(timers[1] >= timers[0] and (route == "tour" or timers[0] == timers[1]), "raster timer")
    raw = lines(read(name+".csv"))
    check(len(raw) == 122 and raw[1] == COLUMNS and body[2:124] == ["AFTERLIGHT "+s for s in raw], "CSV mismatch")
    rows = []
    for tick, row in enumerate(csv.DictReader(raw[1:]), 34):
        check(None not in row and all(v.isdecimal() for v in row.values()), "malformed CSV")
        v = {k: int(value) for k, value in row.items()}
        check(v["tick"] == tick and v["sequence"] == tick-1 and not v["dropped"] and not v["pacing_ns"] and
              0 < v["opaque_ns"] <= v["gpu_ns"] and v["ns"] > 0, "missing, paced or invalid timestamps")
        rows.append(v)
    elapsed = sum(r["ns"] for r in rows)
    check(raw[0] == (f"# mode={mode} route={route} {DIMS} elapsed_ns={elapsed} "
                     "timestamp_ns=52.083332 bits=48 gpu=Adreno (TM) 660"), "GPU or elapsed")
    check_points(body[124:-3], route, build)
    check(body[-3] == "AFTERLIGHT_SCENES frames=120 selection_free=120" and
          body[-1] == "AFTERLIGHT_DONE "+token and body[-2].startswith("AFTERLIGHT_PASSES "), "completion")
    report = parse(read(name+".passes.json"))
    check(report == parse(body[-2].split(" ", 1)[1]) and report["Frames"] == 120 and
          report["GPU"] == sum(r["gpu_ns"] for r in rows) and
          all(report[k] == 0 for k in ("ShadowPagesUpdated", "ShadowDispatches", "FullCascades", "Cached", "Deferred")),
          "conventional pass counters")
    passes = report["Passes"]
    check(set(passes) == {"opaque", "combine", "blit"} and
          passes["opaque"]["NS"] == sum(r["opaque_ns"] for r in rows) and
          all(p["Count"] == 120 and p["NS"] > 0 for p in passes.values()) and
          sum(p["NS"] for p in passes.values()) == report["PassNS"] <= report["GPU"], "pass totals")
    return rows, {k: p["NS"] for k, p in passes.items()}


def metric(values):
    seq = sorted(values)
    return {k: round(v/1e6, 6) for k, v in dict(mean=statistics.mean(seq), median=statistics.median(seq),
            p95=seq[math.ceil(.95*len(seq))-1], p99=seq[math.ceil(.99*len(seq))-1], max=seq[-1]).items()}


def timing(read, meta, build, tokens):
    summary = parse(read("short/summary.json"))
    result = {}
    for route in ("tour", "idle"):
        by_arm = {m: {} for m in MODES}
        totals = {m: Counter() for m in MODES}
        for trial in range(3):
            order = MODES[::-1] if trial == 1 else MODES
            for slot, mode in enumerate(order + order[::-1]):
                name = f"short/{route}-{trial}-{slot}-{mode}"
                rows, passes = block(read, meta, build, name, mode, route, tokens)
                by_arm[mode].update({(trial, slot >= 3, r["tick"]): r for r in rows})
                totals[mode].update(passes)
        baseline = by_arm["off"]
        result[route] = {}
        for mode, records in by_arm.items():
            check(len(records) == 720 and records.keys() == baseline.keys(), "missing intervals")
            increments = {k: r["ns"] - baseline[k]["ns"] for k, r in records.items()}
            means = [metric(v for key, v in increments.items() if key[0] == t)["mean"] for t in range(3)]
            expected = summary[route][mode]
            check(means == expected["trial_mean_increment_ms"], "wrong trial means")
            for field in ("ns", "gpu_ns", "opaque_ns", "record_ns", "present_ns", "pacing_ns"):
                absolute = metric(r[field] for r in records.values())
                increment = metric(r[field]-baseline[k][field] for k, r in records.items())
                check(expected["absolute_ms"][field] == absolute and expected["increment_ms"][field] == increment,
                      "timing summary differs")
            result[route][mode] = dict(
                host=expected["absolute_ms"]["ns"]["mean"], increment=metric(increments.values()),
                trials=means, gpu_increment=expected["increment_ms"]["gpu_ns"]["mean"],
                passes={k: round(v/720e6, 6) for k, v in totals[mode].items()},
                over_33ms_budget=sum(r["ns"]*30 > 1e9 for r in records.values()),
                over_5ms=sum(v > 5000000 for v in increments.values()))
    return result


def audit(build, read, only="all", apk=None):
    build_id = build
    build = {"stamped": "proven", "bins": "hints"}.get(build_id, build_id)
    control = R8 if build == "proven" else DISPLAY
    check(sha(control.read_bytes()) == PINS[control], "control digest")
    stem = "gi-bary8-id" if control == R8 else "gi-display-android"
    with zipfile.ZipFile(control) as z:
        meta = parse(z.read(stem + "-short/manifest.json"))
        reference = parse(z.read(stem + ("-motion.json" if control == R8 else "-tour.json")))
        poses, images = motion(reference, meta, "r8" if control == R8 else "display", set())
        idle = parse(z.read(stem + ("-phone-pixels.json" if control == R8 else "-paired.json")))
    if build_id in BUILDS:
        version, digest, archive = BUILDS[build_id]
        meta.update(version="session-temporal16-"+version, apk_sha256=digest, archive=archive)
    result = {k: meta[k] for k in ("apk_sha256", "archive", "version", "package")}
    tokens = set()
    if apk:
        check(sha(apk.read_bytes()) == meta["apk_sha256"], "wrong APK")
        with zipfile.ZipFile(apk) as z:
            check(z.testzip() is None and len(z.namelist()) == len(set(z.namelist())) and
                  sha(z.read("assets/game.dat")) == meta["archive"], "APK inventory or game data")
            result["native_sha256"] = sha(z.read("lib/arm64-v8a/libkaiju_android.so"))
    if only != "short":
        actual, measured = motion(parse(read("tour.json")), meta, build, tokens)
        check(actual == poses, "camera or lamp differs from control")
        for mode in ("off", "shared"):
            delta = {t: value - images[mode][t][1] for t, (h, value) in measured[mode].items()
                     if (h, value) != images[mode][t]}
            if build == "proven":
                check(all(not 325 <= t <= 360 and v <= 0 for t, v in delta.items()) and len(delta) == 327,
                      "unexpected point-shadow response vs R8")
            else:
                check(not delta, "image mismatch vs Display")
            result[mode] = dict(stream=sha(b"".join(bytes.fromhex(v[0]) for v in measured[mode].values())),
                                changed=len(delta), sum_delta_range=[min(delta.values()), max(delta.values())] if delta else [])
        result["minimum_lit_gain"] = min(measured["shared"][t][1] - row[1]
                                         for t, row in measured["off"].items() if not 325 <= t <= 360)
        if only in ("all", "pixels"):
            modes, retries, rows = paired(read, meta, build, tokens, measured)
            if build != "proven":
                check(modes == idle["modes"], "idle mismatch vs Display")
            result["paired"] = dict(rejected=retries, witnesses=rows, changed=modes["shared"]["changed"],
                                    above_one=modes["shared"]["above_one"], max_delta=modes["shared"]["max_delta"])
    if only in ("all", "short"):
        check(parse(read("short/manifest.json")) == meta, "different build or collection conditions")
        result["timing_ms"] = timing(read, meta, build, tokens)
        result["point_witnesses"] = 4320 if build == "proven" else 0
    result["unique_accepted_launches"] = len(tokens)
    return result


def replay(build, source, only="all", apk=None):
    prefix = f"gi-{build}-android-"
    if source.is_dir():
        return audit(build, lambda name: (source / (prefix + name)).read_bytes(), only, apk)
    with zipfile.ZipFile(source) as z:
        check(len(set(z.namelist())) == len(z.namelist()) and z.testzip() is None, "archive inventory")
        return audit(build, lambda name: z.read(prefix + name), only, apk)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("build", choices=("display", *BUILDS))
    parser.add_argument("--source", type=Path, default=CACHE_ROOT)
    parser.add_argument("--only", choices=("all", "tour", "pixels", "short"), default="all")
    parser.add_argument("--apk", type=Path)
    args = parser.parse_args()
    print(json.dumps(replay(args.build, args.source, args.only, args.apk), indent=2))
