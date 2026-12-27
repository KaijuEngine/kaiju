"""Desktop-only diagnostic. Expand immutable prepass geometry on DepthSun."""
import json
from pathlib import Path
import subprocess
import sys


def generate(base, out):
    overlay = json.loads(base.read_text(encoding='utf-8-sig'))
    replacements = overlay['Replace']
    out.mkdir(exist_ok=False)

    def edit(name, *changes):
        key = next((k for k in replacements if Path(k).name == name),
                   str(Path('src/rendering', name).resolve()))
        code = Path(replacements.get(key, key)).read_text(encoding='utf-8-sig')
        for old, new in changes:
            if code.count(old) != 1:
                raise ValueError((name, old))
            code = code.replace(old, new)
        path = out.resolve() / name
        path.write_bytes(subprocess.check_output(['gofmt'], input=code.encode()))
        replacements[key] = str(path)

    edit('render_id.vk.go', ('type MeshId struct {',
                             'type MeshId struct {\nlinearOffset uintptr'))
    edit('gpu_device.go', ('type GPUDevice struct {', '''
    func (g *GPUDevice) LinearStats() [3]uint64 {
        return [3]uint64{g.linearDraws.Load(), g.indexedDepth.Load(), g.linearBytes.Load()}
    }
    type GPUDevice struct {
        linearDraws, indexedDepth, linearBytes atomic.Uint64'''))
    edit('gpu_device_mesh.go',
         ('mesh.invalidateCacheSuffix()', '''mesh.invalidateCacheSuffix()
             mesh.MeshId.linearOffset = 0'''),
         ('id.vertexBuffer, id.vertexBufferMemory, _ = g.createDynamicVertexBufferImpl',
          '''id.linearOffset = 0
          id.vertexBuffer, id.vertexBufferMemory, _ = g.createDynamicVertexBufferImpl'''),
         ('id.shadow = shadowLayout{}', '''id.shadow = shadowLayout{}
            id.linearOffset = 0'''),
         ('if id.shadow.offset == 0 {', '''
         // meshUploadBatch.stage copies complete converted records for a suffix.
         // Keep the existing suffix at its original offset and publish it unchanged.
         if id.shadow.offset==0 && g.streamMaterialImages.Load() && !mesh.dynamic &&
            !mesh.trackDeformation && len(verts)>0 && len(indices)>0 &&
            g.linearBytes.Load()+uint64(len(indices))*uint64(geometryStride) <= 384<<20 {
             expanded := make([]uint32,0,len(suffix)+len(indices))
             expanded = append(expanded,suffix...)
             expanded = append(expanded,indices...)
             for _,i:=range indices {if i>=vNum {panic("invalid index in linear probe")}}
             id.vertexBuffer,id.vertexBufferMemory,err=uploads.vertices(verts,expanded,shadowStream{})
             if err==nil {
                 id.linearOffset=uintptr(len(verts)+len(suffix))*uintptr(geometryStride)
                 g.linearBytes.Add(uint64(len(indices))*uint64(geometryStride))
             }
         }
         if id.shadow.offset==0 && id.linearOffset==0 {'''))
    edit('gpu_device_drawing_vulkan.go',
         ('bindMesh(vk.Buffer(meshId.vertexBuffer.Handle), vk.Buffer(meshId.indexBuffer.Handle))',
          '''if scratch.depthPhase==1 && scratch==&g.Painter.drawScratch {
                if meshId.linearOffset!=0 && pair && first==0 && count==0 {
                    scratch.buffers[0],scratch.buffers[1]=vk.Buffer(meshId.vertexBuffer.Handle),instances
                    scratch.offsets[0],scratch.offsets[1]=vk.DeviceSize(meshId.linearOffset),offset
                    vk.CmdBindVertexBuffers(cmd,0,2,&scratch.buffers[0],&scratch.offsets[0])
                    vk.CmdDraw(cmd,meshId.indexCount,uint32(state.visibleCount),0,0)
                    g.linearDraws.Add(1)
                    continue
                }
                g.indexedDepth.Add(1)
            }
            bindMesh(vk.Buffer(meshId.vertexBuffer.Handle), vk.Buffer(meshId.indexBuffer.Handle))'''))
    edit('report.go', ('type sample struct {','type sample struct {\nLinear [3]uint64'),
         ('s := sample{PrimaryDraws:', 's := sample{Linear:g.LinearStats(), PrimaryDraws:'))
    edit('mesh_upload_test.go', ('func TestMeshStagingSize(', '''
    func TestLinearDepthSuffix(t *testing.T) {
        verts:=make([]Vertex,3)
        verts[0].Position[0]=1
        verts[1].Position[1]=-2
        verts[2].Position[2]=3
        verts[2].JointIds[2]=7
        // One existing suffix vertex, then two triangles with a reused edge.
        suffix:=[]uint32{1,2,1,0,0,1,2}
        buf:=make([]byte,(len(verts)+len(suffix))*geometryStride)
        b:=meshUploadBatch{staging:&geometryBlock{mapped:buf,capacity:len(buf)}}
        b.stage(nil,verts,suffix,shadowStream{},shadowLayout{})
        for i,index:=range suffix {
            at,src:=(i+len(verts))*geometryStride,int(index)*geometryStride
            if !bytes.Equal(buf[at:at+geometryStride],buf[src:src+geometryStride]){
                t.Fatalf("record %d differs",i)
            }
        }
    }

    func TestMeshStagingSize('''))
    (out / 'overlay.json').write_text(json.dumps(overlay, indent=2), encoding='utf8')


if __name__ == '__main__':
    generate(*map(Path, sys.argv[1:]))
