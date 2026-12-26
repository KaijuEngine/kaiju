"""Build an isolated desktop player with GPU timestamps and optional scratch replays."""
import argparse
import json
import os
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("editor", type=Path)
parser.add_argument("project", type=Path)
parser.add_argument("out", type=Path)
args = parser.parse_args()
project, out = args.project.resolve(), args.out.resolve()
renderer = Path(__file__).resolve().parents[2]/"src/rendering"
validation = json.loads(subprocess.check_output([args.editor.resolve(), "validate", "--project", project]))
assert validation["valid"] and validation["materials"] == validation["editableMaterials"]
out.mkdir()
(out/"validation.json").write_text(json.dumps(validation, indent=2))
build = out/"build"
build.mkdir()
replacements = {}


def edit(text, old, new):
    if text.count(old) != 1:
        raise RuntimeError("Expected exactly one copy of " + old)
    return text.replace(old, new)


def overlay(name, text):
    path = out/name
    path.write_text(text)
    subprocess.run(["gofmt", "-w", path], check=True)
    replacements[str(renderer/name)] = str(path)


# Only the extra pipeline uses this variant. It cannot update a site, the probe
# or temporal history. Every invocation writes one word at the descriptor tail.
src = (renderer/"gi/patches/bounce.comp").read_text()
src = edit(src, "\n    uint tri=data[18]+18u*id;", """
    if (diagnostic==1u) return vec3(distance,bary)+vec3(float(id),0.,0.);
    uint tri=data[18]+18u*id;""")
src = edit(src, "vec3 hit=origin+", """if (diagnostic==2u) return light+diffuse;
    vec3 hit=origin+""")
src = edit(src, "if (traceScene(hit,toSun", "if (diagnostic==3u || traceScene(hit,toSun")
src = edit(src, "|| traceScene(hit,L,stop,true,unused)!=miss", "|| (diagnostic!=3u && traceScene(hit,L,stop,true,unused)!=miss)")
src = src[:src.index("void environmentLobe(")] + """#endif
void main() {
    uint i=gl_GlobalInvocationID.x;
    if (i>=data[1]) return;
    uint a=data[19]+10u*i;
""" + src[src.index("    vec3 n=load3(a+3);\n    vec3 origin="):]
src = src[:src.index("    vec3 mean=sum/float(samples);")] + """
    data[uint(data.length())-data[1]+i]=floatBitsToUint(dot(sum,vec3(1.,2.,3.)));
}
"""
(out/"replay.comp").write_text(src)
spv = out/"replay.spv"
subprocess.run(["glslc", "-O", "-DPATCH_QUERY", "-DPATCH_FEEDBACK", "--target-env=vulkan1.2",
                out/"replay.comp", "-o", spv], check=True)
subprocess.run(["spirv-val", "--target-env", "vulkan1.2", spv], check=True)

name = "surface_queries_vulkan.go"
src = (renderer/name).read_text()
src = edit(src, 'import (', 'import (\n"os"')
src += '\nvar replayEnabled=os.Getenv("SCGI_GPU_REPLAY")=="1"\n'
src += 'var replayCode=[]byte("' + ''.join(f'\\x{b:02x}' for b in spv.read_bytes()) + '")\n'
src = edit(src, 'kernel rayEffects', 'kernel, replay rayEffects')
src = edit(src, 'q.kernel.destroy(g)', 'q.replay.destroy(g)\nq.kernel.destroy(g)')
anchor = 'vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 2, &writes[0], 0, nil)'
src = edit(src, anchor+"\n\tif q.site != nil {", anchor + """
    if replayEnabled && s.settings.transport().Enabled() {
        if err := q.replay.initKernel(g, replayCode, bindings[:], 1, 32); err != nil {return err}
        writes[0].DstSet=q.replay.sets[0]
        writes[1].DstSet=q.replay.sets[0]
        """ + anchor + """
    }
    if q.site != nil {""")
overlay(name, src)

