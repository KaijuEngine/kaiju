"""One uninterrupted 30-minute Gallery tour per arm, disabled then live.

Windows --transfer queue --project DIR --prepared FILE --control COST --output NEW
Duo 2   --transfer pages|demand|winner --serial ID --apk FILE --control COST --output NEW
Offline --replay NEW

COST must contain the same release build's completed screen or three-block
visible-cost run. This runner never installs anything. Use the same Android
package selection as the short run. Windows uses the prepared geometry only
on the live arm. The fixed presets include stationary reuse on both platforms
and material texels plus opaque depth on Duo 2. No idle or pixel test here.
"""
import argparse
import csv
from functools import partial
import json
import math
import os
from pathlib import Path
import platform
import re
import secrets

import analyze_sustained as analysis
import desktop_visible_cost as desktop
import sustain
import long
import session
import visible_cost as android
import visible_pixels as visible

FORMAT = "afterlight-gallery-visible-sustained-v1"
DURATION = 6 * analysis.FIVE
PERIOD = analysis.PERIOD
WINDOWS_COLUMNS = ("seconds", "working_B", "peak_B", "private_B", "board_W", "gpu_C", "clock_MHz")


def check_control(m, transfer):
    if transfer not in ("queue", "pages", "demand", "winner"):
        raise ValueError("Expected queue, pages, demand or winner")
    mobile = transfer in ("pages", "demand", "winner")
    (android if mobile else desktop).check_manifest(m)
    if (m.get("transfer") != transfer or m["scene"] != "gallery" or m.get("stationary") != "reuse"
            or m["material_texels"] != mobile or m.get("opaque") != ("depth" if mobile else None)
            or ("prepared" in m) == mobile or "demand_timing" in m):
        raise ValueError("Wrong short control preset")


def control(folder, transfer):
    m = json.loads((folder/"manifest.json").read_bytes())
    check_control(m, transfer)
    short = (android if transfer in ("pages", "demand", "winner") else desktop).replay(folder)
    live = short["results"]["tour"]["live"]
    if m != short["manifest"] or live["site_range"][0] != live["site_range"][1]:
        raise ValueError("Unstable control")
    return dict(format=FORMAT, warm=PERIOD, minimum_ns=DURATION, route="tour", control=m,
                resources=[live["site_range"][0], live["cpu_bytes"], live["gpu_bytes"], live["donors"]])


def check_manifest(data):
    if (not isinstance(data, dict) or set(data) != {"format", "warm", "minimum_ns", "route", "control", "resources"}
            or data["format"] != FORMAT or data["warm"] != PERIOD or type(data["warm"]) is not int
            or data["minimum_ns"] != DURATION or type(data["minimum_ns"]) is not int
            or data["route"] != "tour" or not isinstance(data["control"], dict)
            or not isinstance(data["resources"], list) or len(data["resources"]) != 4
            or any(type(n) is not int or n <= 0 for n in data["resources"])):
        raise ValueError("Invalid sustained manifest")
    m = data["control"]
    check_control(m, m.get("transfer"))
    return m


def check_state(text, data, mode, *, laps=None):
    # The tick-60 asynchronous warmup probe is lit. Both synchronized
    # boundaries observe the last dark sample of a complete 360-tick lap.
    live = mode == "live"
    fields, counters = visible.parse_state(text, transfer=live)
    if counters != (0, 0):
        raise ValueError("Missing transfer counters")
    if not live:
        if any(fields):
            raise ValueError("Unexpected GI while disabled")
        return
    transfer = data["control"]["transfer"]
    visible.check_transfer(fields, "gallery", mode, laps is None, transfer)
    _, sites, _, cpu, gpu, uploaded, updates, donors, _, _ = fields
    if [sites, cpu, gpu, donors] != data["resources"]:
        raise ValueError("GI resources differ from matching short run")
    if laps is None:
        if uploaded != (524288 if transfer in ("pages", "demand", "winner") else visible.DEVICE_PUSH):
            raise ValueError("Missing lit upload")
    elif uploaded or updates != 325 * (laps + 1):
        raise ValueError("Unexpected revision or upload at dark lap boundary")


