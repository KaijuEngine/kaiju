"""Build the isolated, fixed Gallery lookup cost experiment. Never patches the checkout."""
from pathlib import Path
import argparse
import shutil
import subprocess
import tarfile
import tempfile

from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[2]
CACHE = CACHE_ROOT
SRC = CACHE / "gi-filtered-engine/src"
GAME = CACHE / "gi-filtered-game"


def change(file, old, new):
    text = file.read_text(encoding="utf8")
    if text.count(old) != 1:
        raise ValueError(f"{file} expected one occurrence of {old!r}")
    file.write_text(text.replace(old, new), encoding="utf8")


def engine(fused=False, dedicated=False, late=False, relaxed=False, point=False):
    if fused or dedicated:
        # Keep the display trial independent of concurrent transport changes.
        SRC.parent.mkdir(parents=True)
        with tempfile.TemporaryFile() as stream:
            subprocess.run(["git", "archive", "fadc0d798", "src"], cwd=ROOT,
                           stdout=stream, check=True)
            stream.seek(0)
            with tarfile.open(fileobj=stream) as archive:
                archive.extractall(SRC.parent, filter="data")
    else:
        shutil.copytree(ROOT / "src", SRC)
    rendering = SRC / "rendering"
    change(rendering/"surface_gi.go", "Adaptive bool", """Adaptive bool
    ProbeMap *Texture
    ProbeMode uint32""")
    if not dedicated:
        shadow_slot(rendering)
    texture(rendering)
    shade=SRC/"editor/editor_embedded_content/editor_content/renderer/src/pbr_shade.glsl"
    if dedicated:
        from dedicated import prepare
        if late:
            from dedicated import late_environment
            late_environment(shade, change)
        prepare(SRC, shade, change)
        if relaxed:
            from dedicated import compact_response
            compact_response(SRC, shade, change)
        if point:
            from point import prepare_engine
            prepare_engine(SRC, shade, change)
    else:
        shadow_sample(shade)
        if fused:
            fuse(shade)
    subprocess.run(["go","build","-tags=debug,editor,filedrop,rawsrc","-o","../probe.exe","./"],cwd=SRC,check=True)


def shadow_slot(rendering):
    # Measure the cheapest plausible lookup in a separate game build. In
    # this fixture the final 2D shadow slot is unused. Retain all other
    # bindings. This is not a production descriptor allocation strategy.
    draw = rendering/"gpu_device_drawing_vulkan.go"
    change(draw, "type drawShadowBindings struct {", """type drawShadowBindings struct {
        probe *Texture""")
    change(draw, "seed = shadows.signature", """seed = shadows.signature
            shadows.probe = view.Options.surfaceGI.ProbeMap
            if t:=shadows.probe;t!=nil {
                if !textureDescriptorReady(t) { panic("unavailable probe map") }
                addTextureIdToDescriptorSignature(&seed,&t.TextureId)
            }""")
    change(draw, "infos[i] = shadows.fallback[j]\n\t\t\t}\n\t\t}", """infos[i] = shadows.fallback[j]
            }
        }
        if t:=shadows.probe; t!=nil && j==0 {
            if count!=MaxLocalLights {panic("unexpected shadow slot count")}
            infos[count-1]=imageInfoVk(vk.ImageView(t.View.Handle),vk.Sampler(t.Sampler.Handle))
        }""")


