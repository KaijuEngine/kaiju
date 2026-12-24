"""Independent saved-input check for the disjoint R8 Surface Duo 2 diagnostic.

python -B tools/gi-production/verify/disjoint_duo.py .cache
python -B tools/gi-production/verify/disjoint_duo.py ARCHIVE.zip

Only local evidence is read. The original phone archive supplies the trusted
poses, states and samples. No Android tools, renderer or collector imports.
"""
import argparse
from contextlib import contextmanager
import csv
import hashlib
import json
import math
from pathlib import Path
import re
import statistics
import zipfile


P1 = Path(__file__).resolve().parents[3] / "docs/research/gi/p1"
R8 = P1 / "resume-triangle-duo.zip"
R8_SHA = "0cf6ab55a2b2ae836952c639b0db6b9b1d65cdf09b27fbc5f06cfe7fbd5974c9"
APK = "ae6387e352a47731344a7b692a72151cd5a7a3ca71f1194dc940b3b90ffb1bde"
VERSION = "session-temporal16-9ef826f8d4b546619e7e487f3fa06bba"
PREFIX = "gi-disjoint-android-"
SHORT = PREFIX + "short/"
BASE = "gi-bary8-id-short/"
VIEW = "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"
MODES = ("off", "lookup", "shared")
COLUMNS = "tick ns sequence gpu_ns dropped record_ns present_ns pacing_ns opaque_ns".split()


def check(ok, reason):
    if not ok:
        raise ValueError(reason)


def digest(data):
    return hashlib.sha256(data).hexdigest()


@contextmanager
def source(path):
    if path.is_dir():
        yield lambda name: (path / name).read_bytes()
        return
    with zipfile.ZipFile(path) as archive:
        check(len(set(archive.namelist())) == len(archive.namelist()) and
              sum(i.file_size for i in archive.infolist()) <= 64*1024*1024 and
              archive.testzip() is None, "invalid disjoint archive")
        yield archive.read


def token_once(tokens, token):
    check(token not in tokens and re.fullmatch("[0-9a-f]{16}", token), "invalid or reused launch token")
    tokens.add(token)


def launch(log, tokens, action, route, mode):
    token = log[0].split(":")[-1]
    token_once(tokens, token)
    expected = [
        f"AFTERLIGHT_SESSION {action}:{mode}:{route}:temporal16:6:{token}",
        f"AFTERLIGHT_DIAGNOSTIC temporal16 {token}",
        f"AFTERLIGHT_BUILD {VERSION} {token}",
    ]
    check(log[:3] == expected and log.count(VIEW) == 1, "launch or raster mismatch")
    return token


def pixels(read, original, tokens):
    ref = json.loads(original("gi-bary8-id-motion.json"))
    trial = json.loads(read(PREFIX + "tour.json"))
    fields = {k:v for k,v in ref.items() if k != "launches"}
    fields.update(apk_sha256=APK, version=VERSION)
    check({k:v for k,v in trial.items() if k != "launches"} == fields, "tour identity")
    streams, poses = {}, {}
    for mode, old, log in zip(("off", "shared", "shared", "off"), ref["launches"],
                              trial["launches"], strict=True):
        token = launch(log, tokens, "pixels", "tour", mode)
        rows = [s for s in log if s.startswith("AFTERLIGHT_TOUR ")]
        check(len(rows) == 363 and len(log) == 368, "missing or extra tour records")
        expected = [s.split(" ", 2)[2] for s in old if s.startswith("AFTERLIGHT_TOUR ")]
        end = digest(("\n".join(rows)+"\n").encode())
        check(log[-1] == f"AFTERLIGHT_TOUR_END {token} {end}", "invalid tour end")
        history = {}
        for tick, (line, prior) in enumerate(zip(rows, expected, strict=True), 10):
            # Includes the complete renderer hash and RGB sum, pose, projection,
            # lamp and GI counters. Only the per-launch token may change.
            check(line == f"AFTERLIGHT_TOUR {token} {prior}", f"R8 tour mismatch {mode} {tick}")
            item = dict(v.split("=") for v in prior.split(" GI=")[0].split())
            check(item["mode"] == mode and int(item["tick"]) == tick, "wrong tour sequence")
            pose = tuple(item[k] for k in ("view", "projection", "eye", "lamp"))
            check(poses.setdefault(tick % 360, pose) == pose, "changed pose")
            history[tick] = (item["rgb"], int(item["sum"]))
            if tick >= 370:
                check(history[tick] == history[tick-360], "unstable pose repeat")
        check(streams.setdefault(mode, history) == history, "unstable repeat launch")
    check(len({p[0] for p in poses.values()}) == 360 and len({p[1] for p in poses.values()}) == 1,
          "camera motion or projection")
    off, on = streams["off"], streams["shared"]
    lit = {}
    for tick in off:
        if 325 <= tick <= 360:
            check(on[tick] == off[tick], "blackout mismatch")
        else:
            lit[tick] = on[tick][1]-off[tick][1]
            check(on[tick][0] != off[tick][0] and lit[tick] > 0, "missing lit response")
    stream_hashes = {k:digest(b"".join(bytes.fromhex(h) for h,_ in frames.values()))
                     for k,frames in streams.items()}
    return streams, dict(stream_sha256=stream_hashes, launches=4, samples_per_launch=363,
                         dark=363-len(lit), lit=len(lit), min_increase=min((v,k) for k,v in lit.items()))


