"""Offline, independent replay of a Surface Duo 2 disjoint endurance pair.

python -B tools/gi-production/verify/disjoint_long.py COMPLETE_DIR_OR_ZIP [--apk FILE]
python -B tools/gi-production/verify/disjoint_long.py --r8 --test docs/research/gi/p1/resume-triangle-long.zip

Reads only named evidence. No collector imports, Android tools or device queries.
Saved metadata alone cannot independently attest foreground state or installation.
"""
import argparse
import base64
from bisect import bisect_right
from contextlib import contextmanager
import csv
from hashlib import sha256
import io
import json
import math
from pathlib import Path
import random
import re
from statistics import correlation, mean
import struct
import zipfile
import zlib

ROW = struct.Struct("<5Q")
LAP = 360
SECOND = 10**9
MODES = ("off", "shared")
COLUMNS = "seconds battery_C thermal_status app_pss_KiB app_rss_KiB available_KiB".split()
DATA = "0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174"
BUILD = ("ae6387e352a47731344a7b692a72151cd5a7a3ca71f1194dc940b3b90ffb1bde",
         "session-temporal16-9ef826f8d4b546619e7e487f3fa06bba")
R8 = ("8847f4dcafbe1c67b061e51192b4601aed8135790f70ab6be346bfb3e4877192",
      "session-temporal16-de5c8132ac484ddaaa1af71ff0962cf7")
CONTROL = {"off": "0111d0e60b8f1ac35a33b0ae095866716d3072a072f92c5624d8118e523d8a40",
           "shared": "f0f5114bc7470ee8f677e20cb328da44239bcd91f3ba12a1285ad7dc1a377537"}
PACKAGE = "org.kaiju.afterlight.research"


def require(ok, why):
    if not ok:
        raise ValueError(why)


def unique(pairs):
    obj = dict(pairs)
    require(len(obj) == len(pairs), "duplicate JSON field")
    return obj


@contextmanager
def evidence(path):
    # A zip may preserve failed starts alongside one complete pair.
    if path.is_dir():
        def read(name):
            p = path/name
            require(p.stat().st_size <= 24 << 20, "oversized " + name)
            return p.read_bytes()
        failures = [p.relative_to(path).as_posix() for p in path.rglob("*.partial")]
        yield read, "", sorted(failures)
        return
    with zipfile.ZipFile(path) as z:
        names = z.namelist()
        require(len(names) == len(set(names)) and len(names) < 1024 and
                sum(x.file_size for x in z.infolist()) <= 96 << 20 and z.testzip() is None,
                "invalid archive members or CRC")
        roots = [s[:-len("manifest.json")] for s in names if s.split("/")[-1] == "manifest.json"
                 and s[:-len("manifest.json")]+"summary.json" in names]
        require(len(roots) == 1, "expected one complete pair")
        yield z.read, roots[0], sorted(n for n in names if n.endswith(".partial"))


def identity(read, build, apk):
    digest, version = build
    ref = dict(model="Surface Duo 2", os="12", apk_sha256=digest, archive=DATA, receiver="temporal16",
               subdivisions="6", size="720p", action="long", modes=list(MODES), routes=["tour"],
               temporal_diagnostic=dict(off="normal", lookup="first lit solve frozen",
                                        shared="adaptive temporal propagation"),
               sites=6228, directions=168, orders=16, version=version, package=PACKAGE)
    require(json.loads(read("manifest.json"), object_pairs_hook=unique) == ref, "wrong manifest")
    if apk:
        require(sha256(apk.read_bytes()).hexdigest() == digest, "wrong local APK")
        with zipfile.ZipFile(apk) as z:
            require(z.testzip() is None and z.namelist().count("assets/game.dat") == 1 and
                    sha256(z.read("assets/game.dat")).hexdigest() == DATA, "APK data")
            manifest = z.read("AndroidManifest.xml")
            for s in (PACKAGE, version):
                require(any(s.encode(enc) in manifest for enc in ("utf-16le", "utf8")), "APK identity")
    return ref