def texture(rendering):
    sampler=rendering/"gpu_device_image_vulkan.go"
    change(sampler, "var localSampler vk.Sampler", """if mipLevels==0 {
        samplerInfo.AnisotropyEnable=vulkan_const.False
        samplerInfo.MaxLod=0
        samplerInfo.AddressModeU=vulkan_const.SamplerAddressModeClampToEdge
        samplerInfo.AddressModeV=vulkan_const.SamplerAddressModeClampToEdge
    }
    var localSampler vk.Sampler""")
    # Current SDKs create the sampler on a private upload ID. Retain the
    # original anchor for replaying the earlier measured SDK.
    upload = rendering / "gpu_device_texture_vulkan.go"
    current = "id.Sampler, err = g.CreateTextureSampler(mip, filter)"
    old = "texture.Sampler, err = g.CreateTextureSampler(uint32(mip), filter)"
    target, original = ("id", current) if current in upload.read_text(encoding="utf8") else ("texture", old)
    change(upload, original, f'''if texture.Key == "afterlight-filtered" {{
        {target}.Sampler,err=g.CreateTextureSampler(0,gpu_types.FilterLinear)
    }} else {{
        {original}
    }}''')
    # One triangle per original face. gi.Index(1,i,j) orders corners 0,2,1.
    change(rendering/"surface_gi_vulkan.go","s.atlas.update(values)", """s.atlas.update(values)
        if s.settings.ProbeMode != 0 {
            faces,_,err:=s.scene.triangles()
            if err!=nil {return err}
            levels,err:=incident.AdaptiveLevels(faces)
            if err!=nil{return err}
            if len(faces)!=276 || s.stats.Sites!=828 {panic("unexpected probe geometry")}
            s.atlas.words[3]=s.settings.ProbeMode
            for face,level:=range levels {
                q:=face/2
                x,y:=matrix.Float(16*(q%16))+1.5,matrix.Float(16*(q/16))+1.5
                n:=matrix.Float(level)
                corners:=[3]matrix.Vec3{{x,y,0},{x+n,y+n,0},{x+n,y,0}}
                if face%2!=0 {corners=[3]matrix.Vec3{{x,y,0},{x,y+n,0},{x+n,y+n,0}}}
                for k,c:=range corners {
                    putSurfaceVector(s.atlas.words[4+9*face+3*k:],c.Scale(1.0/256))
                }
            }
        }""")


def shadow_sample(shade):
    change(shade, "if (surfaceGI.words.length() > 4) {", "if (surfaceGI.words.length() > 4 && surfaceGI.words[3] != 1u) {")
    change(shade,"incident = giVertexIncident;", """incident = giVertexIncident;
        if (surfaceGI.words[3] == 2u) {
            incident = textureLod(shadowMap[MAX_LIGHTS-1],giVertexIncident.xy,0.0).rgb;
        }""")


def fuse(shade):
    """Fixed lookup probe only. No fragment storage reads or spatial fallback."""
    change(SRC/"rendering/surface_gi.go", "if !mat.shaderInfo.surfaceGI {", "if !mat.shaderInfo.surfaceGIVertex {")
    draw = SRC/"rendering/gpu_device_drawing_vulkan.go"
    change(draw, "sd.surfaceGI && u != nil && u.surface", "sd.surfaceGIVertex && u != nil && u.surface")
    change(draw, "s.data.surfaceGI && s.data.surfaceGIVertex", "s.data.surfaceGIVertex")
    vertex = shade.with_name("surface_gi_vertex.glsl")
    change(vertex, "return uintBitsToFloat(uvec3(surfaceGI.words[a], surfaceGI.words[a+1], surfaceGI.words[a+2]));",
           """vec2 uv = uintBitsToFloat(uvec2(surfaceGI.words[a],surfaceGI.words[a+1]));
    return vec3(uv, surfaceGI.words[3] == 2u ? 1.0 : 0.0);""")
    lighting = shade.with_name("pbr_lighting.glsl")
    change(lighting, """float metallic, float roughness, float occlusion, float transmission) {
	if (sceneSky.w <= 0.0) return vec3(PBR_DEFAULT_AMBIENT_STRENGTH) * albedo * occlusion;""",
           """float metallic, float roughness, float occlusion, float transmission, bool enabled, out vec3 response) {
    response = vec3(0.0);
    if (sceneSky.w <= 0.0) {
        if (enabled) {
            vec3 F = pbrEnvironmentFresnel(mix(vec3(.04), albedo, metallic),
                clamp(dot(normal, viewDirection), 0.0, 1.0), roughness);
            response = (1.0 - F) * (1.0 - metallic) * albedo;
        }
        return vec3(PBR_DEFAULT_AMBIENT_STRENGTH) * albedo * occlusion;
    }""")
    change(lighting, "return (diffuse * irradiance + specular * reflected) * occlusion;",
           """response = diffuse;
    return (diffuse * irradiance + specular * reflected) * occlusion;""")
    change(shade, "vec3 ambient = pbrEnvironment(albedo, N, V, metallic, roughness, occlusion, transmission);",
           """vec3 response;
#ifdef KAIJU_SURFACE_LATTICE
bool enabled = giVertexIncident.z > 0.5;
#else
bool enabled = false;
#endif
vec3 ambient = pbrEnvironment(albedo, N, V, metallic, roughness, occlusion, transmission, enabled, response);""")
    text = shade.read_text(encoding="utf8")
    start = text.index("if (surfaceGI.words.length()")
    end = text.index("#endif\nvec3 color", start)
    change(shade, text[start:end], """#ifdef KAIJU_SURFACE_LATTICE
if (enabled) {
    ambient += textureLod(shadowMap[MAX_LIGHTS-1],giVertexIncident.xy,0.0).rgb * response;
}
#endif
""")