def paired(read, original, tokens, streams):
    raw = read(PREFIX+"paired.log").decode()
    start = raw.index("{")
    data = json.loads(raw[start:])
    ref = json.loads(original("gi-bary8-id-phone-pixels.json"))
    check(data == dict(ref, apk=APK, version=VERSION), "idle samples or metadata differ from R8")
    rejected, records = [], {}
    for line in raw[:start].splitlines():
        if line.startswith("Rejected "):
            rejected.append(line.split()[1])
            continue
        match = re.fullmatch(r"(off|lookup|shared) AFTERLIGHT_DELTA ([a-f0-9]{16}) tick=(\d+) "
                             r"changed=0 peak=0 bounds=1280,720,-1,-1", line)
        check(match, "unexpected idle delta")
        key = match[1], match[2]
        if key not in records:
            token_once(tokens, key[1])
        elif key != next(reversed(records)):
            raise ValueError("interleaved idle sessions")
        records.setdefault(key, []).append(int(match[3]))
    modes = data["modes"]
    check([k[0] for k in records] == ["off", "shared", "lookup", "off"], "idle launch order")
    for (arm, _), ticks in records.items():
        check(ticks == [*range(61,70), 90,120], "idle sample order")
        sample = modes[arm]
        mode = "off" if arm == "off" else "shared"
        check(set(sample["renderer"].values()) == {streams[mode][361][0]}, "idle vs relight mismatch")
        check(sample["display"] == [sample["sha256"]]*3, "display drift")
    return dict(rejected=rejected, renderer_samples=48, display_samples=12, changed=modes["shared"]["changed"],
                above_one=modes["shared"]["above_one"], max_delta=modes["shared"]["max_delta"])


def physical(row, proof, witness, route, mode):
    seq, gpu = row["sequence"], row["gpu_ns"]
    hit = route == "idle"
    reason = "hit" if hit else "globals"
    event = proof.split()
    check(len(event) == (14 if hit else 15), f"incomplete proof {seq}")
    same_extent = event[5].startswith("same_extent_")
    if same_extent:
        reason = "same_extent_" + reason
    check(event[:12] == ["AFTERLIGHT_REUSE",route,mode,"sequence",str(seq),reason,"44704",
                         str(int(hit)),"true",str(gpu),"0","1"], f"unproven omission {seq}")
    passes = [s.split("=") for s in event[12:]]
    required = ["retained-inputs","blit"] if hit else ["opaque","combine","blit"]
    check([k for k,_ in passes] == required, f"pass order {seq}")
    times = {k:int(v) for k,v in passes}
    check(min(times.values()) > 0 and sum(times.values()) <= gpu and times.get("opaque",0) == row["opaque_ns"],
          f"inconsistent pass times {seq}")
    args = witness.split()
    check(len(args) == 11 and args[:3] == ["AFTERLIGHT_LATE",route,mode], "submission identity")
    counter, record, submit, present, slot, first, count, second = map(int, args[3:])
    check((counter,record,present) == (seq,row["record_ns"],row["present_ns"]) and
          submit >= 0 and slot == seq % 5, f"frame slot mismatch {seq}")
    base = 128*slot
    expected = (base+2,4,base+6) if hit else (base,6,0)
    check((first,count,second) == expected, f"wrong or stale query pair {seq}")
    return dict(row, same_extent=same_extent, submit_ns=submit, gap_ns=gpu-sum(times.values()), **times)


