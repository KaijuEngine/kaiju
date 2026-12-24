"""Preserve accepted idle renderer markers for offline point-shadow verification.

Use receiver_pixels.py options plus --witness NEW.json. No raw logcat or display
planes are archived. The ordinary paired reader still owns all device checks.
"""
import argparse
import json
from pathlib import Path
import re
import sys
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "android"))
import receiver_pixels as pixels

MODES = ("off", "shared", "lookup", "off")
PIXEL = re.compile(r"AFTERLIGHT_PIXELS ([a-f0-9]{16}) tick=(\d+) rgb=([a-f0-9]{64}) "
                   r"mode=(off|shared|lookup) GI=(\{[A-Za-z0-9:{} .+-]+\})")
VIEW = "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"


def markers(log, mode, version):
    lines = [s for s in log.splitlines() if s.startswith((
        "AFTERLIGHT_SESSION ", "AFTERLIGHT_DIAGNOSTIC ", "AFTERLIGHT_BUILD ",
        "AFTERLIGHT_VIEW ", "AFTERLIGHT_PIXELS "))]
    token = lines[0].split(":")[-1]
    spec = pixels.session.request("play", mode, "idle", "temporal16", "6", token)
    if (lines[:4] != ["AFTERLIGHT_SESSION " + spec, "AFTERLIGHT_DIAGNOSTIC temporal16 " + token,
                      f"AFTERLIGHT_BUILD {version} {token}", VIEW]
            or len(lines) != 16 or not all(PIXEL.fullmatch(s) for s in lines[4:])):
        raise ValueError("Unexpected paired witness shape")
    return lines


def main():
    parser = argparse.ArgumentParser(description=__doc__, add_help=False, allow_abbrev=False)
    parser.add_argument("--witness", type=Path, required=True)
    args, rest = parser.parse_known_args()
    if args.witness.exists() or not args.witness.parent.is_dir() or "--paired" not in rest:
        parser.error("Use a new witness path under an existing directory and --paired")
    captured = []
    original = pixels.renderer_samples

    def collect(log, spec, version=None):
        result = original(log, spec, version)
        captured.append(markers(log, MODES[len(captured)], version))
        return result

    with patch.object(sys, "argv", [sys.argv[0], *rest]), patch.object(pixels, "renderer_samples", collect):
        pixels.main()
    if len(captured) != 4:
        raise ValueError("Incomplete idle capture")
    with args.witness.open("x", encoding="ascii") as out:
        json.dump(captured, out, indent=2)


if __name__ == "__main__":
    main()
