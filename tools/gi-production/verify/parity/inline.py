"""Test three exact constant inputs in the pinned Gallery off shader."""
import base64
import hashlib
import json
from pathlib import Path
import struct
import subprocess
import zlib

if __package__:
    from .gather import ORIGINAL
else:
    from gather import ORIGINAL

HERE = Path(__file__).resolve().parent
PROBE = "2d9a29e61cbc4a88825186064b03bfda0c61d14056d39e811af6eec63677e896"
GALLERY = "4e4bd345f4ef025bc5cb471751d82423bc6a8998311b6977746f41e9553a35aa"
# These are the decoded 64x64 constants audited in parity.md. A project override
# with the same basename must never select a different input silently.
DEFAULTS = {
    "blank_square.png": "6774a6ebb3776129d28d425c7243cfd93fd2f07e9e7037f4386486f8c70ec6b4",
    "pbr_default_normal.png": "999949245995a2cfd2b4aedb4719e24955130a8df1901fc0272c430c3c8639a2",
    "square.png": "3753d4b9bd3c3a5e6290b5b6c3c6b135798d90e8d5ade3634fd7510c221a0ea9",
}
LABELS = ["baseMap", "emissiveMap", "normalMap", "ormMap"]


def sha(data):
    return hashlib.sha256(data).hexdigest()


def verify_bindings(material):
    textures = material["Textures"]
    module = material["Program"]["Surface"]
    shader = module["Shader"]
    fragment = base64.b64decode(module["Fragment"], validate=True)
    binding = [(item["Type"], item["Count"]) for group in shader["LayoutGroups"]
               if group["Type"] == "Fragment" for item in group["Layouts"] if item["Binding"] == 1]
    expected = [dict(Label=label, Texture=asset, Filter="Linear") for label, asset in zip(LABELS[1:], DEFAULTS)]
    if (binding != [("sampler2D", 4)] or shader["SamplerLabels"] != LABELS or textures[1:] != expected
            or textures[0]["Label"] != "baseMap" or sha(fragment) != ORIGINAL):
        raise ValueError("Changed material, sampler order, texture or ordinary program")
    return fragment


def verified_assets(archive, expected_digest):
    data = archive.read_bytes()
    if sha(data) != expected_digest or data[:6] != b"PECK\x01\x00":
        raise ValueError("Inline diagnostic requires the audited archive")
    count, size = struct.unpack_from("<IQ", data, 6)
    cursor = 18
    assets = {}
    for _ in range(count):
        end = data.index(b"\0", cursor)
        key = data[cursor:end].decode("utf8")
        start, length, crc = struct.unpack_from("<QII", data, end+1)
        cursor = end+17
        asset = data[start:start+length]
        if length != len(asset) or zlib.crc32(asset) != crc or key in assets:
            raise ValueError("Bad archive entry " + key)
        assets[key] = asset
    if cursor != size+18:
        raise ValueError("Bad archive index size")
    for key, expected in DEFAULTS.items():
        if sha(assets[key]) != expected:
            raise ValueError("Unexpected default PNG " + key)
    return assets


def verified_module(archive):
    assets = verified_assets(archive, GALLERY)
    materials = [json.loads(asset) for asset in assets.values() if asset.startswith(b'{"Program":{"ProbeRemap":')]
    modules = [verify_bindings(material) for material in materials]
    if len(modules) != 5 or sum(s.count(base64.b64encode(modules[0])) for s in assets.values()) != 5:
        raise ValueError("Expected five audited opaque materials")
    return modules[0]


