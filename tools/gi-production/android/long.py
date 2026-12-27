"""Run Afterlight's two uninterrupted mobile arms. Each arm owns one fresh process."""
import argparse
import base64
import csv
import hashlib
import json
import os
from pathlib import Path
import queue
import re
import subprocess
import sys
import threading
import time
import zipfile
import zlib
from toolchain import PACKAGE, build_tools

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from kaiju_cache import CACHE_ROOT
import analyze_sustained as analysis

PREFIX = "AFTERLIGHT_LONG "
CONTEXT = ("seconds", "battery_C", "thermal_status", "app_pss_KiB", "app_rss_KiB", "available_KiB")
MODES = ("off", "shared")


class Tour:
    def __init__(self, mode, output):
        self.mode = mode
        self.output = output
        self.rows = 0
        self.previous = None
        self.dims = None
        self.updates = None

    def accept(self, message):
        kind, data = message.split(" ", 1)
        if kind == "rows":
            offset, checksum, batch = data.split()
            raw = base64.b64decode(batch, validate=True)
            if (not self.dims or self.rows != int(offset) or zlib.crc32(raw) != int(checksum, 16)
                    or len(raw) not in (40, 1800) or self.rows % 45):
                raise ValueError(f"missing or corrupt batch at {self.rows}")
            for frame, ns, seq, gpu, dropped in analysis.ROW.iter_unpack(raw):
                if not seq or not gpu:
                    raise ValueError(f"missing GPU sample at {frame}")
                if self.previous:
                    f, t, s = self.previous
                    if frame != f+1 or ns <= t or seq < s:
                        raise ValueError(f"discontinuity at {frame}")
                self.previous = frame, ns, seq
                self.rows += 1
            self.output.write(raw)
            return False
        if kind not in ("start", "done"):
            raise ValueError(message)
        fields = dict(word.split("=", 1) for word in data.split())
        if int(fields["faces"]) != (276 if self.mode == "shared" else 0):
            raise ValueError(message)
        updates = int(fields["updates"])
        if kind == "start":
            if self.dims or fields["mode"] != self.mode or fields["route"] != "tour":
                raise ValueError(message)
            self.dims = fields["size"], fields["raster"]
            for dim in self.dims:
                w, h = map(int, dim.split("x"))
                if w < 1280 or h < 720:
                    raise ValueError(message)
            self.updates = updates
            return False
        if (not self.previous or int(fields["rows"]) != self.rows or (self.rows-1) % analysis.PERIOD
                or int(fields["ns"]) != self.previous[1] or self.previous[1] < 6*analysis.FIVE
                or (self.mode == "shared" and updates <= self.updates)):
            raise ValueError(message)
        return True


def extract(text, pattern, scale=1):
    match = re.search(pattern, text, re.MULTILINE)
    return int(match[1])/scale if match else ""


def sample(call, seconds):
    def optional(*args):
        try:
            return call("shell", *args)
        except subprocess.CalledProcessError:
            return ""

    battery = optional("dumpsys", "battery")
    thermal = optional("dumpsys", "thermalservice")
    app = optional("dumpsys", "meminfo", PACKAGE)
    system = optional("cat", "/proc/meminfo")
    return [round(seconds, 3), extract(battery, r"^\s*temperature:\s*(-?\d+)", 10),
            extract(thermal, r"Thermal Status:\s*(\d+)"), extract(app, r"TOTAL PSS:\s*(\d+)"),
            extract(app, r"TOTAL RSS:\s*(\d+)"), extract(system, r"^MemAvailable:\s*(\d+)")]


def pump(stream, messages, finished, spec=None):
    matched = spec is None
    try:
        for line in stream:
            if not matched:
                matched = line.strip() == "AFTERLIGHT_SESSION " + spec
                if not matched and line.startswith("AFTERLIGHT_INVALID launch"):
                    messages.put("invalid launch")
                    break
                continue
            if spec and line.startswith(("AFTERLIGHT_INVALID", "AFTERLIGHT_SESSION")):
                messages.put("invalid " + line.strip())
                break
            if spec and line.startswith(("AFTERLIGHT_DIAGNOSTIC ", "AFTERLIGHT_BUILD ",
                                         "AFTERLIGHT_VIEW ", "Afterlight tick=60 ")):
                messages.put("meta " + line.strip())
            if line.startswith(PREFIX):
                if line.startswith(PREFIX + "done "):
                    finished.set()
                messages.put(line[len(PREFIX):].strip())
                if finished.is_set():
                    break
    finally:
        messages.put(None)


