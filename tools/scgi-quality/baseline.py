"""Build-only instrumentation for GI-disabled Bistro on Android.

Run after android/budget.py on a fresh game overlay. Only that temporary
overlay is changed. Each diagnostic starts in a separate process.
"""
from pathlib import Path
import json
import subprocess
import sys

out = Path(sys.argv[1]).resolve()
specialize = len(sys.argv)>2
renderer = Path(__file__).resolve().parents[2] / "src/rendering"
cfg = out / "memory.json"
overlay = json.loads(cfg.read_text())


def edit(text, old, new):
    if text.count(old) != 1:
        raise ValueError("Expected one anchor " + old)
    return text.replace(old, new)


def save(name, source):
    path = out / name
    path.write_bytes(subprocess.check_output(["gofmt"], input=source.encode()))
    if name != "route.go":
        overlay["Replace"][str(renderer/name)] = str(path)


# The game chooses each diagnostic via its replay configuration. Normal
# interactive play does not enable these temporary renderer controls.
s = (out / "route.go").read_text()
s = edit(s, "type options struct {", "type options struct {\n Diagnostic string")
s = edit(s, 'switch run.Action {', '''if run.Diagnostic!="" {
    if run.Mode!="off" || run.Action!="measure" {panic("requires GI off timed mode")}
    switch run.Diagnostic {
    case "base","thin","clip","quarter","flat","simple","reverse","noopaque","noshadow","nocompose","shell":
        rendering.SetCostProbe(run.Diagnostic)
    default: panic("unknown diagnostic")
    }
}
switch run.Action {''')
if specialize:
    s = edit(s,'run.Action!="measure"', '(run.Action!="measure" && run.Action!="capture")')
    s = edit(s,'case "base",','case "nosurface","litonly","nodirect","litbare","bare","base",')
save("route.go", s)

name = "gpu_timing_vulkan.go"
s = (renderer/name).read_text()
s = edit(s, "type RenderCPUTiming struct {", """type RenderCPUTiming struct {
    ProbeCounters""")
s += """
// Recorded by the render thread in the same timer slot as the submission.
type ProbeCounters struct {
    VisibilityNS, VisibilityGPUNS, LoadNS, DecodeNS, SetupTextureNS int64
    Loads, Texels, Tested, Hidden, VisibilityTriangles, HiddenTriangles int64
    OpaqueCalls, OpaqueTriangles, MaskedTriangles, ReplacedTriangles, OmittedTriangles int64
    OtherDraws, ShadowBatches, CompositeBatches, ReverseStreams, ClipPixels int64
}
var costProbe string
func SetCostProbe(mode string){costProbe=mode}
func (g *GPUDevice) probeCounters() *ProbeCounters {
    if t:=g.timing.Load(); t!=nil && t.active!=nil {return &t.active.cpu.ProbeCounters}
    return nil
}
"""
save(name, s)

name = "material_visibility_vulkan.go"
s = (renderer/name).read_text()
s = edit(s, 'import (', 'import (\n"time"')
s = edit(s, "cmd := g.beginSingleTimeCommands()", """// This submission finishes before the main frame reaches its queue.
    c:=g.probeCounters()
    var stamps vk.QueryPool
    dev:=vk.Device(g.LogicalDevice.Handle)
    if c!=nil {
        info:=vk.QueryPoolCreateInfo{SType:vc.StructureTypeQueryPoolCreateInfo,QueryType:vc.QueryTypeTimestamp,QueryCount:2}
        if g.PhysicalDevice.FindGraphicsFamiliy().TimestampValidBits==0 ||
            vk.CreateQueryPool(dev,&info,nil,&stamps)!=vc.Success {panic("visibility timestamps unavailable")}
        defer vk.DestroyQueryPool(dev,stamps,nil)
    }
    cmd := g.beginSingleTimeCommands()""")
s = edit(s, "b := cmd.buffer", """b := cmd.buffer
    if c!=nil {
        vk.CmdResetQueryPool(b,stamps,0,2)
        vk.CmdWriteTimestamp(b,vc.PipelineStageBottomOfPipeBit,stamps,0)
    }""")
s = edit(s, "vk.CmdEndRenderPass(b)", """vk.CmdEndRenderPass(b)
    if c!=nil {vk.CmdWriteTimestamp(b,vc.PipelineStageBottomOfPipeBit,stamps,1)}""")
s = edit(s, "results := make([]uint32, len(list))", """if c!=nil {
        var times [2]uint64
        if vk.GetQueryPoolResults(dev,stamps,0,2,16,unsafe.Pointer(&times[0]),8,vk.QueryResultFlags(vc.QueryResult64Bit|vc.QueryResultWaitBit))!=vc.Success {panic("missing visibility stamps")}
        mask:=^uint64(0)>>(64-g.PhysicalDevice.FindGraphicsFamiliy().TimestampValidBits)
        c.VisibilityGPUNS+=int64(float64((times[1]-times[0])&mask)*float64(g.PhysicalDevice.Properties.Limits.TimestampPeriod))
    }
    results := make([]uint32, len(list))""")
