"""Apply a verified ordinary/lookup shader pair to an isolated published game."""
import argparse
import base64
import json
from pathlib import Path
import re
import subprocess

if __package__:
    from . import inline
else:
    import inline

RELAXED = "8c2a45c4137682507d57269ce26bc166b07b3adc535c703e7e42f23dfab944aa"
LOOKUP = "b470f108eef78be29d87504ca3e5c816a330474d750c94374950d9795d35b47c"
PATCHED = "1d037dd2a0a42294e67289b359d274705b3b802667de2a6f6087fe10c252001a"
VERTEX = {
    "Surface": "9c2ad91f70e1f4ce80ae7dc4e4e36512b0c1d60c231fb6b46d34177a527c9d98",
    "ProbeLookup": "0f266afc9966b86cbcef0ab775c506768288a51127894a808c8a16bc01147a45",
}
FRAGMENT = {"Surface": inline.ORIGINAL, "ProbeLookup": LOOKUP}


def verify_module(key, variant, module):
    shader = module["Shader"]
    expected = {
        "Vertex": [(0, "UniformBufferObject", 1)],
        "Fragment": [(0, "UniformBufferObject", 1), (1, "sampler2D", 4), (2, "sampler2D", 20),
                     (3, "samplerCube", 20), (8, "StorageBuffer", 1)],
    }
    if variant == "ProbeLookup":
        expected["Vertex"].append((12, "StorageBuffer", 1))
        expected["Fragment"].append((13, "sampler2D", 1))
    if (shader["SamplerLabels"] != inline.LABELS or shader["Name"] != f"material/{key}/static/opaque/pbr"
            or len(shader["LayoutGroups"]) != 2):
        raise ValueError(f"Unexpected {variant} material layout")
    groups = {group["Type"]: group for group in shader["LayoutGroups"]}
    for stage, digest in (("Vertex", VERTEX[variant]), ("Fragment", FRAGMENT[variant])):
        group = groups[stage]
        bindings = sorted((b["Binding"], b["Type"], b["Count"]) for b in group["Layouts"] if b["Binding"] >= 0)
        data = base64.b64decode(module[stage], validate=True)
        if group["SHA256"] != digest or inline.sha(data) != digest or bindings != expected[stage]:
            raise ValueError(f"Changed {variant} {stage} bytes or descriptor layout")
    return data


def verify_inputs(assets):
    modules = {}
    count = 0
    for key, data in assets.items():
        if not data.startswith(b'{"Program":{"ProbeRemap":'):
            continue
        material = json.loads(data)
        inline.verify_bindings(material)
        count += 1
        for variant in FRAGMENT:
            modules[variant] = verify_module(key, variant, material["Program"][variant])
    if count != 5:
        raise ValueError("Expected five Gallery graphs")
    # The runtime override is keyed by digest. Reject extra instances of
    # either payload outside the verified five surface and lookup pairs.
    for payload in modules.values():
        encoded = base64.b64encode(payload)
        if sum(data.count(encoded) for data in assets.values()) != count:
            raise ValueError("Unexpected extra copy of the shader")
    return modules


def patch_pair(modules):
    base = inline.specialize(modules["Surface"])
    # This exact relaxed module samples emission (1), ORM (3), normal (2)
    # with UV %2910. Leave base %2918 and explicit GI fetch %3285 alone.
    lookup = inline.replace_samples(modules["ProbeLookup"], LOOKUP, 277, 325, 2910,
                                    [(2957, 2955), (2973, 2971), (2988, 2986)])
    if inline.sha(lookup) != PATCHED:
        raise ValueError("Unexpected patched lookup shader")
    return {inline.ORIGINAL: base, LOOKUP: lookup}


def loader_source(pair):
    body = ['package rendering', '', 'import ("crypto/sha256"; "encoding/base64"; "fmt")', '',
            'func galleryDefaults(module []byte) []byte {',
            'var payload, expected string',
            'switch fmt.Sprintf("%x", sha256.Sum256(module)) {']
    for source, binary in pair.items():
        body.extend([f'case "{source}":', f'expected = "{inline.sha(binary)}"',
                     f'payload = "{base64.b64encode(binary).decode()}"'])
    body.extend(['default: return module', '}', 'data, err := base64.StdEncoding.DecodeString(payload)',
                 'if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != expected {',
                 'panic("invalid specialized Gallery shader")', '}', 'return data', '}'])
    return subprocess.check_output(["gofmt"], input="\n".join(body).encode("ascii"))


def specialize_game(game_path, expected_digest=RELAXED):
    """Patch Vulkan loading only in a disposable game. Keep game.dat byte-identical."""
    game = Path(game_path).resolve()
    renderer = game / "kaiju/rendering"
    loader = renderer / "gpu_device_shader_vulkan.go"
    overlay = renderer / "gallery_defaults.go"
    if not re.fullmatch("[a-fA-F0-9]{64}", expected_digest):
        raise ValueError("Expected an explicit cook SHA-256")
    archive = game / "build/game.dat"
    pair = patch_pair(verify_inputs(inline.verified_assets(archive, expected_digest.lower())))
    for binary in pair.values():
        subprocess.run(["spirv-val", "--target-env", "vulkan1.0", "-"], input=binary, check=True)
    text = loader.read_text(encoding="utf8")
    target = "frag, ok = g.createSpvModule(fMem)"
    if (text.count(target) != 1 or overlay.exists() or "galleryDefaults(" in text or "parity" in text
            or not loader.resolve().is_relative_to(game) or loader.stat().st_nlink != 1):
        raise ValueError("Expected a fresh, isolated SDK with ordinary Vulkan shader loading")
    payload = loader_source(pair)
    with overlay.open("xb") as output:
        output.write(payload)
    loader.write_text(text.replace(target, "fMem = galleryDefaults(fMem)\n\t" + target),
                      encoding="utf8", newline="\n")
    result = {source: inline.sha(binary) for source, binary in pair.items()}
    print("Verified five Gallery materials and specialized fragments", result)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("game_path", type=Path)
    parser.add_argument("--expected-digest", default=RELAXED)
    args = parser.parse_args()
    specialize_game(args.game_path, args.expected_digest)
