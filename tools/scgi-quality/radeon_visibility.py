"""Generate isolated renderer overlays over the verified DepthSun baseline.

Use a fresh directory. Run from the Kaiju root and retain the game archive.
"""
from pathlib import Path
import argparse
import json
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('overlay', type=Path)
parser.add_argument('out', type=Path)
parser.add_argument('--trace', action='store_true', help='Measure same-queue spans and visibility geometry')
parser.add_argument('--keep', action='store_true', help='Conservatively retain positives for four view epochs')
parser.add_argument('--compact', action='store_true', help='Use original-order FP32 XYZ for visibility')
args = parser.parse_args()
out = args.out.resolve()
out.mkdir(parents=True)
m = json.loads(args.overlay.read_text())['Replace']


def edit(name, fn):
    key = next((k for k in m if Path(k).name == name), str(Path('src/rendering', name).resolve()))
    src = Path(m.get(key, key)).read_text(encoding='utf8')
    text = fn(src)
    if text == src:
        raise ValueError('Missing source anchor in ' + name)
    dest = out/name
    dest.write_bytes(subprocess.check_output(['gofmt'], input=text.encode()))
    m[key] = str(dest)


def trace():
    def patch(name,*pairs):
     def apply(s):
      for a,b in pairs:
       assert s.count(a)==1,(name,a)
       s=s.replace(a,b)
      return s
     edit(name,apply)
    patch('gpu_timing_vulkan.go',
     ('type RenderCPUTiming struct {','''type RenderCPUTiming struct {
        RecordAt, QueryAt, VisSubmitAt, VisWaitAt, VisDoneAt, ResultsAt, HiddenAt, DescriptorsAt, SubmitAt, PresentedAt time.Duration
        Upload, OneShotWait, OneShotSubmit time.Duration
        UploadCount, OneShots, Groups, Culled int
        VisBegin, VisEnd, MainBegin, MainEnd uint64
        TickNS float64
        ValidBits uint32'''),
     ('var first, last int64','''sample.Count=0
     sample.CPU.TickNS=t.period
     sample.CPU.ValidBits=t.validBits
     var first,last int64'''),
     ('first = min(first, start)\n\t\tlast = max(last, end)\n\t\tsample.Passes[i] = GPUPassTiming{Name: slot.names[i], Duration: ns(end - start)}','''if slot.names[i]=="visibility-probe" {
      sample.CPU.VisBegin=t.values[i*2]
      sample.CPU.VisEnd=t.values[i*2+1]
      continue
     }
     if sample.Count==0 || start<first { first=start; sample.CPU.MainBegin=t.values[i*2] }
     if sample.Count==0 || end>last { last=end; sample.CPU.MainEnd=t.values[i*2+1] }
     sample.Passes[sample.Count]=GPUPassTiming{Name:slot.names[i],Duration:ns(end-start)}
     sample.Count++'''))
    patch('material_visibility_vulkan.go',
     ('cmd := g.beginSingleTimeCommands()', '''t:=g.timing.Load()
     if t!=nil && t.active!=nil {t.active.cpu.QueryAt=t.clock.Elapsed();t.active.cpu.Groups=len(list)}
     cmd := g.beginSingleTimeCommands()'''),
     ('vk.CmdResetQueryPool(b, v.pool','''scope:=g.beginGPUTimingAt(b,"visibility-probe",vc.PipelineStageBottomOfPipeBit)
     vk.CmdResetQueryPool(b, v.pool'''),
     ('vk.CmdEndRenderPass(b)','''vk.CmdEndRenderPass(b)
     scope.end()
     if t!=nil && t.active!=nil { t.active.cpu.VisSubmitAt=t.clock.Elapsed() }'''),
     ('// endSingleTimeCommands already waited', '''if t!=nil && t.active!=nil { t.active.cpu.VisDoneAt=t.clock.Elapsed() }
     // endSingleTimeCommands already waited'''),
     ('results, missing := visibilityCounts(words)','''results, missing := visibilityCounts(words)
     if t!=nil && t.active!=nil { t.active.cpu.ResultsAt=t.clock.Elapsed() }'''),
     ('g.releaseRasterImages(keep)','''g.releaseRasterImages(keep)
     if t:=g.timing.Load(); t!=nil && t.active!=nil {t.active.cpu.HiddenAt=t.clock.Elapsed();t.active.cpu.Culled=len(hidden)}'''))
    patch('gpu_device_vulkan.go',
     ('cmd.End()\n\tbuff := cmd.buffer','''t:=g.timing.Load()
     var c *RenderCPUTiming
     var begin,wait time.Duration
     if t!=nil && t.active!=nil && t.active.cpu.RecordAt!=0 { c=&t.active.cpu; begin=t.clock.Elapsed();c.OneShots++ }
     cmd.End()
     buff := cmd.buffer'''),
     ('// A busy queue can exceed','''if c!=nil {wait=t.clock.Elapsed();c.OneShotSubmit+=wait-begin; if c.VisSubmitAt!=0 && c.VisDoneAt==0 { c.VisWaitAt=wait }}
     // A busy queue can exceed'''),
     ('if res := vk.ResetFences(vkDevice, 1, &cmd.fence);','''if c!=nil {c.OneShotWait+=t.clock.Elapsed()-wait}
     if res := vk.ResetFences(vkDevice, 1, &cmd.fence);'''),
     ('t.active.cpu = cpu','t.active.cpu = cpu\n t.active.cpu.RecordAt=t.previous'),
     ('t.active.cpu.Record = t.checkpoint()','t.active.cpu.Record = t.checkpoint()\n t.active.cpu.SubmitAt=t.previous'),
     ('t.active.cpu.Present = t.checkpoint()','t.active.cpu.Present = t.checkpoint()\n t.active.cpu.PresentedAt=t.previous'))
    patch('gpu_device_drawing_vulkan.go',('\n\tscratch.descriptors.submit(vk.Device(g.LogicalDevice.Handle))','''
     scratch.descriptors.submit(vk.Device(g.LogicalDevice.Handle))
     if renderPass.construction.Name=="opaque" { if t:=g.timing.Load();t!=nil && t.active!=nil {t.active.cpu.DescriptorsAt=t.clock.Elapsed()} }'''))
    patch('material_stream_vulkan.go',('d, err := TexturePixelsFromAsset(s.source, t.Key)','''if timer:=g.timing.Load();timer!=nil && timer.active!=nil {
      start:=timer.clock.Elapsed()
      c:=&timer.active.cpu
      c.UploadCount++
      defer func(){ c.Upload+=timer.clock.Elapsed()-start }()
     }
     d, err := TexturePixelsFromAsset(s.source, t.Key)'''))



