"""Expose sampled base and atlas RGB values with the actual atlas UV in the same draw."""
from pathlib import Path
import base64
import subprocess

import specialize

HERE = Path(__file__).resolve().parent
ACTIVE = "e8f5d69470d4c6393c51f204b5c3ac66e27301429516329f49862e6696fc66ef"


def instrument(game):
    assets = specialize.inline.verified_assets(game / "build/game.dat", specialize.RELAXED)
    pair = specialize.patch_pair(specialize.verify_inputs(assets))
    renderer = game / "kaiju/rendering"
    if (renderer / "gallery_defaults.go").read_bytes() != specialize.loader_source(pair):
        raise ValueError("Expected the installed paired specialization")
    original = pair[specialize.LOOKUP]
    src = subprocess.check_output(["spirv-dis", "--raw-id", "-"], input=original).decode()
    for op in ("OpDecorate %332 Location 1", "OpDecorate %342 Location 2",
               "%2918 = OpImageSampleImplicitLod %32 %2916 %2910",
               "%3285 = OpImageSampleExplicitLod %32 %3281 %3284 Lod %277", "OpReturn"):
        if src.count(op) != 1:
            raise ValueError(f"Missing instruction {op}")
    # Store exact float32 input UV and base RG in position. Store original
    # atlas RGB followed by base B in normal (binary16). Keep lit HDR intact.
    extra = """%diagPosition = OpVectorShuffle %32 %3284 %2918 0 1 2 3
OpStore %332 %diagPosition
%diagNormal = OpVectorShuffle %32 %3285 %2918 0 1 2 6
OpStore %342 %diagNormal
OpReturn"""
    probe = game / "build/active.spv"
    subprocess.run(["spirv-as", "--target-env", "vulkan1.0", "--preserve-numeric-ids", "-", "-o", probe],
                   input=src.replace("OpReturn", extra).encode(), check=True)
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", probe], check=True)
    binary = probe.read_bytes()
    if binary[20:len(original)-8] != original[20:-8] or binary[-8:] != original[-8:]:
        raise ValueError("Active diagnostic changed the original shader calculation")
    return binary


def prepare(game, change):
    binary = instrument(game)
    digest = specialize.inline.sha(binary)
    if digest != ACTIVE:
        raise ValueError("Unexpected active SPIR-V digest")
    print("active SPIR-V", specialize.PATCHED, "->", digest)
    renderer = game / "kaiju/rendering"
    overlay = (HERE / "active.go.txt").read_text(encoding="utf8")
    overlay = overlay.replace("SOURCE_SHA", specialize.PATCHED).replace("PROBE_SHA", digest)
    overlay = overlay.replace("PROBE_BASE64", base64.b64encode(binary).decode())
    (renderer / "active.go").write_text(overlay, encoding="utf8", newline="\n")
    loader = renderer / "gpu_device_shader_vulkan.go"
    change(loader, "fMem = galleryDefaults(fMem)", "fMem = activeParityModule(galleryDefaults(fMem))")
    draw = renderer / "gpu_device_drawing_vulkan.go"
    anchor = "addTextureIdToDescriptorSignature(&seed, &probe.TextureId)"
    change(draw, anchor, "parityImages(probe, group.MaterialInstance.Textures[0])\n            " + anchor)
    trial = game / "src/gameplay/trial.go"
    trial.write_bytes((HERE / "active_trial.go.txt").read_bytes())


def check(game):
    renderer = game / "kaiju/rendering"
    module = (renderer / "active.go").read_text(encoding="utf8")
    actual = (game / "build/active.spv").read_bytes()
    if (specialize.inline.sha(actual) != ACTIVE or ACTIVE not in module or base64.b64encode(actual).decode() not in module
            or "activeParityModule(galleryDefaults(fMem))" not in (renderer / "gpu_device_shader_vulkan.go").read_text(encoding="utf8")
            or specialize.inline.sha((game / "build/game.dat").read_bytes()) != specialize.RELAXED):
        raise ValueError("Active diagnostic missing or changed")


