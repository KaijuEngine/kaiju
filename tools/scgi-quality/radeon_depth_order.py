"""Generate a depth phase dependency overlay on top of DepthSun."""
import json
from pathlib import Path
import subprocess
import sys


def build(base, output):
    overlay = json.loads(base.read_text(encoding='utf-8-sig'))
    output.mkdir(exist_ok=False)
    replacements = overlay['Replace']

    def edit(name, anchor, replacement):
        key = str(Path('src/rendering', name).resolve())
        code = Path(replacements.get(key, key)).read_text(encoding='utf-8-sig')
        if code.count(anchor) != 1:
            raise ValueError((name, anchor))
        path = output.resolve() / name
        path.write_bytes(subprocess.check_output(
            ['gofmt'], input=code.replace(anchor, replacement).encode()))
        replacements[key] = str(path)

    edit('vk_render_pass.go', 'info := vk.RenderPassCreateInfo{}', '''
    if r.Name == "opaque" {
        selfDependencies = append(selfDependencies, opaqueDepthDependency())
    }
    info := vk.RenderPassCreateInfo{}''')
    edit('gpu_device_drawing_vulkan.go', 'scratch.depthPhase = 2', '''
    if !relay {
        cmd := renderPass.activeSecondaryCommand().buffer
        dep := opaqueDepthDependency()
        mem := vk.MemoryBarrier{
            SType: vulkan_const.StructureTypeMemoryBarrier,
            SrcAccessMask: dep.SrcAccessMask,
            DstAccessMask: dep.DstAccessMask,
        }
        vk.CmdPipelineBarrier(cmd, dep.SrcStageMask, dep.DstStageMask,
            dep.DependencyFlags, 1, &mem, 0, nil, 0, nil)
    }
    scratch.depthPhase = 2''')
    path = Path(replacements[str(Path('src/rendering/vk_render_pass.go').resolve())])
    path.write_text(path.read_text() + """
func opaqueDepthDependency() vk.SubpassDependency {
    tests := vk.PipelineStageFlags(vulkan_const.PipelineStageEarlyFragmentTestsBit |
        vulkan_const.PipelineStageLateFragmentTestsBit)
    write := vk.AccessFlags(vulkan_const.AccessDepthStencilAttachmentWriteBit)
    return vk.SubpassDependency{
        SrcSubpass: 0, DstSubpass: 0,
        SrcStageMask: tests, DstStageMask: tests,
        SrcAccessMask: write, DstAccessMask: write | vk.AccessFlags(vulkan_const.AccessDepthStencilAttachmentReadBit),
        DependencyFlags: vk.DependencyFlags(vulkan_const.DependencyByRegionBit),
    }
}
""", encoding='utf8')
    subprocess.run(['gofmt', '-w', str(path)], check=True)
    (output / 'overlay.json').write_text(json.dumps(overlay, indent=2), encoding='utf8')


if __name__ == '__main__':
    build(*map(Path, sys.argv[1:]))