def header(mode, token, build):
    on = int(mode == "shared")
    return [f"AFTERLIGHT_SESSION long:{mode}:tour:temporal16:6:{token}",
            f"AFTERLIGHT_DIAGNOSTIC temporal16 {token}", f"AFTERLIGHT_BUILD {build[1]} {token}",
            "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720",
            f"Afterlight tick=60 mode={mode} route=tour receiver=temporal16 GI={{Faces:{276*on} "
            f"Sites:{6228*on} Lights:{on} CPUBytes:{7967990*on} GPUBytes:{472016*on} "
            f"UploadedBytes:{74736*on} Skipped:0 Updates:{60*on} Fallback: Donors:{10048*on} "
            f"RelativeError:0 Orders:{16*on} FeedbackAge:{59*on} Restored:false "
            "Applied:{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}",
            f"AFTERLIGHT_LONG start mode={mode} route=tour size=1280x720 raster=1280x720 "
            f"faces={276*on} updates={325*on}"]


def decode(lines, mode, build, tokens, complete=True):
    require(len(lines) >= 6, mode+" missing startup")
    token = lines[0].split(":")[-1]
    require(re.fullmatch("[a-f0-9]{16}", token) and token not in tokens and
            lines[:6] == header(mode, token, build), mode+" wrong, incomplete or repeated identity")
    tokens.add(token)
    batches = lines[6:-1] if complete else lines[6:]
    require(len(batches) <= 5761, "oversized tour")
    out = bytearray()
    for i, line in enumerate(batches):
        m = re.fullmatch(r"AFTERLIGHT_LONG rows (\d+) ([0-9a-f]{8}) ([A-Za-z0-9+/=]+)", line)
        require(m and m[1] == str(i*45), f"{mode} missing or invalid batch {i}")
        data = base64.b64decode(m[3], validate=True)
        n = 1 if complete and i == len(batches)-1 else 45
        require(len(data) == n*ROW.size and zlib.crc32(data) == int(m[2], 16)
                and base64.b64encode(data).decode() == m[3], f"{mode} invalid payload {i}")
        out.extend(data)
    return out


def intervals(data, mode, close):
    elapsed, gpu = [], []
    for i, (frame, ns, seq, duration, drops) in enumerate(ROW.iter_unpack(data)):
        require(frame == i+362 and (i == 0 or ns > elapsed[-1]), f"{mode} host boundary {i}")
        require(seq == frame-7 and duration > 0 and drops == 0, f"{mode} GPU boundary {i}")
        elapsed.append(ns)
        if i:
            gpu.append(duration)
    if close is not None:
        n = len(gpu)
        require(n > 0 and n % LAP == 0 and elapsed[-LAP-1] < 1800*SECOND <= elapsed[-1]-elapsed[0],
                mode+" incomplete, short or late stop")
        on = int(mode == "shared")
        require(close == f"AFTERLIGHT_LONG done rows={n+1} ns={elapsed[-1]} faces={276*on} "
                         f"updates={325*(1+n//LAP)*on}", mode+" bad close or update count")
    return elapsed, gpu


def telemetry(data):
    rows = csv.reader(io.StringIO(data.decode("utf8")))
    require(next(rows, None) == COLUMNS, "telemetry header")
    channels = {k: [] for k in COLUMNS[1:]}
    prev = -1
    for row in rows:
        require(len(row) == len(COLUMNS), "malformed telemetry")
        t = float(row[0])
        require(math.isfinite(t) and t >= 0 and t > prev, "telemetry time")
        prev = t
        for k, raw in zip(channels, row[1:], strict=True):
            if raw.strip() in ("", "[N/A]", "N/A"):
                continue
            x = float(raw)
            require(math.isfinite(x), "nonfinite telemetry")
            if t >= 10:
                channels[k].append(x)
    return {k: dict(first=x[0], last=x[-1], max=max(x), mean=sum(x)/len(x), samples=len(x))
            for k, x in channels.items() if x}


def stats(values):
    ordered = sorted(values)
    require(ordered, "empty measurement")
    n = len(ordered)
    return dict(mean=sum(values)/n/1e6, **{k: ordered[math.ceil(n*q/100)-1]/1e6
                for k, q in (("p50", 50), ("p95", 95), ("p99", 99), ("worst", 100))})


def laps(values):
    return [sum(values[i:i+LAP])/(LAP*1e6) for i in range(0, len(values), LAP)]


def delta(off, on):
    return [b-a for a, b in zip(off, on)]


def corr(x, y):
    return correlation(x, y) if min(len(set(x)), len(set(y))) > 1 else None


