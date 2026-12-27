"""Measure positive Low receiver taps, offline-only. Run from the repository root.
Inputs are bounded Low renderer A overlay, matching Studio emits and fresh output.
Keep the original archive, lights, paths, shader math and compute modules.
"""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

ap = argparse.ArgumentParser(description=__doc__)
ap.add_argument('overlay', type=Path)
ap.add_argument('emitted', type=Path)
ap.add_argument('out', type=Path)
args = ap.parse_args()
out = args.out.resolve()
out.mkdir()
overlay = json.loads(args.overlay.read_text())
mapping = overlay['Replace']
root = Path('src/rendering').resolve()
inc = Path('src/editor/editor_embedded_content/editor_content/renderer/src')


def replace(src, old, new):
    if src.count(old) != 1:
        raise ValueError(old)
    return src.replace(old, new)


def edit(name, callback):
    [file] = [Path(i) for i in mapping if Path(i).name == name] or [root / name]
    code = callback(Path(mapping.get(str(file), file)).read_text())
    dest = out / name
    dest.write_bytes(subprocess.check_output(['gofmt'], input=code.encode()))
    mapping[str(file)] = str(dest)


def compile_frag(src, label, path):
    spv = path / (label + '.spv')
    subprocess.run(['glslc', '-O', '-I', path, '-fshader-stage=fragment',
                    '-o', spv, '-'], input=src.encode(), check=True)
    subprocess.run(['spirv-val', '--target-env', 'vulkan1.0', spv], check=True)
    return spv.read_bytes()


def array(data):
    return '{' + ','.join(map(str, data)) + '}'


# One record per surviving alpha test, before fixed-function depth rejection.
# A value of zero in the four packed pairs means no valid tap.
# All records include depth, even when no level covers the pixel.
for f in inc.glob('*.glsl'):
    (out / f.name).write_bytes(f.read_bytes())
s = (inc / 'surface_gi.glsl').read_text()
s = replace(s, 'vec4 giReconstruct(', '''
uvec4 demand = uvec4(0);
vec4 giReconstruct(''')
s = replace(s, 'light+=vec4(giVector(a+6),1.)*(w.x*w.y*w.z);', '''
        if(w.x*w.y*w.z>0.) demand[j/2] |= id << (16*(j%2));
        light+=vec4(giVector(a+6),1.)*(w.x*w.y*w.z);''')
(out / 'surface_gi.glsl').write_text(s)
emit = '''
    if (surfaceGI.words.length()>4 && surfaceGI.words[2]==0x53475032u) {
        uint base=uint(surfaceGI.words.length())-1u-7u*16777216u;
        uint index=atomicAdd(surfaceGI.words[base],1u);
        if(index<16777216u) {
            uint off=base+1u+index*7u;
            surfaceGI.words[off]=uint(gl_FragCoord.x)+1920u*uint(gl_FragCoord.y);
            surfaceGI.words[off+1u]=floatBitsToUint(gl_FragCoord.z);
            for(int i=0; i<4; i++) surfaceGI.words[off+2u+i]=demand[i];
            surfaceGI.words[off+6u]=floatBitsToUint(probeBounced);
        }
    }
'''
shade = (inc / 'pbr_shade.glsl').read_text()
shade = replace(shade, 'ambient += bounced;', '''
        probeBounced=dot(bounced,vec3(.2126,.7152,.0722));
        ambient += bounced;''')
(out / 'pbr_shade.glsl').write_text(shade)
original, measured = [], []
for name in ('opaque', 'masked'):
    src = (args.emitted / (name + '-primary.frag')).read_text()
    key = hashlib.sha256((args.emitted / (name + '.spv')).read_bytes()).digest()
    # Compare against the unmodified include set, not the probe copy.
    spv = out / (name + '-reference.spv')
    subprocess.run(['glslc', '-O', '-I', inc, '-fshader-stage=fragment',
                    '-o', spv, '-'], input=src.encode(), check=True)
    original.append(array(key) + ':' + array(spv.read_bytes()))
    src = replace(src, '#define FRAGMENT_SHADER', '#define FRAGMENT_SHADER\n#define KAIJU_INCIDENT_WRITER')
    src = replace(src, '#include "pbr_shade.glsl"', 'float probeBounced=0.;\n#include "pbr_shade.glsl"\n' + emit)
    measured.append(array(key) + ':' + array(compile_frag(src, name, out)))


def fragment(code):
    head, old = code.split('var firstDirectional = map[[32]byte][]byte')
    if any(pair not in ''.join(old.split()) for pair in original):
        raise ValueError('Unmatched reference SPIR-V')
    return head + 'var firstDirectional = map[[32]byte][]byte{' + ','.join(measured) + '}\n'


