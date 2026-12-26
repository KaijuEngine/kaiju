"""Log Vulkan buffer binding decisions for the packed surface cache in a separate player."""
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
for name, anchor, probe in (
    ("gpu_device_vulkan.go", "return buffer, bufferMemory, nil\n}\n\nfunc (g *GPUDevice) destroyBufferImpl", r'''
    if usage==patchUsage {
        var props vk.PhysicalDeviceMemoryProperties
        vk.GetPhysicalDeviceMemoryProperties(vk.PhysicalDevice(g.PhysicalDevice.handle),&props)
        actual:=props.MemoryTypes[memType]
        fmt.Fprintf(os.Stderr,"SCGI_BOUND handle=%p size=%d requirement=%d bits=%#x type=%d heap=%d flags=%#x localCandidate=%d\n",
            buffer.Handle,size,memRequirements.Size,memRequirements.MemoryTypeBits,memType,actual.HeapIndex,actual.PropertyFlags,
            g.PhysicalDevice.FindMemoryType(memRequirements.MemoryTypeBits,properties|gpu_types.MemoryPropertyDeviceLocalBit))
    }
    '''),
    ("surface_patches_vulkan.go", "s.slots[0].block = block\n\t\t\treturn patchWordsMapped", r'''
    fmt.Fprintf(os.Stderr,"SCGI_SNAPSHOT handle=%p size=%d logical=%d\n", block.buffer.Handle,block.capacity,n*4)
    '''),
):
    src = renderer/name
    text = src.read_text()
    imports = [f'"{package}"' for package in ['os','fmt'] if f'"{package}"' not in text]
    text = text.replace("import (","import (\n"+"\n".join(imports),1)
    if text.count(anchor)!=1:
        raise RuntimeError("expected one anchor "+anchor)
    path = out/name
    path.write_text(text.replace(anchor,probe+anchor))
    subprocess.run(["gofmt","-w",path],check=True)
    replacements[str(src)] = str(path)
config = out/"overlay.json"
config.write_text(json.dumps({"Replace":replacements},indent=2))
subprocess.run(["go","build","-overlay="+str(config),"-o",build/"game.exe","."],
               cwd=project/"src",env=dict(os.environ,CGO_ENABLED="0"),check=True)
os.link(project/"build/game.dat",build/"game.dat")
print("Memory diagnostics",build)