s = edit(s, "var list []visibilityDraw", """c:=g.probeCounters()
    if c!=nil {start:=time.Now();defer func(){c.VisibilityNS+=time.Since(start).Nanoseconds()}()}
    var list []visibilityDraw""")
s = edit(s, "for i, n := range hits {", """for i, n := range hits {
        if c!=nil {
            tris:=int64(list[i].group.Mesh.MeshId.indexCount/3)*int64(list[i].state.visibleCount)
            c.Tested++
            c.VisibilityTriangles+=tris
            if n==0 { c.Hidden++; c.HiddenTriangles+=tris }
        }""")
save(name, s)

name = "material_stream_vulkan.go"
s = (renderer/name).read_text()
s = edit(s, 'import (', 'import (\n"time"')
s = edit(s, "d, err := TexturePixelsFromAsset(s.source, t.Key)", """c:=g.probeCounters()
    start:=time.Now()
    d, err := TexturePixelsFromAsset(s.source, t.Key)
    decoded:=time.Now()""")
s = edit(s, "s.raster = out", """if c!=nil {
        now:=time.Now()
        c.Loads++; c.Texels+=int64(d.Width)*int64(d.Height)
        c.LoadNS+=now.Sub(start).Nanoseconds()
        c.DecodeNS+=decoded.Sub(start).Nanoseconds()
        c.SetupTextureNS+=now.Sub(decoded).Nanoseconds()
    }
    s.raster = out""")
save(name, s)

# Use a constant three-output shader only in the diagnostic. Keep the
# graph's vertex module, bindings, texture loads and depth state intact.
frag = out / "flat.frag"
frag.write_text("""#version 450
layout(location=0) out vec4 color;
layout(location=1) out vec4 position;
layout(location=2) out vec4 normal;
void main(){
    color=vec4(.4,.4,.4,1.);
    position=vec4(0.,0.,0.,2.);
    normal=vec4(0.,1.,0.,1.);
}
""")
spv = out / "flat.spv"
subprocess.run(["glslc", "-O", "--target-env=vulkan1.0", frag, "-o", spv], check=True)
subprocess.run(["spirv-val", "--target-env", "vulkan1.0", spv], check=True)
name = "gpu_device_shader_vulkan.go"
s = (renderer/name).read_text()
if '"strings"' not in s:
    s = edit(s, 'import (', 'import (\n"strings"')
s += "\nvar probeFlat=[]byte{" + ",".join(map(str,spv.read_bytes())) + "}\n"
s += """
func replaceForProbe(s *Shader)bool{
    if costProbe!="flat" && costProbe!="simple" {return false}
    p:=s.pipelineInfo
    if p==nil || len(p.ColorBlendAttachments)!=3 || s.data.modules==nil || s.data.standaloneFragment {return false}
    return strings.Contains(s.data.Name,"/static/opaque") || (costProbe=="simple" && strings.Contains(s.data.Name,"/static/masked"))
}
"""
s = edit(s, "frag, ok = g.createSpvModule(fMem)", """if replaceForProbe(shader) { fMem=probeFlat }
    frag, ok = g.createSpvModule(fMem)""")
if specialize:
    import hashlib
    emitted = Path(sys.argv[2])
    include = renderer.parent / "editor/editor_embedded_content/editor_content/renderer/src"
    s = edit(s, "if replaceForProbe(shader) { fMem=probeFlat }", """if variant:=probeVariant(shader);variant!=nil {
        if sha256.Sum256(fMem)!=variant.source {panic("unexpected original material binary")}
        fMem=variant.code
    }else if replaceForProbe(shader){fMem=probeFlat}""")
    s = edit(s, 'if costProbe!="flat"', 'if probeVariant(s)!=nil {return true}; if costProbe!="flat"')
    s += """
type probeModule struct {source [32]byte;code []byte}
func probeVariant(s *Shader)*probeModule{
    if s.data.modules==nil || s.data.standaloneFragment || s.pipelineInfo==nil || len(s.pipelineInfo.ColorBlendAttachments)!=3 {return nil}
    return probeModules[costProbe][s.data.NameDescriptionForProbe()]
}
func (s *ShaderDataCompiled)NameDescriptionForProbe()string{
    if strings.Contains(s.Name,"/static/opaque"){return "opaque"}
    if strings.Contains(s.Name,"/static/masked"){return "masked"}
    return ""
}
var probeModules=map[string]map[string]*probeModule{
"""
    for mode in ("nosurface","litonly","nodirect","litbare","bare"):
        s += '"'+mode+'":{\n'
        for blend in ("opaque","masked"):
            original = (emitted/(blend+".spv")).read_bytes()
            code = (emitted/(blend+".frag")).read_text()
            flags = ["-DKAIJU_NO_SURFACE_GI"] if mode in ("nosurface","litbare","bare") else []
            if mode in ("litonly","litbare"):
                lights = (include/"pbr_lighting.glsl").read_text()
                lights = edit(lights, "float visibility = pbrLightVisibility(light.type, lightIndex, shadowNormal,\n\t\tlightDirection, light);", "float visibility = 1.;")
                code = edit(code, '#include "pbr_lighting.glsl"', lights)
            if mode in ("nodirect","bare"):
                shade = (include/"pbr_shade.glsl").read_text()
                shade = edit(shade, "pbrAccumulateLights(fragLightIds, albedo, N, V,\n\tmetallic, roughness, occlusion, transmission, Lo, ambient);", "")
                code = edit(code, '#include "pbr_shade.glsl"', shade)
            target = out/(mode+"-"+blend+".spv")
            subprocess.run(["glslc","-O","-I",include,"-fshader-stage=fragment",*flags,"-o",target,"-"],input=code.encode(),check=True)
            subprocess.run(["spirv-val","--target-env","vulkan1.0",target],check=True)
            s += '"'+blend+'":{[32]byte{'+','.join(map(str,hashlib.sha256(original).digest()))+'},[]byte{'+','.join(map(str,target.read_bytes()))+'}},\n'
        s += '},\n'
    s += '}\n'