edit('gpu_device_shader_vulkan.go', fragment)
edit('gpu_logical_device_vulkan.go', lambda code: replace(code,
     'if surfaceRequestStores && physicalDevice.Features.FragmentStoresAndAtomics {',
     'if !physicalDevice.Features.FragmentStoresAndAtomics {panic("need fragment stores")}; {'))


def save_frames(code):
    return replace(code, 'if i >= 0 || digest == reference[run.Mode][i] {', 'if false {')


original_mapping = json.loads(args.overlay.read_text())['Replace']
edit('report.go', save_frames)
reference = original_mapping.copy()
for key in mapping:
    if Path(key).name == 'report.go':
        dst = out / 'control.go'
        dst.write_bytes(Path(mapping[key]).read_bytes())
        reference[key] = str(dst)
(out / 'control.json').write_text(json.dumps({'Replace':reference},indent=2))
edit('report.go', lambda code: replace(code, 'n++\n\t\tstats := v.SurfaceGIStats()',
     '''n++
        rendering.DumpDemand(g, run.Output, n-warmup-1, frames, f.PrimaryCamera.View(), f.PrimaryCamera.Projection())
        stats := v.SurfaceGIStats()'''))


def patch(code):
    code = replace(code, 'import (', 'import (\n "kaijuengine.com/matrix"\n "fmt"\n "os"\n "path/filepath"\n "encoding/binary"')
    code = replace(code, 'reserve := func(n int) ([]uint32, error) {',
                   'reserve := func(n int) ([]uint32, error) {\n n+=probeExtra')
    code = replace(code, 'return patchWordsMapped(block)[:n], nil',
                   'patchWordsMapped(block)[block.capacity/4-probeExtra]=0;return patchWordsMapped(block)[:n-probeExtra:n-probeExtra], nil')
    # The format packs two 16-bit site IDs per word. Never let an
    # incompatible replay submit the fixed-size ray log to the GPU.
    code = replace(code, 'size := len(grid.Words) * 4', '''if grid.Words[1] > 65535 || grid.Words[1] == 0 ||
        !boundedPatchStorage || s.settings.Directions != 2 || s.settings.Cascades != 4 ||
        s.settings.transport().Enabled() || s.settings.HardwareQueries {
        panic("require bounded Low with at most 65535 active sites")
    }
    size := len(grid.Words) * 4''')
    code = replace(code, 'timer := g.beginGPUTiming(cmd, "surface-patches")',
                   'probeState=s;timer := g.beginGPUTiming(cmd, "surface-patches")')
    code = replace(code, 'allocate := newGeometryBlock', '''allocate := func(g *GPUDevice,n int,usage gpu_types.BufferUsageFlags)*geometryBlock{
        return allocateGeometryBlock(g,n,usage,gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit|gpu_types.MemoryPropertyHostCachedBit)
    }''')
    return code + r'''
const probeExtra=1+7*16777216
var probeState *surfaceGPU
var probeDepth [1920*1080]uint32

func DumpDemand(g *GPUDevice, dir string, i, frames int, view, projection matrix.Mat4) {
    if probeState==nil {
        if i>=0 && i<frames { panic("missing state") }
        return
    }
    s:=probeState
    probeState=nil
    if err:=vk.Error(vk.DeviceWaitIdle(vk.Device(g.LogicalDevice.Handle)));err!=nil{panic(err)}
    w:=patchWordsMapped(s.slots[0].block)
    buf:=w[len(w)-probeExtra:]
    n:=int(buf[0])
    buf[0]=0
    if i<0 || i>=frames {return}
    if n==0 || n>16777216 || w[1]>65535 || w[14]!=0 || w[13]!=0 || int(w[1])!=len(s.patches.history.Sites) {panic(fmt.Sprint("unsupported probe ",n,w[:24]))}
    clear(probeDepth[:])
    rows:=buf[1:1+n*7]
    for j:=0;j<len(rows);j+=7{
        z:=rows[j+1]+1
        at:=rows[j]
        if probeDepth[at]==0 || z<probeDepth[at]{probeDepth[at]=z}
    }
    var header [10]uint32
    header[0],header[1],header[2]=w[1],uint32(n),uint32(i)
    // level, positive taps, nearest taps including ties, age, nearest lit taps
    counts:=make([][5]uint32,w[1])
    for id,k:=range s.patches.history.Sites{
        counts[id][0]=k.Level
        counts[id][3]=w[int(w[19])+10*id+9]
    }
    for j:=0;j<len(rows);j+=7{
        nearest:=probeDepth[rows[j]]==rows[j+1]+1
        lit:=rows[j+6]>0 && rows[j+6]<0x7f800000
        used:=false
        for k:=0;k<8;k++{
            id:=(rows[j+2+k/2]>>(16*(k%2)))&65535
            if id==0 {continue}
            used=true
            c:=&counts[id-1]
            c[1]++
            if nearest {
                c[2]++
                if lit { c[4]++ }
            }
        }
        if nearest {
            header[3]++
            if used {header[4]++}
            if lit {header[5]++}
        }
    }
    for _,z:=range probeDepth {if z!=0{header[6]++}}
    copy(header[7:],w[4:7])
    f,e:=os.Create(filepath.Join(dir,fmt.Sprintf("%03d.bin",i)));if e!=nil{panic(e)}
    for _,v:=range []any{header,view,projection,counts,w[int(w[19]):int(w[19])+10*len(counts)]} {
        if err:=binary.Write(f,binary.LittleEndian,v);err!=nil{panic(err)}
    }
    if err:=f.Close();err!=nil{panic(err)}
}
'''


