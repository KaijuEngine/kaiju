"""Create controlled copies of the published Gallery, retaining its cook."""
import argparse
from pathlib import Path
import shutil
import subprocess


def clone(source, dest):
    dest.mkdir()
    for name in ("kaiju", "src"):
        shutil.copytree(source/name, dest/name)
    (dest/"build").mkdir()
    for file in ("go.work", "build/game.dat"):
        shutil.copyfile(source/file, dest/file)


def single_level(game):
    path = game/"kaiju/rendering/gpu_device_image_vulkan.go"
    code = path.read_text(encoding="utf8")
    src = "samplerInfo.AnisotropyEnable = vulkan_const.True"
    if code.count(src) != 1:
        raise ValueError("Unexpected sampler implementation")
    path.write_text(code.replace(src, "if mipLevels > 1 { " + src + " }"), encoding="utf8")
    subprocess.run(["gofmt", "-w", path], check=True)


def float_atlas(game):
    from filtered import change
    render = game/"kaiju/rendering"
    # Loader data is newly allocated, before queuePendingLocked exposes
    # the texture to the upload thread. No production path reads this key.
    cache = render/"texture_cache.go"
    change(cache, "tex.SetPendingColorFormat(textures.TextureColorFormatRgbaUnorm)", """
    if key=="afterlight-filtered" {
        if len(data)!=width*height*8 || tex.pendingData==nil {panic("invalid half atlas")}
        d:=tex.pendingData
        d.Width,d.Height=width,height
        d.Format=textures.TextureColorFormatRgbaFloat
        d.Type=textures.TextureMemTypeHalfFloat
        d.InternalFormat=textures.TextureInputTypeRgba16F
        tex.MipLevels=1
    } else { tex.SetPendingColorFormat(textures.TextureColorFormatRgbaUnorm) }""")
    tex = render/"textures/ktx.go"
    change(tex, "func packHalf(x float32)", "func EncodeHalf(x float32) uint16 {return packHalf(x)}\nfunc packHalf(x float32)")
    stage = game/"src/gameplay/surface.go"
    change(stage, "256*256*4", "256*256*8")
    gpu = render/"surface_gi_vulkan.go"
    change(gpu, "len(s.layout.pixels) / 1024", "len(s.layout.pixels) / 2048")
    change(gpu, "stats.GPUBytes += 256 * 256 * 4", "stats.GPUBytes += 256 * 256 * 8")
    atlas = render/"published_atlas.go"
    change(atlas, '"errors"', '"errors"\n"encoding/binary"\n"kaijuengine.com/rendering/textures"')
    change(atlas, "*16*256*4", "*16*256*8")
    change(atlas, "uint32(4 *", "uint32(8 *")
    change(atlas, "x <= 1)", "x <= 65504)")
    change(atlas, "linear RGBA8", "linear RGBA16F")
    change(atlas, "a.pixels[int(at)+ch] = byte(x*255 + .5)",
           "binary.LittleEndian.PutUint16(a.pixels[int(at)+2*ch:], textures.EncodeHalf(float32(x)))")
    change(atlas, "a.pixels[at+3] = 255", "binary.LittleEndian.PutUint16(a.pixels[at+6:],0x3c00)")
    test = render/"published_atlas_test.go"
    for old,new in [("32*256*4","32*256*8"),("offset/4","offset/8"),("offset%4","offset%8"),
                    ("int(offset)+4","int(offset)+8"), ("{1, .5, 0}", "{2, .5, 0}"),
                    ("[4]byte(atlas.pixels[at:at+4]) != [4]byte{255, 128, 0, 255}",
                     "[8]byte(atlas.pixels[at:at+8]) != [8]byte{0,64,0,56,0,0,0,60}"), ("1.01,", "65505,")]:
        s = test.read_text(encoding="utf8")
        if old not in s:
            raise ValueError("Unexpected atlas check: "+old)
        test.write_text(s.replace(old,new), encoding="utf8")
    subprocess.run(["gofmt", "-w", cache, tex, stage, gpu, atlas, test],check=True)
    subprocess.run(["go", "test", "-run", "^TestPublishedAtlas$", "./rendering"], cwd=game/"kaiju",check=True)


def temporal(game):
    from filtered import change
    gpu = game/"kaiju/rendering/surface_gi_vulkan.go"
    change(gpu, "values, changed, err := s.field.Update(points[:count])", """solve:=s.field.Advance
    if s.unpublished {solve=s.field.Confirm}
    values,changed,err:=solve(points[:count])""")
    change(gpu, "s.field.Update([]incident.Point{source})", "s.field.Advance([]incident.Point{source})")
    subprocess.run(["gofmt","-w",gpu],check=True)


def propagation(game, orders):
    # Keep the off and frozen controls in this executable. Do not alter
    # lighting inputs, camera path or material programs between arms.
    render = game/"kaiju/rendering"
    for path in (Path(__file__).resolve().parents[2]/"src/rendering/gi/incident").glob("*.go"):
        if not path.name.endswith("_test.go"):
            shutil.copyfile(path, render/"gi/incident"/path.name)
    file = render/"surface_gi_vulkan.go"
    text = file.read_text(encoding="utf8")
    target = "incident.NewCompactLevels(faces, s.layout.levels, s.settings.Directions, sample, .35, true)"
    if text.count(target) != 1:
        raise ValueError("Expected the compact field")
    replacement = f"incident.NewGuidedPropagation(faces, s.layout.levels, s.settings.Directions, sample, .35, {orders})"
    file.write_text(text.replace(target, replacement), encoding="utf8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("output", type=Path)
    trial = parser.add_mutually_exclusive_group(required=True)
    trial.add_argument("--single-level", action="store_true")
    trial.add_argument("--orders", type=int, choices=range(1, 17))
    parser.add_argument("--temporal", action="store_true", help="Reuse the prior field on small source movements")
    args = parser.parse_args()
    if args.temporal and args.orders != 16:
        parser.error("The temporal comparison requires --orders 16")
    clone(args.source, args.output)
    if args.orders:
        propagation(args.output, args.orders)
        float_atlas(args.output)
        if args.temporal:
            temporal(args.output)
    else:
        single_level(args.output)
    subprocess.run(["go", "build", "-tags=surfacegi", "-o", "../build/game.exe", "./"],
                   cwd=args.output/"src", check=True)