def startup(lines, spec, *, data, mode):
    m = data["control"]
    token = spec.split(":")[-1]
    if spec != session.request("long", mode, "tour", "visible", "6", token, pages=True):
        raise ValueError("Unexpected session")
    session.diagnostic_markers(lines, "visible", token, m["version"])
    prefix = f"Afterlight tick=60 mode={mode} route=tour receiver=charts GI="
    if len(lines) != 4 or lines[2] != visible.VIEW or not lines[-1].startswith(prefix):
        raise ValueError("Invalid warmup")
    check_state(lines[-1][len(prefix):], data, mode)
    return session.view_dimensions(lines, "720p", m["model"])


def boundary(line, data, token, mode, *, rows=None, ns=None, prepared=None):
    m = data["control"]
    if rows is None:
        marker, count = "start", 0
    else:
        marker, count = f"done rows={rows} ns={ns}", rows-1
        if count <= 0 or count % PERIOD or ns < DURATION:
            raise ValueError("Incomplete tour")
    laps = count//PERIOD
    if mode == "off":
        prepared = "none"
    elif m["transfer"] == "queue":
        prepared = m["prepared"]["sha256"]
    elif prepared is None:
        # Only the game can inspect the APK-private unlit geometry.
        # Bind the engine's validated digest at both endpoints.
        digest = re.search(r" prepared=([0-9a-f]{64}) ", line)
        if not digest:
            raise ValueError("Missing prepared Android geometry digest")
        prepared = digest[1]
    expected = (f"{marker} id={token} mode={mode} route=tour size=1280x720 raster=1280x720 "
                f"transfer={visible.TRANSFER_REQUESTS[m['transfer']]} stationary=reuse texels={int(m['material_texels'])} "
                f"opaque={m.get('opaque', 'none')} archive={m['archive']} prepared={prepared} pixels=false "
                f"checked={count} lit={laps*324} dark={laps*36} invalid=0 GI=")
    if not line.startswith(expected):
        raise ValueError(f"Invalid sustained {marker} evidence, expected {expected}, got {line}")
    check_state(line[len(expected):], data, mode, laps=laps)
    return prepared