def arm(read, mode, build, tokens):
    lines = read(mode+".log").decode("ascii").splitlines()
    raw = decode(lines, mode, build, tokens)
    require(read(mode+".bin") == raw, mode+" log/binary disagreement")
    digest = sha256(raw).hexdigest()
    if build == R8:
        require(digest == CONTROL[mode], "R8 binary changed")
    times, gpu = intervals(raw, mode, lines[-1])
    host = delta(times, times[1:])
    h, g = laps(host), laps(gpu)
    first = sum(t <= 300*SECOND for t in times[LAP::LAP])
    last = sum(times[-1]-t <= 300*SECOND for t in times[:-1:LAP])
    require(first and last, "insufficient lap coverage for drift")
    report = dict(sha256=digest, frames=len(host), seconds=sum(host)/SECOND, gpu_repeated=0, gpu_skipped=0,
                  pass_overflow=0, over_33ms=sum(t*30 > SECOND for t in host), host_ms=stats(host),
                  first_5min_ms=stats(host[:LAP*first]), last_5min_ms=stats(host[-LAP*last:]),
                  telemetry=telemetry(read(mode+".csv")))
    require(json.loads(read(mode+"-summary.json"), object_pairs_hook=unique) == report,
            mode+" reported summary disagrees with binary")
    longest = run = duration = longest_ns = 0
    for t in host:
        if t*30 > SECOND:
            run += 1
            duration += t
            if run > longest:
                longest, longest_ns = run, duration
        else:
            run = duration = 0
    edges = [bisect_right(times, times[0]+i*30*SECOND) for i in range(61)]
    windows = delta(edges, edges[1:])
    diagnostics = dict(laps=len(h), batches=len(lines)-7, first_host=362, last_host=362+len(host),
                       gpu_lag=7, elapsed_before_last_lap_s=times[-LAP-1]/SECOND, updates_per_s=SECOND/mean(host),
                       longest_over_33=dict(intervals=longest, seconds=longest_ns/SECOND),
                       below_30_laps=sum(v > 1000/30 for v in h), slowest_lap_ms=max(h),
                       min_30s_completions=min(windows), below_900_windows_s=[30*i for i,v in enumerate(windows) if v<900],
                       first_last_5min_laps=[first, last], completed_gpu_ms=stats(gpu), host_gpu_lap_corr=corr(h, g),
                       adjacent_lap_ms=stats(delta(host, host[LAP:])),
                       half_run_ms=stats(delta(host, host[(len(h)//2)*LAP:])))
    return host, h, g, report, diagnostics


def blocks(values, rng):
    # Independently draw circular five-lap blocks within each whole arm.
    n = len(values)
    require(n >= 10, "short bootstrap")
    for _ in range(2000):
        total = 0
        for i in range(0, n, 5):
            start = rng.randrange(n)
            total += sum(values[(start+j) % n] for j in range(min(5, n-i)))
        yield total/n


def paired(a, b):
    off, ha, ga, ar, _ = a
    on, hb, gb, br, _ = b
    d = delta(off, on)
    n = len(d)//LAP
    pose = delta([sum(off[k::LAP])/len(ha) for k in range(LAP)],
                 [sum(on[k::LAP])/len(hb) for k in range(LAP)])
    summary = dict(off=ar, shared=br, paired_frames=len(d), paired_ms=stats(d),
                   pose_mean_increment_ms=stats(pose),
                   difference_of_distributions_ms={k: br["host_ms"][k]-v for k,v in ar["host_ms"].items()})
    ls = [stats(d[i:i+LAP]) for i in range(0, len(d), LAP)]
    # Shift only the longer arm. All alternate pairings have equal lengths.
    shifts = abs(len(ha)-len(hb))+1
    require(shifts*len(d) <= 12_000_000, "alignment analysis exceeds replay bound")
    align = []
    for i in range(shifts):
        start = i*LAP
        test = delta(off[start:], on) if len(off) >= len(on) else delta(off, on[start:])
        align.append(stats(test))
    gl, hl = delta(ga,gb), delta(ha,hb)
    rng = random.Random(381)
    draws = sorted(delta(list(blocks(ha, rng)), list(blocks(hb, rng))))
    count = min(29, n)*LAP
    passes = lambda r: r["mean"] <= 3 and r["p95"] <= 5
    sensitivity = dict(moving_cost_pass=passes(summary["paired_ms"]),
        laps=n, paired_seconds=[sum(a[:len(d)])/SECOND for a in (off,on)],
        intervals_over_5ms=sum(x>5_000_000 for x in d), negative_intervals=sum(x<0 for x in d),
        first_lit_over_5ms=sum(x>5_000_000 for x in d[::LAP]),
        laps_missing_mean=sum(x["mean"]>3 for x in ls), laps_missing_p95=sum(x["p95"]>5 for x in ls),
        laps_passing_both=sum(map(passes, ls)), first_lit_ms=stats(d[::LAP]),
        other_lit_ms=stats([v for i,v in enumerate(d) if 1 <= i%LAP < 324]),
        blackout_ms=stats([v for i,v in enumerate(d) if i%LAP >= 324]),
        excluding_first_lit_ms=stats([v for i,v in enumerate(d) if i%LAP]),
        pose_means_over_3ms=sum(x>3_000_000 for x in pose),
        shifts=shifts, shifts_passing_both=sum(map(passes,align)),
        shift_ranges_ms={k:[min(s[k] for s in align),max(s[k] for s in align)] for k in ("mean","p95")},
        edge_laps=count//LAP, first_ms=stats(delta(off[:count],on[:count])), last_ms=stats(delta(off[-count:],on[-count:])),
        independent_5lap_mean_95_ms=[draws[49],draws[1949]],
        all_completed_gpu_increment_ms=mean(gb)-mean(ga), paired_completed_gpu_increment_ms=mean(gl),
        paired_lap_corr=corr(hl,gl), max_lap_host_gpu_delta_ms=max(map(abs,delta(hl,gl))))
    return summary, sensitivity


def rejected(read, names, build, tokens):
    # Report partial streams separately. Never fold them into a scored arm.
    out = []
    for name in names:
        mode = name.split("/")[-1].removesuffix(".partial")
        require(mode in MODES, "unknown partial")
        data, log = read(name), read(name[:-8]+".log").decode("ascii").splitlines()
        if data:
            require(decode(log, mode, build, tokens, False) == data, "partial mismatch")
        elapsed, _ = intervals(data, mode, None)
        out.append(dict(path=name, rows=len(elapsed), seconds=(elapsed[-1]-elapsed[0])/SECOND if elapsed else 0,
                        identified=bool(data), startup_lines=min(len(log), 6), scored=0))
    return out


def negative_tests(read, build):
    lines = read("off.log").decode("ascii").splitlines()
    raw = read("off.bin")

    def fail(fn, *args):
        try:
            fn(*args)
        except ValueError:
            return
        raise ValueError("accepted a corrupted fixture")

    for index in range(6):
        bad = lines.copy()
        bad[index] += "!"
        fail(decode, bad, "off", build, set())
    fail(decode, lines, "off", build, {lines[0].split(":")[-1]})
    fail(decode, lines[:6]+lines[7:], "off", build, set())
    fail(decode, lines[:7]+lines[6:], "off", build, set())
    fail(decode, [*lines[:6], lines[6][:-1]+"!", *lines[7:]], "off", build, set())
    words = lines[6].split()
    words[3] = f"{int(words[3], 16)^1:08x}"
    fail(decode, [*lines[:6], " ".join(words), *lines[7:]], "off", build, set())
    fail(decode, lines[:-1], "off", build, set())
    fail(intervals, raw[:-ROW.size*LAP], "off", lines[-1])
    fail(intervals, raw, "off", lines[-1]+"!")
    for col, val in [(0, 362), (1, 0), (2, 355), (2, 357), (3, 0), (4, 1)]:
        damaged = bytearray(raw[:ROW.size*2])
        struct.pack_into("<Q", damaged, ROW.size+8*col, val)
        fail(intervals, damaged, "off", None)


def main():
    cli = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    cli.add_argument("path", type=Path)
    cli.add_argument("--r8", action="store_true", help="require the original archived control instead")
    cli.add_argument("--apk", type=Path, help="also inspect the local APK and embedded data")
    cli.add_argument("--test", action="store_true", help="also challenge the reader with corrupted copies in memory")
    args = cli.parse_args()
    build, tokens = R8 if args.r8 else BUILD, set()
    with evidence(args.path) as (source, root, partials):
        def read(name):
            return source(root+name)
        ref = identity(read, build, args.apk)
        a, b = [arm(read, mode, build, tokens) for mode in MODES]
        summary, comparison = paired(a, b)
        require(json.loads(read("summary.json"), object_pairs_hook=unique) == summary, "paired summary disagreement")
        excluded = rejected(source, partials, build, tokens)
        if args.test:
            negative_tests(read, build)
        print(json.dumps(dict(manifest=ref, local_apk_checked=bool(args.apk), negative_tests=args.test,
                              summary=summary, off=a[4], shared=b[4], comparison=comparison,
                              excluded=excluded), indent=2, allow_nan=False))


if __name__ == "__main__":
    main()
