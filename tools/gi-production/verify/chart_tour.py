"""Verify Windows chart controls from PREFIX-{off,live,lookup}-tour.log.

Example from the repository root:
python -B tools/gi-production/verify/chart_tour.py textured .cache/gi-chart1-textured --original-off .cache/gi-proof-head-textured-off-tour.log

The chart harness names its frozen zero arm 'live' and its per-placement
diagnostic 'lookup'. RGB hashes can establish a frame response, not which
instances received it, material correctness, transport quality or timing.
"""
import argparse
import json
from pathlib import Path
import re


# Compact counts at four texels/metre from p1/general.md. For Gallery,
# sum 2*(xy+yz+zx) over the 23 boxes in chartcheck's textured export,
# with each axis count equal to 1 + ceil(4 * world extent).
SCENES = {"gallery": (276, 19132), "textured": (916, 19360), "nocturne": (36308, 112172)}
# (Eligible 64² RGBA8 uploads, unique draw headers). Gallery and Nocturne
# load square, blank_square and the neutral normal. Stock ceramic loads
# its default metallic/roughness map before applying the Stage overrides.
# An eligible upload does not imply that a draw reads that particular image.
MIRRORS = {"gallery": (3, 2), "textured": (4, 4), "nocturne": (3, 1)}
TICKS = range(10, 373)
SNAPSHOTS = (10, 60, 180)
RGB = re.compile(
    r"AFTERLIGHT_RGB tour (off|live|lookup) ([0-9]+) 1280x720 1280x720 ([0-9a-f]{64}) ([0-9]+)"
)
STATE = re.compile(
    r"Afterlight tick=([0-9]+) mode=(off|live|lookup) route=tour receiver=(charts|spatial) GI=\{"
    r"Faces:([0-9]+) Sites:([0-9]+) Lights:0 CPUBytes:([0-9]+) GPUBytes:([0-9]+) "
    r"UploadedBytes:0 Skipped:0 Updates:([0-9]+) Fallback:(.*?) Donors:0 RelativeError:0 "
    r"Orders:0 FeedbackAge:0 Restored:false Applied:\{Version:0 Orders:0 Temporal:false "
    r"GuideOpenings:false IndirectOnly:false\}(?: SiteCount:0 SiteFailure:0(?: CacheRejected:0 CacheDrawBytes:0)?)?\}"
)


