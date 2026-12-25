"""Install one reviewed Afterlight APK, or run trials without reinstalling."""
import argparse
from contextlib import contextmanager
import hashlib
import io
import json
import os
from pathlib import Path
import queue
import re
import secrets
import subprocess
import sys
import threading
import time
import zipfile

import long
import measure
from toolchain import BASE_PACKAGE, build_tools

PACKAGE = long.PACKAGE
MODES = ("off", "lookup", "shared", "live", "indirect", "shared-indirect")
ROUTES = ("tour", "idle", "vault", "lamp")
RECEIVERS = ("spatial", "lattice", "adaptive", "filtered", "published", "temporal16", "charts", "chartcost", "visible")
FILTERED = {"off": "normal", "live": "remapped geometry without lighting",
            "lookup": "texture read", "shared": "zero texture blackout on frame 1"}
PUBLISHED = {"off": "normal", "lookup": "first update frozen", "shared": "updating compact field"}
TEMPORAL = {"off": "normal", "lookup": "first lit solve frozen", "shared": "adaptive temporal propagation"}
CHARTS = {"off": "disabled", "live": "frozen zero atlas", "lookup": "frozen placement colors"}
CHART_COST = {mode: CHARTS[mode] for mode in ("off", "lookup")}
DIAGNOSTICS = {"filtered": FILTERED, "published": PUBLISHED, "temporal16": TEMPORAL,
               "charts": CHARTS, "chartcost": CHART_COST,
               "visible": {"off": "disabled", "live": "current first hits", "lookup": "visible lookup comparator"}}
LOCKED = ("published", "temporal16")
BUILD_LOCKED = (*LOCKED, "charts", "chartcost", "visible")
PUBLISHED_CONFIG = dict(published_diagnostic=PUBLISHED, sites=6228, directions=168)
TEMPORAL_CONFIG = dict(temporal_diagnostic=TEMPORAL, sites=6228, directions=168, orders=16)


def apk_version(info, receiver, install=False):
    if receiver == "intervalpeak":
        identity = re.search(r"versionName='(session-intervalpeak-[0-9a-f]{32})'", info)
        if PACKAGE != BASE_PACKAGE+".research" or f"package: name='{PACKAGE}'" not in info or not identity:
            raise ValueError("Expected the research interval memory diagnostic")
        return identity[1]
    identity = re.search(r"versionName='(session-(?:(filtered|published|temporal16|charts|chartcost|visible)-)?[0-9a-f]{32})'", info)
    if f"package: name='{PACKAGE}'" not in info or not identity:
        raise ValueError("Expected a reusable Afterlight APK")
    if (receiver in DIAGNOSTICS or (not install and identity[2] in BUILD_LOCKED)) and receiver != identity[2]:
        raise ValueError(f"Session APK does not match receiver {receiver}")
    return identity[1]


def diagnostic_markers(lines, receiver, token, version):
    expected = [f"AFTERLIGHT_DIAGNOSTIC {receiver} {token}"] if receiver in DIAGNOSTICS else []
    if [s for s in lines if s.startswith("AFTERLIGHT_DIAGNOSTIC ")] != expected:
        raise ValueError("Wrong diagnostic receiver or token")
    builds = [s for s in lines if s.startswith("AFTERLIGHT_BUILD ")]
    if receiver in BUILD_LOCKED:
        if (not re.fullmatch("session-" + receiver + "-[0-9a-f]{32}", version or "")
                or builds != [f"AFTERLIGHT_BUILD {version} {token}"]):
            raise ValueError("Missing or mismatched " + receiver + " session build")
    elif builds:
        raise ValueError("Unexpected published session build")


class ReviewRequired(Exception):
    pass


