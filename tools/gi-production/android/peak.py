"""Collect the three isolated Duo 2 gipeak launches or replay their filtered logs."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import queue
import re
import subprocess
import threading
import time

import session

ROUTES = ("tour", "door", "pressure")
VIEW = "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"
CONFIG = dict(action="peak", modes=["shared"], routes=list(ROUTES), receiver="temporal16",
              model="Surface Duo 2", size="720p", subdivisions="6", orders=16)
TOTALS = "Seq Prepare CPU GPU Retiring PeakGPU PeakEstimate Allocations Frees Reuses".split()
SAMPLE = ("Mode Sites Donors Updates StartCPU Incoming GrossAlloc IntervalGPU Estimate "
          "HeapBefore HeapAfter StackBefore StackAfter Collections").split()
# Renderer prepare indices. Disabled frames after the release bypass preparation.
REBUILDS = {
    "tour": [(1, False)],
    "door": [(1, False), (41, False), (81, True), (121, True), (161, True)],
    "pressure": [(1, False), (41, False), (42, True), (43, False), (44, False),
                 (45, False), (102, False)],
}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def unique(pairs):
    result = dict(pairs)
    require(len(result) == len(pairs), "Duplicate JSON field")
    return result


def fields(obj, counts, flags, extra=()):
    require(isinstance(obj, dict) and set(obj) == set(counts).union(flags, extra)
            and all(type(obj[k]) is int and 0 <= obj[k] < 2**64 for k in counts)
            and all(type(obj[k]) is bool for k in flags), "Malformed GI_PEAK record")


def record(line):
    r = json.loads(line.removeprefix("GI_PEAK "), object_pairs_hook=unique)
    require(isinstance(r, dict) and r.get("Event") in ("prepare", "release", "free"), "Unexpected GI_PEAK event")
    prepare = r["Event"] == "prepare"
    fields(r, TOTALS, ["Invalid"], ["Event", "Sample"] if prepare else ["Event"])
    if prepare:
        fields(r["Sample"], SAMPLE, ["Rebuild", "Restored", "Ready"])
    return r


def ledger(rows, route):
    prev = dict.fromkeys(TOTALS, 0)
    rebuilds, disabled, releases, samples = [], [], [], {}
    drained = False
    for i, row in enumerate(rows, 1):
        n, event = row["Prepare"], row["Event"]
        require(row["Seq"] == i and not row["Invalid"] and n >= prev["Prepare"] and n > 0,
                f"Missing, invalid or reordered GI_PEAK event {i}")
        require(row["Retiring"] <= row["GPU"] and row["Frees"] <= row["Allocations"]
                and (row["GPU"] == 0) == (row["Allocations"] == row["Frees"])
                and row["Frees"]-prev["Frees"] == int(event == "free")
                and row["Allocations"] >= prev["Allocations"]
                and (row["Allocations"] > prev["Allocations"]) == (row["GPU"] > prev["GPU"])
                and 0 <= row["Reuses"]-prev["Reuses"] <= int(event == "release")
                and row["PeakGPU"] == max(prev["PeakGPU"], row["GPU"]), f"Inconsistent GPU counts at {i}")
        estimate = prev["PeakEstimate"]
        if event == "prepare":
            s = row["Sample"]
            require(n not in samples and s["IntervalGPU"] >= row["GPU"] and
                    s["Estimate"] == max(row["CPU"], s["StartCPU"]+s["Incoming"]+s["GrossAlloc"])+s["IntervalGPU"],
                    f"Invalid peak estimate at {i}")
            estimate = max(estimate, s["Estimate"])
            samples[n] = row
            if s["Mode"] == 0:
                require(not s["Ready"] and not s["Rebuild"] and not row["CPU"], "Bad disable")
                disabled.append(n)
            else:
                require(s["Mode"] == 1 and s["Ready"] and s["Sites"] == 6228 and s["Donors"] > 0
                        and s["Updates"] > 0 and row["CPU"] > 0 and row["GPU"] > row["Retiring"],
                        f"Unready field at {n}")
                if s["Rebuild"]:
                    rebuilds.append((n, s["Restored"]))
        elif event == "free":
            require(row["GPU"] < prev["GPU"], "Free did not release bytes")
            if n == 101 and not row["GPU"] and row["Allocations"] == row["Frees"]:
                drained = True
        else:
            require(not row["CPU"], "Retained CPU field on release")
            releases.append(n)
        require(row["PeakEstimate"] == estimate, f"Inconsistent cumulative peak at {i}")
        prev = row
    pressure = route == "pressure"
    expected_releases = [n for n, _ in REBUILDS[route] if n not in (1, 102)]
    expected_releases.extend([101, 149] if pressure else [168])
    require(releases == expected_releases and rebuilds == REBUILDS[route] and disabled == ([101] if pressure else [])
            and {60, 120} <= samples.keys(), "Missing generation or unexpected transition")
    if pressure:
        require(drained and len({samples[n]["Sample"]["Donors"] for n in (1, 41, 43, 44)}) == 4,
                "Missing intermediate drain or distinct pressure poses")
    if route == "tour":
        require(samples[120]["Sample"]["Updates"] > samples[60]["Sample"]["Updates"], "Stale tour")
    require(prev["Prepare"] == (149 if pressure else 168) and prev["Allocations"] == prev["Frees"] > 0
            and prev["CPU"] == prev["GPU"] == prev["Retiring"] == 0 and rows[-1]["Event"] == "free",
            "Incomplete renderer teardown")
    peak = max(samples.values(), key=lambda r: r["Sample"]["Estimate"])
    return dict(events=len(rows), prepares=prev["Prepare"], allocations=prev["Allocations"],
                frees=prev["Frees"], reuses=prev["Reuses"], peak_gpu_bytes=prev["PeakGPU"],
                max_retiring_bytes=max(r["Retiring"] for r in rows),
                peak_estimate_bytes=prev["PeakEstimate"], peak_prepare=peak["Prepare"],
                estimate_below_32_MB=prev["PeakEstimate"] < 32_000_000,
                rebuilds=[n for n, _ in rebuilds], restored=[n for n, restored in rebuilds if restored])


def analyze(lines, route, version):
    require(lines and lines[0].startswith("AFTERLIGHT_SESSION "), "Missing peak launch")
    token = lines[0].split(":")[-1]
    spec = session.request("peak", "shared", route, "temporal16", "6", token)
    actual = "tour" if route == "tour" else "door"
    done = "AFTERLIGHT_DONE "+token
    require(lines[0] == "AFTERLIGHT_SESSION "+spec and lines[-1] == "AFTERLIGHT_PEAK_END "+spec
            and lines.count(VIEW) == lines.count(done) == 1, "Missing peak identity, view or completion")
    session.diagnostic_markers(lines, "temporal16", token, version)
    states = [line for line in lines if line.startswith("Afterlight tick=")]
    require(len(states) == 2, "Missing GI snapshots")
    for tick, state in zip((10, 60), states):
        prefix = f"Afterlight tick={tick} mode=shared route={actual} receiver=temporal16 GI="
        require(state.startswith(prefix) and "Faces:276 Sites:6228 " in state and " Skipped:0 " in state
                and " Fallback: Donors:" in state, "Bad field snapshot")
        session.validate_temporal_light(state)
        updates = re.search(r" Updates:(\d+) ", state)
        require(updates and int(updates[1]) in ((tick-1, tick) if actual == "tour" else (1, 2)),
                "Unexpected field updates")
    rows = [record(line) for line in lines if line.startswith("GI_PEAK ")]
    teardown = [record(s) for s in lines[lines.index(done)+1:] if s.startswith("GI_PEAK ")]
    require(len(lines) == len(rows)+8 and any(r["Event"] == "release" for r in teardown),
            "Unexpected records or missing teardown events")
    return token, ledger(rows, route)


def replay(folder):
    manifest = json.loads((folder/"manifest.json").read_text(), object_pairs_hook=unique)
    require(all(manifest.get(k) == v for k, v in CONFIG.items())
            and manifest.get("package") in (session.BASE_PACKAGE, session.BASE_PACKAGE+".research")
            and all(re.fullmatch("[0-9a-f]{64}", manifest.get(k, "")) for k in ("archive", "apk_sha256"))
            and set(manifest.get("logs", {})) == set(ROUTES),
            "Invalid peak manifest")
    tokens, result = set(), {}
    for route in ROUTES:
        raw = (folder/(route+".log")).read_bytes()
        require(hashlib.sha256(raw).hexdigest() == manifest["logs"][route], "Changed peak log")
        token, result[route] = analyze(raw.decode("ascii").splitlines(), route, manifest["version"])
        require(token not in tokens, "Reused peak launch identity")
        tokens.add(token)
    return result


def pump(stream, spec, version, messages):
    """Restrict the saved stream to known game records from this fresh launch."""
    token = spec.split(":")[-1]
    start = "AFTERLIGHT_SESSION "+spec
    end = "AFTERLIGHT_PEAK_END "+spec
    allowed = {start, end, VIEW, "AFTERLIGHT_BUILD "+version+" "+token,
               "AFTERLIGHT_DIAGNOSTIC temporal16 "+token, "AFTERLIGHT_DONE "+token}
    matched = False
    count = 0
    try:
        for raw in stream:
            line = raw.strip()
            if not matched:
                # A process ID can recur in the buffered startup backlog.
                matched = line == start
                if not matched and not line.startswith("AFTERLIGHT_INVALID launch"):
                    continue
            if line.startswith("GI_PEAK"):
                record(line)
            elif line.startswith("Afterlight tick="):
                require(re.fullmatch(r"Afterlight tick=(10|60) mode=shared route=(tour|door) "
                                     r"receiver=temporal16 GI=\{[A-Za-z0-9 .:+{}-]+\}", line), "Bad snapshot")
            elif line.startswith(("AFTERLIGHT ", "AFTERLIGHT_PASSES ", "AFTERLIGHT_SCENES ")):
                continue  # Never publish diagnostic timing data.
            elif line.startswith("AFTERLIGHT_"):
                require(line in allowed, "Invalid or unexpected peak session marker")
            else:
                continue
            count += 1
            require(count <= 1024 and len(line) <= 4096, "Oversized diagnostic")
            messages.put(line)
            if line == end:
                return
    except (ValueError, OSError) as exc:
        messages.put(exc)
    finally:
        messages.put(None)


def collect(device, route, path):
    pid, spec = device.launch("peak", "shared", route)
    messages = queue.Queue()
    with path.open("x", encoding="ascii", newline="\n") as out, subprocess.Popen(
            [*device.adb, "logcat", "-v", "raw", "--pid="+pid, "-s", "KaijuEngineLog:I"],
            stdout=subprocess.PIPE, text=True, errors="replace") as proc:
        reader = threading.Thread(target=pump, args=(proc.stdout, spec, device.version, messages), daemon=True)
        reader.start()
        try:
            device.check(foreground=True)
            deadline = time.monotonic()+90
            while time.monotonic() < deadline:
                try:
                    line = messages.get(timeout=1)
                except queue.Empty:
                    continue
                if line is None:
                    raise RuntimeError("Interrupted peak stream")
                if isinstance(line, Exception):
                    raise line
                print(line, file=out, flush=True)
                if line == "AFTERLIGHT_PEAK_END "+spec:
                    break
            else:
                raise TimeoutError("Missing peak teardown. Check --peak and the selected APK.")
        finally:
            if proc.poll() is None:
                proc.terminate()
            proc.wait(timeout=10)
            reader.join(timeout=5)
    device.check()


def run(args):
    device = session.Device(args)
    if not device.installed():
        raise RuntimeError("Expected the installed peak APK")
    release = device.call("shell", "getprop", "ro.build.version.release")
    require(re.fullmatch(r"\d+(?:\.\d+)*", release), "Unexpected OS version")
    manifest = dict(CONFIG, package=session.PACKAGE, version=device.version, os=release,
                    apk_sha256=device.digest, archive=device.archive, logs={})
    args.output.mkdir(parents=True)
    for route in ROUTES:
        path = args.output/(route+".log")
        collect(device, route, path)
        manifest["logs"][route] = hashlib.sha256(path.read_bytes()).hexdigest()
    (args.output/"manifest.json").write_text(json.dumps(manifest, indent=2)+"\n")
    result = replay(args.output)
    (args.output/"summary.json").write_text(json.dumps(result, indent=2)+"\n")
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--output", type=Path, help="Create a new folder for all three untimed routes")
    mode.add_argument("--replay", type=Path, help="Verify saved launch records offline")
    parser.add_argument("--serial")
    parser.add_argument("--apk", type=Path)
    parser.add_argument("--sdk", type=Path)
    parser.set_defaults(model=CONFIG["model"], receiver="temporal16", subdivisions="6", size="720p")
    args = parser.parse_args()
    if args.replay:
        result = replay(args.replay)
    else:
        if not args.apk or not args.serial:
            parser.error("--output requires --apk and --serial")
        args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"])/"Android/Sdk"
        result = run(args)
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
