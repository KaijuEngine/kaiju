"""Read an existing off/idle session log, or launch one off/idle diagnostic on the installed APK."""
import argparse
import json
import os
from pathlib import Path
import re
import sys
import time

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[3] / "tools/gi-production/android"))
import session
import receiver_pixels
from prepare import ARCHIVE


def analyze(log, spec, version, archive=ARCHIVE):
    if spec != session.request("play", "off", "idle", "published", "6", spec.split(":")[-1]):
        raise ValueError("Requires published idle off play")
    samples = receiver_pixels.renderer_samples(log, spec, version)
    token = spec.split(":")[-1]
    lines = log.partition("AFTERLIGHT_SESSION " + spec)[2].splitlines()
    readings = [line.split() for line in lines if line.startswith("AFTERLIGHT_PARITY ")]
    if len(readings) != 32:
        raise ValueError("Expected 32 parity samples")
    blocks = {}
    for b, (name, mode) in enumerate((("control", 0), ("depth", 1), ("full", 2), ("restored", 0))):
        seen = []
        prev = 0
        for j, offset in enumerate(range(33, 125, 13)):
            _, run, *fields = readings[8*b+j]
            values = dict(item.split("=", 1) for item in fields)
            passes, barriers = int(values["passes"]), int(values["barriers"])
            if (run != token or int(values["block"]) != b or int(values["mode"]) != mode
                    or int(values["tick"]) != b*130 + offset or passes <= prev
                    or (mode == 0 and barriers) or (mode == 1 and barriers != passes)
                    or (mode == 2 and barriers < 2*passes)
                    or not re.fullmatch("[0-9a-f]{64}", values["rgb"])):
                raise ValueError(f"Wrong identity, order or barrier count at block {b} sample {j}")
            prev = passes
            seen.append(values)
            if (int(values["changed"]) == 0) != (values["rgb"] == seen[0]["rgb"]):
                raise ValueError("Delta and image hash disagree")
        blocks[name] = dict(unique=len({s["rgb"] for s in seen}), first=seen[0]["rgb"],
                            peak=max(int(s["peak"]) for s in seen),
                            max_changed=max(int(s["changed"]) for s in seen))
    return dict(spec=spec, version=version, archive=archive, regular=samples, blocks=blocks)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--attachments", action="store_true")
    p.add_argument("--active", choices=("lookup", "shared"), help="Capture active shader inputs in one idle mode")
    p.add_argument("--archive", default=ARCHIVE, help="Expected SHA-256 of the dedicated cook")
    p.add_argument("--log", type=Path, required=True, help="New path for a run, existing path with --read")
    p.add_argument("--read", action="store_true", help="Read saved log only")
    p.add_argument("--serial")
    p.add_argument("--apk", type=Path)
    p.add_argument("--sdk", type=Path, default=Path(os.environ.get("LOCALAPPDATA", ""))/"Android/Sdk")
    p.set_defaults(model="Surface Duo 2", receiver="published", subdivisions="6", size="720p")
    args = p.parse_args()
    evaluate = analyze
    if args.attachments:
        from planes import analyze as evaluate
    if args.active:
        import specialize
        from active import analyze as evaluate
        args.archive = specialize.RELAXED
    if args.read:
        log = args.log.read_text(encoding="utf8")
        spec = re.findall(r"^AFTERLIGHT_SESSION (\S+)$", log, re.M)[-1]
        version = re.findall(r"^AFTERLIGHT_BUILD (\S+) ", log, re.M)[-1]
        if args.active and spec.split(":")[1] != args.active:
            raise ValueError("Wrong active mode")
        print(json.dumps(evaluate(log, spec, version, args.archive), indent=2))
        return
    if not args.serial or not args.apk or args.log.exists() or not args.log.parent.is_dir():
        p.error("Specify --serial --apk and a fresh --log file")
    device = session.Device(args)
    if not device.installed() or device.archive != args.archive:
        raise ValueError("Expected the exact installed parity package and Gallery archive")
    pid, spec = device.launch("play", args.active or "off", "idle")
    deadline = time.monotonic() + 90
    marker = "AFTERLIGHT_PARITY " + spec.split(":")[-1] + " block=3 mode=0 tick=514 "
    if args.attachments:
        marker = "AFTERLIGHT_PLANES " + spec.split(":")[-1] + " tick=228 "
    if args.active:
        marker = "AFTERLIGHT_ACTIVE " + spec.split(":")[-1] + " tick=228 "
    log = ""
    try:
        while time.monotonic() < deadline:
            time.sleep(1)
            log = device.log(pid)
            current = log.partition("AFTERLIGHT_SESSION " + spec)[2]
            if device.pid() != pid or "AFTERLIGHT_INVALID" in current:
                raise RuntimeError("Parity session interrupted")
            device.check(foreground=True)
            if marker in current:
                break
        else:
            raise RuntimeError("Missing final parity marker")
    finally:
        with args.log.open("x", encoding="utf8") as output:
            output.write(log)
    print(json.dumps(dict(apk=device.digest, **evaluate(log, spec, device.version, device.archive)), indent=2))


if __name__ == "__main__":
    main()
