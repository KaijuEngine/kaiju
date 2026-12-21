//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
)

func (b *direct3D) drawParticles(draw directDraw, p *d3d12.Program, bindings d3d12.Bindings, mesh *directMesh) error {
	v := draw.state.vfx
	if v == nil || v.vfxStorage == nil || draw.count <= 0 || draw.count > v.capacity {
		return errors.New("invalid D3D12 particle capture")
	}
	indices := draw.group.Mesh.MeshId.indexCount
	cache, _ := v.native.(*d3d12.Particles)
	if cache != nil && v.reuseOutput(indices) {
		return b.DrawParticles(p, mesh.Mesh, cache, uint32(spriteStride), bindings)
	}
	var depth *d3d12.Texture
	if v.kernel == vfxDepth {
		var err error
		depth, err = b.SceneInput(true)
		if err != nil {
			return err
		}
		w, h := depth.Dimensions()
		if b.temporal.upscaling() {
			w, h = b.temporal.rasterSize()
		}
		vp := matrix.Mat4Multiply(readMat4(b.globals), readMat4(b.globals[mat4Size:]))
		header := (*vfxLayerHeader)(unsafe.Pointer(&v.words[0]))
		for i := range 8 {
			header.curve[7+i].Reserved = [2]float32{float32(vp[2*i]), float32(vp[2*i+1])}
		}
		header.curve[15].Reserved = [2]float32{float32(w), float32(h)}
	}
	if cache == nil {
		inputWords := cap(v.words) + vfxPointWords(len(v.points)) + len(v.schedule)
		var err error
		cache, err = b.NewParticles(inputWords*4, vfxOutputBytes(v.capacity), v.stateSlots*vfxStateStride, len(v.schedule) > 0)
		if err != nil {
			return err
		}
		v.native = cache
	}
	updates := b.particleUpdates[:0]
	v.tableUpdates(func(offset int, words []uint32) {
		updates = append(updates, d3d12.ParticleUpdate{Offset: offset, Words: words})
	})
	v.groups = vfxDispatchGroups(draw.count)
	steps := b.particleSteps[:0]
	switch {
	case v.batch != nil:
		steps = append(steps, d3d12.ParticleStep{X: v.batch.x, Y: v.batch.y})
	case v.kernel.pushed():
		if f := v.flock; f != nil {
			f.lastTick, f.lastGeneration = v.flockTick, v.flockGeneration
		}
		v.proceduralPasses(func(groups, control uint32) {
			steps = append(steps, d3d12.ParticleStep{X: groups, Y: 1, Control: control})
		})
	default:
		steps = append(steps, d3d12.ParticleStep{X: v.groups, Y: 1})
	}
	b.particleSteps, b.particleUpdates = steps, updates
	err := b.SimulateParticles(cache, vfxModules[v.kernel], indices, updates, steps, depth)
	clear(updates) // staging has copied the data, release references to particle tables
	if err != nil {
		return err
	}
	if f := v.flock; f != nil {
		v.flockTick, v.flockGeneration = f.lastTick, f.lastGeneration
	}
	v.initialized, v.last, v.command[0] = true, v, indices
	return b.DrawParticles(p, mesh.Mesh, cache, uint32(spriteStride), bindings)
}