class PagesTour(long.Tour):
    """Share the CRC, batch alignment and counter checks with long.py."""

    def __init__(self, mode, output, *, data, token):
        super().__init__(mode, output)
        self.data, self.token = data, token
        self.done = False
        self.phases = []

    def accept(self, line):
        if self.done:
            raise ValueError("Unexpected trailing record")
        if line.startswith("rows "):
            if self.phases:
                raise ValueError("Timing batch after pass totals")
            return super().accept(line)
        if not self.dims:
            self.prepared = boundary(line, self.data, self.token(), self.mode)
            self.dims = ("1280x720", "1280x720")
            return False
        if not self.previous:
            raise ValueError("Missing batches")
        if self.data["control"]["transfer"] in ("demand", "winner"):
            if line.startswith("phase "):
                w, phase = divmod(len(self.phases), 3)
                prefix = f"phase {self.token()} {w} {phase} "
                if w >= 6 or not line.startswith(prefix) or not re.fullmatch(r"[0-9]+(?: [0-9]+){5}", line[len(prefix):]):
                    raise ValueError("Unexpected retirement window")
                count, gpu, opaque, shadow, combine, blit = map(int, line[len(prefix):].split())
                if min(count, gpu, opaque, combine, blit) <= 0 or (phase == 0) != (shadow > 0):
                    raise ValueError("Invalid per-phase pass totals")
                self.phases.append(dict(window=w, phase=("lit", "blackout", "dark")[phase], count=count,
                                        gpu_ns=gpu, opaque_ns=opaque, shadows_ns=shadow, combine_ns=combine, blit_ns=blit))
                return False
            totals = [sum(b["count"] for b in self.phases[k::3]) for k in range(3)]
            if len(self.phases) != 18 or totals != [(self.rows-1)//PERIOD * n for n in (324, 1, 35)]:
                raise ValueError("Incomplete phase totals")
        boundary(line, self.data, self.token(), self.mode, rows=self.rows, ns=self.previous[1], prepared=self.prepared)
        self.done = True
        return True


class CompareRows:
    def __init__(self, source):
        self.source = source

    def write(self, raw):
        if self.source.read(len(raw)) != raw:
            raise ValueError("Log and binary timing disagree")


def phone_log(path, data, mode, report=None):
    with path.open(encoding="utf8") as log, path.with_suffix(".bin").open("rb") as raw:
        header = log.readline().rstrip()
        if not header.startswith("AFTERLIGHT_SESSION "):
            raise ValueError("Missing session nonce")
        spec = header.removeprefix("AFTERLIGHT_SESSION ")
        startup([log.readline().rstrip() for _ in range(4)], spec, data=data, mode=mode)
        token = spec.split(":")[-1]
        trial = PagesTour(mode, CompareRows(raw), data=data, token=lambda: token)
        for line in log:
            if not line.startswith(long.PREFIX):
                raise ValueError("Unexpected session output")
            trial.accept(line[len(long.PREFIX):].rstrip())
        if not trial.done or raw.read(1):
            raise ValueError("Incomplete session or trailing binary samples")
        if report is not None and trial.phases:
            report["retired_by_phase"] = trial.phases
        return token, trial.prepared


def desktop_log(path, data, mode, rows, ns):
    m = data["control"]
    lines = path.read_text(encoding="utf8").splitlines()
    visible.check_prepared(lines, m, mode)
    records = [s for s in lines if s.startswith(("AFTERLIGHT", "Afterlight tick=", "panic:", "fatal error:"))]
    if len(records) != 9:
        raise ValueError("Missing or unexpected desktop markers")
    # These ordinary warmup probes precede the synchronized start marker.
    # Require each shadow report and its corresponding lit state, including
    # on GI-off runs where the production lamp must still cast shadows.
    for i, tick in enumerate((10, 60, 180)):
        shadows, probe = records[1+2*i:3+2*i]
        prefix = f"Afterlight tick={tick} mode={mode} route=tour receiver=charts GI="
        if (shadows != f"AFTERLIGHT_POINT_SHADOWS tick={tick} "
                       "{Published:1 Faces:6 Overflow:0 Invalid:0 Bytes:3145728 Fallback:}"
                or not probe.startswith(prefix)):
            raise ValueError("Invalid desktop warmup")
        check_state(probe[len(prefix):], data, mode)
    records = [records[0], *records[7:]]
    header = re.fullmatch(r"AFTERLIGHT_WINDOWS ([0-9a-f]{16}) "+m["exe_sha256"]+" "+m["archive"], records[0])
    if not header or not all(s.startswith(long.PREFIX) for s in records[1:]):
        raise ValueError("Missing Windows evidence")
    token = header[1]
    prepared = boundary(records[1][len(long.PREFIX):], data, token, mode)
    boundary(records[2][len(long.PREFIX):], data, token, mode, rows=rows, ns=ns)
    return token, prepared


def telemetry(path, mobile):
    columns = long.CONTEXT if mobile else WINDOWS_COLUMNS
    stamps = []
    with path.open(encoding="utf8", newline="") as stream:
        rows = csv.reader(stream)
        if tuple(next(rows, ())) != columns:
            raise ValueError("Wrong telemetry columns")
        for row in rows:
            if (len(row) != len(columns) or not math.isfinite(float(row[0]))
                    or any(not math.isfinite(float(v)) for v in row[1:] if v.strip() not in ("", "N/A", "[N/A]"))):
                raise ValueError("Malformed telemetry")
            stamps.append(float(row[0]))
    if (not stamps or not 0 <= stamps[0] <= 90 or stamps[-1] < 1710
            or any(not 0 < b-a <= 120 for a, b in zip(stamps, stamps[1:]))):
        raise ValueError("Interrupted telemetry")


def read(folder, data, mode):
    mobile = data["control"]["transfer"] in ("pages", "demand", "winner")
    path = folder/(mode+".log")
    telemetry(path.with_suffix(".csv"), mobile)
    ns, report = analysis.read(folder, mode)
    rows = len(ns)+1
    # The latest completed GPU frame may repeat or skip. Never pair such
    # samples by host frame or describe observed frame cadence as scanout.
    gpu, last, first = [], None, None
    with path.with_suffix(".bin").open("rb") as f:
        while chunk := f.read(65536*analysis.ROW.size):
            for _, at, seq, duration, _ in analysis.ROW.iter_unpack(chunk):
                if first is None:
                    first = at
                if seq != last:
                    gpu.append(duration)
                elif gpu[-1] != duration:
                    raise ValueError("Repeated GPU sequence changed duration")
                last = seq
    if (report["pass_overflow"] or len(gpu) < PERIOD or first > 1_000_000_000
            or at-sum(ns[-PERIOD:]) >= DURATION):
        raise ValueError("Invalid sustained timing span or GPU samples")
    token, prepared = phone_log(path, data, mode, report) if mobile else desktop_log(path, data, mode, rows, at)
    report.update(token=token, prepared=prepared, completed_gpu_ms=analysis.stats(gpu), completed_gpu_samples=len(gpu),
                  average_fps=report["frames"]/report["seconds"], laps=len(ns)//PERIOD,
                  missing_telemetry=sorted(set((long.CONTEXT if mobile else WINDOWS_COLUMNS)[1:])-report["telemetry"].keys()),
                  log_sha256=desktop.win.digest(path), csv_sha256=desktop.win.digest(path.with_suffix(".csv")))
    return ns, report


def summarize(folder, data, run=None):
    check_manifest(data)
    intervals, reports = {}, {}
    for mode in visible.MODES:
        if run:
            expected = run(mode)
        ticks, result = read(folder, data, mode)
        if run:
            if result["token"] != expected:
                raise ValueError("Launch nonce mismatch")
            save(folder/(mode+"-summary.json"), result)
        intervals[mode], reports[mode] = ticks, result
    off, live = intervals["off"], intervals["live"]
    if reports["off"]["token"] == reports["live"]["token"]:
        raise ValueError("Repeated nonce")

    def means(values):
        return [sum(values[k::PERIOD])/(len(values)//PERIOD) for k in range(PERIOD)]

    # Pair complete laps from the start, retaining the longer arm's extra
    # laps separately in its absolute and all-lap per-pose statistics.
    paired = [b-a for a, b in zip(off, live)]
    return dict(manifest=data, **reports, paired_frames=len(paired), paired_ms=analysis.stats(paired),
                pose_mean_increment_ms=analysis.stats([b-a for a, b in zip(means(off), means(live))]),
                difference_of_distributions_ms={k: reports["live"]["host_ms"][k]-v
                                                  for k, v in reports["off"]["host_ms"].items()})


def replay(folder):
    if (folder/"failure.json").exists():
        raise ValueError("Failed capture, inspect failure.json")
    result = summarize(folder, json.loads((folder/"manifest.json").read_bytes()))
    for name, expected in [("summary", result), *((mode+"-summary", result[mode]) for mode in visible.MODES)]:
        if json.loads((folder/(name+".json")).read_bytes()) != expected:
            raise ValueError(f"Changed {name} or raw evidence")
    return result


def windows_arm(args, data, mode):
    m = data["control"]
    project = args.project.resolve()
    exe = project/"build/game.exe"

    def verify():
        if (platform.platform() != m["os"] or desktop.win.digest(exe) != m["exe_sha256"]
                or desktop.win.digest(project/"build/game.dat") != m["archive"]
                or visible.prepared_identity(args.prepared) != m["prepared"]):
            raise ValueError("Windows build, geometry or OS changed")

    verify()
    if b"AFTERLIGHT_VISIBLE_LONG" not in exe.read_bytes():
        raise ValueError("Executable predates visible sustained trials")
    token = secrets.token_hex(8)
    env = {k: v for k, v in os.environ.items() if not k.startswith(("AFTERLIGHT_", "KAIJU_"))}
    env.update(KAIJU_GI_VISIBLE="1", KAIJU_GI_VISIBLE_RAYS="32", AFTERLIGHT_VISIBLE_LONG=token,
               AFTERLIGHT_COST_ARCHIVE=m["archive"], AFTERLIGHT_COST_EXE=m["exe_sha256"],
               AFTERLIGHT_RECEIVER="charts", AFTERLIGHT_SUBDIVISIONS="6", AFTERLIGHT_RESOLUTION="1280x720",
               AFTERLIGHT_MATERIAL_TEXELS="0", AFTERLIGHT_POINT_SHADOWS="1")
    visible.select_cache(env, m)
    visible.prepared_env(env, m, mode, args.prepared)
    sustain.run(exe, args.output, mode, environment=env, cwd=project, timeout=2100)
    verify()
    return token


def phone_arm(args, data, mode):
    m = data["control"]
    device = session.Device(args)
    if ((session.PACKAGE, device.version, device.digest, device.archive) !=
            (m["package"], m["version"], m["apk_sha256"], m["archive"])):
        raise ValueError("APK does not match reviewed short run")
    visible.check_transfer_apk(device, m["transfer"], "reuse", opaque_depth=True, sustained=True)
    device.check()
    if device.call("shell", "getprop", "ro.build.version.release") != m["os"] or not device.installed():
        raise session.ReviewRequired("OS or installed APK changed")
    token = None

    def launch(action, arm, route):
        nonlocal token
        pid, spec = device.launch(action, arm, route, pages=True)
        token = spec.split(":")[-1]
        return pid, spec

    long.collect(device.adb, device.call, device.check, device.apk, mode, args.output,
                 launch_session=launch, validate_session=partial(startup, data=data, mode=mode),
                 early=True, tour_factory=partial(PagesTour, data=data, token=lambda: token), boot_timeout=300)
    device.check()
    if not device.installed():
        raise session.ReviewRequired("Installed APK changed during trial")
    return token


def save(path, data):
    with path.open("x", encoding="utf8") as f:
        json.dump(data, f, indent=2, allow_nan=False)
        f.write("\n")


def capture(args):
    data = control(args.control, args.transfer)
    check_manifest(data)
    args.output = args.output.resolve()
    args.output.mkdir(parents=True)
    save(args.output/"manifest.json", data)
    run = phone_arm if args.transfer in ("pages", "demand", "winner") else windows_arm
    try:
        result = summarize(args.output, data, partial(run, args, data))
        save(args.output/"summary.json", result)
        return replay(args.output)
    except BaseException as exc:
        save(args.output/"failure.json", dict(error=type(exc).__name__, detail=str(exc)))
        raise


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__)
    a = p.add_mutually_exclusive_group(required=True)
    a.add_argument("--output", type=Path)
    a.add_argument("--replay", type=Path)
    p.add_argument("--control", type=Path)
    p.add_argument("--transfer", choices=("queue", "pages", "demand", "winner"))
    p.add_argument("--project", type=Path)
    p.add_argument("--prepared", type=Path)
    p.add_argument("--serial")
    p.add_argument("--apk", type=Path)
    p.add_argument("--sdk", type=Path)
    args = p.parse_args(argv)
    windows = (args.project, args.prepared)
    mobile = (args.serial, args.apk, args.sdk)
    if args.replay:
        if any(x is not None for x in (*windows, *mobile, args.control, args.transfer)):
            p.error("--replay accepts only the saved folder")
        result = replay(args.replay)
    else:
        if not args.control or not args.transfer:
            p.error("--output requires --control and --transfer")
        if args.transfer == "queue":
            if not all(windows) or any(x is not None for x in mobile):
                p.error("--transfer queue requires --project and --prepared only")
        else:
            if any(windows) or not args.apk or not (args.serial or "").strip():
                p.error("Mobile transfers require --apk and --serial, with optional --sdk")
            args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"])/"Android/Sdk"
            args.model, args.receiver, args.subdivisions, args.size = "Surface Duo 2", "visible", "6", "720p"
        result = capture(args)
    print(json.dumps({"paired_ms": result["paired_ms"], "live_fps": result["live"]["average_fps"]}, indent=2))


if __name__ == "__main__":
    main()