edit('surface_patches_vulkan.go', patch)
(out / 'probe.json').write_text(json.dumps(overlay, indent=2))


# Second replay. Keep the original fragments and record the two bounce
# hit positions, returned radiance and shadow traversals for each site.
mapping.clear()
mapping.update(original_mapping)
directory = root / 'gi/patches'
shader = (directory / 'bounce.comp').read_text()
args_glsl = ['glslc', '-O', '-DPATCH_PREFETCH', '-DPATCH_PAIR', '--target-env=vulkan1.0',
             '-fshader-stage=compute', '-o', out / 'bounce.spv', '-']


def compute(src):
    subprocess.run(args_glsl, input=src.encode(), check=True)
    subprocess.run(['spirv-val', '--target-env', 'vulkan1.0', out / 'bounce.spv'], check=True)
    return (out / 'bounce.spv').read_bytes()


if compute(shader) != (directory / 'bounce_pair.spv').read_bytes():
    raise ValueError('Pair shader drift')
shader = replace(shader, 'const uint miss=0xffffffffu;', '''
const uint miss=0xffffffffu;
uint shadowCount=0;
uint hitID=miss;
vec3 hitPos=vec3(0);
''')
shader = replace(shader, 'uint node=data[16], winner=miss;',
                 'if(shadow) shadowCount++;\n    uint node=data[16], winner=miss;')
shader = replace(shader, 'uint id=traceScene(origin,direction,distance,false,bary);', '''
    uint id=traceScene(origin,direction,distance,false,bary);
    hitID=id;
    if(id!=miss) hitPos=origin+distance*direction;
''')
shader = replace(shader, 'results[gl_LocalInvocationIndex]=bounce(origin,d);', '''
        vec3 rad=bounce(origin,d);
        results[gl_LocalInvocationIndex]=rad;
        uint dest=uint(data.length())-1048576u+8u*gl_GlobalInvocationID.x;
        data[dest]=hitID;
        data[dest+1u]=shadowCount;
        for(int j=0;j<3;j++) {
            data[dest+2u+j]=floatBitsToUint(hitPos[j]);
            data[dest+5u+j]=floatBitsToUint(rad[j]);
        }
''')
module = compute(shader)


def donors(code):
    instrumented = patch(code).split('const probeExtra=')[0]
    instrumented = replace(instrumented, 'shader = patches.PairShader',
                           'shader = []byte' + array(module))
    return instrumented + '''
const probeExtra=1048576
var probeState *surfaceGPU

func DumpDemand(g *GPUDevice, dir string, i, frames int, view, projection matrix.Mat4) {
    if i<0 || i>=frames {return}
    s:=probeState
    probeState=nil
    if err:=vk.Error(vk.DeviceWaitIdle(vk.Device(g.LogicalDevice.Handle)));err!=nil{panic(err)}
    w:=patchWordsMapped(s.slots[0].block)
    n:=int(w[1])
    if n<=0 || n>65535 || s.stats.PatchSiteGroups==0 {panic("invalid pair count")}
    off:=len(w)-probeExtra
    f,e:=os.Create(filepath.Join(dir,fmt.Sprintf("%03d.rays",i)));if e!=nil{panic(e)}
    for _,v:=range []any{view,projection,w[int(w[19]):int(w[19])+10*n],w[off:off+16*n]} {
        if err:=binary.Write(f,binary.LittleEndian,v);err!=nil{panic(err)}
    }
    if err:=f.Close();err!=nil{panic(err)}
}
'''


def observe(code):
    return replace(code, 'n++\n\t\tstats := v.SurfaceGIStats()',
                   '''n++
        rendering.DumpDemand(g, run.Output, n-warmup-1, frames, f.PrimaryCamera.View(), f.PrimaryCamera.Projection())
        stats := v.SurfaceGIStats()''')


def donor_file(name, callback):
    source = next(key for key in mapping if Path(key).name == name)
    dest = out / ('donor_' + name)
    code = callback(Path(mapping[source]).read_text())
    dest.write_bytes(subprocess.check_output(['gofmt'], input=code.encode()))
    mapping[source] = str(dest)


donor_file('surface_patches_vulkan.go', donors)
donor_file('report.go', observe)
(out / 'donor.json').write_text(json.dumps(overlay, indent=2))