name = "surface_patches_vulkan.go"
src = (renderer/name).read_text()
# One possible receiver per signed orientation per cell per level.
src = edit(src, 'reserve := func(n int) ([]uint32, error) {', '''reserve := func(n int) ([]uint32, error) {
    logical:=n
    if replayEnabled {n+=p.volume.Levels*patches.Side*patches.Side*patches.Side*6}''')
src = edit(src, 'return patchWordsMapped(block)[:n], nil', 'return patchWordsMapped(block)[:logical], nil')
first = '\tvk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 32, unsafe.Pointer(&push[0]))\n\tvk.CmdDispatch(cmd, groups, 1, 1)\n\tif'
src = edit(src, first, '''
    if replayEnabled && p.queries!=nil && s.settings.transport().Enabled() {
        if s.stats.Sites>p.volume.Levels*patches.Side*patches.Side*patches.Side*6 {panic("replay scratch")}
        scratchLayout:=bindPatchKernel(cmd,&p.queries.replay)
        replayPush:=push
        b:=vk.MemoryBarrier{SType:vc.StructureTypeMemoryBarrier,SrcAccessMask:read|write,DstAccessMask:read|write}
        labels:=[4]string{"probe-primary","probe-material","probe-unshadowed","probe-lit"}
        for j:=range labels {
            k:=(j+replayRotation)%4
            replayPush[3]=uint32(k+1)
            vk.CmdPushConstants(cmd,scratchLayout,vk.ShaderStageFlags(vc.ShaderStageComputeBit),0,32,unsafe.Pointer(&replayPush[0]))
            t:=g.beginGPUTimingAt(cmd,labels[k],vc.PipelineStageBottomOfPipeBit)
            vk.CmdDispatch(cmd,uint32((s.stats.Sites+63)/64),1,1)
            t.end()
            vk.CmdPipelineBarrier(cmd,compute,compute,0,1,&b,0,nil,0,nil)
        }
        replayRotation=(replayRotation+1)%4
        layout=bindPatchKernel(cmd,p.queries.site)
    }
    shade:=g.beginGPUTimingAt(cmd,"gi-bounce",vc.PipelineStageBottomOfPipeBit)
''' + first.replace('\n\tif','\n\tshade.end()\n\tif'))
src = edit(src, 'vk.CmdDispatch(cmd, 6, 1, 1)', """sky:=g.beginGPUTimingAt(cmd,"gi-environment",vc.PipelineStageBottomOfPipeBit)
        vk.CmdDispatch(cmd, 6, 1, 1)
        sky.end()""")
src += '\nvar replayRotation int\n'
src = edit(src, 'push[7] = 2', 'filter:=g.beginGPUTimingAt(cmd,"gi-filter",vc.PipelineStageBottomOfPipeBit)\n push[7] = 2')
src = edit(src, '1, 1)\n\t}\n\tbarrier.SrcAccessMask', '1, 1)\n filter.end()\n\t}\n\tbarrier.SrcAccessMask')
overlay(name, src)

name = "vk_render_pass.go"
src = (renderer/name).read_text()
src = edit(src, 'timing       gpuTimingScope', 'timing, measuredOpaque gpuTimingScope')
src = edit(src, 'vk.CmdBeginRenderPass(cmd.buffer, &r.beginInfo,', '''if r.construction.Name=="opaque" {
    r.measuredOpaque=g.beginGPUTimingAt(cmd.buffer,"gi-raster",vulkan_const.PipelineStageBottomOfPipeBit)
}
vk.CmdBeginRenderPass(cmd.buffer, &r.beginInfo,''')
src = edit(src, 'vk.CmdEndRenderPass(cmd.buffer)', '''vk.CmdEndRenderPass(cmd.buffer)
r.measuredOpaque.end()
r.measuredOpaque=gpuTimingScope{}''')
overlay(name, src)
config = out/"overlay.json"
config.write_text(json.dumps({"Replace":replacements},indent=2))
subprocess.run(["go","build","-overlay="+str(config),"-o",build/"game.exe","."],
               cwd=project/"src",env=dict(os.environ,CGO_ENABLED="0"),check=True)
os.link(project/"build/game.dat",build/"game.dat")
print("Profile build",build)
