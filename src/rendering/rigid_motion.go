package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

// Visibility compaction can change an instance's index every frame. Match by
// instance and mesh so another placement cannot inherit its velocity.
type rigidMotionKey struct {
	instance *ShaderDataBase
	mesh     *Mesh
}

type rigidMotionDraw struct {
	mesh              *Mesh
	current, previous matrix.Mat4
	fresh             bool
}

// Per view, in graphics submission order. A failed recording can be discarded
// without overwriting the poses corresponding to the last submitted image.
type rigidMotionFrame struct {
	previous, pending map[rigidMotionKey]matrix.Mat4
	draws             []rigidMotionDraw
	skin              skinnedMotionFrame
}

func (m *rigidMotionFrame) reset() {
	m.skin.reset()
	clear(m.pending)
	clear(m.draws)
	m.draws = m.draws[:0]
}

func (m *rigidMotionFrame) submitted() {
	m.previous, m.pending = m.pending, m.previous
	m.skin.previous, m.skin.pending = m.skin.pending, m.skin.previous
	m.reset()
}

// A departure can expose background even if no surviving object moved.
func (m *rigidMotionFrame) hasChanges() bool {
	return len(m.draws) != 0 || len(m.previous) != len(m.pending) || m.skin.hasChanges()
}

func (m *rigidMotionFrame) capture(group *DrawInstanceGroup, state *DrawInstanceViewState, hasHistory bool) {
	// Immutable placement fields use camera reprojection. The template's
	// model does not describe the individual placements. Dynamic vertices,
	// streamed topology and cutouts need their own motion shaders.
	mesh, mat := group.Mesh, group.MaterialInstance
	if group.static != nil || group.shadowCaster || group.spriteBatch ||
		!group.MatchesLayer(RenderLayerWorld) || mesh == nil || mesh.dynamic || mesh.virtual != nil ||
		mat == nil || mat.Shader == nil || state.geometry.culled || state.visibleCount <= 0 {
		return
	}
	s := &mat.Shader.data
	basicSkin, pbrSkin := s.Vertex == "basic_skinned.vert.spv", s.Vertex == "pbr_skinned.vert.spv"
	basic := (s.Vertex == "basic.vert.spv" || basicSkin) && s.Fragment == "basic.frag.spv"
	pbr := (s.Vertex == "pbr.vert.spv" || pbrSkin) &&
		(s.Fragment == "pbr.frag.spv" || s.Fragment == "pbr_opaque.frag.spv")
	if (!basic && !pbr) || s.Geometry != "" || s.TessellationControl != "" || s.TessellationEvaluation != "" {
		return
	}
	// A custom pipeline using the stock shaders must still produce the
	// triangle depths tested by the motion pass.
	p := mat.Shader.pipelineInfo
	if p == nil || p.InputAssembly.Topology != gpu_enums.PrimitiveTopologyTriangleList ||
		p.Rasterization.PolygonMode != gpu_enums.PolygonModeFill || p.Rasterization.DepthBiasEnable ||
		p.Rasterization.DepthClampEnable || !p.DepthStencil.DepthTestEnable || !p.DepthStencil.DepthWriteEnable {
		return
	}

	// The rendering thread owns the capture until recording completes.
	// Use visible only for identity; live transforms may already have moved.
	raw, stride := state.frameData.raw, group.instanceSize
	if !state.frameData.ready || stride < int(ShaderBaseDataSize) ||
		state.visibleCount > len(state.visible) || state.visibleCount > len(raw)/stride {
		return
	}
	if basicSkin || pbrSkin {
		m.skin.capture(mesh, state, hasHistory)
		return
	}
	if m.pending == nil {
		m.pending = make(map[rigidMotionKey]matrix.Mat4, state.visibleCount)
	}
	for i, instance := range state.visible[:state.visibleCount] {
		key := rigidMotionKey{instance.Base(), mesh}
		var model matrix.Mat4
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&model)), ShaderBaseDataSize), raw[i*stride:])
		m.pending[key] = model
		if !hasHistory {
			// Seed the new history without allocating a draw for every instance.
			continue
		}
		prev, ok := m.previous[key]
		if !ok {
			prev = model
		} else if prev == model {
			continue
		}
		m.draws = append(m.draws, rigidMotionDraw{mesh: mesh, current: model, previous: prev, fresh: !ok})
	}
}