def request(action, mode, route, receiver, subdivisions, token, *, pages=False):
    if receiver == "intervalpeak":
        if (pages or PACKAGE != BASE_PACKAGE+".research" or (action, mode, subdivisions) != ("peak", "live", "6")
                or route not in ("tour", "door", "pressure") or not re.fullmatch("[0-9a-f]{16}", token)):
            raise ValueError("Unsupported interval peak launch")
        return ":".join((action, mode, route, "visible", subdivisions, token))
    if pages:
        # Exclusive to visible_sustained after its matching APK and cost
        # preflight. Never accept this via the generic long runner.
        if ((action, route, receiver, subdivisions) != ("long", "tour", "visible", "6")
                or mode not in ("off", "live") or not re.fullmatch("[0-9a-f]{16}", token)):
            raise ValueError("Unsupported visible sustained launch")
        return ":".join((action, mode, route, receiver, subdivisions, token))
    routes = ("tour", "door", "pressure") if action == "peak" else ((*ROUTES, "door") if receiver == "visible" else ROUTES)
    if (action not in ("short", "long", "play", "pixels", "peak") or mode not in MODES or route not in routes
            or receiver not in RECEIVERS or subdivisions not in ("6", "13")
            or (receiver == "adaptive" and subdivisions != "6")
            or (receiver in DIAGNOSTICS and (subdivisions != "6" or mode not in DIAGNOSTICS[receiver]))
            or (receiver == "filtered" and action == "long")
            or (receiver == "charts" and (action, route) not in (("play", "idle"), ("pixels", "tour")))
            or (receiver == "chartcost" and (action != "short" or route not in ("tour", "idle")))
            or (receiver == "visible" and (action, route) not in (("play", "idle"), ("play", "tour"), ("pixels", "tour"),
                                                                  ("pixels", "door"), ("pixels", "lamp"), ("short", "tour"), ("short", "idle")))
            or (receiver == "visible" and mode == "lookup" and (action == "play" or route in ("door", "lamp")))
            or (action == "peak" and (receiver != "temporal16" or mode != "shared"))
            or (action == "pixels" and receiver not in ("charts", "visible") and
                (receiver != "temporal16" or route != "tour" or mode not in ("off", "shared")))
            or (action == "long" and (route != "tour" or mode not in long.MODES))
            or not re.fullmatch("[0-9a-f]{16}", token)):
        raise ValueError("Unsupported Afterlight launch")
    return ":".join((action, mode, route, receiver, subdivisions, token))


def pump(stream, spec, messages):
    """Keep only this launch, even if an earlier process used the same PID."""
    pixels = spec.startswith("pixels:")
    matched = False
    try:
        for line in stream:
            line = line.rstrip("\r\n")
            if not matched:
                matched = line == "AFTERLIGHT_SESSION " + spec
                if not matched and not line.startswith("AFTERLIGHT_INVALID launch"):
                    continue
            if not pixels or line.startswith("AFTERLIGHT_"):
                messages.put(line)
                # The pixel app stays open. Short closes itself and can have
                # more buffered diagnostics, including an invalidation.
                if line.startswith("AFTERLIGHT_INVALID") or pixels and line.startswith("AFTERLIGHT_TOUR_END "):
                    return
    except Exception as exc:
        messages.put(exc)
    finally:
        messages.put(None)