def gameplay():
    game = GAME/"src/gameplay"
    atlas=(CACHE/"gi-filtered-atlas.rgba").read_bytes()
    if len(atlas)!=256*256*4:
        raise ValueError("Expected a 256x256 RGBA8 atlas")
    (game/"lookup.rgba").write_bytes(atlas)
    file=game/"surface.go"
    if SRC.parent.name in ("gi-fused-display", "gi-dedicated-display", "gi-late-display", "gi-relaxed-display", "gi-point2-display"):
        # Use the matching settings schema from the same revision as the SDK.
        file.write_bytes(subprocess.check_output(
            ["git", "show", "fadc0d798:tools/gi-production/gameplay/surface.go"], cwd=ROOT))
    change(file,'import (','import (\n    _ "embed"\n    "kaijuengine.com/rendering/textures"')
    change(file,'var Receiver = "spatial"', '''//go:embed lookup.rgba
var samples []byte
var probe *rendering.Texture
var Receiver = "spatial"''')
    change(file,'Receiver != "adaptive"', 'Receiver != "adaptive" && Receiver != "filtered"')
    change(file,'host.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()', '''host.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()
        if Receiver=="filtered" {
            data:=samples
            if Mode=="shared" {data=make([]byte,len(samples))}
            var err error
            probe,err=host.TextureCache().InsertRawLinearTextureWithPriority("afterlight-filtered",data,256,256,textures.TextureFilterLinear,rendering.TextureUploadPriorityHigh)
            if err!=nil{panic(err)}
        }''')
    change(file,'v.SetSurfaceGI(s)', '''if Receiver=="filtered" && Mode!="off" {
        s.Mode=rendering.SurfaceGILookup
        s.DonorCell=0
        s.Subdivisions=1
        s.ProbeMap=probe
        s.ProbeMode=2
        if Mode=="live" {s.ProbeMode=1}
    }
    v.SetSurfaceGI(s)''')
    if SRC.parent.name in ("gi-dedicated-display", "gi-late-display", "gi-relaxed-display", "gi-point2-display"):
        change(file, "data:=samples", """host.Window.GpuInstance.PrimaryDevice().SelectProbeShader(Mode != "live")
            data:=samples""")
        # GalleryCamera.Start runs after the first frame is captured. The
        # dedicated shader requires its descriptor on that first frame too.
        change(file, "if err!=nil{panic(err)}", """if err!=nil{panic(err)}
            configureReceiver(host)""")
        change(file, "func configure(host *engine.Host) {", "func configureReceiver(host *engine.Host) {")
        change(file, "v.SetSurfaceGI(s)", """v.SetSurfaceGI(s)
}
func configure(host *engine.Host) {
    configureReceiver(host)
    v, _ := host.RenderViews.Default()""")
    subprocess.run(["gofmt","-w",file],check=True)


if __name__ == "__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("step",choices=["engine","gameplay"])
    variant=p.add_mutually_exclusive_group()
    variant.add_argument("--fused",action="store_true",help="Isolate vertex mode selection and shared PBR response")
    variant.add_argument("--dedicated",action="store_true",help="Cook ordinary, remap and dedicated atlas shader variants")
    variant.add_argument("--late", action="store_true", help="Evaluate the environment after the direct light loop in the atlas shader")
    variant.add_argument("--relaxed", action="store_true", help="Late shader with relaxed GI response precision")
    variant.add_argument("--point",action="store_true",help="Add a separate point shadow binding to both relaxed Studio variants")
    args=p.parse_args()
    if args.fused:
        SRC = CACHE / "gi-fused-display/src"
        GAME = CACHE / "gi-fused-game"
    if args.dedicated:
        SRC = CACHE / "gi-dedicated-display/src"
        GAME = CACHE / "gi-dedicated-game"
    if args.late:
        SRC = CACHE / "gi-late-display/src"
        GAME = CACHE / "gi-late-game"
    if args.relaxed:
        SRC = CACHE / "gi-relaxed-display/src"
        GAME = CACHE / "gi-relaxed-game"
    if args.point:
        SRC = CACHE / "gi-point2-display/src"
        GAME = CACHE / "gi-point2-game"
        args.relaxed = True
    if args.step=="engine":
        engine(args.fused, args.dedicated or args.late or args.relaxed, args.late or args.relaxed, args.relaxed, args.point)
    else:
        gameplay()
