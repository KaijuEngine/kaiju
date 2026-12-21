//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
)

// Cinematic and motion variants share the same sprite stream, material
// textures and opaque depth snapshot. Replay the existing indirect command
// for GPU particles so simulation only advances once for this view.
type directSpriteMotion struct {
	shader    *Shader
	mesh      *d3d12.Mesh
	particles *d3d12.Particles
	instances []byte
	textures  [4]*d3d12.Texture
	depth     [1]*d3d12.Texture
	surface   *VFXSurface
}

func (b *direct3D) captureSpriteMotion(draw directDraw, mesh *directMesh, bindings d3d12.Bindings, instances []byte) {
	m := directSpriteMotion{shader: draw.group.spriteMotion.Shader, mesh: mesh.Mesh, instances: instances, surface: draw.group.spriteSurface}
	// Snapshot the two arrays declared by vfx_motion.frag. The next draw
	// may reuse the descriptor scratch space before this pass runs.
	copy(m.textures[:], bindings.Textures[1])
	copy(m.depth[:], bindings.Textures[2])
	if draw.state.litSurface != nil {
		m.surface = draw.state.litSurface
	}
	if draw.group.gpuSprites {
		m.particles, _ = draw.state.vfx.native.(*d3d12.Particles)
	}
	b.spriteMotion = append(b.spriteMotion, m)
}

func (b *direct3D) drawSpriteMotion(t *gpuTemporal) error {
	if err := b.BeginParticleMotion(); err != nil {
		return err
	}
	defer b.EndParticleMotion()
	var push [128]byte
	for i := range b.spriteMotion {
		m := &b.spriteMotion[i]
		if m.shader == nil || m.shader.frameProgram == nil {
			return errors.New("missing D3D12 VFX motion shader")
		}
		t.motion.push.VFXSurface = *m.surface
		vfxMotionLayout.pack(unsafe.Pointer(&push[0]), unsafe.Pointer(&t.motion.push))
		bindings := d3d12.Bindings{Globals: b.globals, Push: push[:], Textures: map[uint32][]*d3d12.Texture{1: m.textures[:], 2: m.depth[:]}}
		shader := m.shader.frameProgram
		p := d3d12.Program{VS: shader.vertex, PS: shader.fragment, Inputs: shader.inputs, Motion: true, Additive: true, Cull: true, FrontCCW: true}
		if m.particles != nil {
			if err := b.DrawParticles(&p, m.mesh, m.particles, uint32(spriteStride), bindings); err != nil {
				return err
			}
		} else if err := b.DrawProgram(&p, m.mesh, m.instances, uint32(spriteStride), bindings); err != nil {
			return err
		}
	}
	return nil
}