class Device:
    def __init__(self, args):
        self.args = args
        self.adb = [str(args.sdk / "platform-tools/adb.exe"), "-s", args.serial]
        self.apk = args.apk.resolve(strict=True)
        self.digest = hashlib.sha256(self.apk.read_bytes()).hexdigest()
        with zipfile.ZipFile(self.apk) as z, z.open("assets/game.dat") as data:
            self.archive = hashlib.file_digest(data, "sha256").hexdigest()
        info = subprocess.check_output([build_tools(args.sdk) / "aapt2.exe", "dump", "badging",
                                        self.apk], text=True, errors="replace")
        self.version = apk_version(info, args.receiver, getattr(args, "action", "") == "install")

    def call(self, *cmd):
        return subprocess.check_output([*self.adb, *cmd], text=True, errors="replace", timeout=30).strip()

    def focused(self):
        focus = [line for line in self.call("shell", "dumpsys", "window").splitlines()
                 if "mCurrentFocus=" in line or "mFocusedApp=" in line]
        if any("PlayProtectDialogsActivity" in line for line in focus):
            raise ReviewRequired("Play Protect requires owner review. No further installs or launches.")
        return any("mCurrentFocus=" in line and PACKAGE+"/" in line for line in focus)

    def check(self, foreground=False):
        if self.call("shell", "getprop", "ro.product.model") != self.args.model:
            raise ReviewRequired("Unexpected device model")
        focused = self.focused()
        if "showing=false" not in self.call("shell", "dumpsys", "window", "policy"):
            raise ReviewRequired("Device locked")
        if foreground and not focused:
            raise RuntimeError("Afterlight left the foreground")

    def installed(self):
        if f"package:{PACKAGE}" not in self.call("shell", "pm", "list", "packages", PACKAGE).splitlines():
            return False
        paths = self.call("shell", "pm", "path", PACKAGE).splitlines()
        if len(paths) != 1 or not re.fullmatch(r"package:/data/app/[a-zA-Z0-9_./=+~-]+/base.apk", paths[0]):
            raise ReviewRequired("Cannot identify a single installed base APK")
        path = paths[0].removeprefix("package:")
        actual = self.call("shell", "sha256sum", path).split()[0]
        return actual == self.digest

    def install(self):
        self.check()
        if self.installed():
            print("Identical Afterlight APK already installed", self.digest)
            return
        # One ordinary installation. Leave security decisions to the owner.
        with subprocess.Popen([*self.adb, "install", "--no-streaming", "-r", self.apk],
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True) as proc:
            try:
                deadline = time.monotonic() + 120
                while proc.poll() is None:
                    self.focused()
                    if time.monotonic() > deadline:
                        raise ReviewRequired("Installation unresolved. Check the device.")
                    time.sleep(.6)
                self.focused()
                if proc.returncode or "Success" not in proc.stdout.read():
                    raise ReviewRequired("Installation did not complete. Check the device.")
            finally:
                if proc.poll() is None:
                    proc.terminate()
        if not self.installed():
            raise ReviewRequired("Installed APK hash mismatch")
        print("Verified Afterlight", self.digest)

    def launch(self, action, mode, route, *, pages=False):
        self.check()
        token = secrets.token_hex(8)
        spec = request(action, mode, route, self.args.receiver, self.args.subdivisions, token, pages=pages)
        self.call("shell", "am", "force-stop", PACKAGE)
        text = self.call("shell", "am", "start", "-W", "-n", PACKAGE + "/.MainActivity",
                         "--es", "afterlight", spec, "--es", "size", self.args.size)
        if "Status: ok" not in text:
            self.focused()
            raise RuntimeError("Afterlight launch failed")
        pid = self.pid()
        if not pid.isdecimal():
            self.focused()
            raise RuntimeError("Afterlight process missing")
        return pid, spec

    def pid(self):
        try:
            return self.call("shell", "pidof", PACKAGE)
        except subprocess.CalledProcessError as exc:
            if exc.returncode == 1:
                return ""
            raise

    def log(self, pid):
        return self.call("logcat", "-d", "-v", "raw", "--pid="+pid, "-s", "KaijuEngineLog:I")

    @contextmanager
    def launch_stream(self, action, mode, route):
        # As in long.collect, listen before am start -W can lose the header.
        # Never clear the device log. Bind the buffered records to the exact
        # process and request before forwarding anything to either validator.
        if (action not in ("short", "pixels") and (action, route) != ("play", "idle")
                and not (action == "peak" and self.args.receiver == "intervalpeak")):
            raise ValueError("Unexpected streamed action")
        messages = queue.Queue()
        reader = None
        with subprocess.Popen([*self.adb, "logcat", "-T", "1", "-v", "threadtime", "-s", "KaijuEngineLog:I"],
                              stdout=subprocess.PIPE, text=True, encoding="utf8") as proc:
            try:
                pid, spec = self.launch(action, mode, route)
                reader = threading.Thread(target=pump, args=(long.from_pid(proc.stdout, pid), spec, messages),
                                          daemon=True)
                reader.start()
                yield pid, spec, messages
                if proc.poll() is not None:
                    raise RuntimeError("Logcat interrupted")
            finally:
                if proc.poll() is None:
                    proc.terminate()
                proc.wait(timeout=10)
                if reader is not None:
                    reader.join(timeout=5)
                    if reader.is_alive():
                        raise RuntimeError("Log reader did not stop")

    def short(self, path, mode, route, validate=None, *, validate_saved=None):
        lines = []
        seen = False
        try:
            with self.launch_stream("short", mode, route) as (pid, spec, messages):
                deadline = time.monotonic()+(900 if self.args.receiver == "visible" else 75)
                check_at = 0
                closed = False
                while time.monotonic() < deadline:
                    if time.monotonic() >= check_at:
                        focused = self.focused()
                        active = self.pid()
                        if active and active != pid:
                            raise RuntimeError("Afterlight process changed")
                        seen |= focused
                        # A short launch closes itself immediately after DONE.
                        # Drain already delivered rows before rejecting focus loss.
                        closed = not active or (seen and not focused)
                        check_at = time.monotonic()+.4
                    try:
                        line = messages.get(timeout=0 if closed else .4)
                    except queue.Empty:
                        if closed:
                            raise RuntimeError("Afterlight exited or left the foreground")
                        continue
                    if isinstance(line, Exception):
                        raise RuntimeError("Short log reader failed") from line
                    if line is None:
                        raise RuntimeError("Short log ended early")
                    lines.append(line)
                    if line.startswith(("AFTERLIGHT_INVALID", "AFTERLIGHT_DONE ")):
                        break
                else:
                    raise RuntimeError("Short launch timed out")
                self.check()
            # The reader has joined. Reject buffered launch changes, duplicate
            # completion and interrupted reads just as for the initial block.
            for line in iter(messages.get_nowait, None):
                if isinstance(line, Exception):
                    raise RuntimeError("Short log reader failed") from line
                lines.append(line)
        finally:
            log = "\n".join(lines)
            path.with_suffix(".log").write_text(log, encoding="utf8")
        if not seen:
            raise RuntimeError("Unconfirmed foreground")
        rows, passes = (validate or validate_short)(log, spec, self.args.size, self.args.model, self.version)
        tmp = path.with_suffix(".partial")
        tmp.write_text("\n".join(rows)+"\n")
        if validate_saved is None:
            validate_passes(measure.read(tmp), passes)
        else:
            if validate is None:
                raise ValueError("A custom timing reader requires explicit launch validation")
            validate_saved(tmp, passes)
        path.with_suffix(".passes.json").write_text(json.dumps(passes, indent=2)+"\n")
        tmp.rename(path)


