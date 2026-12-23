"""Install one reviewed Afterlight APK, or run trials without reinstalling."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import time
import zipfile

import long
import measure

PACKAGE = long.PACKAGE
MODES = ("off", "lookup", "shared", "live", "indirect", "shared-indirect")
ROUTES = ("tour", "idle", "vault", "lamp")
RECEIVERS = ("spatial", "lattice", "adaptive", "filtered", "published")
FILTERED = {"off": "normal", "live": "remapped geometry without lighting",
            "lookup": "texture read", "shared": "zero texture blackout on frame 1"}
PUBLISHED = {"off": "normal", "lookup": "first update frozen", "shared": "updating compact field"}
DIAGNOSTICS = {"filtered": FILTERED, "published": PUBLISHED}
PUBLISHED_CONFIG = dict(published_diagnostic=PUBLISHED, sites=6228, directions=168)


def apk_version(info, receiver, install=False):
    identity = re.search(r"versionName='(session-(?:(filtered|published)-)?[0-9a-f]{32})'", info)
    if f"package: name='{PACKAGE}'" not in info or not identity:
        raise ValueError("Expected a reusable Afterlight APK")
    if (receiver in DIAGNOSTICS or (not install and identity[2] == "published")) and receiver != identity[2]:
        raise ValueError(f"Session APK does not match receiver {receiver}")
    return identity[1]


def diagnostic_markers(lines, receiver, token, version):
    expected = [f"AFTERLIGHT_DIAGNOSTIC {receiver} {token}"] if receiver in DIAGNOSTICS else []
    if [s for s in lines if s.startswith("AFTERLIGHT_DIAGNOSTIC ")] != expected:
        raise ValueError("Wrong diagnostic receiver or token")
    builds = [s for s in lines if s.startswith("AFTERLIGHT_BUILD ")]
    if receiver == "published":
        if (not re.fullmatch(r"session-published-[0-9a-f]{32}", version or "")
                or builds != [f"AFTERLIGHT_BUILD {version} {token}"]):
            raise ValueError("Missing or mismatched published session build")
    elif builds:
        raise ValueError("Unexpected published session build")


class ReviewRequired(Exception):
    pass


def request(action, mode, route, receiver, subdivisions, token):
    if (action not in ("short", "long", "play") or mode not in MODES or route not in ROUTES
            or receiver not in RECEIVERS or subdivisions not in ("6", "13")
            or (receiver == "adaptive" and subdivisions != "6")
            or (receiver in DIAGNOSTICS and (subdivisions != "6" or mode not in DIAGNOSTICS[receiver]))
            or (receiver == "filtered" and action == "long")
            or (action == "long" and (route != "tour" or mode not in long.MODES))
            or not re.fullmatch("[0-9a-f]{16}", token)):
        raise ValueError("Unsupported Afterlight launch")
    return ":".join((action, mode, route, receiver, subdivisions, token))


class Device:
    def __init__(self, args):
        self.args = args
        self.adb = [str(args.sdk / "platform-tools/adb.exe"), "-s", args.serial]
        self.apk = args.apk.resolve(strict=True)
        self.digest = hashlib.sha256(self.apk.read_bytes()).hexdigest()
        with zipfile.ZipFile(self.apk) as z, z.open("assets/game.dat") as data:
            self.archive = hashlib.file_digest(data, "sha256").hexdigest()
        info = subprocess.check_output([args.sdk / "build-tools/36.0.0/aapt2.exe", "dump", "badging",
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

    def launch(self, action, mode, route):
        self.check()
        token = secrets.token_hex(8)
        spec = request(action, mode, route, self.args.receiver, self.args.subdivisions, token)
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

    def short(self, path, mode, route):
        pid, spec = self.launch("short", mode, route)
        seen = False
        deadline = time.monotonic()+75
        while time.monotonic() < deadline:
            focused = self.focused()
            seen |= focused
            log = self.log(pid)
            current = log.partition("AFTERLIGHT_SESSION " + spec)[2]
            if "AFTERLIGHT_DONE " + spec.split(":")[-1] in current or "AFTERLIGHT_INVALID" in current:
                break
            if seen and not focused:
                break
            time.sleep(.4)
        path.with_suffix(".log").write_text(log)
        self.check()
        if not seen:
            raise RuntimeError("Unconfirmed foreground")
        rows, passes = validate_short(log, spec, self.args.size, self.args.model, self.version)
        tmp = path.with_suffix(".partial")
        tmp.write_text("\n".join(rows)+"\n")
        validate_passes(measure.read(tmp), passes)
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


def validate_launch(lines, spec, size, model, version=None):
    _, mode, route, receiver, subdivisions, token = spec.split(":")
    sites = 6228 if receiver in ("adaptive", "published") else {"6": 7728, "13": 28980}[subdivisions]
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
    revision = re.search(r" Updates:(\d+) ", states[0])
    if not revision or int(revision[1]) not in expected:
        raise ValueError("Lighting updates do not match the selected mode and route")
    return view_dimensions(lines, size, model)


def validate_short(log, spec, size, model, version=None):
    marker = "AFTERLIGHT_SESSION " + spec
    if log.count(marker) != 1:
        raise ValueError("Missing or repeated launch marker")
    action, mode, route, receiver, subdiv, token = spec.split(":")
    if action != "short" or request(action, mode, route, receiver, subdiv, token) != spec:
        raise ValueError("Unexpected short request")
    lines = log.split(marker)[1].splitlines()
    if (lines.count("AFTERLIGHT_DONE " + token) != 1 or
            any(line.startswith(("AFTERLIGHT_INVALID", "AFTERLIGHT_SESSION ")) for line in lines)):
        raise ValueError("Interrupted or incomplete session")
    rows = [s.removeprefix("AFTERLIGHT ") for s in lines if s.startswith("AFTERLIGHT ")]
    if len(rows) != 122 or not rows[0].startswith(f"# mode={mode} route={route} "):
        raise ValueError("Invalid timing block")
    reports = [json.loads(s.removeprefix("AFTERLIGHT_PASSES ")) for s in lines
               if s.startswith("AFTERLIGHT_PASSES ")]
    if len(reports) != 1 or reports[0]["Frames"] != 120:
        raise ValueError("Expected pass statistics for 120 frames")
    if dimensions(rows[0], size, model) != validate_launch(lines, spec, size, model, version):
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


def validate_published_manifest(manifest, mode, route):
    modes = manifest.get("modes", [])
    if (any(manifest.get(k) != v for k, v in PUBLISHED_CONFIG.items())
            or "filtered_diagnostic" in manifest or manifest.get("action") != "short"
            or manifest.get("subdivisions") != "6" or manifest.get("receiver") != "published"
            or not re.fullmatch(r"session-published-[0-9a-f]{32}", manifest.get("version", ""))
            or any(not re.fullmatch("[0-9a-f]{64}", manifest.get(k, "")) for k in ("archive", "apk_sha256"))
            or not set(modes) <= PUBLISHED.keys() or len(set(modes)) != len(modes)
            or "off" not in modes or mode not in modes or route not in manifest.get("routes", [])):
        raise ValueError("Invalid published session manifest")


def read_capture(path, manifest, mode, route):
    if manifest["receiver"] == "filtered" and manifest.get("filtered_diagnostic") != FILTERED:
        raise ValueError("Expected a marked filtered diagnostic manifest")
    if manifest["receiver"] == "published":
        validate_published_manifest(manifest, mode, route)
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
    if info.exists() and json.loads(info.read_text()) != manifest:
        raise ValueError("Cannot resume with a changed configuration")
    info.write_text(json.dumps(manifest, indent=2)+"\n")
    sizes = set()
    tokens = set()
    result = {}
    if args.action == "long":
        for mode in modes:
            for attempt in range(3):
                started = time.monotonic()
                try:
                    pair = long.collect(device.adb, device.call, device.check, None, mode, out,
                                        launch_session=device.launch,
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


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["install", "play", "short", "long"])
    parser.add_argument("--serial", required=True)
    parser.add_argument("--model", required=True)
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--resume", action="store_true")
    parser.add_argument("--receiver", choices=RECEIVERS, default="spatial")
    parser.add_argument("--size", choices=["native", "720p"], default="native")
    parser.add_argument("--subdivisions", choices=["6", "13"], default="6")
    parser.add_argument("--mode", choices=MODES, default="shared", help="Interactive mode")
    parser.add_argument("--route", choices=ROUTES, default="tour", help="Interactive route")
    parser.add_argument("--modes", choices=MODES, nargs="+", help="Mirrored short trials")
    parser.add_argument("--routes", choices=ROUTES, nargs="+", default=["tour","idle"])
    parser.add_argument("--sdk", type=Path, default=Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk")
    args = parser.parse_args()
    if not args.serial.strip() or not args.model.strip():
        parser.error("Supply the exact serial and model")
    if args.action in ("short", "long") and not args.output:
        parser.error("Use --output DIR for timing data")
    if args.modes is None:
        args.modes = list(PUBLISHED if args.receiver == "published" else MODES[:4])
    if args.receiver == "adaptive" and args.subdivisions != "6":
        parser.error("Adaptive selects its own refinement, use subdivisions 6")
    if args.receiver in DIAGNOSTICS:
        modes = args.modes if args.action == "short" else [args.mode]
        if args.action == "long":
            if args.receiver == "filtered":
                parser.error("Frozen filtered textures cannot measure sustained updates")
            modes = long.MODES
        if args.subdivisions != "6" or any(m not in DIAGNOSTICS[args.receiver] for m in modes):
            parser.error(f"{args.receiver} requires subdivisions 6 and {list(DIAGNOSTICS[args.receiver])}")
    if args.resume and args.action != "short":
        parser.error("Only short trials support resuming")
    if "off" not in args.modes or len(set(args.modes)) != len(args.modes):
        parser.error("Include off and select each mode at most once")
    try:
        run(args)
    except ReviewRequired as exc:
        sys.exit(str(exc))