def decode_quad(position, normal, raw):
    import math
    u, v, r, g = position
    if not (math.isfinite(u) and math.isfinite(v)):
        raise ValueError("Nonfinite atlas coordinates")
    x, y = u*256-.5, v*256-.5
    fx, fy = x-math.floor(x), y-math.floor(y)
    weights = [(1-fx)*(1-fy), fx*(1-fy), (1-fx)*fy, fx*fy]
    # Reproduce the saved four-tap evaluation in order. Python 3.12+
    # changed float sum() to compensated summation.
    expected = [0.0] * 3
    for i, w in enumerate(weights):
        for channel in range(3):
            expected[channel] += w * raw[i*4+channel]/255
    return dict(uv=[u, v], base=[r, g, normal[3]], atlas=normal[:3], bilinear=expected,
                error=max(abs(a-b) for a,b in zip(normal, expected)))


def analyze(log, spec, version, archive):
    import re
    import session
    import receiver_pixels
    from planes import pair, FORMATS
    _, mode, _, _, _, token = spec.split(":")
    if (archive != specialize.RELAXED or mode not in ("lookup", "shared")
            or spec != session.request("play", mode, "idle", "published", "6", token)):
        raise ValueError("Expected active paired idle replay")
    regular = receiver_pixels.renderer_samples(log, spec, version)
    lines = log.partition("AFTERLIGHT_SESSION " + spec)[2].splitlines()
    readings = [s.split() for s in lines if s.startswith("AFTERLIGHT_ACTIVE ")]
    if len(readings) != 12:
        raise ValueError("Expected twelve active input records")
    hashes = {name: [] for name in (*FORMATS, "atlas", "white", "floor")}
    totals = dict(uv=0, base=0, fetch=0, changed=0)
    masks = [0]*8
    events = []
    prev = 0
    modules = set()
    for tick, (_, run, *fields) in zip(range(41, 229, 17), readings):
        row = dict(item.split("=", 1) for item in fields)
        passes = int(row["passes"])
        if (run != token or int(row["tick"]) != tick or passes <= prev or len(row) != len(fields)
                or row["mode"] != mode or row["source"] != specialize.PATCHED
                or row["probe"] != ACTIVE or int(row["modules"]) <= 0):
            raise ValueError("Bad active probe, tick, pass or launch")
        modules.add(int(row["modules"]))
        prev = passes
        counts = {k: int(row[k]) for k in totals}
        bins = [int(x) for x in row["hdr_masks"].split(",")]
        if (len(bins) != 8 or any(v < 0 for v in bins) or sum(bins) > 1280*720
                or any(not 0 <= v <= 1280*720 for v in counts.values())):
            raise ValueError("Invalid per-channel counts")
        for bit, key in enumerate(("uv", "base", "fetch")):
            if sum(n for i,n in enumerate(bins) if i & (1<<bit)) > counts[key]:
                raise ValueError("Invalid HDR intersection")
        for name, seq in hashes.items():
            value = row[name]
            if not re.fullmatch("[0-9a-f]{64}", value):
                raise ValueError("Invalid image hash")
            seq.append(value)
        changed = {k: seq[-1] != seq[0] for k, seq in hashes.items()}
        peak = int(row["peak"])
        if (changed["rgb"] != bool(counts["changed"]) or not 0 <= peak <= 255 or bool(peak) != changed["rgb"]
                or changed["color"] != bool(sum(bins)) or (changed["position"] or changed["normal"]) !=
                bool(counts["uv"]+counts["base"]+counts["fetch"])):
            raise ValueError("Active image digest and pixel differences disagree")
        decoded = {k: pair(row[k+"_pair"], fmt) for k, fmt in FORMATS.items()}
        quads = pair(row["quads"], "<16B")
        points = [decode_quad(*values) for values in zip(decoded["position"], decoded["normal"], quads)]
        for k,v in counts.items():
            totals[k] += v
        masks = [a+b for a,b in zip(masks, bins)]
        if any(changed.values()):
            events.append(dict(tick=tick, at=row["at"], peak=peak, changed=counts, masks=bins,
                               samples=points, color=decoded["color"], rgb=decoded["rgb"]))
    if len(modules) != 1:
        raise ValueError("Changing active module count")
    return dict(spec=spec, version=version, archive=archive, source=specialize.PATCHED, probe=ACTIVE,
                regular=regular, modules=modules.pop(), unique={k:len(set(v)) for k,v in hashes.items()},
                first={k:v[0] for k,v in hashes.items()}, totals=totals, hdr=sum(masks),
                hdr_masks=dict(zip(("neither", "uv", "base", "uv_base", "fetch", "uv_fetch", "base_fetch", "all"), masks)),
                events=events)