def validate_passes(ticks, passes):
    if any(r["tick"] != i+34 or r["sequence"] != i+33 for i, r in enumerate(ticks)):
        raise ValueError("Unexpected tick/sequence")
    names = passes["Passes"]
    if (passes["GPU"] != sum(r["gpu_ns"] for r in ticks)
            or names["opaque"]["NS"] != sum(r["opaque_ns"] for r in ticks)
            or passes["PassNS"] != sum(p["NS"] for p in names.values())
            or any(p["Count"] <= 0 or p["NS"] < 0 for p in names.values())):
        raise ValueError("Pass report does not match the timing block")


def validate_published_light(state):
    # A field can have sites and one update yet have frozen the unlit startup frame.
    if " Lights:1 " not in state or not re.search(r" Donors:[1-9][0-9]*(?: |})", state):
        raise ValueError("Published field has no Gallery lamp or active donors")


def validate_temporal_light(state):
    # Applied describes the selected artist profile. Only the outer Orders
    # field reports the actual transport depth, including diagnostic overrides.
    state = state.partition(" Applied:")[0]
    validate_published_light(state)
    if re.findall(r" Orders:(\d+)(?= |}|$)", state) != ["16"]:
        raise ValueError("Expected 16 orders on the adaptive receiver")


def validate_launch(lines, spec, size, model, version=None):
    _, mode, route, receiver, subdivisions, token = spec.split(":")
    sites = 6228 if receiver in ("adaptive", *LOCKED) else {"6": 7728, "13": 28980}[subdivisions]
    diagnostic_markers(lines, receiver, token, version)
    if receiver == "filtered":
        sites = 828
    faces = 276
    if mode == "off":
        faces = sites = 0
    states = [s for s in lines if s.startswith("Afterlight tick=60 ")]
    if (len(states) != 1 or f"mode={mode} route={route} receiver={receiver} " not in states[0]
            or f"Faces:{faces} Sites:{sites} " not in states[0] or "Skipped:0 " not in states[0]
            or not re.search(r"Fallback:(?: [A-Z]\w*:|})", states[0])):
        raise ValueError("Unexpected GI state")
    if receiver == "temporal16" and mode != "off":
        validate_temporal_light(states[0])
    if receiver == "published" and mode != "off":
        validate_published_light(states[0])
        if "EarlySolves:" in states[0] and " Recomputed:0 " not in states[0]:
            raise ValueError("Unexpected second field solve")
    # At tick 60 the authored lamp has moved on every non-idle update.
    # The renderer can be one tick behind. Reject stale or rebuilding fields.
    expected = {59, 60}
    if mode == "off":
        expected = {0}
    elif receiver == "filtered" or mode == "lookup" or route == "idle":
        expected = {1}
        if receiver == "temporal16" and mode == "shared":
            expected.add(2)  # One full solve after startup motion ceases.
    revision = re.search(r" Updates:(\d+) ", states[0])
    if not revision or int(revision[1]) not in expected:
        raise ValueError("Lighting updates do not match the selected mode and route")
    return view_dimensions(lines, size, model)


