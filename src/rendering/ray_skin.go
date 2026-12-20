package rendering

import (
	"bytes"
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Poses are shared only by passes using the same live skeleton. Captured
// matrices never alias gameplay memory. The acceleration cache retains a
// pose until the last GPU slot referencing it has retired.
type rayPose struct {
	world    []matrix.Mat4
	revision uint64
	used     bool
}

// Compare the CPU pose before packing it. A paused skeleton otherwise
// requires sixteen floating-point comparisons for every joint every frame.
func rayPaletteBytes(world []matrix.Mat4) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(world))), len(world)*int(unsafe.Sizeof(matrix.Mat4{})))
}

func (s *rayScene) capturePose(skin *SkinnedShaderDataHeader) *rayPose {
	if s.poses == nil {
		s.poses = make(map[*SkinnedShaderDataHeader]*rayPose)
	}
	p := s.poses[skin]
	if p == nil {
		p = new(rayPose)
		s.poses[skin] = p
	}
	if !p.used {
		// An off-camera caster may have skipped its raster upload.
		skin.SkinUpdateNamedData()
		if !bytes.Equal(rayPaletteBytes(p.world), rayPaletteBytes(skin.jointTransforms)) {
			p.world = append(p.world[:0], skin.jointTransforms...)
			p.revision++
		}
		p.used = true
	}
	return p
}

func (s *rayScene) retirePoses() {
	for skin, p := range s.poses {
		if !p.used {
			delete(s.poses, skin)
		}
		p.used = false
	}
}

const raySkinShader = "ray_skin.comp.spv"

// Device addresses are already enabled for ray queries. Push them as pairs
// of 32-bit words so the kernel doesn't require shaderInt64 or a descriptor
// allocation per animated instance.
type raySkinPush struct {
	vertices, palette               vk.DeviceAddress
	count, stride, ids, paletteSize uint32
}

func (s *rayAccel) prepareSkin(g *GPUDevice, f *rayFrame) error {
	var joints int
	var skinned bool
	for i := range s.pending {
		b := &s.pending[i]
		if b.pose == nil {
			continue
		}
		if (b.mesh.vertexCount-1)/64 >= g.PhysicalDevice.Properties.Limits.MaxComputeWorkGroupCount[0] ||
			b.vertexBytes()/4 > 1<<32-1 || uint64(len(b.pose.world)) > 1<<32-1 {
			return errors.New("ray skinning exceeds compute limits")
		}
		skinned = true
		joints += len(b.pose.world)
	}
	if !skinned {
		return nil
	}
	if s.skin == nil {
		if g.Painter.caches == nil {
			return errors.New("no ray skinning shaders")
		}
		shader := newBuiltinComputeShader(raySkinShader)
		if err := g.CreateShader(shader, g.Painter.caches.AssetDatabase()); err != nil {
			g.releaseShaderHandle(shader.RenderId)
			return err
		}
		s.skin = shader
	}
	// A zero-length palette is valid. Invalid joints use the identity,
	// including the case where no bones have been bound yet.
	const stride = vk.DeviceSize(mat4Size)
	if err := f.palette.ensure(g, vk.DeviceSize(max(1, joints))*stride, rayScratchUsage, true); err != nil {
		return err
	}
	dst := unsafe.Slice((*gpuMat4)(f.palette.mapped), joints)
	offset := 0
	for i := range s.pending {
		b := &s.pending[i]
		if b.pose == nil {
			continue
		}
		b.push = raySkinPush{
			vertices: f.staging.address, palette: f.palette.address + uint64(offset)*uint64(stride),
			count: b.mesh.vertexCount, stride: uint32(rayVertexSize / 4),
			ids: uint32(unsafe.Offsetof(gpuVertex{}.JointIds) / 4), paletteSize: uint32(len(b.pose.world)),
		}
		offset += packMatrices(dst[offset:], b.pose.world)
	}
	return nil
}

func (b *rayBuild) skinVertices(cmd vk.CommandBuffer, shader *Shader) {
	id := &shader.RenderId
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdPushConstants(cmd, vk.PipelineLayout(id.pipelineLayout.Handle), vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, uint32(unsafe.Sizeof(b.push)), unsafe.Pointer(&b.push))
	vk.CmdDispatch(cmd, (b.push.count-1)/64+1, 1, 1)
}
