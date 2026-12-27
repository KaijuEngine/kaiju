"""Rebuild existing graphs in a disposable Gallery or textured copy.

Use the editor from affine_overlay.py --bands. The stock module is the
ordinary opaque program plus the same contact reader. Keep that replacement
local to the disposable game and use the reviewed module hashes only.
"""
from pathlib import Path
import argparse
import hashlib
import json
import subprocess

from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[2]
EDITOR = ROOT/"kaiju-gi-bands.exe"
SOURCE = ROOT/"src/editor/editor_embedded_content/editor_content/renderer/src/pbr.frag"
OLD = "a786f2e9b51831408e1f75607205a0254536757f72f76e967078b2ae5248e6ad"
NEW = "55f76522476fa325d4fc1e061b2bad1a1d307d7fe615f4938fa2ee9d56bfcac8"
GRAPH = """
local p=kaiju.params()
local m=kaiju.material
local d=m.open{path=p.path}
assert(d.source.document and m.validate{}.valid)
local revision=d.revision
if p.set then
    revision=m.patch{revision=d.revision,edits={{op="set",id="roughness",value=p.set}}}.revision
    assert(m.validate{}.valid)
end
if p.save then
    m.save{revision=revision}
else
    if p.expected then
        local found=false
        for _,param in ipairs(d.source.document.parameters) do
            if param.id=="roughness" then
                found=math.abs(param.default[1]-p.expected)<.0001
            end
        end
        assert(found)
    end
    local validation=kaiju.project.validate()
    assert(validation.valid)
    return {path=p.path,roughness=p.expected,validation=validation}
end
"""


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def run(*args):
    r = json.loads(subprocess.check_output([EDITOR, *args, "--project", PROJECT], cwd=ROOT))
    print(json.dumps(r), flush=True)
    return r


def graph(path, **kwargs):
    p = path.relative_to(PROJECT).as_posix()
    args = ["--allow-save"] if kwargs.get("save") else []
    r = run("eval", GRAPH, "--params", json.dumps(dict(path=p, **kwargs)), *args)
    if kwargs.get("save") and r["action"]["path"] != p:
        raise ValueError("Changed graph identity")