def validate_short(log, spec, size, model, version=None, *, validate=validate_launch):
    marker = "AFTERLIGHT_SESSION " + spec
    if log.count(marker) != 1:
        raise ValueError("Missing or repeated launch marker")
    action, mode, route, receiver, subdiv, token = spec.split(":")
    if action != "short" or request(action, mode, route, receiver, subdiv, token) != spec:
        raise ValueError("Unexpected short request")
    lines = log.split(marker)[1].splitlines()
    if ([s for s in lines if s.startswith("AFTERLIGHT_DONE ")] != ["AFTERLIGHT_DONE " + token] or
            any(line.startswith(("AFTERLIGHT_INVALID", "AFTERLIGHT_SESSION ")) for line in lines)):
        raise ValueError("Interrupted or incomplete session")
    rows = [s.removeprefix("AFTERLIGHT ") for s in lines if s.startswith("AFTERLIGHT ")]
    if len(rows) != 122 or not rows[0].startswith(f"# mode={mode} route={route} "):
        raise ValueError("Invalid timing block")
    reports = [json.loads(s.removeprefix("AFTERLIGHT_PASSES ")) for s in lines
               if s.startswith("AFTERLIGHT_PASSES ")]
    if len(reports) != 1 or reports[0]["Frames"] != 120:
        raise ValueError("Expected pass statistics for 120 frames")
    if dimensions(rows[0], size, model) != validate(lines, spec, size, model, version):
        raise ValueError("Window changed during trial")
    return rows, reports[0]


def view_dimensions(lines, size, model):
    views = [s for s in lines if s.startswith("AFTERLIGHT_VIEW ")]
    if len(views) != 1 or not views[0].startswith("AFTERLIGHT_VIEW "+size+" "):
        raise ValueError("Missing or unexpected application window profile")
    return dimensions(views[0], size, model)


def dimensions(header, size, model):
    dims = re.findall(r"(?:size|raster)=(\d+)x(\d+)", header)
    expected = ("1280", "720") if size == "720p" else ("1892", "1344") if model == "Surface Duo 2" else None
    if (len(dims) != 2 or dims[0] != dims[1] or any(int(w) < 1280 or int(h) < 720 or int(w) <= int(h) for w, h in dims)
            or (expected and dims[0] != expected)):
        raise ValueError("Invalid window or raster size")
    return tuple(dims)


