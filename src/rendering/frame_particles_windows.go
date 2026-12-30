//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/internal/d3d12"
)

type billboardPrograms struct {
	stockVS, stockPS []byte
	modes            [4]struct{ vs, ps []byte }
}

// Every GPU sprite carries the layer's exact render mode, including any
// texture, soft-depth and crop flags. Only plain additive modes 0..3 have
// specialized shaders. Keep custom DXIL and the full input layout intact.
func (cache *billboardPrograms) specialize(p *d3d12.Program, v *vfxView) bool {
	if !p.Additive || !v.analytical || len(v.words) < vfxLayerWords {
		return false
	}
	h := (*vfxLayerHeader)(unsafe.Pointer(&v.words[0]))
	if h.analytical != 1 || h.shape < 0 || h.shape > 3 || float32(int(h.shape)) != h.shape {
		return false
	}
	if cache.stockVS == nil {
		cache.stockVS = dxil.LookupName("vfx.vert.spv")
		cache.stockPS = dxil.LookupName("vfx_additive.frag.spv")
	}
	if len(p.VS) == 0 || len(p.PS) == 0 || !bytes.Equal(p.VS, cache.stockVS) || !bytes.Equal(p.PS, cache.stockPS) {
		return false
	}
	variant := &cache.modes[int(h.shape)]
	if variant.vs == nil {
		stem := fmt.Sprintf("vfx_billboard_%d.", int(h.shape))
		variant.vs = dxil.LookupName(stem + "vert.spv")
		variant.ps = dxil.LookupName(stem + "frag.spv")
	}
	if len(variant.vs) != 0 && len(variant.ps) != 0 {
		p.VS, p.PS = variant.vs, variant.ps
		return true
	}
	return false
}

// Schedule independent layers before their draws. This keeps all indirect
// output transitions together and preserves the captured blend order.
func (b *direct3D) prepareParticles(pass *RenderPassGroup, view RenderViewFrame) error {
	queued := false
	for i := range pass.draws {
		groups := pass.draws[i].instanceGroups
		for j := range groups {
			g := &groups[j]
			if !g.gpuSprites || g.destroyed || !g.MatchesLayer(view.LayerMask()) || g.Mesh.MeshId.native == nil {
				continue
			}
			state := g.viewStates[view.Key()]
			if state == nil || state.frameData.visibleCount == 0 {
				continue
			}
			if !queued {
				b.markPass("vfx_compute")
				queued = true
			}
			if err := b.queueParticles(view, directDraw{group: g, state: state, count: state.frameData.visibleCount}); err != nil {
				return errors.Join(err, b.FlushParticles(&b.particleBatch))
			}
		}
	}
	if queued {
		return b.FlushParticles(&b.particleBatch)
	}
	return nil
}

func (b *direct3D) queueParticles(view RenderViewFrame, draw directDraw) error {
	v := draw.state.vfx
	if v == nil || v.vfxStorage == nil || draw.count <= 0 || draw.count > v.capacity {
		return errors.New("invalid D3D12 particle capture")
	}
	indices := draw.group.Mesh.MeshId.indexCount
	cache, _ := v.native.(*d3d12.Particles)
	if cache != nil && v.reuseOutput(indices) {
		return nil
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
		projection := readMat4(b.globals[mat4Size:])
		vp := matrix.Mat4Multiply(readMat4(b.globals), projection)
		if projection[10] > 0 {
			w = -w // vfx_depth.glsl: signed width selects reversed depth.
		}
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
	kernel := vfxModules[v.kernel]
	if v.kernel == vfxEvent && b.canCullSamples(view, draw) {
		w, h := b.WorldSize()
		if b.temporal.upscaling() {
			w, h = b.temporal.rasterSize()
		}
		camera := &b.particleCamera
		copy(camera.Matrices[:], b.globals)
		camera.Extent = [2]float32{float32(w), float32(h)}
		steps[0].Camera = camera
		kernel = d3d12.CulledEventModule
	}
	err := b.QueueParticles(&b.particleBatch, cache, kernel, indices, updates, steps, depth)
	clear(updates) // staging has copied the data, release references to particle tables
	if err != nil {
		return err
	}
	if f := v.flock; f != nil {
		v.flockTick, v.flockGeneration = f.lastTick, f.lastGeneration
	}
	v.initialized, v.last, v.command[0] = true, v, indices
	return nil
}

// Never use a camera-dependent result in a shared simulation. The sample
// test also relies on the stock disk discard, centered UVs and no motion pass.
func (b *direct3D) canCullSamples(view RenderViewFrame, draw directDraw) bool {
	group := draw.group
	mesh, _ := group.Mesh.MeshId.native.(*directMesh)
	if mesh == nil || !mesh.unitQuad || group.spriteMotion != nil || draw.state.vfx.refs != 1 || view.ViewMode() != RenderViewModeNormal {
		return false
	}
	mat := group.MaterialInstance
	if mat.renderPass.construction.Name != "vfx_additive" || mat.Shader == nil || mat.Shader.frameProgram == nil {
		return false
	}
	stock := mat.Shader.frameProgram
	program := d3d12.Program{VS: stock.vertex, PS: stock.fragment, Additive: true}
	return b.billboards.specialize(&program, draw.state.vfx)
}
