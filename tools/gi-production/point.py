"""One point shadow on fixed opaque Studio geometry in the isolated Gallery only."""
from pathlib import Path
import subprocess
import shutil

DATA = Path(__file__).with_name("testdata")


def prepare_engine(src, shade, change):
    rendering = src / "rendering"
    emitter = src / "materials/renderer_glsl.go"
    include = r'e.write("#include \"pbr_lighting.glsl\"")'
    change(emitter, include, '''e.write("#define KAIJU_POINT_PROBE")
        e.write("layout(set=0, binding=14) uniform highp sampler2D probeDepth;")
        ''' + include)
    # The normal map changes shading, but never moves the shadow receiver.
    # Declare this interpolant before the fragment visibility function.
    normal = 'if active.normal {\n\t\te.write("layout(location = 1) FRAG_INOUT vec3 worldNormal;")\n\t}'
    change(emitter, normal, "")
    change(emitter, 'if lit && !vertex {\n\t\te.write("#define KAIJU_POINT_PROBE")',
           normal + '\n\tif lit && !vertex {\n\t\te.write("#define KAIJU_POINT_PROBE")')
    lighting = shade.with_name("pbr_lighting.glsl")
    hook = (DATA / "point_shadow.glsl.txt").read_text(encoding="utf8")
    change(lighting, 'float pbrLightVisibility(', '#ifdef KAIJU_POINT_PROBE\n' + hook +
           '\n#endif\nfloat pbrLightVisibility(')
    change(lighting, 'if (light.shadowIndex < 0) {', '''#ifdef KAIJU_POINT_PROBE
    if (lightType == 1 && textureSize(probeDepth,0) == ivec2(768,512))
        return pointShadowVisibility(fragPos - light.position, worldNormal);
#endif
    if (light.shadowIndex < 0) {''')
    change(rendering / "shader_validation.go", 'stage == "Fragment" && l.Binding == 13',
           'stage == "Fragment" && (l.Binding == 13 || l.Binding == 14)')
    change(rendering / "surface_gi.go", "ProbeMap *Texture", "ProbeMap *Texture\n    ProbeDepth *Texture")
    # Editor previews use the neutral placeholder. The published runtime
    # requires the full, separate shadow image with GI disabled as well.
    draw = rendering / "gpu_device_drawing_vulkan.go"
    change(draw, "var probe *Texture", """var shadowProbe *Texture
        if sd.DescriptorCount(14,vulkan_const.DescriptorTypeCombinedImageSampler) != 0 {
            shadowProbe = view.Options.surfaceGI.ProbeDepth
            if shadowProbe == nil || !group.MaterialInstance.ReceivesShadows {
                shadowProbe = g.Painter.fallbackShadowMap
            }
            if !textureDescriptorReady(shadowProbe) {panic("missing point shadow texture")}
            addTextureIdToDescriptorSignature(&seed, &shadowProbe.TextureId)
        }
        var probe *Texture""")
    change(draw, "if probe != nil {", """if shadowProbe != nil {
            batch.addImages(ds,14,vulkan_const.DescriptorTypeCombinedImageSampler,1)[0] =
                imageInfoVk(vk.ImageView(shadowProbe.View.Handle),vk.Sampler(shadowProbe.Sampler.Handle))
        }
        if probe != nil {""")
    test = rendering / "materialbuild/dedicated_test.go"
    change(test, "if (sd.DescriptorCount(12,", """if sd.DescriptorCount(14, vc.DescriptorTypeCombinedImageSampler) != 1 ||
            (sd.DescriptorCount(12,""")
    subprocess.run(["go", "test", "-count=1", "-run", "^TestDedicatedReceiver$",
                    "./rendering/materialbuild"], check=True, cwd=src)