def replace_samples(original, digest, zero, one, uv, operations):
    # Numeric IDs are valid only for this pinned fragment. Keep every other
    # instruction and the original header intact except for the ID bound.
    if sha(original) != digest:
        raise ValueError("Unexpected original fragment")
    words = list(struct.unpack(f"<{len(original)//4}I", original))
    first = words[3]
    words[3] += 4
    offset = words.index(5 << 16 | 54, 5)  # OpFunction
    if words[offset+1:offset+5] != [2, 4, 0, 3]:
        raise ValueError("Unexpected entry point")
    middle = struct.unpack("<I", struct.pack("<f", 128/255))[0]
    constants = [4 << 16 | 43, 6, first, middle]  # OpConstant
    for i, components in enumerate(([zero]*4, [one]*4, [first, first, one, one]), 1):
        constants += [7 << 16 | 44, 32, first+i, *components]  # OpConstantComposite
    for i, (result, sampler) in enumerate(operations, 1):
        # Replace three OpImageSampleImplicitLod results with OpCopyObject.
        # Leave the base, shadow and any illumination fetches unchanged.
        pos = words.index(result, offset)-2
        if words[pos:pos+5] != [5 << 16 | 87, 32, result, sampler, uv]:
            raise ValueError("Unexpected original texture operation")
        words[pos:pos+5] = [4 << 16 | 83, 32, result, first+i, 1 << 16]  # OpNop padding
    words[offset:offset] = constants
    return struct.pack(f"<{len(words)}I", *words)


def specialize(original):
    binary = replace_samples(original, ORIGINAL, 272, 320, 2841, [(2888, 2886), (2904, 2902), (2919, 2917)])
    if sha(binary) != PROBE:
        raise ValueError("Unexpected inline shader bytes")
    return binary


def overlay(binary):
    payload = (HERE / "inline.go.txt").read_text(encoding="utf8")
    return (payload.replace("SOURCE_SHA", ORIGINAL).replace("PROBE_SHA", sha(binary))
            .replace("PROBE_BASE64", base64.b64encode(binary).decode()))


def prepare(game, change):
    binary = specialize(verified_module(game / "build/game.dat"))
    probe = game / "build/inline.spv"
    probe.write_bytes(binary)
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", probe], check=True)
    print("inline SPIR-V", ORIGINAL, "->", sha(binary))
    renderer = game / "kaiju/rendering"
    (renderer / "inline.go").write_text(overlay(binary), encoding="utf8", newline="\n")
    loader = renderer / "gpu_device_shader_vulkan.go"
    anchor = "frag, ok = g.createSpvModule(fMem)"
    change(loader, anchor, "fMem = parityInlineModule(fMem)\n\t" + anchor)
    trial = game / "src/gameplay/trial.go"
    anchor = 'logging.ExtPlatformLogInfo(line + " " + planeChanges(first, current))'
    change(trial, anchor, "logging.ExtPlatformLogInfo(rendering.ParityInlineSummary(sessionID, tick))\n\t\t\t" + anchor)


def check(game):
    binary = specialize(verified_module(game / "build/game.dat"))
    renderer = game / "kaiju/rendering"
    if ((game / "build/inline.spv").read_bytes() != binary
            or (renderer / "inline.go").read_text(encoding="utf8") != overlay(binary)
            or "fMem = parityInlineModule(fMem)" not in (renderer / "gpu_device_shader_vulkan.go").read_text(encoding="utf8")
            or "rendering.ParityInlineSummary(" not in (game / "src/gameplay/trial.go").read_text(encoding="utf8")):
        raise ValueError("Inline diagnostic does not match the verified shader")


def summarize(result, lines, token, reference_rgb):
    entries = [line.split() for line in lines if line.startswith("AFTERLIGHT_INLINE ")]
    if not entries:
        return result
    if result["archive"] != GALLERY or len(entries) != 12 or "gather" in result:
        raise ValueError("Unexpected archive or mixed diagnostics")
    modules = set()
    for tick, (_, run, *fields) in zip(range(41, 229, 17), entries):
        row = dict(field.split("=", 1) for field in fields)
        if (run != token or len(row) != len(fields) or int(row["tick"]) != tick or row["source"] != ORIGINAL
                or row["probe"] != PROBE or int(row["modules"]) <= 0):
            raise ValueError("Incorrect inline shader, token or sample")
        modules.add(int(row["modules"]))
    if len(modules) != 1:
        raise ValueError("Inline module count changed during replay")
    result["inline"] = dict(source=ORIGINAL, probe=PROBE, modules=modules.pop(),
                            stable=all(count == 1 for count in result["unique"].values())
                            and set(result["regular"].values()) == {reference_rgb})
    return result