def read(path, scene, mode, *, original=False, shadows=False, texels=False):
    """Require all three GI snapshots interleaved with the exact capture sequence."""
    faces, sites = SCENES[scene] if mode != "off" else (0, 0)
    rows = {}
    receiver = None if original else "charts"
    material_bytes = cube_bytes = None
    last_groups = last_mirrored = last_filtered = 0
    lines = iter(path.read_text(encoding="utf-8").splitlines())
    for tick in TICKS:
        if tick in SNAPSHOTS:
            if texels:
                row = re.fullmatch(
                    rf"AFTERLIGHT_MATERIAL_TEXELS tick={tick} \{{Enabled:true GPUBytes:(\d+) Images:(\d+) "
                    r"CapturedBytes:(\d+) Headers:(\d+) ActiveGroups:(\d+) ActiveSlots:(\d+) "
                    r"ImageSlots:(\d+) Invalidations:0 Rejected:0\}", next(lines, ""))
                if not row:
                    raise ValueError(f"{path}: missing material buffer at {tick}")
                size, images, uploaded, headers, groups, mirrored, filtered = map(int, row.groups())
                # All draws here use four maps and at least one mirrored
                # slot. Limestone and the ceramic pair retain image reads.
                if ((images, headers) != MIRRORS[scene] or uploaded != images * 64 * 64 * 4
                        or not uploaded + (headers + 1) * 64 <= size <= 2**21
                        or material_bytes not in (None, size)
                        or groups < headers or groups <= last_groups
                        or mirrored < groups or mirrored <= last_mirrored or filtered < last_filtered
                        or mirrored + filtered != 4 * groups
                        or (scene == "nocturne") != (filtered == 0)
                        or (scene == "gallery" and filtered > groups)):
                    raise ValueError(f"{path}: invalid material storage at {tick}")
                material_bytes = size
                last_groups, last_mirrored, last_filtered = groups, mirrored, filtered
            if shadows:
                cube = re.fullmatch(
                    rf"AFTERLIGHT_POINT_SHADOWS tick={tick} \{{Published:1 Faces:6 Overflow:0 Invalid:0 "
                    r"Bytes:(\d+) Fallback:\}", next(lines, ""))
                if not cube or int(cube[1]) < 6*512*512*2 or cube_bytes not in (None, int(cube[1])):
                    raise ValueError(f"{path}: missing or invalid point shadow at {tick}")
                cube_bytes = int(cube[1])
            state = STATE.fullmatch(next(lines, ""))
            if not state:
                raise ValueError(f"{path}: missing or invalid GI state at {tick}")
            at, arm, kind, nf, ns, cpu, gpu, updates, fallback = state.groups()
            receiver = receiver or kind
            if fallback:
                raise ValueError(f"{path}: fallback at {tick}: {fallback}")
            if (at, arm, kind) != (str(tick), mode, receiver):
                raise ValueError(f"{path}: unexpected GI state at {tick}")
            if (int(nf), int(ns), int(updates)) != (faces, sites, int(mode != "off")):
                raise ValueError(f"{path}: wrong faces, sites or updates at {tick}")
            if any((int(value) > 0) != (mode != "off") for value in (cpu, gpu)):
                raise ValueError(f"{path}: unexpected chart allocation at {tick}")

        frame = RGB.fullmatch(next(lines, ""))
        if not frame or frame.groups()[:2] != (mode, str(tick)):
            raise ValueError(f"{path}: missing or invalid RGB frame at {tick}")
        digest, total = frame.group(3), int(frame.group(4))
        if not 0 < total < 1280 * 720 * 3 * 255:
            raise ValueError(f"{path}: invalid RGB total at {tick}")
        rows[tick] = digest, total
        if tick >= 370 and rows[tick] != rows[tick - 360]:
            raise ValueError(f"{path}: wrap mismatch at {tick}")
    if next(lines, None) is not None:
        raise ValueError(f"{path}: unexpected trailing records")
    if len({digest for digest, _ in rows.values()}) != 360:
        raise ValueError(f"{path}: expected 360 distinct moving frames")
    return rows


def verify(scene, prefix, original_off=None, *, shadows=False, texels=False):
    def arm(mode):
        return read(Path(f"{prefix}-{mode}-tour.log"), scene, mode, shadows=shadows, texels=texels)

    off, zero, placement = map(arm, ("off", "live", "lookup"))
    gains = []
    for tick in TICKS:
        if off[tick] != zero[tick]:
            raise ValueError(f"{prefix}: mapped zero mismatch at {tick}")
        gain = placement[tick][1] - off[tick][1]
        if placement[tick][0] == off[tick][0] or gain <= 0:
            raise ValueError(f"{prefix}: missing positive placement response at {tick}")
        gains.append(gain)

    comparison = None
    if original_off is not None:
        if original_off.samefile(f"{prefix}-off-tour.log"):
            raise ValueError("original off cannot be the candidate off file")
        original = read(original_off, scene, "off", original=True, shadows=shadows)
        changed = [tick for tick in TICKS if original[tick] != off[tick]]
        comparison = dict(different_frames=len(changed), ticks=changed)
    faces, sites = SCENES[scene]
    return dict(scene=scene, scope="frozen chart controls", size="1280x720",
                point_shadows=shadows, material_texels=texels,
                frames=len(off), faces=faces, sites=sites, updates=1,
                mapped_zero_equal=len(zero), placement_brighter=len(gains),
                min_rgb_gain=min(gains), original_off=comparison)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("scene", choices=SCENES)
    parser.add_argument("prefix", type=Path)
    parser.add_argument("--point-shadows", action="store_true")
    parser.add_argument("--material-texels", action="store_true")
    parser.add_argument("--original-off", type=Path, help="report differing ticks and exit nonzero on a mismatch")
    args = parser.parse_args()
    try:
        result = verify(args.scene, args.prefix, args.original_off, shadows=args.point_shadows, texels=args.material_texels)
    except (OSError, ValueError) as err:
        parser.exit(1, f"{err}\n")
    print(json.dumps(result))
    if result["original_off"] and result["original_off"]["different_frames"]:
        parser.exit(1, "original off differs from candidate off\n")


if __name__ == "__main__":
    main()