def keep():
    def change(s):
     def sub(a,b,n=1):
      nonlocal s
      assert s.count(a)==n,a
      s=s.replace(a,b)
     sub("type visibilityDraw struct {","""type visibilityDraw struct {
      accepted bool""")
     sub("vk.CmdResetQueryPool(b, v.pool, 0, uint32(len(list)))","""var count uint32
     for _,d:=range list { if !d.accepted {count++} }
     if count!=0 { vk.CmdResetQueryPool(b, v.pool, 0, count) }
     var tested uint32""")
     sub("for i, d := range list {\n\t\t\tmesh :=", """for _, d := range list {
                if phase==1 && d.accepted {continue}
                mesh :=""")
     sub("vk.CmdBeginQuery(b, v.pool, uint32(i), 0)","vk.CmdBeginQuery(b, v.pool, tested, 0)")
     sub("vk.CmdEndQuery(b, v.pool, uint32(i))","vk.CmdEndQuery(b, v.pool, tested);tested++")
     sub("words := make([]uint32, 2*len(list))","""if count==0 {return nil,nil}
     words := make([]uint32, 2*count)""")
     sub("uint32(len(list)), uint(len(words)*4)", "count, uint(len(words)*4)")
     sub("visibilityDraw{group: group, state: state}","visibilityDraw{group: group, state: state,accepted:state.acceptVisibility(epoch)}")
     sub("for i, n := range hits {\n\t\tif !list[i].state.keepVisibility(epoch, n) {\n\t\t\thidden[list[i].group] = true\n\t\t}\n\t}","""for _,d:=range list {
            if d.accepted {
               d.state.visibilityPositive=epoch
               continue
            }
            n:=hits[0]
            hits=hits[1:]
            if n!=0 {d.state.visibilityCheck=epoch+4}
            if !d.state.keepVisibility(epoch,n) {hidden[d.group]=true}
        }""")
     sub("// Remember only the query, never the decision made using the previous query.","// Never extend the positive deadline from a skipped query or a zero.")
     return s+"""
    // Only skip work when drawing unconditionally. Still use current depth
    // from every group for all rejection decisions. A negative is never reused.
    func (s *DrawInstanceViewState) acceptVisibility(epoch uint64) bool {
     return s.visibilityPositive!=0 && s.visibilityPositive+1==epoch && epoch<s.visibilityCheck
    }
    """
    edit("draw_instance.go",lambda s:s.replace("visibilityPositive uint64","visibilityPositive,visibilityCheck uint64"))
    edit("material_visibility_vulkan.go",change)
    edit("shadow_damage_test.go",lambda s:s+"""
    func TestVisibilityDeadline(t *testing.T) {
     var v DrawInstanceViewState
     if v.acceptVisibility(1){t.Fatal("empty")}
     v.keepVisibility(1,1)
     v.visibilityCheck=5
     if v.acceptVisibility(3){t.Fatal("discontinuous")}
     for i:=uint64(2);i<5;i++ {
        if !v.acceptVisibility(i){t.Fatal(i)}
        v.visibilityPositive=i
     }
     if v.acceptVisibility(5) || !v.keepVisibility(5,0) || v.acceptVisibility(6) || v.keepVisibility(6,0){t.Fatal("expired")}
    }
    """)