save(name, s)

name = "gpu_device_drawing_vulkan.go"
s = (renderer/name).read_text()
s = edit(s, 'defer tracing.NewRegion("GPUDevice.drawImpl").End()', '''defer tracing.NewRegion("GPUDevice.drawImpl").End()
    probeName:=renderPass.construction.Name
    // Keep attachments, clears, render passes and composition in the empty control.
    if costProbe=="shell" && (probeName=="opaque" || probeName=="transparent" || renderPass.IsShadowPass()) {drawings=nil}''')
s = edit(s, "for i := start; i < end; i++ {", """c:=g.probeCounters()
            opaque:=probeName=="opaque"
            reverse:=opaque && costProbe=="reverse"
            if reverse && c!=nil {c.ReverseStreams++}
            if opaque && (costProbe=="clip" || costProbe=="quarter") {
                box:=vk.Rect2D{Extent:vk.Extent2D{Width:1,Height:1}}
                if costProbe=="quarter" {
                    box.Extent.Width=ext.Width/2; box.Extent.Height=ext.Height/2
                    box.Offset.X=int32(ext.Width/4); box.Offset.Y=int32(ext.Height/4)
                }
                vk.CmdSetScissor(cmd,0,1,&box)
                if c!=nil {c.ClipPixels=int64(box.Extent.Width)*int64(box.Extent.Height)}
            }
            for j := start; j < end; j++ {
                i:=j
                if reverse {i=end-1-(j-start)}""")
s = edit(s, "g.renderInstanceRange(cmd, groups, shader, push, view, layerMask, 0, 0)", """if shadow {
                if c!=nil {c.ShadowBatches++}
                if costProbe=="noshadow" {continue}
            }
            if probeName=="combine" {
                if c!=nil {c.CompositeBatches++}
                if costProbe=="nocompose" {continue}
            }
            if opaque && costProbe!="" {
                // This private player uses ordinary rigid direct draws only.
                // Count the same candidates even in the omission controls.
                for k:=range groups {
                    group:=&groups[k]
                    if !group.MatchesLayer(layerMask) || !group.IsReady(){continue}
                    state:=group.viewStateForView(view.Key())
                    if state.visibleCount==0 || state.geometry.culled {continue}
                    if state.static!=nil || len(state.geometry.indirect)!=0 || len(state.geometry.ranges)!=0 {
                        if c!=nil {c.OtherDraws++}
                    }
                    tris:=int64(group.Mesh.MeshId.indexCount/3)*int64(state.visibleCount)
                    if c!=nil {
                        c.OpaqueCalls++;c.OpaqueTriangles+=tris
                        if cfg:=group.MaterialInstance.SelectRoot().programConfig;cfg!=nil && cfg.alphaCutoff>0 {c.MaskedTriangles+=tris}
                        if replaceForProbe(shader){c.ReplacedTriangles+=tris}
                    }
                    if costProbe=="thin" || costProbe=="noopaque" {
                        id:=group.Mesh.Key()
                        hash:=uint32(2166136261)
                        for k:=0;k<len(id);k++ { hash=(hash^uint32(id[k]))*16777619 }
                        if costProbe=="noopaque" || hash>>30!=0 {
                            if c!=nil {c.OmittedTriangles+=tris}
                            continue
                        }
                        g.renderInstanceRange(cmd,groups[k:k+1],shader,push,view,layerMask,0,0)
                    }
                }
                if costProbe=="thin" || costProbe=="noopaque" {continue}
            }
            g.renderInstanceRange(cmd, groups, shader, push, view, layerMask, 0, 0)""")
save(name, s)
cfg.write_text(json.dumps(overlay, indent=2))