def from_pid(lines, pid):
    """Retain only the exact process and tag from an early threadtime stream."""
    if not pid.isdecimal():
        raise ValueError("Missing player PID")
    pattern = re.compile(r"^\S+\s+\S+\s+" + re.escape(pid) +
                         r"\s+\d+\s+[IWEF]\s+KaijuEngineLog\s*:\s?(.*)$")
    for line in lines:
        match = pattern.match(line)
        if match:
            yield match[1] + "\n"


def collect(adb, call, check, apk, mode, out, launch_session=None, validate_session=None, early=False,
            *, tour_factory=Tour, boot_timeout=120):
    # Some phones discard the launch identification burst before am start -W
    # returns. Begin listening before launch. Keep the same PID, nonce, build,
    # pose and stream checks as for the post-launch logcat reader.
    proc = None
    if early:
        proc = subprocess.Popen([*adb, "logcat", "-T", "1", "-v", "threadtime", "-s", "KaijuEngineLog:I"],
                                stdout=subprocess.PIPE, text=True, errors="replace")
    try:
        return collect_arm(adb, call, check, apk, mode, out, launch_session, validate_session, proc,
                           tour_factory=tour_factory, boot_timeout=boot_timeout)
    finally:
        if proc:
            if proc.poll() is None:
                proc.terminate()
            proc.wait(timeout=10)
            proc.stdout.close()


def collect_arm(adb, call, check, apk, mode, out, launch_session, validate_session, listener,
                *, tour_factory=Tour, boot_timeout=120):
    spec = None
    if launch_session:
        start = time.monotonic()
        pid, spec = launch_session("long", mode, "tour")
    else:
        check()
        call("shell", "am", "force-stop", PACKAGE)
        if "Success" not in call("install", "--no-streaming", "-r", apk):
            raise RuntimeError("Afterlight install failed")
        check()
        start = time.monotonic()
        launch = call("shell", "am", "start", "-W", "-n", PACKAGE + "/.MainActivity")
        if "Status: ok" not in launch:
            raise RuntimeError("Afterlight launch failed")
        pid = call("shell", "pidof", PACKAGE)
    if not pid.isdecimal():
        raise RuntimeError("Expected one running Afterlight process")
    partial = out / (mode + ".partial")
    with partial.open("xb") as raw, (out / (mode+".log")).open("x") as log, \
            (out / (mode+".csv")).open("x", newline="") as samples:
        writer = csv.writer(samples)
        writer.writerow(CONTEXT)
        tour = tour_factory(mode, raw)
        messages = queue.Queue()
        finished = threading.Event()
        proc = listener or subprocess.Popen([*adb, "logcat", "-v", "raw", "--pid="+pid, "-s", "KaijuEngineLog:I"],
                                stdout=subprocess.PIPE, text=True, errors="replace")
        metadata = []
        lines = from_pid(proc.stdout, pid) if listener else proc.stdout
        thread = threading.Thread(target=pump, args=(lines, messages, finished, spec), daemon=True)
        thread.start()
        try:
            check(foreground=True)
            deadline = start + boot_timeout
            next_check = start + 10
            next_sample = start
            while True:
                now = time.monotonic()
                if now > deadline or now > start+1980+boot_timeout:
                    raise TimeoutError(f"{mode} timed out after {tour.rows} rows")
                try:
                    line = messages.get(timeout=1)
                except queue.Empty:
                    line = ""
                if line is None:
                    raise RuntimeError("logcat interrupted")
                if line:
                    if spec and line.startswith("meta "):
                        if not metadata:
                            print("AFTERLIGHT_SESSION " + spec, file=log, flush=True)
                        print(line[5:], file=log, flush=True)
                        if tour.dims:
                            raise ValueError("Late startup metadata")
                        metadata.append(line[5:])
                        if line.startswith("meta Afterlight tick=60 "):
                            validate_session(metadata, spec)
                        continue
                    print(PREFIX + line, file=log, flush=True)
                    complete = tour.accept(line)
                    if spec and line.startswith("start "):
                        dimensions = validate_session(metadata, spec)
                        if tuple("x".join(pair) for pair in dimensions) != tour.dims:
                            raise ValueError("Unexpected window or raster size")
                    deadline = now + 90
                    if not line.startswith("rows "):
                        print(mode, line, flush=True)
                    if complete:
                        if time.monotonic() - start < 1800:
                            raise RuntimeError("Short wall-clock interval")
                        break
                if now >= next_check and not finished.is_set():
                    # The app closes immediately after the last log record.
                    # A probe already in flight can finish after that record.
                    try:
                        check(foreground=True)
                        if call("shell", "pidof", PACKAGE) != pid:
                            raise RuntimeError("Afterlight process changed")
                    except (RuntimeError, subprocess.CalledProcessError):
                        if not finished.is_set():
                            raise
                    next_check = now + 10
                if now >= next_sample and not finished.is_set():
                    writer.writerow(sample(call, now-start))
                    samples.flush()
                    raw.flush()
                    print(mode, round(now-start), "seconds", tour.rows, "rows", flush=True)
                    next_sample = now + 60
        finally:
            if proc.poll() is None:
                proc.terminate()
            proc.wait(timeout=10)
            thread.join(timeout=5)
            proc.stdout.close()
    partial.rename(out / (mode + ".bin"))
    return tour.dims