def counts():

    edit('gpu_timing_vulkan.go',lambda s:s.replace("type RenderCPUTiming struct {","type RenderCPUTiming struct {\n VisCalls,VisIndices [2]uint64\n"))
    edit('material_visibility_vulkan.go',lambda s:s.replace("mesh := &d.group.Mesh.MeshId","""mesh := &d.group.Mesh.MeshId
                if t!=nil && t.active!=nil {
                    t.active.cpu.VisCalls[phase]++
                    t.active.cpu.VisIndices[phase]+=uint64(mesh.indexCount)*uint64(d.state.visibleCount)
                }"""))


def compact():
    """Append a position-only stream on static meshes, preserving item order."""
    def patch(name, *changes):
        def apply(s):
            for old, new in changes:
                if old not in s:
                    raise ValueError((name, old))
                s = s.replace(old, new)
            return s
        edit(name, apply)

    patch('render_id.vk.go', ('type MeshId struct {', '''type MeshId struct {
    visibilityOffset uintptr'''))
    patch('shadow_vertex_vulkan.go', ('type shadowLayout struct {', '''type shadowLayout struct {
    visibilityOffset uintptr'''))
    patch('gpu_device_mesh_vulkan.go',
          ('copyGPUVertices(dst[:len(vertices)], vertices)', '''copyGPUVertices(dst[:len(vertices)], vertices)
        if layout.visibilityOffset != 0 {
            // Preserve the exact converted FP32 coordinates and original
            // index order, including when the CPU uses double precision.
            xyz := unsafe.Slice((*[3]float32)(unsafe.Pointer(&data[layout.visibilityOffset])), len(vertices))
            for i := range xyz { xyz[i] = [3]float32(dst[i].Position) }
        }'''),
          ('func (b *meshUploadBatch) vertices(', '''func visibilityTail(count, suffix int) shadowLayout {
    return shadowLayout{visibilityOffset:uintptr(count+suffix)*uintptr(geometryStride),bytes:uintptr(count)*12}
}

func (b *meshUploadBatch) vertices('''))
    patch('gpu_device_mesh.go',
          ('mesh.invalidateCacheSuffix()', 'mesh.invalidateCacheSuffix()\n mesh.MeshId.visibilityOffset=0'),
          ('id.vertexBuffer, id.vertexBufferMemory, _ = g.createDynamicVertexBufferImpl', '''id.visibilityOffset=0
    id.vertexBuffer, id.vertexBufferMemory, _ = g.createDynamicVertexBufferImpl'''),
          ('id.shadow = shadowLayout{}', 'id.shadow = shadowLayout{}\n id.visibilityOffset=0'),
          ('if id.shadow.offset == 0 {', '''if id.shadow.offset==0 && g.streamMaterialImages.Load() && !mesh.dynamic && !mesh.trackDeformation && len(verts)>0 {
        tail:=visibilityTail(len(verts),len(suffix))
        id.vertexBuffer,id.vertexBufferMemory,err=uploads.upload(nil,verts,suffix,shadowStream{},tail,gpu_types.BufferUsageVertexBufferBit)
        if err==nil {id.visibilityOffset=tail.visibilityOffset}
    }
    if id.shadow.offset==0 && id.visibilityOffset==0 {'''))
    patch('material_visibility_vulkan.go',
          ('map[uint32]vk.Pipeline', 'map[[2]uint32]vk.Pipeline'),
          ('pipeline(g *GPUDevice, stride uint32)', 'pipeline(g *GPUDevice, stride, vertexStride uint32)'),
          ('v.pipelines[stride]', 'v.pipelines[[2]uint32{stride,vertexStride}]'),
          ('{Stride: uint32(geometryStride),', '{Stride: vertexStride,'),
          ('p, err := v.pipeline(g, uint32(d.state.instanceBuffer.size))', '''vertexStride:=uint32(geometryStride)
        if d.group.Mesh.MeshId.visibilityOffset!=0 { vertexStride=12 }
        p, err := v.pipeline(g, uint32(d.state.instanceBuffer.size),vertexStride)'''),
          ('offsets := [2]vk.DeviceSize{0, d.state.instanceOffset(frame)}', '''offsets := [2]vk.DeviceSize{vk.DeviceSize(mesh.visibilityOffset), d.state.instanceOffset(frame)}'''))
    edit('mesh_upload_test.go', lambda s: s + '''
func TestVisibilityPositionTail(t *testing.T) {
    verts:=make([]Vertex,3)
    verts[0].Position[1]=.25
    verts[1].Position[2]=-100
    verts[2].Position[0]=.0625
    verts[1].JointIds[3]=7
    suffix:=[]uint32{2,0}
    l:=visibilityTail(len(verts),len(suffix))
    const prefix=12
    end:=int(l.visibilityOffset+l.bytes)
    data:=bytes.Repeat([]byte{0x55},prefix+end+4)
    b:=meshUploadBatch{used:prefix,staging:&geometryBlock{mapped:data,capacity:len(data)}}
    r:=b.stage(nil,verts,suffix,shadowStream{},l)
    if unsafe.Offsetof(gpuVertex{}.Position)!=0 || int(r.Size)!=end || int(r.SrcOffset)!=prefix ||
        b.used!=prefix+end || data[prefix-1]!=0x55 || data[prefix+end]!=0x55 {t.Fatal("invalid staging region")}
    base:=data[prefix:]
    for i:=range verts {
        at:=int(l.visibilityOffset)+i*12
        if !bytes.Equal(base[at:at+12],base[i*geometryStride:i*geometryStride+12]) {t.Fatal("XYZ mismatch",i)}
    }
    for i,n:=range suffix {
        at:=(len(verts)+i)*geometryStride
        if !bytes.Equal(base[at:at+geometryStride],base[int(n)*geometryStride:int(n+1)*geometryStride]) {t.Fatal("damaged suffix",i)}
    }
    m:=new(Mesh)
    m.MeshId.visibilityOffset=l.visibilityOffset
    new(GPUDevice).vertexUploadComplete(m,verts)
    if m.MeshId.visibilityOffset!=0 {t.Fatal("stale position stream")}
}
''')
    if args.trace:
        patch('gpu_timing_vulkan.go', ('type RenderCPUTiming struct {','type RenderCPUTiming struct {\n CompactGroups,CompactIndices uint64\n'))
        patch('material_visibility_vulkan.go',('t.active.cpu.Groups = len(list)','''t.active.cpu.Groups = len(list)
            for _,d:=range list {
                id:=&d.group.Mesh.MeshId
                if id.visibilityOffset!=0 {
                    t.active.cpu.CompactGroups++
                    t.active.cpu.CompactIndices+=uint64(id.indexCount)*uint64(d.state.visibleCount)
                }
            }'''))

if args.trace:
    trace()
if args.keep:
    keep()
if args.compact:
    compact()
if args.trace:
    counts()
(out/'overlay.json').write_text(json.dumps({'Replace': m}, indent=2))