def prepare_runtime(rendering, surface, frame, change):
    """Compile only the isolated one-view Gallery in the publication SDK."""
    change(surface, 'var probe *rendering.Texture', '''var probe *rendering.Texture
var pointDepth *rendering.Texture
var PointShadows = "on"''')
    change(surface, 'if Mode != "off" {\n\t\thost.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()', '''if r := os.Getenv("AFTERLIGHT_POINT_SHADOWS"); r!="" {PointShadows=r}
    if PointShadows!="on" && PointShadows!="off" {panic("unknown point shadow setting")}
    if PointShadows=="on" {
        if Receiver != "published" {panic("point shadows require published receiver")}
        host.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()
        var err error
        pointDepth,err=host.TextureCache().InsertRawLinearTextureWithPriority("afterlight-point-depth",
            make([]byte,rendering.PointShadowBytes),rendering.PointShadowWidth,rendering.PointShadowHeight,
            textures.TextureFilterNearest,rendering.TextureUploadPriorityHigh)
        if err!=nil {panic(err)}
        if Mode=="off" {configureReceiver(host)}
    }
    if Mode != "off" {
        host.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()''')
    change(surface, 'v.SetSurfaceGI(s)', 's.ProbeDepth = pointDepth\n    v.SetSurfaceGI(s)')
    shader = rendering / "surface_gi.go"
    change(shader, '"kaijuengine.com/matrix"', '"kaijuengine.com/matrix"\n "kaijuengine.com/rendering/vulkan_const"')
    change(shader, "if !mat.shaderInfo.surfaceGIVertex {", '''if !mat.shaderInfo.surfaceGIVertex &&
        mat.shaderInfo.DescriptorCount(14, vulkan_const.DescriptorTypeCombinedImageSampler) != 1 {''')
    change(shader, "type SurfaceGIStats struct {", '''type SurfaceGIStats struct {
        PointUpdates,PointFaces,PointCPUBytes,PointGPUBytes,PointRingBytes,PointUploadedBytes int
        PointRasterNS int64
        PointActive bool''')
    draw = rendering / "drawing.go"
    change(draw, 'views[i].Options.surfaceGI.Mode != SurfaceGIOff && !views[i].Options.UIIsolation',
           '(views[i].Options.surfaceGI.Mode != SurfaceGIOff || views[i].Options.surfaceGI.ProbeDepth != nil) && !views[i].Options.UIIsolation')
    # The shadow image is output-only. Never clone its contents into CPU
    # material pixels or generate mipmaps from packed RGB depth.
    tex = rendering / "gpu_device_texture_vulkan.go"
    pending = "u.image, u.mask = g.rayTextureInputs(data, width, height)"
    if pending in tex.read_text(encoding="utf8"):
        change(tex, "mip := texture.MipLevels", '''mip := texture.MipLevels
        if texture.Key=="afterlight-point-depth" {mip=1}''')
        change(tex, pending, 'if texture.Key!="afterlight-point-depth" {' + pending + '}')
    else:
        change(tex, "g.captureRayTexture(texture, data, width, height)", '''if texture.Key=="afterlight-point-depth" {
            texture.MipLevels=1
        } else {g.captureRayTexture(texture, data, width, height)}''')
    device = rendering / "gpu_device.go"
    change(device, "type GPUDevice struct {", "type GPUDevice struct {\n    pointCache pointDepthCache")
    change(frame, "g.recordPendingImageWrites(frame)", '''var pointView *RenderView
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
    }''')
    ring=rendering/"gpu_image_write_ring_vulkan.go"
    # Single-view writes are all borrowed here. Round up from 64 KiB for
    # one or two planes. Never reduce the default for unrelated requests.
    change(ring,"if len(g.pendingImageWrites) == 1 && g.pendingImageWrites[0].borrowed {",
           '''borrowed := true
        for i:=range g.pendingImageWrites {borrowed=borrowed && g.pendingImageWrites[i].borrowed}
        if borrowed {''')
    for name in ("point_shadow.go","point_shadow_test.go"):
        shutil.copyfile(DATA / (name+".txt"), rendering / name)
    publish=rendering/"point_publish.go"
    publish.write_text(POINT_PUBLISH, encoding="utf8")
    subprocess.run(["gofmt","-w",device,shader,publish,tex,ring],check=True)


POINT_PUBLISH = """// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
    "time"
    "unsafe"

    "kaijuengine.com/matrix"
    "kaijuengine.com/rendering/gi/incident"
    "kaijuengine.com/rendering/gpu_types"
)

// One opaque point caster and one view. The render thread owns pixels
// through recordPendingImageWrites. Each transfer copies into a fenced slot.
type pointDepthCache struct {
    scene *surfaceSnapshotGI
    image gpu_types.Image
    faces []incident.Triangle
    pixels []byte
    lamp matrix.Vec3
    active bool
    updates int
    rasterNS int64
}

func (g *GPUDevice) preparePointDepth(view RenderViewFrame,lights []Light) {
    t:=view.Options.surfaceGI.ProbeDepth
    v:=view.Key()
    if !textureDescriptorReady(t)||t.Width!=PointShadowWidth||t.Height!=PointShadowHeight||
       t.Format!=gpu_types.FormatR8g8b8a8Unorm||t.MipLevels!=1||t.rayImage!=nil {
        panic("invalid point depth image")
    }
    var lamp matrix.Vec3
    active,selected:=false,false
    for i:=range lights {
        l:=&lights[i]
        if !l.IsValid() || l.lightType!=LightTypePoint || l.intensity<=0 {continue}
        if selected {panic("multiple point lights in one-shadow trial")}
        selected=true
        active=l.CastsShadows()
        lamp=l.position
    }
    cache:=&g.pointCache
    dirty:=cache.image!=t.Image || cache.scene!=view.surface
    if cache.scene!=view.surface {
        cache.faces=nil
        if view.surface!=nil && len(view.surface.objects)!=0 {
            faces,_,err:=view.surface.triangles()
            if err!=nil {panic(err)}
            if len(faces)!=276 {panic("incomplete point shadow geometry")}
            cache.faces=faces
        }
        cache.scene=view.surface
    }
    if cache.pixels==nil {cache.pixels=make([]byte,PointShadowBytes)}
    uploaded:=0
    if dirty || active!=cache.active || (active && lamp!=cache.lamp) {
        start:=time.Now()
        if active {
            if len(cache.faces)==0 {panic("missing point shadow casters")}
            if err:=RasterPointShadow(cache.pixels,cache.faces,lamp);err!=nil {panic(err)}
        } else {clear(cache.pixels)}
        cache.rasterNS+=time.Since(start).Nanoseconds()
        request:=GPUImageWriteRequest{Region:matrix.Vec4i{0,0,PointShadowWidth,PointShadowHeight}, Pixels:cache.pixels}
        if err:=g.queueFramePixels(t,[]GPUImageWriteRequest{request},true);err!=nil {panic(err)}
        cache.active,cache.lamp,cache.image=active,lamp,t.Image
        cache.updates++
        uploaded=PointShadowBytes
    }
    v.mutex.Lock()
    stats:=&v.surfaceStats
    stats.PointUpdates=cache.updates
    stats.PointFaces=len(cache.faces)
    stats.PointActive=active
    stats.PointCPUBytes=len(cache.pixels)+cap(cache.faces)*int(unsafe.Sizeof(incident.Triangle{}))+int(unsafe.Sizeof(*cache))
    stats.PointGPUBytes=PointShadowBytes
    stats.PointUploadedBytes=uploaded
    stats.PointRasterNS=cache.rasterNS
    v.mutex.Unlock()
}
"""