def validate_locked_manifest(manifest, mode, route, receiver):
    def valid_list(items, allowed, selected):
        return (isinstance(items, list) and selected in items
                and all(isinstance(item, str) and item in allowed for item in items)
                and len(set(items)) == len(items))

    config = TEMPORAL_CONFIG if receiver == "temporal16" else PUBLISHED_CONFIG
    modes = manifest.get("modes")
    if (receiver not in LOCKED or any(manifest.get(k) != v for k, v in config.items())
            or any(k.endswith("_diagnostic") and k not in config for k in manifest)
            or manifest.get("action") != "short" or manifest.get("subdivisions") != "6"
            or manifest.get("receiver") != receiver
            or not isinstance(manifest.get("version"), str)
            or not re.fullmatch("session-" + receiver + "-[0-9a-f]{32}", manifest["version"])
            or any(not isinstance(manifest.get(k), str) or not re.fullmatch("[0-9a-f]{64}", manifest[k])
                   for k in ("archive", "apk_sha256"))
            or not valid_list(modes, DIAGNOSTICS[receiver], mode) or "off" not in modes
            or not valid_list(manifest.get("routes"), ROUTES, route)
            or (receiver == "temporal16" and manifest.get("package") not in
                (BASE_PACKAGE, BASE_PACKAGE + ".research"))):
        raise ValueError(f"Invalid {receiver} session manifest")


def validate_published_manifest(manifest, mode, route):
    validate_locked_manifest(manifest, mode, route, "published")


def read_capture(path, manifest, mode, route):
    if manifest["receiver"] in LOCKED:
        validate_locked_manifest(manifest, mode, route, manifest["receiver"])
    if manifest["receiver"] == "filtered" and manifest.get("filtered_diagnostic") != FILTERED:
        raise ValueError("Expected a marked filtered diagnostic manifest")
    log = path.with_suffix(".log").read_text()
    markers = re.findall(r"^AFTERLIGHT_SESSION (\S+)$", log, re.MULTILINE)
    if not markers:
        raise ValueError(f"No launch identity for {path.name}")
    token = markers[-1].split(":")[-1]
    spec = request("short", mode, route, manifest["receiver"], manifest["subdivisions"], token)
    rows, passes = validate_short(log, spec, manifest["size"], manifest["model"], manifest.get("version"))
    if (rows != path.read_text().splitlines()
            or json.loads(path.with_suffix(".passes.json").read_text()) != passes):
        raise ValueError(f"Log, CSV and pass metadata disagree for {path.name}")
    validate_passes(measure.read(path), passes)
    return token, dimensions(rows[0], manifest["size"], manifest["model"]), passes


def completed_off(source, dest, manifest):
    """Carry forward a whole verified arm. Never concatenate fragments."""
    if json.loads((source/"manifest.json").read_bytes()) != manifest:
        raise ValueError("Sustained configuration changed")
    if (source/"shared.bin").exists() or (source/"summary.json").exists():
        raise ValueError("Pair already complete")
    raw = io.BytesIO()
    stream = long.Tour("off", raw)
    log = (source/"off.log").read_text().splitlines()
    if not log or not log[0].startswith("AFTERLIGHT_SESSION "):
        raise ValueError("No sustained identity")
    spec = log[0].removeprefix("AFTERLIGHT_SESSION ")
    token = spec.split(":")[-1]
    if not re.fullmatch("[0-9a-f]{16}", token) or spec != request(
            "long", "off", "tour", manifest["receiver"], manifest["subdivisions"], token):
        raise ValueError("Unexpected off session")
    start = next((i for i, s in enumerate(log) if s.startswith(long.PREFIX)), None)
    if start is None:
        raise ValueError("Missing timing log")
    dims = validate_launch(log[1:start], spec, manifest["size"], manifest["model"], manifest.get("version"))
    for i, s in enumerate(log[start:], start):
        if (not s.startswith(long.PREFIX) or stream.accept(s[len(long.PREFIX):]) != (i == len(log)-1)):
            raise ValueError("Invalid or incomplete off stream")
    if stream.dims != tuple("x".join(p) for p in dims) or raw.getvalue() != (source/"off.bin").read_bytes():
        raise ValueError("Off bytes or dimensions changed")
    _, stats = long.analysis.read(source, "off")
    if json.loads((source/"off-summary.json").read_bytes()) != stats or stats["seconds"] < 1800:
        raise ValueError("Incomplete or altered off summary")
    for name in ("off.log", "off.csv", "off.bin", "off-summary.json"):
        with (dest/name).open("xb") as f:
            f.write((source/name).read_bytes())
    return stream.dims


