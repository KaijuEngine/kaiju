"""Untimed gipeak diagnostic only. Requires an existing matching player.

Each invocation collects one fresh 168-frame launch. For Android use the
installed research 24 or 26 memory APK only. Start with tour to construct the
unlit file. Door and pressure use it when the original partition is closed.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import queue
import re
import secrets
import subprocess
import sys
import time
import zipfile

from interval_peak import PREFIX, records, replay, require, unique


ROUTES = {"tour": [1], "door": [1, 41, 81, 121, 161], "pressure": [1, 41, 42, 43, 44, 45, 102]}
PACKAGE = "org.kaiju.afterlight.research"


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def check_apk(lib, version, archive, selector=24):
    require(selector in (24, 26), "Unsupported mobile memory selector")
    # Do not infer mobile safety from a matching filename or log line.
    # An earlier trace-enabled player accepts the same visible receiver.
    flags = set(re.findall(rb'build\t-ldflags="([^"\n]*)"', lib))
    require(len(flags) == 1 and b"GI_INTERVAL_PEAK " in lib and b"AFTERLIGHT_INTERVAL_PEAK " in lib,
            "Expected an interval memory diagnostic")
    expected = dict(Mode="off", sessionDiagnostic="intervalpeak", sessionBuild=version,
                    Visible="1", VisibleRays="32", PrimitiveRequests=str(selector), Stationary="reuse",
                    sessionOpaque="depth", chartCostArchive=archive, PointShadows="1", MaterialTexels="1")
    wanted = [(f"game/gameplay.{key}", value) for key, value in expected.items()]
    wanted += [("kaijuengine.com/rendering.opaque"+opt+"Option", "1") for opt in ("Depth", "Tile")]
    linked = re.findall(r"(?:^| )-X (\S+?)=(\S+)", flags.pop().decode("ascii"))
    require(sorted(linked) == sorted(wanted), "Incorrect interval memory player flags")


def analyze(folder):
    m = json.loads((folder/"manifest.json").read_text(), object_pairs_hook=unique)
    selector, route, token, archive = m["selector"], m["route"], m["token"], m["archive"]
    require(selector in (23, 24, 25, 26, 27) and route in ROUTES and re.fullmatch("[0-9a-f]{16}", token)
            and all(re.fullmatch("[0-9a-f]{64}", m[k]) for k in ("player", "archive", "log"))
            and digest(folder/"peak.log") == m["log"], "Bad memory run manifest")
    lines = (folder/"peak.log").read_text(encoding="utf8", errors="replace").splitlines()
    meta = [s for s in lines if s.startswith(("AFTERLIGHT_INTERVAL_", "AFTERLIGHT_WINDOWS_", "AFTERLIGHT_INVALID",
                                             "AFTERLIGHT_DIAGNOSTIC ", "AFTERLIGHT_BUILD ", "AFTERLIGHT_SESSION ",
                                             "AFTERLIGHT_PEAK_END ", "AFTERLIGHT_VIEW ", "GI_PEAK "))]
    mobile = selector in (24, 26)
    if mobile:
        require(m["package"] == PACKAGE and re.fullmatch("session-intervalpeak-[0-9a-f]{32}", m["version"]),
                "Wrong peak APK")
        spec = f"peak:live:{route}:visible:6:{token}"
        expected = ["AFTERLIGHT_SESSION "+spec, "AFTERLIGHT_DIAGNOSTIC intervalpeak "+token,
                    f"AFTERLIGHT_BUILD {m['version']} {token}"]
    else:
        expected = [f"AFTERLIGHT_WINDOWS_PEAK {token} {m['player']} {archive}"]
    expected += [f"AFTERLIGHT_INTERVAL_PEAK {token} route={route} transfer={selector} faces={m['faces']} "
                 f"texels={str(mobile).lower()} archive={archive}"]
    if mobile:
        expected += ["AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"]
    done = f"AFTERLIGHT_INTERVAL_DONE {token} raster=1280x720"
    expected.append(done)
    if mobile:
        expected += ["AFTERLIGHT_PEAK_END "+spec]
    require(meta == expected and any(records(lines[lines.index(done)+1:])), "Wrong memory session or missing drain")
    result = replay(records(lines), selector, mobile)
    pressure = route == "pressure"
    releases = [i for i in ROUTES[route] if i not in (1, 102)]+([101, 149] if pressure else [168])
    require(result["releases"] == releases and list(result["generations"]) == ROUTES[route]
            and result["prepares"] == (149 if pressure else 168)
            and result["disabled"] == ([101] if pressure else []), "Unexpected rebuild or frame count")
    if not mobile:
        require(result["generations"][1]["Loaded"] == ("prepared" in m), "Wrong initial preparation")
    if route != "tour":
        require(not result["generations"][41]["Loaded"], "Stale operator for changed geometry")
    return result


def android(args, path):
    sys.path.insert(0, str(Path(__file__).resolve().parent/"android"))
    import session
    require(session.PACKAGE == PACKAGE and args.serial.strip(), "Expected research package and exact Duo 2 serial")
    device = session.Device(args)
    with zipfile.ZipFile(device.apk) as apk:
        check_apk(apk.read("lib/arm64-v8a/libkaiju_android.so"), device.version, device.archive, args.selector)
    device.check()
    require(device.installed(), "Expected the identical installed research APK")
    with path.open("x", encoding="ascii", newline="\n") as log, device.launch_stream("peak", "live", args.route) as (pid, spec, messages):
        token = spec.split(":")[-1]
        allowed = {"AFTERLIGHT_SESSION "+spec, "AFTERLIGHT_DIAGNOSTIC intervalpeak "+token,
                   f"AFTERLIGHT_BUILD {device.version} {token}", "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720",
                   f"AFTERLIGHT_INTERVAL_PEAK {token} route={args.route} transfer={args.selector} faces=276 texels=true archive={device.archive}",
                   f"AFTERLIGHT_INTERVAL_DONE {token} raster=1280x720", "AFTERLIGHT_PEAK_END "+spec}
        deadline = time.monotonic()+2400
        check_at = 0
        count = 0
        done = False
        while time.monotonic() < deadline:
            if time.monotonic() >= check_at and not done:
                device.check(foreground=True)
                require(device.pid() == pid, "Peak process changed")
                check_at = time.monotonic()+10
            try:
                line = messages.get(timeout=2)
            except queue.Empty:
                continue
            if isinstance(line, Exception):
                raise line
            require(line is not None and not line.startswith("AFTERLIGHT_INVALID"), "Invalidated peak session")
            if not line.startswith((PREFIX, "AFTERLIGHT_")):
                continue
            count += 1
            require(count <= 2048 and len(line) <= 4096, "Oversized diagnostic")
            if line.startswith(PREFIX):
                next(records([line]))
            else:
                require(line in allowed, "Unexpected peak marker")
            print(line, file=log, flush=True)
            done |= line.startswith("AFTERLIGHT_INTERVAL_DONE ")
            if line == "AFTERLIGHT_PEAK_END "+spec:
                break
        else:
            raise TimeoutError("Missing interval peak teardown")
    device.check()
    return dict(package=PACKAGE, version=device.version, token=spec.split(":")[-1],
                player=device.digest, archive=device.archive)


def windows(args, path):
    exe, data = (args.project/"build"/name for name in ("game.exe", "game.dat"))
    identity = dict(token=secrets.token_hex(8), player=digest(exe), archive=digest(data))
    player = exe.read_bytes()
    require(b"AFTERLIGHT_WINDOWS_PEAK " in player and b"GI_INTERVAL_PEAK" in player,
            "Build the dedicated gipeak executable first")
    del player
    env = {k: v for k, v in os.environ.items() if not k.startswith(("AFTERLIGHT_", "KAIJU_GI_", "KAIJU_OPAQUE_"))
           and k != "KAIJU_GPU_STATS"}
    env.update(AFTERLIGHT_INTERVAL_PEAK=identity["token"], AFTERLIGHT_COST_ARCHIVE=identity["archive"],
               AFTERLIGHT_COST_EXE=identity["player"], AFTERLIGHT_STATIONARY_REUSE="1", AFTERLIGHT_MODE="live",
               AFTERLIGHT_ROUTE="door" if args.route == "pressure" else args.route,
               AFTERLIGHT_PRESSURE=str(int(args.route == "pressure")), AFTERLIGHT_RESOLUTION="1280x720",
               AFTERLIGHT_RECEIVER="charts", AFTERLIGHT_SUBDIVISIONS="6", AFTERLIGHT_POINT_SHADOWS="1",
               AFTERLIGHT_MATERIAL_TEXELS="0", KAIJU_GI_VISIBLE="1", KAIJU_GI_VISIBLE_RAYS="32",
               KAIJU_GI_REQUESTS=str(args.selector))
    if args.prepared:
        identity["prepared"] = digest(args.prepared)
        env.update(KAIJU_GI_PREPARED=str(args.prepared.resolve()), KAIJU_GI_PREPARED_SHA256=identity["prepared"])
    with path.open("xb") as log:
        subprocess.run([exe.resolve()], cwd=args.project, env=env, stdout=log, stderr=subprocess.STDOUT,
                       check=True, timeout=2400)
    require((digest(exe), digest(data)) == (identity["player"], identity["archive"]), "Player changed during launch")
    return identity


def main():
    p = argparse.ArgumentParser(description=__doc__)
    mode = p.add_mutually_exclusive_group(required=True)
    mode.add_argument("--replay", type=Path)
    mode.add_argument("--output", type=Path)
    p.add_argument("--selector", type=int, choices=(23, 24, 25, 26, 27))
    p.add_argument("--route", choices=ROUTES)
    p.add_argument("--faces", type=int, choices=(276, 916), default=276)
    p.add_argument("--project", type=Path)
    p.add_argument("--prepared", type=Path)
    p.add_argument("--serial")
    p.add_argument("--apk", type=Path)
    p.add_argument("--sdk", type=Path)
    p.set_defaults(model="Surface Duo 2", receiver="intervalpeak", subdivisions="6", size="720p")
    args = p.parse_args()
    if args.replay:
        print(json.dumps(analyze(args.replay), indent=2))
        return
    if args.route is None or args.selector is None:
        p.error("Supply --selector and --route")
    mobile = args.selector in (24, 26)
    if mobile:
        if not args.serial or not args.apk or args.project or args.prepared or args.faces != 276:
            p.error("Use --serial and --apk for the installed Gallery memory diagnostic")
        args.sdk = args.sdk or Path(os.environ["LOCALAPPDATA"])/"Android/Sdk"
    elif not args.project or args.serial or args.apk:
        p.error("Use --project for a Windows memory diagnostic")
    args.output.mkdir(parents=True)
    m = (android if mobile else windows)(args, args.output/"peak.log")
    m.update(selector=args.selector, route=args.route, faces=args.faces, log=digest(args.output/"peak.log"))
    (args.output/"manifest.json").write_text(json.dumps(m, indent=2)+"\n")
    result = json.dumps(analyze(args.output), indent=2)
    (args.output/"summary.json").write_text(result+"\n")
    print(result)


if __name__ == "__main__":
    main()