def timing_block(read, original, tokens, route, mode, name):
    base = SHORT+name
    log = read(base+".log").decode().splitlines()
    token = launch(log, tokens, "short", route, mode)
    ref = original(BASE+name+".log").decode().splitlines()
    check(len(log) == 371 and log[3:6] == ref[3:6], f"wrong startup state {name}")
    check(log[-1] == "AFTERLIGHT_DONE "+token and log[-3] == "AFTERLIGHT_SCENES frames=120 selection_free=120",
          f"missing selection or session close {name}")
    table = read(base+".csv").decode().splitlines()
    check(len(table) == 122 and ["AFTERLIGHT "+line for line in table] == log[6:128], "CSV differs from log")
    rows = []
    for seq, fields in enumerate(csv.reader(table[2:]), 33):
        row = dict(zip(COLUMNS, map(int, fields), strict=True))
        check(row["tick"] == seq+1 and row["sequence"] == seq and min(row.values()) >= 0 and
              min(row["ns"],row["gpu_ns"]) > 0 and row["dropped"] == row["pacing_ns"] == 0,
              f"invalid interval {name}/{seq}")
        index = 128+2*(seq-33)
        rows.append(physical(row, log[index], log[index+1], route, mode))
    elapsed = sum(r["ns"] for r in rows)
    header = (f"# mode={mode} route={route} size=1280x720 raster=1280x720 elapsed_ns={elapsed} "
              "timestamp_ns=52.083332 bits=48 gpu=Adreno (TM) 660")
    check(table[:2] == [header, ",".join(COLUMNS)], f"CSV metadata {name}")
    keys = ["retained-inputs","blit"] if route == "idle" else ["opaque","combine","blit"]
    totals = {k:{"Count":120, "NS":sum(r[k] for r in rows)} for k in keys}
    stats = dict(Frames=120, ShadowPagesUpdated=0, ShadowDispatches=0, FullCascades=0,
                 Cached=0, Deferred=0, GPU=sum(r["gpu_ns"] for r in rows),
                 PassNS=sum(x["NS"] for x in totals.values()), Passes=totals)
    check(log[-2].startswith("AFTERLIGHT_PASSES ") and
          stats == json.loads(log[-2].split(" ",1)[1]) == json.loads(read(base+".passes.json")),
          f"pass summary {name}")
    return rows


def metric(values):
    seq = sorted(values)
    return {k:round(v/1e6, 6) for k,v in (
        ("mean", statistics.mean(seq)), ("median", statistics.median(seq)),
        ("p95", seq[math.ceil(.95*len(seq))-1]), ("p99", seq[math.ceil(.99*len(seq))-1]), ("max", seq[-1]))}


def scores(route, rows, summary):
    baseline = rows["off"]
    report = {}
    for mode, records in rows.items():
        check(len(records) == 720 and records.keys() == baseline.keys(), "unpaired blocks")
        expected = summary[mode]
        differences = {k:r["ns"]-baseline[k]["ns"] for k,r in records.items()}
        trial_means = [metric([v for k,v in differences.items() if k[0] == i])["mean"] for i in range(3)]
        check(trial_means == expected["trial_mean_increment_ms"], "trial means")
        for field in ("ns","gpu_ns","record_ns","present_ns","pacing_ns","opaque_ns"):
            check(metric([r[field] for r in records.values()]) == expected["absolute_ms"][field] and
                  metric([r[field]-baseline[k][field] for k,r in records.items()]) == expected["increment_ms"][field],
                  f"summary mismatch {route}/{mode}/{field}")
        gaps = [x["gap_ns"] for x in records.values()]
        passes = ("retained-inputs","blit") if route=="idle" else ("opaque","combine","blit")
        means = {k:round(statistics.mean(x[k] for x in records.values())/1e6, 6)
                 for k in ("ns","gpu_ns","record_ns","present_ns","submit_ns",*passes)}
        report[mode] = dict(mean_ms=means, host_delta_ms=metric(list(differences.values())),
                            gpu_delta_ms=expected["increment_ms"]["gpu_ns"], trial_delta_ms=trial_means,
                            trial_host_ms=[metric([r["ns"] for k,r in records.items() if k[0] == i])["mean"]
                                           for i in range(3)],
                            same_extent=sum(x["same_extent"] for x in records.values()),
                            over_30fps_budget=sum(x["ns"]*30 > 1e9 for x in records.values()),
                            over_5ms_increment=sum(x > 5_000_000 for x in differences.values()),
                            gap_ns=[min(gaps),statistics.median(gaps),max(gaps)])
    return report


def verify(read, original, through="all"):
    tokens = set()
    streams, tour = pixels(read, original, tokens)
    result = {"tour_pixels":tour}
    if through == "tour":
        return result
    result["idle_pixels"] = paired(read, original, tokens, streams)
    if through == "pixels":
        return result
    manifest = json.loads(read(SHORT+"manifest.json"))
    expected = json.loads(original(BASE+"manifest.json"))
    check(manifest == dict(expected, apk_sha256=APK, version=VERSION), "short configuration or build mismatch")
    summary = json.loads(read(SHORT+"summary.json"))
    for route in (("tour",) if through=="moving" else ("tour","idle")):
        rows = {m:{} for m in MODES}
        for trial in range(3):
            order = MODES[::-1] if trial == 1 else MODES
            for slot, mode in enumerate(order+order[::-1]):
                name = f"{route}-{trial}-{slot}-{mode}"
                for row in timing_block(read, original, tokens, route, mode, name):
                    rows[mode][trial, slot//3, row["tick"]] = row
        result[route] = scores(route, rows, summary[route])
    result["accepted_launches"] = len(tokens)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("path", type=Path)
    parser.add_argument("--through", choices=("tour","pixels","moving","all"), default="all",
                        help="Stop after tour pixels, paired pixels, tour timing or all evidence")
    args = parser.parse_args()
    check(digest(R8.read_bytes()) == R8_SHA, "R8 reference hash changed")
    with source(args.path) as read, zipfile.ZipFile(R8) as old:
        report = verify(read, old.read, args.through)
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