def run(args):
    device = Device(args)
    if args.action == "install":
        return device.install()
    device.check()
    if not device.installed():
        raise ReviewRequired("Install the selected APK once before starting a session")
    if args.action == "play":
        pid, spec = device.launch("play", args.mode, args.route)
        for _ in range(40):
            if device.focused():
                _, _, log = device.log(pid).partition("AFTERLIGHT_SESSION " + spec)
                if "AFTERLIGHT_INVALID" in log:
                    raise RuntimeError("Invalid launch")
                if "AFTERLIGHT_VIEW " in log:
                    diagnostic_markers(log.splitlines(), args.receiver, spec.split(":")[-1], device.version)
                    print("Playing", spec, view_dimensions(log.splitlines(), args.size, args.model))
                    return
            time.sleep(.25)
        raise RuntimeError("No matching gameplay launch")
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=args.resume)
    modes = args.modes if args.action == "short" else list(long.MODES)
    manifest = dict(model=args.model, os=device.call("shell", "getprop", "ro.build.version.release"),
                    apk_sha256=device.digest, archive=device.archive, receiver=args.receiver,
                    subdivisions=args.subdivisions, size=args.size,
                    action=args.action, modes=modes, routes=args.routes if args.action=="short" else ["tour"])
    info = out / "manifest.json"
    if args.receiver == "filtered":
        manifest["filtered_diagnostic"] = FILTERED
        manifest["effective_subdivisions"] = 1
        manifest["directions"] = 32
    elif args.receiver == "published":
        manifest.update(PUBLISHED_CONFIG, version=device.version)
    elif args.receiver == "temporal16":
        manifest.update(TEMPORAL_CONFIG, version=device.version, package=PACKAGE)
    if info.exists() and json.loads(info.read_text()) != manifest:
        raise ValueError("Cannot resume with a changed configuration")
    info.write_text(json.dumps(manifest, indent=2)+"\n")
    sizes = set()
    tokens = set()
    result = {}
    if args.action == "long":
        if getattr(args, "completed_off", None):
            sizes.add(completed_off(args.completed_off, out, manifest))
            modes = ["shared"]
        for mode in modes:
            for attempt in range(3):
                started = time.monotonic()
                try:
                    pair = long.collect(device.adb, device.call, device.check, None, mode, out,
                                        launch_session=device.launch, early=True,
                                        validate_session=lambda lines, spec: validate_launch(
                                            lines, spec, args.size, args.model, device.version))
                    break
                except (RuntimeError, ValueError, TimeoutError, subprocess.SubprocessError) as exc:
                    if attempt == 2 or time.monotonic()-started > 150:
                        raise
                    device.check()
                    rejected = out / f"rejected-{mode}-{attempt}"
                    rejected.mkdir()
                    for artifact in out.glob(mode+".*"):
                        artifact.rename(rejected / artifact.name)
                    print(mode, "rejected startup", exc, flush=True)
                    time.sleep(2)
            sizes.add(pair)
            if len(sizes) != 1:
                raise ValueError("Resolution changed")
            _, stats = long.analysis.read(out, mode)
            (out / (mode+"-summary.json")).write_text(json.dumps(stats, indent=2)+"\n")
        result = long.analysis.analyze(out)
    else:
        measure.MODES = tuple(modes)
        for route in args.routes:
            for trial in range(3):
                order = modes if trial % 2 == 0 else modes[::-1]
                for slot, mode in enumerate(order+order[::-1]):
                    path = out / f"{route}-{trial}-{slot}-{mode}.csv"
                    if not path.exists():
                        print(path.name, flush=True)
                        for attempt in range(3):
                            try:
                                device.short(path, mode, route)
                                break
                            except (RuntimeError, ValueError, subprocess.SubprocessError) as exc:
                                print("Rejected", path.name, exc, flush=True)
                                device.check()
                                if attempt == 2:
                                    raise
                                rejected = out / "rejected"
                                rejected.mkdir(exist_ok=True)
                                for file in out.glob(path.stem+".*"):
                                    file.rename(rejected / f"{time.time_ns()}-{file.name}")
                                time.sleep(2)
                    token, dims, _ = read_capture(path, manifest, mode, route)
                    if token in tokens:
                        raise ValueError("Repeated launch token")
                    tokens.add(token)
                    sizes.add(dims)
                    if len(sizes) != 1:
                        raise ValueError("Resolution changed")
            result[route] = measure.measure(out, route, True)
            (out / "summary.json").write_text(json.dumps(result, indent=2)+"\n")
    (out / "summary.json").write_text(json.dumps(result, indent=2)+"\n")


