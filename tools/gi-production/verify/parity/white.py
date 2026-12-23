"""Specialize verified white base maps in a fresh copy of a paired Gallery game."""
import argparse
import json
from pathlib import Path
import struct
import subprocess
import sys

if __package__:
    from . import specialize
else:
    import specialize

HERE = Path(__file__).resolve().parent
FLOOR = "510d70ae91c3cf5df106308df68959f04b009be2dfd40ab4a4a2cbee2ae75b0c"


def base_keys(assets):
    names = {}
    for data in assets.values():
        if not data.startswith(b'{"Program":{"ProbeRemap":'):
            continue
        graph = json.loads(data)
        slot = graph["Textures"][0]
        name = graph["Program"]["Surface"]["Shader"]["Name"]
        key = slot["Texture"]
        if (slot["Label"] != "baseMap" or slot["Filter"] != "Linear" or name in names
                or (key != "square.png" and specialize.inline.sha(assets[key]) != FLOOR)):
            raise ValueError("Unverified base texture or duplicate material")
        names[name] = key
    if len(names) != 5 or list(names.values()).count("square.png") != 4:
        raise ValueError("Expected four white graphs and one limestone graph")
    return names


def white_base(binary):
    # Both previously checked modules already declare an opaque white
    # constant for ORM. Redirect the single base fetch to this exact value.
    ordinary = specialize.inline.sha(binary)
    result, sampler, uv, white = {
        specialize.inline.PROBE: (2849, 2847, 2841, 8728),
        specialize.PATCHED: (2918, 2916, 2910, 8917),
    }[ordinary]
    before = struct.pack("<5I", 5 << 16 | 87, 32, result, sampler, uv)
    after = struct.pack("<5I", 4 << 16 | 83, 32, result, white, 1 << 16)
    if binary.count(before) != 1:
        raise ValueError("Missing unique base fetch")
    patched = binary.replace(before, after)
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", "-"], input=patched, check=True)
    return patched


def source(names, pair):
    override = specialize.loader_source(pair).decode("ascii")
    override = override.replace("func galleryDefaults(module []byte) []byte {",
                                """func galleryWhiteBase(name string, module []byte) []byte {
    key:=galleryBaseKey(name)
    if key=="" || key!="square.png" {return module}""")
    override = override.replace("default:\n\t\treturn module", 'default:\n\t\tpanic("unexpected white-base shader variant")')
    if 'panic("unexpected white-base shader variant")' not in override:
        raise ValueError("Expected exact paired loader")
    cases = [f"case {json.dumps(name)}: return {json.dumps(key)}" for name, key in sorted(names.items())]
    override += """
func galleryBaseKey(name string) string {
    switch name {
""" + "\n".join(cases) + """
    }
    return ""
}

func checkGalleryTextures(name string, textures []*Texture) {
    key:=galleryBaseKey(name)
    if key=="" {return}
    expected := [...]string{key, "blank_square.png", "pbr_default_normal.png", "square.png"}
    if len(textures)!=len(expected) {panic("unexpected Gallery texture count")}
    for i, want:=range expected {
        if textures[i]==nil || textures[i].Key!=want {panic(fmt.Sprintf("changed Gallery texture slot %d on %s", i, name))}
    }
}
"""
    return subprocess.check_output(["gofmt"], input=override.encode("ascii"))


def apply_white(game, expected_digest=specialize.RELAXED):
    game = Path(game).resolve()
    assets = specialize.inline.verified_assets(game / "build/game.dat", expected_digest.lower())
    originals = specialize.patch_pair(specialize.verify_inputs(assets))
    names = base_keys(assets)
    pair = {specialize.inline.sha(b): white_base(b) for b in originals.values()}
    renderer = game / "kaiju/rendering"
    loader = renderer / "gpu_device_shader_vulkan.go"
    draw = renderer / "gpu_device_drawing_vulkan.go"
    helper = renderer / "gallery_white.go"
    a = "fMem = galleryDefaults(fMem)"
    b = "if len(state.imageInfos) != texCount {"
    before = loader.read_text(encoding="utf8")
    draws = draw.read_text(encoding="utf8")
    if (helper.exists() or before.count(a) != 1 or draws.count(b) != 1
            or any(not path.resolve().is_relative_to(game) or path.stat().st_nlink != 1 for path in (loader, draw))
            or (renderer / "gallery_defaults.go").read_bytes() != specialize.loader_source(originals)):
        raise ValueError("Expected fresh isolated paired SDK")
    with helper.open("xb") as f:
        f.write(source(names, pair))
    loader.write_text(before.replace(a, "fMem = galleryWhiteBase(shader.data.Name, galleryDefaults(fMem))"),
                      encoding="utf8", newline="\n")
    draw.write_text(draws.replace(b, "checkGalleryTextures(sd.Name,group.MaterialInstance.Textures)\n\t\t" + b),
                    encoding="utf8", newline="\n")
    subprocess.run(["gofmt", "-w", loader, draw], check=True)
    print("Specialized base maps", names)
    print("White fragment pair", {key:specialize.inline.sha(b) for key,b in pair.items()})


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("source", type=Path)
    p.add_argument("output", type=Path)
    p.add_argument("--expected-digest", default=specialize.RELAXED)
    args = p.parse_args()
    sys.path.insert(0, str(HERE.parents[1]))
    import controlled
    if args.output.resolve().is_relative_to(args.source.resolve()):
        p.error("Use a separate game directory")
    controlled.clone(args.source, args.output)
    apply_white(args.output, args.expected_digest)
    subprocess.run(["go", "build", "-tags=surfacegi", "-o", "../build/game.exe", "./"],
                   cwd=args.output/"src", check=True)
