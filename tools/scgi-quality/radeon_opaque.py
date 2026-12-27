"""Build the Radeon GI-off local-shadow specialization over DepthClip.

From repository root pass DepthClip/overlay.json, the verified Studio emit
directory, and a new output directory. The live GI path is unchanged.
"""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("base", type=Path)
parser.add_argument("emit", type=Path)
parser.add_argument("out", type=Path)
parser.add_argument("--analytic", action="store_true",
                    help="Specialize for the analytic sky with optional effects inactive")
parser.add_argument("--retain", choices=("gi", "gi-and-textures"),
                    help="Preserve the original short GI interface, optionally also texture dispatch")
args = parser.parse_args()
if args.retain and not args.analytic:
    parser.error("--retain requires --analytic")
out = args.out.resolve()
out.mkdir(parents=True)
mapping = json.loads(args.base.read_text())["Replace"]
renderer = Path("src/rendering").resolve()
include = Path("src/editor/editor_embedded_content/editor_content/renderer/src")


def patch(name, *edits, suffix=""):
    key = next((p for p in mapping if Path(p).name == name), str(renderer / name))
    source = Path(mapping.get(key, key)).read_text(encoding="utf8")
    for old, new in edits:
        if source.count(old) != 1:
            raise ValueError((name, old))
        source = source.replace(old, new)
    dest = out / name
    dest.write_bytes(subprocess.check_output(["gofmt"], input=(source + suffix).encode()))
    mapping[key] = str(dest)


def compile_shader(name, text):
    path = out / (name + ".spv")
    subprocess.run(["glslc", "-O", "-I", include, "-fshader-stage=fragment",
                    "-o", path, "-"], input=text.encode(), check=True)
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", path], check=True)
    return path.read_bytes()


def literal(raw):
    return "{" + ",".join(map(str, raw)) + "}"


modules = []
for kind, digest in (
    ("opaque", "b0283bd26e999122b789bf091fff9d56b381d3d89c2e456822840721eeb2e785"),
    ("masked", "4cbdbf141d4541a134279e0e347fad4e7c2cb32925bed44e304af8df07f95ddf"),
):
    base = (args.emit / (kind + "-primary.frag")).read_text()
    original = compile_shader(kind + "-base", base)
    if hashlib.sha256(original).hexdigest() != digest:
        raise ValueError("Unrecognized source")
    light = (include / "pbr_lighting.glsl").read_text()
    site = "if (directional) light.type = 0;"
    if light.count(site) != 1 or "KAIJU_MATERIAL_LIGHT_MASK" not in base:
        raise ValueError("Recheck light dispatch")
    light = light.replace(site, site + " else light.shadowIndex = -1;")
    if args.analytic:
        # Material shader still reads the real sky, local light mask, light
        # data, textures, environment and cascades. Fold only the branches
        # excluded by the guard. Define constants after the shared UBO so
        # no descriptor, member offset or shadow helper is redefined.
        light = light.replace("sceneSky.w <= 0.0", "false")
        light = light.replace("sceneSky.w > 0.0", "true")
        light = light.replace("clusterParams.x", "0.0")
        base = base.replace('#include "kaiju.glsl"', """#include "kaiju.glsl"
#define KAIJU_NO_SURFACE_GI
#define reflectionSettings vec4(0.0)
#define skyParams vec4(0.0)
#define skyTint vec4(0.0)
#define sceneIndirect vec4(0.0)""")
        # Keep the original fragment inputs and short descriptor test
        # when isolating a failure in the reduced lighting path.
        if args.retain:
            base = base.replace("#define KAIJU_NO_SURFACE_GI\n", "")
        if args.retain != "gi-and-textures":
            base = base.replace('#include "material_texels.glsl"', """#include "material_texels.glsl"
#define hasMaterialTexels(slot) false""")
    src = base.replace('#include "pbr_lighting.glsl"', light)
    (out / (kind + ".frag")).write_text(src)
    code = compile_shader(kind, src)
    print(kind, len(original), len(code), hashlib.sha256(code).hexdigest())
    if code == original:
        raise ValueError("Missing specialization")
    modules.append(literal(bytes.fromhex(digest)) + ":" + literal(code))

original = "fixed := spirv.FixedFragmentLength(fragment, surfaceGIBinding, shortSurfaceBytes/4)"
fixed = ("fixed := code" if args.analytic and not args.retain
         else original.replace("fragment,", "code,"))
patch("opaque_depth_vulkan.go",
      (original, """code := primaryShadowModules[sha256.Sum256(fragment)]
      if code == nil {return}
      """ + fixed),
      suffix="""
var primaryShadowModules = map[[32]byte][]byte{""" + ",".join(modules) + """}

// Check the actual view after shadow slots have been published, before
// recording the material pass. Slot zero must take the primary branch.
// The legacy mask includes all active lights considered by the shader.
func primaryShadowsOnly(u *GlobalShaderData) bool {
    if u == nil || u.ClusterParams[0] != 0 || u.LightInfos[0].Type != int32(LightTypeDirectional) {return false}
    mask:=uint32(u.ClusterParams[3])
    if mask&1==0 || mask>=1<<len(u.LightInfos) || float32(mask)!=float32(u.ClusterParams[3]) {return false}
    for i:=1; mask>>i != 0; i++ {
        if mask&(1<<i)!=0 && u.LightInfos[i].ShadowIndex>=0 {return false}
    }
    return true
}
""")
patch("gpu_draw_scratch_vulkan.go", ("type vulkanDrawScratch struct {", """type vulkanDrawScratch struct {
    primaryOnly bool"""))