def parse_args(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["install", "play", "short", "long"])
    parser.add_argument("--serial", required=True)
    parser.add_argument("--model", required=True)
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--resume", action="store_true")
    parser.add_argument("--completed-off", type=Path, help="Use an entire verified off arm from an interrupted pair")
    parser.add_argument("--receiver", choices=(*RECEIVERS, "intervalpeak"), default="spatial")
    parser.add_argument("--size", choices=["native", "720p"], default="native")
    parser.add_argument("--subdivisions", choices=["6", "13"], default="6")
    parser.add_argument("--mode", choices=MODES, default="shared", help="Interactive mode")
    parser.add_argument("--route", choices=ROUTES, default="tour", help="Interactive route")
    parser.add_argument("--modes", choices=MODES, nargs="+", help="Mirrored short trials")
    parser.add_argument("--routes", choices=ROUTES, nargs="+", default=["tour","idle"])
    parser.add_argument("--sdk", type=Path, default=Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk")
    args = parser.parse_args(argv)
    if args.receiver == "intervalpeak" and (args.action != "install" or args.model != "Surface Duo 2" or PACKAGE != BASE_PACKAGE+".research"):
        parser.error("Use interval_peak.py for research interval peak sessions on Duo 2")
    if not args.serial.strip() or not args.model.strip():
        parser.error("Supply the exact serial and model")
    if args.action in ("short", "long") and not args.output:
        parser.error("Use --output DIR for timing data")
    if args.modes is None:
        args.modes = list(DIAGNOSTICS[args.receiver] if args.receiver in LOCKED else MODES[:4])
    if args.receiver == "adaptive" and args.subdivisions != "6":
        parser.error("Adaptive selects its own refinement, use subdivisions 6")
    if args.receiver in DIAGNOSTICS:
        modes = args.modes if args.action == "short" else [args.mode]
        if args.receiver == "chartcost":
            if args.action != "install":
                parser.error("Use chart_cost.py for short 720p chart trials")
            modes = []
        if args.receiver == "charts":
            if args.action == "install":
                modes = []
            elif (args.action, args.route, args.size) != ("play", "idle", "720p"):
                parser.error("Use receiver_pixels.py for stationary 720p chart diagnostics")
        if args.receiver == "visible":
            if args.action == "install":
                modes = []
            elif args.action != "play" or args.mode == "lookup" or args.size != "720p" or args.route not in ("tour", "idle"):
                parser.error("Use 720p live or off play, visible_pixels.py for captures or visible_cost.py for timing")
        if args.action == "long":
            if args.receiver == "filtered":
                parser.error("Frozen filtered textures cannot measure sustained updates")
            modes = long.MODES
        if args.subdivisions != "6" or any(m not in DIAGNOSTICS[args.receiver] for m in modes):
            parser.error(f"{args.receiver} requires subdivisions 6 and {list(DIAGNOSTICS[args.receiver])}")
    if args.completed_off and args.action != "long":
        parser.error("A complete off arm is only valid for sustained pairs")
    if args.resume and args.action != "short":
        parser.error("Only short trials support resuming")
    if "off" not in args.modes or len(set(args.modes)) != len(args.modes):
        parser.error("Include off and select each mode at most once")
    if args.action == "short" and len(set(args.routes)) != len(args.routes):
        parser.error("Select each short route at most once")
    return args


if __name__ == "__main__":
    try:
        run(parse_args())
    except ReviewRequired as exc:
        sys.exit(str(exc))
