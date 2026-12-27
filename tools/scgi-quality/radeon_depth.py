"""Reproduce the isolated Radeon Shared GI-off depth experiment.

From the repo root, pass the timed hold C overlay, the Studio emit folder
and an empty output path. Supply --counts only for a separate draw census.
Build the game with -overlay=OUT/overlay.json and set KAIJU_OPAQUE_DEPTH=1.
No game content is written. The program digests deliberately limit the
coverage proof to the exact vertex and fragment modules that were inspected.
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
parser.add_argument("--counts", action="store_true")
parser.add_argument("--bound", action="store_true",
                    help="Use a conservative depth bound and original LESS shading")
parser.add_argument("--android", action="store_true",
                    help="Enable the bounded pass in the isolated Android build")
parser.add_argument("--resident", action="store_true",
                    help="Use immutable resident textures on the desktop test only")
args = parser.parse_args()
if args.resident and args.android:
    parser.error("The desktop residency test exceeds the mobile memory policy")
if args.android and not args.bound:
    parser.error("--android requires --bound")
out = args.out.resolve()
out.mkdir(parents=True)
mapping = json.loads(args.base.read_text())["Replace"]
include = Path("src/editor/editor_embedded_content/editor_content/renderer/src")
renderer = Path("src/rendering").resolve()


def patch(name, *edits):
    key = next((k for k in mapping if Path(k).name == name), str(renderer / name))
    source = Path(mapping.get(key, key)).read_text(encoding="utf8")
    for old, new in edits:
        if source.count(old) != 1:
            raise ValueError((name, old))
        source = source.replace(old, new)
    target = out / name
    target.write_text(source, encoding="utf8")
    subprocess.run(["gofmt", "-w", target], check=True)
    mapping[key] = str(target)


def compile_fragment(name, text):
    dest = out / (name + ".spv")
    subprocess.run(["glslc", "-O", "-I", include, "-fshader-stage=fragment",
                    "-o", dest, "-"], input=text.encode(), check=True)
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", dest], check=True)
    return dest.read_bytes()


def literal(data):
    return "{" + ",".join(map(str, data)) + "}"


# Both audited graphs emit alpha one, never modify fragment depth and
# have no side effects. The only discard uses the incoming alpha, texture
# and per-material multiplier. Retain the expression and UV derivatives.
opaque = (args.emit / "opaque-primary.frag").read_text()
masked = (args.emit / "masked-primary.frag").read_text()
cut = "if ((vec4(n10, n29)).a < 0.5) discard;"
if masked.count(cut) != 1 or "discard" in opaque:
    raise ValueError("Reinspect graph coverage")
solid_id = "b0283bd26e999122b789bf091fff9d56b381d3d89c2e456822840721eeb2e785"
mask_id = "4cbdbf141d4541a134279e0e347fad4e7c2cb32925bed44e304af8df07f95ddf"
for name, text, expected in [("opaque", opaque, solid_id), ("masked", masked, mask_id)]:
    if hashlib.sha256(compile_fragment(name, text)).hexdigest() != expected:
        raise ValueError("Studio program changed: " + name)
coverage = masked[:masked.index(cut) + len(cut)] + "\n}\n"
(out / "coverage.frag").write_text(coverage)
code = compile_fragment("coverage", coverage)
vertex_ids = ["68ac634137a4d905ba7dccd52be0fb30165b5312ff9aa63b8969acb95752c594",
              "6a0756dc378fda78e81df709e5425ddfd1fa9c5dbc883fafa9fb689772b54708"]


def pair(i, digest):
    return ("sha256.Sum256(vertex) == [32]byte" + literal(bytes.fromhex(vertex_ids[i])) +
            " && sha256.Sum256(fragment) == [32]byte" + literal(bytes.fromhex(digest)))


# Gate the private depth paths on the two proven program pairs. Preserve
# selection, vertex purity, stencil lifetime, shader state and stream guards.
patch("opaque_depth_vulkan.go",
      ('"os"', '"os"\n"crypto/sha256"'),
      ("blend := false", "solid := " + pair(0, solid_id) + "\n masked := " +
       pair(1, mask_id) + "\n blend := false"),
      ("if blend {\n\t\tif !opaqueReplacementEligible",
       """if solid || masked {
        if !s.RenderId.selectionFree || s.RenderId.tileReader { return }
        for i,b := range attachments {
         if b.BlendEnable != vc.False && (i != 0 ||
          b.SrcColorBlendFactor != vc.BlendFactorSrcAlpha || b.DstColorBlendFactor != vc.BlendFactorOneMinusSrcAlpha ||
          b.ColorBlendOp != vc.BlendOpAdd || b.SrcAlphaBlendFactor != vc.BlendFactorOne ||
          b.DstAlphaBlendFactor != vc.BlendFactorZero || b.AlphaBlendOp != vc.BlendOpAdd) { return }
        }
       } else if blend {
        if !opaqueReplacementEligible"""),
      ("info.StageCount = 1\n\tinfo.PDepthStencilState = &write",
       """info.StageCount = 1
       if masked {
        mod, ok := g.createSpvModule([]byte""" + literal(code) + """)
        if !ok {return}
        defer func(){vk.DestroyShaderModule(device,mod,nil);g.LogicalDevice.dbg.remove(unsafe.Pointer(mod))}()
        pair := [2]vk.PipelineShaderStageCreateInfo{stages[0],stages[1]}
        pair[1].Module = mod
        info.PStages = &pair[0]
        info.StageCount = 2
       }
       info.PDepthStencilState = &write"""),
      ("info.StageCount = 2\n\tinfo.PDepthStencilState = &shade",
       "info.StageCount = 2\n info.PStages = &stages[0]\n info.PDepthStencilState = &shade"),
      ("s.RenderId.depthShade.Handle = unsafe.Pointer(second)",
       """s.RenderId.depthShade.Handle = unsafe.Pointer(second)
       if (solid || masked) && s.RenderId.shortSurfacePipeline.IsValid() {
        fixed := spirv.FixedFragmentLength(fragment,surfaceGIBinding,shortSurfaceBytes/4)
        if fixed == nil {return}
        mod,ok := g.createSpvModule(fixed)
        if !ok {return}
        defer func(){vk.DestroyShaderModule(device,mod,nil);g.LogicalDevice.dbg.remove(unsafe.Pointer(mod))}()
        pair := [2]vk.PipelineShaderStageCreateInfo{stages[0],stages[1]}
        pair[1].Module = mod
        info.PStages = &pair[0]
        var short vk.Pipeline
        if vk.CreateGraphicsPipelines(device,nil,1,&info,nil,&short)==vc.Success {
          g.LogicalDevice.dbg.track(unsafe.Pointer(short))
          s.RenderId.depthShort.Handle=unsafe.Pointer(short)
        }
       }"""),
      ("anyDraw = anyDraw || state.visibleCount > 0",
       """if state.visibleCount > 0 && state.shortSurface[g.Painter.currentFrame] && !id.depthShort.IsValid() {return false}
       anyDraw = anyDraw || state.visibleCount > 0"""))

if args.bound:
    # Never mix a biased LESS bound with the legacy stencil EQUAL shader.
    # This variant is limited to the verified Studio pairs. A single
    # unsupported active draw falls back to the ordinary pass.
    changes = [
        ("if solid || masked {\n\t\tif !s.RenderId.selectionFree",
         "if !solid && !masked { return }\n if solid || masked {\n if !s.RenderId.selectionFree"),
        ("info.PDepthStencilState = &write\n\tif vk.CreateGraphicsPipelines",
         """info.PDepthStencilState = &write
         // Preliminary depths are upper bounds, never the final surface.
         // Let the original strict LESS in submission order resolve ties.
         original := info.PRasterizationState
         bound := *original
         bound.DepthBiasEnable = vc.True
         bound.DepthBiasConstantFactor = 16
         bound.DepthBiasSlopeFactor = 0.03125
         info.PRasterizationState = &bound
         write, shade = d, d
         if vk.CreateGraphicsPipelines"""),
        ("info.PStages = &stages[0]\n\tinfo.PDepthStencilState = &shade",
         "info.PStages = &stages[0]\n info.PRasterizationState = original\n info.PDepthStencilState = &shade"),
    ]
    if args.android:
        changes.append(("var opaqueDepthOption string",
                        'var opaqueDepthOption = "1"'))
    patch("opaque_depth_vulkan.go", *changes)

# A shared program owns its derived pipelines too. Acquire and release
# them under the same lock and lifetime as the corresponding full shader.
patch("render_id.vk.go",
      ("depthWrite, depthShade gpu_types.Pipeline",
       "depthWrite, depthShade, depthShort gpu_types.Pipeline"))
patch("shader_pipeline_vulkan.go",
      ("device.createShortSurfacePipeline(shader, pipelineInfo, stages, fragment)",
       """device.createShortSurfacePipeline(shader, pipelineInfo, stages, fragment)
       if opaqueDepthRequested {
         device.createOpaqueDepth(shader,renderPass,pipelineInfo,stages,colorBlendAttachment,vertex,fragment)
       }"""),
      ("if success && opaqueDepthRequested {", "if success && opaqueDepthRequested && !mobileSurface {"))
patch("surface_pipeline_cache.go",
      ("full, short    gpu_types.Pipeline",
       "full, short, write, shade, depthShort, incident gpu_types.Pipeline"),
      ("id.graphicsPipeline, id.shortSurfacePipeline = pair.full, pair.short",
       """id.graphicsPipeline, id.shortSurfacePipeline = pair.full, pair.short
       id.depthWrite,id.depthShade,id.depthShort,id.depthIncident = pair.write,pair.shade,pair.depthShort,pair.incident"""),
      ("full: id.graphicsPipeline,", """write:id.depthWrite,shade:id.depthShade,depthShort:id.depthShort,incident:id.depthIncident,
       full: id.graphicsPipeline,"""))
patch("gpu_device_shader_vulkan.go",
      ("id.shortSurfacePipeline = gpu_types.Pipeline{}",
       """id.shortSurfacePipeline = gpu_types.Pipeline{}
       id.depthWrite,id.depthShade,id.depthShort,id.depthIncident = gpu_types.Pipeline{},gpu_types.Pipeline{},gpu_types.Pipeline{},gpu_types.Pipeline{}"""),
      ("id.depthIncident, id.depthShade}", "id.depthIncident, id.depthShade,id.depthShort}"))
patch("gpu_device_drawing_vulkan.go",
      ("} else if scratch.depthPhase == 0 && state.shortSurface[frame]",
       """} else if scratch.depthPhase == 2 && state.shortSurface[frame] && s.RenderId.depthShort.IsValid() {
        active = vk.Pipeline(s.RenderId.depthShort.Handle)
       } else if scratch.depthPhase == 0 && state.shortSurface[frame]"""))
patch("surface_pipeline_cache_test.go",
      ("id.shortSurfacePipeline.Handle = unsafe.Pointer(new(int))",
       """id.shortSurfacePipeline.Handle = unsafe.Pointer(new(int))
        id.depthShort.Handle=unsafe.Pointer(new(int))
        id.depthWrite.Handle=unsafe.Pointer(new(int))
        id.depthShade.Handle=unsafe.Pointer(new(int))
        id.depthIncident.Handle=unsafe.Pointer(new(int))"""),
      ("a.graphicsPipeline != b.graphicsPipeline ||",
       "a.depthShort!=b.depthShort || a.depthWrite!=b.depthWrite || a.depthShade!=b.depthShade || a.depthIncident!=b.depthIncident || a.graphicsPipeline != b.graphicsPipeline ||"))

if args.resident:
    patch("route.go",
          ("host.TextureCache().StreamRigidMaterialImages()\n\thost.TextureCache().SetRasterImageReserve(256 << 20)",
           "host.TextureCache().ShareImmutableMaterialImages()"))

# The capture observer reads the cumulative count too. The per-pose
# timing sample always uses the fenced submission's count.
patch("report.go",
      ("FullCascades, ShadowPagesUpdated, ShadowDispatches int",
       """DrawStats rendering.GPUPipelineStatistics
       DepthFrames uint64
       ShadowCache [rendering.MaxCascades]rendering.ShadowCacheCounters
       FullCascades, ShadowPagesUpdated, ShadowDispatches int"""),
      ("s := sample{pose:", "s := sample{DepthFrames:g.OpaqueDepthFrames(),pose:"),
      ("s.Passes = frame.Passes",
       """s.DrawStats=frame.Statistics
       s.DepthFrames=frame.OpaqueDepthFrames
       s.ShadowCache=frame.ShadowCache
       s.Passes = frame.Passes"""))
if args.counts:
    # In this scene the two verified fragment programs have different
    # culling modes. Classify the vertex-only prepass separately from shade.
    patch("gpu_device_drawing_vulkan.go",
          ("class := renderPass.statisticsClass(shader, shadow, late)",
           """class := renderPass.statisticsClass(shader, shadow, late)
            if !shadow && !late && renderPass.construction.Name=="opaque"{
             if shader.pipelineInfo.Rasterization.CullMode==0 {class=earlyMasked}
             if scratch.depthPhase==1 {
              if class==earlyMasked {class=lateMasked} else {class=lateSolid}
             }
            }"""))
(out / "overlay.json").write_text(json.dumps({"Replace": mapping}, indent=2))
