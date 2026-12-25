// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"kaijuengine.com/matrix"
)

// Each D16 cube costs 3 MiB before driver alignment. The depth bias in
// kaiju.glsl uses this resolution. All faces share the same caster stream.
const pointShadowSize = 512

// MaxPointShadowMaps is the simultaneous cube budget shared by all view lights.
const MaxPointShadowMaps = 2

// PointShadowStats reports actual complete cube maps for this view.
type PointShadowStats struct {
	Published, Faces, Overflow, Invalid int
	Bytes                               uint64
	Fallback                            string
}

type pointShadowView struct {
	cubes   [MaxPointShadowMaps]pointShadowCube
	sampled [MaxPointShadowMaps]TextureId
	plan    pointShadowPlan
}

// SetPointShadows opts into cube depth passes for shadow-casting point
// lights. Requires matching native and compiled material depth shaders.
// The ordinary directional cascades retain their own cache and light index.
func (v *RenderView) SetPointShadows(on bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.pointShadows != on {
		v.options.pointShadows = on
		v.options.temporalRevision++
		v.pointStats = PointShadowStats{}
	}
}

func (v *RenderView) PointShadowStats() PointShadowStats {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.pointStats
}

func (g *GPUDevice) releasePointShadows(state *globalUniformBufferSet, deferred bool) {
	p := state.points
	if p == nil {
		return
	}
	state.points = nil
	destroy := func() {
		for i := range p.cubes {
			p.cubes[i].destroy(g)
		}
	}
	if deferred {
		g.afterGraphicsReaders(destroy)
	} else {
		destroy()
	}
}

// Reflect the world about the light before projection. This retains the
// front-face convention of the existing depth pipelines. The cube lookup
// applies the same Y reflection to the incoming direction.
func (s *pointShadowSlot) casterMatrices(y matrix.Float) [cubeMapSides]matrix.Mat4 {
	out := s.matrix
	for i := range out {
		m := &out[i]
		for col := range 4 {
			m[12+col] += 2 * y * m[4+col]
			m[4+col] = -m[4+col]
		}
	}
	return out
}

// An older caster expects CascadeIndex to be an array index. Never
// send an encoded selector to that shader, even if its byte count matches.
func pointShadowShader(data *ShaderDataCompiled) bool {
	stage := data.SelectLayout("Vertex")
	if stage == nil || stage.PushConstant == nil {
		return false
	}
	b := stage.PushConstant
	// Optimized Studio binaries strip names. The old signed integer
	// only accepted cascades. New depth programs use a uint32 selector.
	if b.Type == nil || len(b.Type.Members) != 1 || b.Start != 0 || b.End != 4 || b.Unresolved {
		return false
	}
	m := b.Type.Members[0]
	return m.Type != nil && m.Type.Kind == "uint" && m.Type.Width == 32 && m.Offset != nil && *m.Offset == 0
}

func (d *Drawings) drawPointShadows(g *GPUDevice, state *globalUniformBufferSet, view RenderViewFrame, lights LightsForRender) {
	if !view.Options.pointShadows || view.Key() == nil || view.Options.UIIsolation {
		g.releasePointShadows(state, true)
		return
	}
	var stats PointShadowStats
	defer func() {
		v := view.Key()
		v.mutex.Lock()
		if v.options.pointShadows {
			v.pointStats = stats
		}
		v.mutex.Unlock()
	}()
	if state.points == nil {
		state.points = new(pointShadowView)
	}
	p := state.points
	clear(p.sampled[:])
	p.plan.selectLights(lights, MaxPointShadowMaps)
	stats.Overflow, stats.Invalid = p.plan.overflow, p.plan.invalid
	defer func() {
		for i := range p.cubes {
			stats.Bytes += p.cubes[i].bytes
		}
	}()
	if p.plan.count == 0 {
		return
	}
	var group *RenderPassGroup
	for _, step := range d.plan {
		if step.shadow && step.cascade == 0 {
			group = &d.renderPassGroups[step.group]
			break
		}
	}
	if group == nil || !group.activeForView(&view) || !group.renderPass.Buffer.IsValid() || !g.LogicalDevice.SwapChain.IsValid() {
		stats.Fallback = "missing point depth caster pass"
		return
	}
	for i := range group.draws {
		for j := range group.draws[i].instanceGroups {
			caster := &group.draws[i].instanceGroups[j]
			if !caster.MatchesLayer(view.LayerMask()) || caster.IsEmpty() {
				continue
			}
			mat := group.draws[i].material
			if mat == nil || mat.Shader == nil || !pointShadowShader(&mat.Shader.data) {
				stats.Fallback = "rebuild depth shaders for point light selection"
				return
			}
			if caster.static != nil || !caster.IsReady() {
				stats.Fallback = "unsupported or unready point depth caster"
				return
			}
		}
	}
	ubo := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame])
	if ubo == nil {
		stats.Fallback = "missing point shadow uniforms"
		return
	}
	rp := group.renderPass
	original, failed := rp.Buffer, g.passes.shadowFailed
	defer func() { rp.Buffer = original; g.passes.shadowFailed = failed }()
	for i := range p.plan.count {
		slot := &p.plan.slots[i]
		light := slot.light
		cube := &p.cubes[i]
		if err := cube.prepare(g, rp, pointShadowSize); err != nil {
			stats.Fallback = err.Error()
			continue
		}
		ubo.VertLights[light].Matrix = slot.casterMatrices(lights.Lights[light].position[1])
		g.passes.shadowFailed = false
		for face := range cubeMapSides {
			rp.Buffer = cube.buffers[face]
			view.pointFace = (int(light)+1)<<3 | face
			g.DrawView(rp, group.draws, lights, nil, view, view.LayerMask())
			if g.passes.shadowFailed {
				break
			}
			stats.Faces++
		}
		rp.Buffer = original
		if g.passes.shadowFailed {
			stats.Fallback = "incomplete point shadow cube"
			continue
		}
		p.sampled[i] = cube.depth
		ubo.LightInfos[light].ShadowIndex = int32(i)
		stats.Published++
	}
}
