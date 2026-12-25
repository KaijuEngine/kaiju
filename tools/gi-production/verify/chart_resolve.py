"""Compare frozen chart resolve controls from PREFIX-SCENE-MODE-idle[.log].

python -B tools/gi-production/verify/chart_resolve.py --scene nocturne --before .cache/gi-ref2 --after .cache/gi-resolve1
For Gallery and textured add --before-reference .cache/gi-ref3 to supply the
missing baseline statistics from a byte-identical repeat. This checks the
displayed frame, not geometric isolation, transport quality or timing.
"""
import argparse
import json
import math
from pathlib import Path
import re

import numpy as np
from PIL import Image

from chart_tour import SCENES


# Rays, valid centers and positive centers in p1/general.md's frozen screen.
SUPPORT = {"gallery": (1024, 19132, 6526), "textured": (1024, 19248, 6592),
           "nocturne": (256, 99757, 30271)}


def arm(prefix, scene, mode, supplement=None):
    stem = Path(f"{prefix}-{scene}-{mode}-idle")
    lines = Path(f"{stem}.log").read_text(encoding="utf-8").splitlines()
    if supplement is not None:
        repeat = Path(f"{supplement}-{scene}-{mode}-idle")
        logged = Path(f"{repeat}.log").read_text(encoding="utf-8").splitlines()
        if (mode != "reference" or len(lines) != 1 or logged[1:] != lines
                or (repeat / "012.png").read_bytes() != (stem / "012.png").read_bytes()):
            raise ValueError(f"{stem}: unmatched reference repeat")
        lines = logged
    faces, sites = SCENES[scene] if mode != "off" else (0, 0)
    ref = int(mode == "reference")
    updates = int(mode != "off")
    allocation = "[1-9][0-9]*" if sites else "0"
    state = (
        rf"Afterlight tick=10 mode={mode} route=idle receiver=charts GI=\{{Faces:{faces} Sites:{sites} "
        rf"Lights:{ref} CPUBytes:{allocation} GPUBytes:{allocation} UploadedBytes:0 Skipped:0 "
        rf"Updates:{updates} Fallback: Donors:0 RelativeError:0 Orders:{ref} FeedbackAge:0 "
        r"Restored:false Applied:\{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false\}"
        r"(?: SiteCount:0 SiteFailure:0(?: CacheRejected:0 CacheDrawBytes:0)?)?\}"
    )
    if len(lines) != 1 + ref or not re.fullmatch(state, lines[-1]):
        raise ValueError(f"{stem}: invalid coverage, state or fallback")
    if ref:
        rays, valid, positive = SUPPORT[scene]
        match = re.fullmatch(
            rf"KAIJU_CHART_REFERENCE lights=1 samples={rays} valid={valid} unsupported={sites-valid} "
            rf"positive={positive} rms=(\S+) rmsStdErr=(\S+)", lines[0])
        if not match or not all(0 < float(v) < math.inf for v in match.groups()):
            raise ValueError(f"{stem}: invalid reference support or uncertainty")
    with Image.open(stem / "012.png") as image:
        if image.format != "PNG" or image.mode != "RGB" or image.size != (1280, 720):
            raise ValueError(f"{stem}: expected 1280x720 RGB PNG")
        return np.array(image), lines


def read(prefix, scene, supplement=None):
    off, _ = arm(prefix, scene, "off")
    zero, _ = arm(prefix, scene, "live")
    if not np.array_equal(off, zero):
        raise ValueError(f"{prefix}: mapped zero differs from off")
    reference, stats = arm(prefix, scene, "reference", supplement)
    if not np.any(reference > off):
        raise ValueError(f"{prefix}: missing positive response")
    return off, reference, stats


def compare(scene, before, after):
    base, old, stats = before
    off, new, current = after
    if not np.array_equal(base, off):
        raise ValueError("off image changed")
    # Earlier SDKs lack the optional, zero-only suffix validated by arm.
    def comparable(lines):
        return [re.sub(r" SiteCount:0 SiteFailure:0(?: CacheRejected:0 CacheDrawBytes:0)?\}$", "}", s) for s in lines]
    if comparable(stats) != comparable(current):
        raise ValueError("reference statistics changed")

    def pixels(mask):
        return int(mask.any(axis=2).sum())

    decreases = pixels(new < off)
    if decreases:
        raise ValueError(f"{scene}: {decreases} pixel{'s' if decreases != 1 else ''} decreased")
    return dict(scene=scene, scope="frozen idle frame 012", reference=stats[0],
                before_decreases=pixels(old < off), after_decreases=decreases,
                after_increases=pixels(new > off), reference_changes=pixels(old != new))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--scene", choices=SCENES, required=True)
    parser.add_argument("--before", type=Path, required=True)
    parser.add_argument("--before-reference", type=Path, help="prefix of a logged repeat of the baseline reference")
    parser.add_argument("--after", type=Path, required=True)
    args = parser.parse_args()
    try:
        before = read(args.before, args.scene, args.before_reference)
        after = read(args.after, args.scene)
        print(json.dumps(compare(args.scene, before, after)))
    except (OSError, ValueError) as error:
        parser.exit(1, f"{error}\n")


if __name__ == "__main__":
    main()
