"""Build a private R8 Gallery with an independently toggled analytic box shadow."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess

import author
import point
import triangles
from triangles import replace_once as change

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SRC = ROOT/"src"
DATA = HERE/"testdata"
TAGS = "-tags=debug,editor,filedrop,rawsrc,uniformmaps"


def edits():
    files = {}

    def edit(name, before, after):
        key = "rendering/"+name+".go"
        text = files.get(key) or (SRC/key).read_text(encoding="utf8")
        files[key] = change(text, before, after)

    edit("shader_validation", 'if l.Binding == 1 && (l.Image.Dim == "2D"', '''if stage=="Fragment" && l.Binding==14 && l.Count==1 && l.Image.Dim=="2D" {return nil}
            if l.Binding == 1 && (l.Image.Dim == "2D"''')
    edit("surface_gi", "type SurfaceGISettings struct {", "type SurfaceGISettings struct {\n ProbeDepth *Texture")
    edit("surface_gi", "type SurfaceGIStats struct {", """type SurfaceGIStats struct {
        PointUpdates,PointFaces,PointCPUBytes,PointGPUBytes,PointRingBytes,PointUploadedBytes int
        PointRasterNS int64
        PointActive bool""")
    edit("drawing", "if views[i].Options.surfaceGI.Mode != SurfaceGIOff && !views[i].Options.UIIsolation",
         "if (views[i].Options.surfaceGI.Mode != SurfaceGIOff || views[i].Options.surfaceGI.ProbeDepth!=nil) && !views[i].Options.UIIsolation")
    draw = "gpu_device_drawing_vulkan"
    anchor = "signature := descriptorSignatureForDrawGroup(material, group, state, frame,"
    edit(draw,anchor,"""var shadowProbe *Texture
        if sd.DescriptorCount(14,vulkan_const.DescriptorTypeCombinedImageSampler) == 1 {
            shadowProbe = view.Options.surfaceGI.ProbeDepth
            if shadowProbe == nil || !group.MaterialInstance.ReceivesShadows {
                shadowProbe = g.Painter.fallbackShadowMap
            }
            if !textureDescriptorReady(shadowProbe) {panic("point descriptor not ready")}
            addTextureIdToDescriptorSignature(&seed, &shadowProbe.TextureId)
        }
        """+anchor)
    anchor = "batch.addDrawResources(ds, state, frame, shadows, shadowCounts, group.MaterialInstance.ReceivesShadows)"
    edit(draw,anchor,"""if shadowProbe != nil {
            batch.addImages(ds,14,vulkan_const.DescriptorTypeCombinedImageSampler,1)[0] =
                imageInfoVk(vk.ImageView(shadowProbe.View.Handle),vk.Sampler(shadowProbe.Sampler.Handle))
        }
        """+anchor)
    tex = "gpu_device_texture_vulkan"
    edit(tex, "mip := texture.MipLevels", '''mip := texture.MipLevels
        if texture.Key=="afterlight-box-depth" {mip=1}''')
    pending = "u.image, u.mask = g.rayTextureInputs(data, width, height)"
    edit(tex, pending, 'if texture.Key!="afterlight-box-depth" {' + pending + '}')
    return files


def witnesses(rendering, edit):
    edit(rendering/'gpu_image_write_ring_vulkan.go', 'neededCap := defaultImageWriteRingBytes', '''neededCap := defaultImageWriteRingBytes
        if len(g.pendingImageWrites)==1 && g.pendingImageWrites[0].texture.Key=="afterlight-box-depth" && totalBytes==PointShadowBytes {neededCap=8192}''')

    # The point-image upload precedes the diffuse publication in drawing.go.
    # Keep both ledgers under the same lock and revision checks.
    counters = ("PointUpdates PointFaces PointCPUBytes PointGPUBytes PointRingBytes "
                "PointUploadedBytes PointRasterNS PointActive").split()
    write = "v.surfaceStats = stats"
    edit(rendering/"surface_gi.go", write,
         "\n".join(f"stats.{k} = v.surfaceStats.{k}" for k in counters) + "\n" + write)


def timing(rendering, gameplay, edit):
    # Copy the point update number to the timestamp slot after uploads.
    # Reporting runs after the last measurement, never in the timed loop.
    path = rendering/"gpu_timing_vulkan.go"
    edit(path, "type GPUFrameTiming struct {", "type GPUFrameTiming struct {\n PointCounter int")
    edit(path, "type gpuQuerySlot struct {", "type gpuQuerySlot struct {\n pointCounter int")
    anchor = "sample.SelectionFreeScenes = slot.selectionFreeScenes"
    edit(path, anchor, anchor+"\n sample.PointCounter = slot.pointCounter")
    edit(rendering/"gpu_device_vulkan.go","t.active.cpu = cpu",
         "t.active.pointCounter = g.pointCache.updates\n t.active.cpu = cpu")
    edit(gameplay/"scene_counters.go","free := 0",'''for _, sample:=range samples {
            line:=fmt.Sprintf("AFTERLIGHT_POINT %d %d", sample.Sequence,sample.PointCounter)
            if Measure=="log" {logging.ExtPlatformLogInfo(line)} else {fmt.Fprintln(os.Stderr,line)}
        }
        free := 0''')


def runtime(project):
    rendering = project/"kaiju/rendering"
    changed = []

    def edit(file, before, after):
        text = change(file.read_text(encoding="utf8"),before,after)
        file.write_text(text,encoding="utf8")
        if file not in changed:
            changed.append(file)

    witnesses(rendering,edit)
    timing(rendering,project/"src/gameplay",edit)
    edit(rendering/"gpu_device.go","type GPUDevice struct {","type GPUDevice struct {\npointCache pointDepthCache")
    edit(rendering/"gpu_device_vulkan.go","g.recordPendingImageWrites(frame)","""var pointView *RenderView
    for _,view:=range views {
        if view.Options.surfaceGI.ProbeDepth==nil || view.Options.UIIsolation {continue}
        v:=view.Key()
        if v==nil || pointView!=nil {panic("one point shadow view required")}
        pointView=v
        state:=g.globalUniformsForView(v)
        if state==nil {panic("point shadow missing view state")}
        g.preparePointDepth(view,state.lights.values[:state.lights.count])
    }
    g.recordPendingImageWrites(frame)
    if pointView!=nil {
        pointView.mutex.Lock()
        pointView.surfaceStats.PointRingBytes=0
        for i:=range g.imageWriteRing {
            pointView.surfaceStats.PointRingBytes+=int(g.imageWriteRing[i].capacity)
        }
        pointView.mutex.Unlock()
    }""")
    publisher = change(point.POINT_PUBLISH, "g.queueFramePixels(t,[]GPUImageWriteRequest{request},true)",
                       "g.queueTextureWritePixels(t,[]GPUImageWriteRequest{request})")
    publisher = change(publisher, "if len(faces)!=276", """for _,o:=range view.surface.objects {
                if len(o.mesh.indices)!=36 {panic("unsupported box geometry")}
            }
            if len(faces)!=276""")
    (rendering/"point_publish.go").write_text(publisher,encoding="utf8")
    changed.append(rendering/"point_publish.go")
    for name in ("box_shadow.go","box_shadow_test.go"):
        shutil.copyfile(DATA/(name+".txt"),rendering/name)
    surface = project/"src/gameplay/surface.go"
    edit(surface, '"kaijuengine.com/rendering"', '"kaijuengine.com/rendering"\n "kaijuengine.com/rendering/textures"')
    edit(surface, 'var Receiver =', 'var pointDepth *rendering.Texture\nvar Receiver =')
    edit(surface,'if Mode != "off" {\n\t\thost.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()', '''switch os.Getenv("AFTERLIGHT_BOX_SHADOW") {
    case "off":
    case "", "on":
        var err error
        pointDepth,err=host.TextureCache().InsertRawLinearTextureWithPriority("afterlight-box-depth",
            make([]byte,rendering.PointShadowBytes),rendering.PointShadowWidth,rendering.PointShadowHeight,
            textures.TextureFilterNearest,rendering.TextureUploadPriorityHigh)
        if err!=nil {panic(err)}
    default: panic("invalid box shadow mode")
    }
    if pointDepth!=nil || Mode != "off" {
        host.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()''')
    edit(surface, 'v.SetSurfaceGI(s)\n\tif pressureTest', 's.ProbeDepth = pointDepth\n v.SetSurfaceGI(s)\n\tif pressureTest')
    subprocess.run(["gofmt","-w",*changed],check=True)


def build(out):
    out.mkdir(parents=True)
    shader = (SRC/"editor/editor_embedded_content/editor_content/renderer/src/pbr_lighting.glsl").read_text(encoding="utf8")
    helper = (DATA/"box_shadow.glsl.txt").read_text(encoding="utf8")
    shader = change(shader,"float pbrLightVisibility(", "layout(set=0,binding=14) uniform highp sampler2D probeDepth;\n"+helper+"\nfloat pbrLightVisibility(")
    anchor = "if (light.shadowIndex < 0) {"
    shader = change(shader,anchor,'''if(lightType==1 && textureSize(probeDepth,0)==ivec2(32,54))
        return pointShadowVisibility(fragPos - light.position);
    '''+anchor)
    files = edits()
    key = "materials/renderer_glsl.go"
    compiler = triangles.compiler((SRC/key).read_text(encoding="utf8"),False)
    files[key] = change(compiler,r'e.write("#include \"pbr_lighting.glsl\"")',"e.block("+json.dumps(shader)+")")
    replacements = {}
    for k, text in files.items():
        path = out/Path(k).name
        path.write_text(text,encoding="utf8")
        replacements[str(SRC/k)] = str(path)
    subprocess.run(["gofmt","-w",*replacements.values()],check=True)
    overlay = out/"compiler.json"
    overlay.write_text(json.dumps(dict(Replace=replacements)),encoding="utf8")
    editor = ROOT/("kaiju-"+out.name+".exe")
    if editor.exists():
        raise FileExistsError(editor)
    subprocess.run(["go","build","-overlay",overlay,TAGS,"-o",editor,"./"],cwd=SRC,check=True)
    project = out/"gallery"
    author.author(editor, project, door=True, joined=False)
    for k in files:
        shutil.copyfile(out/Path(k).name,project/"kaiju"/k)
    shutil.copyfile(DATA/"triangle_lattice.go.txt",project/"kaiju/rendering/surface_gi_lattice.go")
    runtime(project)
    subprocess.run([editor,"validate","--project",project],cwd=ROOT,check=True)
    subprocess.run(["go","run","-overlay",overlay,TAGS,HERE/"android/archive.go",project,"surfacegi","uniformmaps"],cwd=SRC,check=True)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("out", type=Path)
    build(cli.parse_args().out.resolve())