patch("gpu_device.go", ("opaqueDepthFrames          atomic.Uint64", """primaryDraws atomic.Uint64
    opaqueDepthFrames atomic.Uint64"""),
      suffix="\nfunc (g *GPUDevice) PrimaryDraws() uint64 {return g.primaryDraws.Load()}\n")
guard = "primaryShadowsOnly((*GlobalShaderData)(u.mapped[g.Painter.currentFrame]))"
if args.analytic:
    guard = "analyticSkyView((*GlobalShaderData)(u.mapped[g.Painter.currentFrame]),g.LogicalDevice.materialTexels.enabled.Load())"
    patch("opaque_depth_vulkan.go", suffix="""
// Caller additionally requires the actual short GI descriptor and the
// audited pair of first-pass and surface programs.
func analyticSkyView(u *GlobalShaderData, mirror bool) bool {
    if mirror || !primaryShadowsOnly(u) || !(u.SceneSky[3]>0) || u.SkyParams[0]!=0 || u.SkyTint[3]!=0 {
        return false
    }
    for _,v:=range u.reflectionUniforms.settings {
        if v!=0 {return false}
    }
    // No screen-space material response is packed in this case.
    return u.SceneIndirect[0]==0 || (u.SceneIndirect[1]==0 && u.SceneIndirect[2]==0)
}
""")
    patch("shadow_damage_test.go", suffix="""
func TestPrimaryShadowSkyGuard(t *testing.T) {
    u:=GlobalShaderData{}
    u.SceneSky[3]=1
    u.LightInfos[0].Type=int32(LightTypeDirectional)
    u.ClusterParams[3]=1
    if !analyticSkyView(&u,false) || analyticSkyView(nil,false) || analyticSkyView(&u,true) {
        t.Fatal("analytic eligibility")
    }
    for _,active:=range []*matrix.Float{&u.SkyParams[0],&u.SkyTint[3],&u.reflectionUniforms.settings[0],&u.reflectionUniforms.settings[1],&u.reflectionUniforms.settings[2],&u.reflectionUniforms.settings[3]} {
        *active=1
        if analyticSkyView(&u,false) {t.Fatal("optional lighting unexpectedly eligible")}
        *active=0
    }
    u.SceneIndirect[0]=1
    for _,i:=range []int{1,2}{
        u.SceneIndirect[i]=1
        if analyticSkyView(&u,false) {t.Fatal("screen-space indirect")}
        u.SceneIndirect[i]=0
    }
    u.SceneSky[3]=0
    if analyticSkyView(&u,false){t.Fatal("legacy tone mapping")}
}
""")
patch("gpu_device_drawing_vulkan.go",
      ("scratch.depthPhase = 2", """scratch.depthPhase = 2
      scratch.primaryOnly=false
      if u:=g.globalUniformsForView(view.Key()); u!=nil {
          scratch.primaryOnly = """ + guard + """
      }"""),
      ("scratch.depthPhase == 2 && state.shortSurface[frame] && s.RenderId.depthShort.IsValid() {",
       """scratch.depthPhase == 2 && scratch.primaryOnly && state.shortSurface[frame] && s.RenderId.depthShort.IsValid() {
          g.primaryDraws.Add(1)"""))
patch("report.go", ("DepthFrames                                        uint64", "DepthFrames, PrimaryDraws uint64"),
      ("sample{DepthFrames: g.OpaqueDepthFrames(),", "sample{PrimaryDraws:g.PrimaryDraws(),DepthFrames:g.OpaqueDepthFrames(),"))
patch("shadow_damage_test.go", suffix="""
func TestPrimaryShadowGuard(t *testing.T) {
    u := GlobalShaderData{}
    u.LightInfos[0].Type = int32(LightTypeDirectional)
    u.ClusterParams[3]=27
    for _,i:=range []int{1,3,4}{u.LightInfos[i].ShadowIndex=-1}
    if !primaryShadowsOnly(&u){t.Fatal("eligible non-contiguous mask rejected")}
    for _,i:=range []int{1,3,4}{
        u.LightInfos[i].ShadowIndex=0
        if primaryShadowsOnly(&u){t.Fatal("missed local shadow",i)}
        u.LightInfos[i].ShadowIndex=-1
    }
    for _,m:=range []float32{0,2,19.5,1<<21}{
        u.ClusterParams[3]=matrix.Float(m)
        if primaryShadowsOnly(&u){t.Fatal("invalid mask",m)}
    }
    u.ClusterParams[3]=1
    u.ClusterParams[0]=2
    if primaryShadowsOnly(&u){t.Fatal("clustered mask")}
    u.ClusterParams[0]=0
    u.LightInfos[0].Type=int32(LightTypePoint)
    if primaryShadowsOnly(&u){t.Fatal("non-directional primary")}
}
""")
(out / "overlay.json").write_text(json.dumps({"Replace": mapping}, indent=2))
