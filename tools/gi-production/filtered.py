"""Build the isolated, fixed Gallery lookup cost experiment. Never patches the checkout."""
from pathlib import Path
import argparse
import shutil
import subprocess

ROOT = Path(__file__).resolve().parents[2]
CACHE = ROOT / ".cache"
SRC = CACHE / "gi-filtered-engine/src"
GAME = CACHE / "gi-filtered-game"


def change(file, old, new):
    text = file.read_text(encoding="utf8")
    if text.count(old) != 1:
        raise ValueError(f"{file} expected one occurrence of {old!r}")
    file.write_text(text.replace(old, new), encoding="utf8")


def engine():
    shutil.copytree(ROOT / "src", SRC)
    rendering = SRC / "rendering"
    change(rendering/"surface_gi.go", "Adaptive bool", """Adaptive bool
    ProbeMap *Texture
    ProbeMode uint32""")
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
    sampler=rendering/"gpu_device_image_vulkan.go"
    change(sampler, "var localSampler vk.Sampler", """if mipLevels==0 {
        samplerInfo.AnisotropyEnable=vulkan_const.False
        samplerInfo.MaxLod=0
        samplerInfo.AddressModeU=vulkan_const.SamplerAddressModeClampToEdge
        samplerInfo.AddressModeV=vulkan_const.SamplerAddressModeClampToEdge
    }
    var localSampler vk.Sampler""")
    change(rendering/"gpu_device_texture_vulkan.go","texture.Sampler, err = g.CreateTextureSampler(uint32(mip), filter)", """if texture.Key == "afterlight-filtered" {
        texture.Sampler,err=g.CreateTextureSampler(0,gpu_types.FilterLinear)
    } else {
        texture.Sampler, err = g.CreateTextureSampler(uint32(mip), filter)
    }""")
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
    shade=SRC/"editor/editor_embedded_content/editor_content/renderer/src/pbr_shade.glsl"
    change(shade, "if (surfaceGI.words.length() > 4) {", "if (surfaceGI.words.length() > 4 && surfaceGI.words[3] != 1u) {")
    change(shade,"incident = giVertexIncident;", """incident = giVertexIncident;
        if (surfaceGI.words[3] == 2u) {
            incident = textureLod(shadowMap[MAX_LIGHTS-1],giVertexIncident.xy,0.0).rgb;
        }""")
    subprocess.run(["go","build","-tags=debug,editor,filedrop,rawsrc","-o","../probe.exe","./"],cwd=SRC,check=True)


def gameplay():
    game = GAME/"src/gameplay"
    atlas=(CACHE/"gi-filtered-atlas.rgba").read_bytes()
    if len(atlas)!=256*256*4:
        raise ValueError("Expected a 256x256 RGBA8 atlas")
    (game/"lookup.rgba").write_bytes(atlas)
    file=game/"surface.go"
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
    subprocess.run(["gofmt","-w",file],check=True)


if __name__ == "__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("step",choices=["engine","gameplay"])
    args=p.parse_args()
    if args.step=="engine":
        engine()
    else:
        gameplay()