def run(args):
    if not args.serial.strip() or not args.model.strip():
        raise ValueError("Specify the authorized phone serial and model")
    adb = [str(args.sdk / "platform-tools/adb.exe"), "-s", args.serial]

    def call(*cmd):
        return subprocess.check_output([*adb, *map(str, cmd)], text=True, errors="replace", timeout=90).strip()

    def check(foreground=False):
        if call("shell", "getprop", "ro.product.model") != args.model:
            raise RuntimeError("Device does not match requested model")
        if "showing=false" not in call("shell", "dumpsys", "window", "policy"):
            raise RuntimeError("Device locked or unavailable")
        if foreground:
            windows = call("shell", "dumpsys", "window")
            if not any("mCurrentFocus=" in line and PACKAGE + "/" in line for line in windows.splitlines()):
                raise RuntimeError("Afterlight not in foreground")

    apks = {mode: args.apks / f"{mode}-tour-long.apk" for mode in MODES}
    manifest = dict(model=args.model, packages={})
    for mode, apk in apks.items():
        info = subprocess.check_output([build_tools(args.sdk) / "aapt2.exe", "dump", "badging", apk],
                                       text=True, errors="replace")
        if f"package: name='{PACKAGE}'" not in info:
            raise ValueError("Unexpected application ID")
        with zipfile.ZipFile(apk) as z, z.open("assets/game.dat") as dat:
            archive = hashlib.file_digest(dat, "sha256").hexdigest()
        if manifest.setdefault("archive", archive) != archive:
            raise ValueError("Use the same game.dat for both APKs")
        manifest["packages"][apk.name] = hashlib.sha256(apk.read_bytes()).hexdigest()
    check()
    manifest["os"] = call("shell", "getprop", "ro.build.version.release")
    out = args.output.resolve()
    out.mkdir(parents=True)
    (out / "manifest.json").write_text(json.dumps(manifest, indent=2)+"\n")
    dims = None
    for mode in MODES:
        # Rotation during Android's cold launch can leave a stale portrait
        # surface. Preserve and reject that attempt before repeating the arm.
        for attempt in range(4):
            started = time.monotonic()
            try:
                measured = collect(adb, call, check, apks[mode], mode, out)
                break
            except (RuntimeError, ValueError, TimeoutError, subprocess.SubprocessError) as exc:
                if attempt == 3 or time.monotonic()-started > 150:
                    raise
                check()
                rejected = out / f"rejected-{mode}-{attempt}"
                rejected.mkdir()
                for artifact in out.glob(mode+".*"):
                    artifact.rename(rejected / artifact.name)
                print(mode, "rejected startup", type(exc).__name__, flush=True)
                time.sleep(2)
        if dims and dims != measured:
            raise ValueError("Resolution differs between arms")
        dims = measured
        _, result = analysis.read(out, mode)
        (out / (mode+"-summary.json")).write_text(json.dumps(result, indent=2)+"\n")
    (out / "summary.json").write_text(json.dumps(analysis.analyze(out), indent=2)+"\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--serial", required=True)
    parser.add_argument("--model", required=True)
    parser.add_argument("--apks", type=Path, default=CACHE_ROOT / "gi-android")
    parser.add_argument("--sdk", type=Path, default=Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk")
    run(parser.parse_args())
