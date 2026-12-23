"""Build a fresh, isolated no-selection Gallery diagnostic from the white control."""
import argparse
import hashlib
import json
from pathlib import Path
import struct
import subprocess
import sys
import tempfile

import specialize
import white
from verify_pair import instructions, reject

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
import controlled

GAME = "d78c47e02484d9d7b113f0ba1b72e577ba5160eff42fed811920395afcb880d5"
RENDER = "6324d7c376950b3508f4b8e8579eef5d064ffa1ff74205b358aa0619a824ca0f"
COMBINE = "5bd4771c2da33845bf08c68e5d9fff99b41a56e14ac8fd58fa13802e14e50ca0"
PATCHED = "00da2607d5b1b0319304faf98c25bfb93220c2e7bdadedfd4054c43007086e9f"


def source_hash(root):
    h = hashlib.sha256()
    for path in sorted(root.rglob("*.go")):
        h.update(path.relative_to(root).as_posix().encode() + b"\0")
        h.update(path.read_bytes().replace(b"\r\n", b"\n") + b"\0")
    return h.hexdigest()


def verify_flags(stage, payload):
    out, vector, value = {"Surface": (327, 3495, 345), "ProbeLookup": (332, 3579, 350)}[stage]
    lines = instructions(payload)
    # The only store to location 1 writes occupied bit 30 and no selection bit.
    stores = [line for line in lines if line.startswith(f"OpStore %{out} ")]
    if (f"OpDecorate %{out} Location 1" not in lines or stores != [f"OpStore %{out} %{vector}"]
            or f"%{value} = OpConstant %6 2" not in lines
            or not any(line.startswith(f"%{vector} = OpCompositeConstruct %32 ")
                       and line.endswith(f" %{value}") for line in lines)):
        raise ValueError(f"Unexpected {stage} position flags")


def no_selection(payload):
    # The first loop is selectionCoverage's outer y loop. Its initial
    # nearest = 1e9 and innerCoverage = 0 give exactly zero outline alpha.
    if specialize.inline.sha(payload) != COMBINE:
        raise ValueError("Unverified combine shader")
    original = struct.pack("<4I", 4 << 16 | 250, 3636, 3637, 3729)
    bypass = struct.pack("<4I", 4 << 16 | 250, 3496, 3637, 3729)
    if payload.count(original) != 1:
        raise ValueError("Expected a single selection loop")
    patched = payload.replace(original, bypass)
    before, after = instructions(payload), instructions(patched)
    diff = [(a, b) for a, b in zip(before, after) if a != b]
    if (specialize.inline.sha(patched) != PATCHED or len(before) != len(after)
            or "%3496 = OpConstantFalse %16" not in before
            or "%399 = OpConstant %27 1073741825" not in before
            or diff != [("OpBranchConditional %3636 %3637 %3729", "OpBranchConditional %3496 %3637 %3729")]):
        raise ValueError("Unexpected SPIR-V difference")
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", "-"], input=patched, check=True)
    print("Validated sole instruction change", diff)
    return patched


def verify_loader(directory, loader, combine, distortion):
    # Exercise the actual generated Go loader without creating a renderer.
    with tempfile.TemporaryDirectory(dir=directory) as tmp:
        path = Path(tmp)
        (path/"gallery_defaults.go").write_bytes(loader)
        (path/"combine.spv").write_bytes(combine)
        (path/"distortion.spv").write_bytes(distortion)
        test = '''package rendering
import ("testing"; "os"; "crypto/sha256"; "fmt"; "bytes")
func TestNoSelection(t *testing.T){
    b,err:=os.ReadFile("combine.spv")
    if err!=nil || fmt.Sprintf("%x",sha256.Sum256(galleryDefaults(b)))!="PATCHED" { t.Fatal("wrong replacement") }
    d,err:=os.ReadFile("distortion.spv")
    if err!=nil || !bytes.Equal(d,galleryDefaults(d)) { t.Fatal("changed distortion") }
    b[0]^=1
    if !bytes.Equal(b,galleryDefaults(b)) { t.Fatal("changed unverified input") }
}
'''
        (path/"loader_test.go").write_text(test.replace("PATCHED", PATCHED), encoding="ascii")
        subprocess.run(["go", "test", "-count=1", "gallery_defaults.go", "loader_test.go"], cwd=path, check=True)


def apply(game):
    renderer = game/"kaiju/rendering"
    if source_hash(game/"src") != GAME or source_hash(renderer) != RENDER:
        raise ValueError("Expected the original white Gallery gameplay and renderer")
    assets = specialize.inline.verified_assets(game/"build/game.dat", specialize.RELAXED)
    position = json.loads(assets["opaque.renderpass"])["AttachmentDescriptions"][1]
    if (position["LoadOp"] != "Clear" or position["Image"]["Name"] != "opaque.position"
            or position["Image"]["Clear"]["A"] != 0 or position["Format"] != "R32g32b32a32Sfloat"):
        raise ValueError("Unknown clear or position format")
    originals = specialize.verify_inputs(assets)
    pair = specialize.patch_pair(originals)
    names = white.base_keys(assets)
    whites = {}
    for stage, module in originals.items():
        textured = pair[specialize.inline.sha(module)]
        solid = white.white_base(textured)
        whites[specialize.inline.sha(textured)] = solid
        for fragment in (textured, solid):
            verify_flags(stage, fragment)
    defaults = renderer/"gallery_defaults.go"
    if (defaults.read_bytes() != specialize.loader_source(pair)
            or (renderer/"gallery_white.go").read_bytes() != white.source(names, whites)):
        raise ValueError("Unexpected prior diagnostic")
    combine = assets["combine.frag.spv"]
    reject(lambda: no_selection(assets["combine_distortion.frag.spv"]))
    pair[COMBINE] = no_selection(combine)
    loader = specialize.loader_source(pair)
    verify_loader(game/"build", loader, combine, assets["combine_distortion.frag.spv"])
    draw = renderer/"gpu_device_drawing_vulkan.go"
    src = draw.read_text(encoding="utf8")
    anchor = "checkGalleryTextures(sd.Name, group.MaterialInstance.Textures)"
    if src.count(anchor) != 1:
        raise ValueError("Expected the white control draw guard")
    guard = '''if material.renderPass.construction.Name == "opaque" && galleryBaseKey(sd.Name) == "" {
            panic("unverified opaque shader in no-selection trial: "+sd.Name)
        }
        '''
    defaults.write_bytes(loader)
    draw.write_text(src.replace(anchor, guard+anchor), encoding="utf8", newline="\n")
    subprocess.run(["gofmt", "-w", draw], check=True)
    print("Verified no selection on", len(names), "materials. Combine", COMBINE, "->", PATCHED)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("source", type=Path)
    p.add_argument("output", type=Path)
    args = p.parse_args()
    if args.output.resolve().is_relative_to(args.source.resolve()):
        p.error("Supply a separate, fresh output directory")
    controlled.clone(args.source, args.output)
    apply(args.output.resolve())
    subprocess.run(["go", "build", "-tags=surfacegi", "-o", "../build/game.exe", "./"],
                   cwd=args.output/"src", check=True)
