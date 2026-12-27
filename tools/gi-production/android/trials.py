"""Run the signed Afterlight measurement APKs on one unlocked test phone."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from kaiju_cache import CACHE_ROOT
import measure

PACKAGE = "org.kaiju.afterlight"
ACTIVITY = PACKAGE + "/.MainActivity"


def run(args):
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=args.resume)
    sdk = Path(os.environ["LOCALAPPDATA"]) / "Android/Sdk/platform-tools/adb.exe"
    adb = [str(sdk)] + (["-s", args.serial] if args.serial else [])

    def call(*cmd):
        return subprocess.check_output([*adb, *map(str, cmd)], text=True, errors="replace", timeout=90).strip()

    def ready():
        if "showing=false" not in call("shell", "dumpsys", "window", "policy"):
            raise RuntimeError("Phone locked or unavailable")
        if any("mCurrentFocus=" in line and "PlayProtectDialogsActivity" in line
               for line in call("shell", "dumpsys", "window").splitlines()):
            raise RuntimeError("Play Protect is awaiting device review")

    def installed(apk):
        # A previous installation may have finished after host timeout.
        # Reuse only an exact match of this package, verified on the phone.
        try:
            path = call("shell", "pm", "path", PACKAGE).removeprefix("package:")
            if not re.fullmatch(r"/data/app/[-\w~.=+/]+/base\.apk", path):
                return False
            return call("shell", "sha256sum", path).split()[0] == hashlib.sha256(apk.read_bytes()).hexdigest()
        except (subprocess.CalledProcessError, IndexError):
            return False

    def start(apk):
        ready()
        call("shell", "am", "force-stop", PACKAGE)
        if not installed(apk) and "Success" not in call("install", "--no-streaming", "-r", apk):
            raise RuntimeError("Install failed")
        ready()
        launch = call("shell", "am", "start", "-W", "-n", ACTIVITY)
        if "Status: ok" not in launch:
            raise RuntimeError(launch)

    def collect(path, mode, route):
        print(path.name, flush=True)
        apk = args.apks / f"{mode}-{route}-log.apk"
        start(apk)
        pid = call("shell", "pidof", PACKAGE)
        if not pid.isdecimal():
            raise RuntimeError("no unique Afterlight process")
        deadline = time.monotonic()+60
        foreground = False
        while time.monotonic() < deadline:
            focus = call("shell", "dumpsys", "window")
            foreground |= any("mCurrentFocus=" in line and PACKAGE in line for line in focus.splitlines())
            log = call("logcat", "-d", "-v", "raw", "--pid="+pid, "-s", "KaijuEngineLog:I")
            rows = [l.removeprefix("AFTERLIGHT ") for l in log.splitlines() if l.startswith("AFTERLIGHT ")]
            if len(rows) >= 122:
                break
            if time.monotonic()+50 < deadline and not foreground:
                raise RuntimeError("missing foreground activity")
            time.sleep(1)
        path.with_suffix(".log").write_text(log+"\n")
        ready()
        if not foreground or len(rows) != 122 or not rows[0].startswith(f"# mode={mode} route={route} "):
            raise RuntimeError(f"invalid foreground run or incomplete data: {foreground} {len(rows)}")
        dims = re.findall(r"(?:size|raster)=(\d+)x(\d+)", rows[0])
        if len(dims) != 2 or dims[0] != dims[1] or sizes and tuple(dims) not in sizes:
            raise ValueError("unstable surface or raster extent")
        if mode not in ("original", "off") and not any(
                "tick=60 " in line and "Faces:276 " in line and "Skipped:0 " in line
                and "Fallback: Donors:" in line for line in log.splitlines()):
            raise RuntimeError("GI unavailable")
        print(rows[0], flush=True)
        tmp = path.with_suffix(".partial")
        tmp.write_text("\n".join(rows)+"\n")
        measure.read(tmp)
        tmp.replace(path)

    if call("shell", "getprop", "ro.product.model") != args.model:
        raise ValueError("device does not match the selected test model")
    ready()
    routes = ("tour", "idle")
    apks = [args.apks / f"{m}-{r}-log.apk" for r in routes for m in measure.MODES]
    manifest = dict(model=call("shell", "getprop", "ro.product.model"),
                    os=call("shell", "getprop", "ro.build.version.release"),
                    packages={p.name:hashlib.sha256(p.read_bytes()).hexdigest() for p in apks})
    info = out / "manifest.json"
    if info.exists() and json.loads(info.read_text()) != manifest:
        raise ValueError("device or package set changed")
    info.write_text(json.dumps(manifest, indent=2)+"\n")
    result = {}
    sizes = set()
    for route in routes:
        for trial in range(3):
            order = measure.MODES if trial%2 == 0 else measure.MODES[::-1]
            for slot, mode in enumerate(order+order[::-1]):
                path = out / f"{route}-{trial}-{slot}-{mode}.csv"
                if not path.exists():
                    for attempt in range(5):
                        previous = path.with_suffix(".log")
                        if previous.exists():
                            failed = out / "rejected"
                            failed.mkdir(exist_ok=True)
                            previous.rename(failed / f"{path.stem}-{time.time_ns()}.log")
                        try:
                            collect(path, mode, route)
                            break
                        except (RuntimeError, ValueError, subprocess.SubprocessError) as error:
                            print("Discarded", path.name, type(error).__name__, flush=True)
                            ready()
                            if attempt == 4:
                                raise
                            time.sleep(2)
                measure.read(path)
                header = path.read_text().splitlines()[0]
                dims = re.findall(r"(?:size|raster)=(\d+)x(\d+)", header)
                if len(dims) != 2 or any(int(w) < 1280 or int(h) < 720 for w, h in dims):
                    raise ValueError(header)
                sizes.add(tuple(dims))
                if len(sizes) > 1:
                    raise ValueError("resolution changed")
        result[route] = measure.measure(out, route, True)
        (out / "summary.json").write_text(json.dumps(result, indent=2)+"\n")
    start(args.apks / "shared-tour.apk")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--serial", required=True)
    parser.add_argument("--model", required=True)
    parser.add_argument("--resume", action="store_true")
    parser.add_argument("--apks", type=Path, default=CACHE_ROOT / "gi-android")
    run(parser.parse_args())
