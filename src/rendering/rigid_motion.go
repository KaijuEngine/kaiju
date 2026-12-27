package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Visibility compaction can change an instance's index every frame. Match by
// instance and mesh so another placement cannot inherit its velocity.
type rigidMotionKey struct {
	instance *ShaderDataBase
	mesh     *Mesh
	topology uint32
	textures DescriptorWriteSignature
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
	deform            deformMotionFrame
	custom            shaderMotionFrame
}

func (m *rigidMotionFrame) reset() {
	m.skin.reset()
	m.deform.reset()
	m.custom.reset()
	clear(m.pending)
	clear(m.draws)
	m.draws = m.draws[:0]
}

func (m *rigidMotionFrame) submitted() {
	m.previous, m.pending = m.pending, m.previous
	m.skin.previous, m.skin.pending = m.skin.pending, m.skin.previous
	m.deform.previous, m.deform.pending = m.deform.pending, m.deform.previous
	m.custom.previous, m.custom.pending = m.custom.pending, m.custom.previous
	m.reset()
}

// A departure can expose background even if no surviving object moved.
func (m *rigidMotionFrame) hasChanges() bool {
	return len(m.draws) != 0 || len(m.previous) != len(m.pending) || m.skin.hasChanges() || m.custom.hasChanges()
}

func (m *rigidMotionFrame) capture(group *DrawInstanceGroup, state *DrawInstanceViewState, hasHistory bool) {
	// Immutable placement fields use camera reprojection. The template's
	// model does not describe the individual placements. Streamed topology
	// does not guarantee the same vertex indices between frames.
	mesh, mat := group.Mesh, group.MaterialInstance
	if group.static != nil || group.shadowCaster || group.spriteBatch ||
		!group.MatchesLayer(RenderLayerWorld) || mesh == nil || mesh.virtual != nil ||
		mat == nil || mat.Shader == nil || state.geometry.culled || state.visibleCount <= 0 {
		return
	}
	s := &mat.Shader.data
	basicSkin, pbrSkin := s.Vertex == "basic_skinned.vert.spv", s.Vertex == "pbr_skinned.vert.spv"
	basic := (s.Vertex == "basic.vert.spv" || basicSkin) && s.Fragment == "basic.frag.spv"
	pbr := (s.Vertex == "pbr.vert.spv" || pbrSkin) &&
		(s.Fragment == "pbr.frag.spv" || s.Fragment == "pbr_opaque.frag.spv" || s.Fragment == "pbr_masked.frag.spv")
	skinned := basicSkin || pbrSkin
	var companion *Material
	if !basic && !pbr {
		root := mat.SelectRoot()
		companion = root.motionVariant
		if companion == nil {
			// Studio only cooks a motion companion for a vertex position
			// override. Ordinary opaque graphs use the stock model / skin
			// transform even though their shader names are asset-specific.
			if root.programConfig == nil || root.programConfig.pass != "opaque.renderpass" {
				return
			}
			skinned = s.DescriptorCount(jointBinding, vc.DescriptorTypeStorageBuffer) != 0
		}
	}
	if s.Geometry != "" || s.TessellationControl != "" || s.TessellationEvaluation != "" {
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
	// Queue any later CPU edits after all pending reads of this buffer.
	// A GPU-only displacement never needs a CPU vertex snapshot.
	mesh.trackDeformation = true
	// The motion pass only sees the current sampled images. A changed
	// binding or an in-place upload invalidates just the affected surfaces.
	key := rigidMotionKey{mesh: mesh, topology: mesh.topologyRevision, textures: NewDescriptorWriteSignature()}
	if mat.Shader.frameProgram != nil {
		for _, tex := range mat.Textures {
			key.textures.AddPointer(unsafe.Pointer(tex))
			if tex != nil {
				key.textures.AddUint64(tex.contentRevision)
			}
		}
	}
	for i, image := range state.imageInfos {
		key.textures.AddHandle(image.ImageView.GpuHandle)
		key.textures.AddHandle(image.Sampler.GpuHandle)
		if i < len(mat.Textures) && mat.Textures[i] != nil {
			key.textures.AddUint64(mat.Textures[i].contentRevision)
		}
	}
	if companion != nil {
		m.custom.capture(companion, group, state, hasHistory, key)
		return
	}
	if len(mesh.deformPositions) != 0 && len(mesh.deformPositions) != int(mesh.MeshId.vertexCount) {
		return
	}
	deform := m.deform.capture(mesh, hasHistory)
	if skinned {
		m.skin.capture(key, state, hasHistory, deform)
		return
	}
	if m.pending == nil {
		m.pending = make(map[rigidMotionKey]matrix.Mat4, state.visibleCount)
	}
	for i, instance := range state.visible[:state.visibleCount] {
		key.instance = instance.Base()
		model := readMat4(raw[i*stride:])
		m.pending[key] = model
		if !hasHistory {
			// Seed the new history without allocating a draw for every instance.
			continue
		}
		prev, ok := m.previous[key]
		if !ok || deform.fresh {
			prev = model
		} else if deform.offset != 0 {
			m.skin.addDeformedModel(mesh, model, prev, deform.offset)
			continue
		} else if prev == model {
			continue
		}
		m.draws = append(m.draws, rigidMotionDraw{mesh: mesh, current: model, previous: prev, fresh: !ok || deform.fresh})
	}
}
