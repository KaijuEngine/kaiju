//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
)

func (b *direct3D) beginScene() error {
	clear(b.spriteMotion)
	b.spriteMotion = b.spriteMotion[:0]
	if err := b.BeginWorld(); err != nil {
		return err
	}
	if b.temporal.upscaling() {
		b.RasterSize(b.temporal.rasterSize())
	}
	return nil
}

func (b *direct3D) prepareRigidMotion(g *GPUDevice, state *globalUniformBufferSet) error {
	t := state.temporal
	if t == nil || !t.active || t.recorded || t.rigidPrepared {
		return nil
	}
	t.rigidPrepared = true
	if t.push.valid == 0 || !t.rigid.hasChanges() {
		return nil
	}
	if t.rigid.custom.invalid {
		t.push.valid = 0
		return nil
	}
	u := (*GlobalShaderData)(state.mapped[0])
	if len(t.rigid.draws)+len(t.rigid.skin.draws)+len(t.rigid.custom.draws) > 0 {
		if err := b.recordMotion(g, t, u); err != nil {
			return err
		}
	}
	t.push.valid |= 1
	if u.SceneSky[3] > 0 {
		u.SceneSky[3] = 2
	}
	return nil
}

func (b *direct3D) finishScene(g *GPUDevice, state *globalUniformBufferSet, shadows [MaxCascades]*d3d12.Texture) error {
	t := state.temporal
	if t != nil && t.active && !t.recorded {
		if b.rays.active {
			b.markPass("rigid_motion")
		} else if len(b.spriteMotion) == 0 {
			b.markPass("temporal")
		}
		if err := b.ResolveOIT(); err != nil {
			return errors.Join(err, b.EndWorld(b.globals))
		}
		if b.MotionFlags()&16 != 0 {
			// Stationary display history also tracks the presence of glass.
			t.backendReveal = true
		}
		u := (*GlobalShaderData)(state.mapped[0])
		if err := b.prepareRigidMotion(g, state); err != nil {
			return errors.Join(err, b.EndWorld(b.globals))
		}
		if t.push.valid != 0 && len(b.spriteMotion) > 0 {
			b.markPass("vfx_motion")
			if err := b.drawSpriteMotion(t); err != nil {
				return errors.Join(err, b.EndWorld(b.globals))
			}
		}
		if !b.rays.active && len(b.spriteMotion) > 0 {
			b.markPass("temporal")
		}
		if t.upscaling() {
			u.ScreenSize = matrix.Vec2{matrix.Float(t.width), matrix.Float(t.height)}
		}
		viewportUniformLayout.pack(unsafe.Pointer(&b.globals[0]), state.mapped[0])
	}
	if b.rays.active {
		if err := b.rays.resolve(b, g, state); err != nil {
			return errors.Join(err, b.EndWorld(b.globals))
		}
	}
	return b.endWorld(g, state, shadows)
}

func (b *direct3D) drawMotionBatch(mat *Material, mesh *Mesh, data []byte, stride uint32, bindings d3d12.Bindings) error {
	if mat == nil || mat.Shader == nil || mat.Shader.frameProgram == nil {
		return errors.New("missing D3D12 motion shader")
	}
	m, ok := mesh.MeshId.native.(*directMesh)
	if !ok {
		return errors.New("missing D3D12 motion mesh")
	}
	shader := mat.Shader
	inputs := shader.frameProgram.inputs
	p := d3d12.Program{VS: shader.frameProgram.vertex, PS: shader.frameProgram.fragment, Inputs: inputs, Motion: true}
	return b.DrawProgram(&p, m.Mesh, data, stride, bindings)
}

func (b *direct3D) recordMotion(g *GPUDevice, t *gpuTemporal, u *GlobalShaderData) error {
	if err := b.BeginMotion(); err != nil {
		return err
	}
	defer b.EndMotion()
	load := func(name string) (*Material, error) {
		caches := g.Painter.caches
		mat, err := caches.MaterialCache().Material(name)
		if err != nil {
			return nil, fmt.Errorf("motion material %s: %w", name, err)
		}
		if mat.Shader != nil && mat.Shader.frameProgram == nil {
			caches.ShaderCache().CreatePending()
		}
		return mat, nil
	}
	push := [2]gpuMat4{packMat4(u.View), packMat4(u.Projection)}
	bind := d3d12.Bindings{Push: unsafe.Slice((*byte)(unsafe.Pointer(&push)), unsafe.Sizeof(push))}
	if draws := t.rigid.draws; len(draws) > 0 {
		mat, err := load("rigid_motion.material")
		if err != nil {
			return err
		}
		instances := make([]rigidMotionInstance, len(draws))
		for i, d := range draws {
			instances[i].model = packMat4(d.current)
			if !d.fresh {
				instances[i].previousMVP = packMat4(matrix.Mat4Multiply(d.previous, t.push.previous))
			}
		}
		const stride = uint32(unsafe.Sizeof(rigidMotionInstance{}))
		for i := 0; i < len(draws); {
			end := i + 1
			for end < len(draws) && draws[end].mesh == draws[i].mesh {
				end++
			}
			data := unsafe.Slice((*byte)(unsafe.Pointer(&instances[i])), (end-i)*int(stride))
			if err := b.drawMotionBatch(mat, draws[i].mesh, data, stride, bind); err != nil {
				return err
			}
			i = end
		}
	}
	if draws := t.rigid.skin.draws; len(draws) > 0 {
		mat, err := load("skinned_motion.material")
		if err != nil {
			return err
		}
		// SV_InstanceID starts at zero. Each mesh's headers and palettes
		// share the same offset convention as the Vulkan motion shader.
		for i := 0; i < len(draws); {
			end := i + 1
			for end < len(draws) && draws[end].mesh == draws[i].mesh {
				end++
			}
			size := skinnedMotionSize(draws[i:end], t.rigid.deform.count, 1<<30)
			if size == 0 {
				return errors.New("D3D12 skin motion exceeds the storage buffer limit")
			}
			data := make([]byte, size)
			packSkinnedMotion(data, draws[i:end], t.push.previous, &t.rigid.deform)
			bind.Buffers = map[uint32][]byte{jointBinding: data}
			at := (end - i) * jointHeaderSize
			if err := b.drawMotionBatch(mat, draws[i].mesh, data[at:at+(end-i)*mat4Size], uint32(mat4Size), bind); err != nil {
				return err
			}
			i = end
		}
	}
	if len(t.rigid.custom.batches) > 0 {
		return b.drawCustomMotion(g, t, u)
	}
	return nil
}