def main():
    global PROJECT, EDITOR
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("--scene", choices=("gallery", "textured"), default="textured")
    args.add_argument("--fans", action="store_true", help="Test conforming interpolation in a separate copy of the band project")
    args.add_argument("--ring", action="store_true", help="Match bilinear edge limits around the perimeter")
    args.add_argument("--probeview", action="store_true", help="Diagnostic only, use an isolated copy of the ring player")
    args.add_argument("--centre", action="store_true", help="Use the guarded centre retry from a copy of the ring player")
    args.add_argument("--polar", action="store_true", help="Resolve near and far irradiance from a projected copy")
    args.add_argument("--pointplane", action="store_true", help="Filter direct shadows on the actual receiver plane from a centre2 copy")
    args.add_argument("--horizon", action="store_true", help="Check geometric incidence from a pcf copy")
    options = args.parse_args()
    if options.polar:
        if options.centre or options.ring or options.pointplane or options.horizon:
            args.error("use --polar as a separate comparison")
        options.centre = True
    if options.horizon:
        options.pointplane = True
    if options.pointplane:
        options.centre = True
    if options.centre and options.probeview:
        args.error("choose only one ring comparison")
    if options.centre:
        options.ring = True
    if options.probeview:
        options.ring = True
    if options.ring and options.fans:
        args.error("choose either --ring or --fans")
    scene = options.scene
    variant_name = "fans" if options.fans else "bands"
    if options.ring:
        variant_name = "probeview" if options.probeview else "ring"
    if options.centre:
        variant_name = "pointplane" if options.pointplane else "centre"
    if options.polar:
        variant_name = "polar"
    if options.horizon:
        variant_name = "horizon"
    if options.fans or options.ring:
        EDITOR = ROOT/f"kaiju-gi-{variant_name}.exe"
    project_name = "centre2" if variant_name == "centre" else variant_name
    if options.pointplane:
        project_name = "horizon" if options.horizon else "pcf"
    PROJECT = CACHE_ROOT / f"gi-transfer-{project_name}-{scene}"
    STOCK = PROJECT/"database/stock"
    if PROJECT.resolve() != PROJECT or STOCK.resolve() != STOCK:
        raise ValueError("Only the disposable project copy is permitted")
    before = run("validate")
    totals = (6, 6, 27) if scene == "textured" else (5, 5, 25)
    if (before["materials"], before["editableMaterials"], before["entities"]) != totals:
        raise ValueError("Wrong project")
    shader, spv = STOCK/"pbr_opaque.shader", STOCK/"pbr_opaque.frag.spv"
    variant = CACHE_ROOT / f"gi-{variant_name}-overlay" / spv.name
    old, new = OLD, NEW
    flags = ["-O", "-DKAIJU_OPAQUE", "-DKAIJU_SURFACE_BANDS"]
    if options.fans:
        old, new = NEW, "7187954bc43fcb47d0720186d28b8931c46ca886ed51f34c6826e389d1a5e825"
        flags.append("-DKAIJU_SURFACE_FANS")
    if options.ring:
        old, new = "7187954bc43fcb47d0720186d28b8931c46ca886ed51f34c6826e389d1a5e825", "8de0d0d35c64e88291c6d16d26a680f11df99804f387bab384727cb838868761"
        flags.extend(["-DKAIJU_SURFACE_FANS", "-DKAIJU_SURFACE_RING"])
    if options.probeview:
        old, new = new, "8571eac594dc82c1af7e9ce04ca292b39d101023c379e7e2b0c7179de2f4897c"
        flags.append("-DKAIJU_SURFACE_PROBE")
    if options.centre:
        old, new = new, "595a989b31a21b7346a225cef686d568382f6ea7ced419ffc7a0d87bb32dcce2"
        flags.append("-DKAIJU_SURFACE_CENTRE")
    if options.polar:
        # Accept the isolated first polar cook for a repeat after the capacity failure.
        prior = "811882f6de1788ab6272a4572ee491be50c47b75babfab2e257faf0b639b6bc3"
        old = prior if digest(spv) == prior else new
        new = "12159c5ad3cdfdd45a73408ecb5db8bd573ef04a5d780e4e89946a51297ca738"
        flags.append("-DKAIJU_SURFACE_POLAR")
    if options.pointplane:
        old, new = new, "89d8da5cf4259afb2187b988c34f28efe2733d074dd4141a2ee1deeded76a3bc"
        flags.append("-DKAIJU_POINT_PLANE")
    if options.horizon:
        old, new = new, "2efbd79e765de179df98d4396be5416b2157e83281bd930f92c0e2aa22a4585a"
        flags.append("-DKAIJU_POINT_HORIZON")
    subprocess.run(["glslc", *flags, SOURCE, "-o", variant], check=True)
    subprocess.run(["spirv-val", variant], check=True)
    if digest(variant) != new:
        raise ValueError("Review stock selection and bindings for new compiler output")
    metadata = shader.read_text(encoding="utf8")
    # Gallery has no stock opaque instances. Keep its original stock
    # archive as the disabled control and compile its five Studio graphs.
    if scene == "textured" and digest(spv) == old and metadata.count(old) == 1:
        shader.write_text(metadata.replace(old, new).replace(json.dumps(" ".join(flags[:-1])), json.dumps(" ".join(flags))), encoding="utf8")
        spv.write_bytes(variant.read_bytes())
    stock_hash = digest(spv)
    if scene == "textured" and (stock_hash != new or shader.read_text().count(new) != 1):
        raise ValueError("Unexpected stock program")
    for path in sorted((PROJECT/"Content").rglob("*.material")):
        graph(path, save=True)
        graph(path)
    plaster = PROJECT/"Content/Finishes/Plaster.material"
    graph(plaster, expected=.86)
    initial = digest(plaster)
    for value in (.38, .86):
        graph(plaster, save=True, set=value)
        graph(plaster, expected=value)
    print(initial, digest(plaster))
    if digest(plaster) != initial or run("validate") != before or digest(spv) != stock_hash:
        raise ValueError("Restoration failed")


if __name__ == "__main__":
    main()
