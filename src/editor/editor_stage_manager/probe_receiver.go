// Copyright (c) 2015-present Brent Farris. MIT License.

package editor_stage_manager

import (
	shaders "kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Stage panes share a lighting profile and a single set of world draws.
// Rebind only when the sampling policy or requested spacing changes.
func (m *StageManager) SetProbeView(view *rendering.RenderView) {
	if m.host == nil {
		return
	}
	opts := view.Options()
	spacing := m.host.MeshCache().VertexProbeSpacing(&opts)
	m.probeView = view
	if m.probeSpacing == spacing {
		return
	}
	m.probeSpacing = spacing
	m.updateProbeReceivers()
}

func (m *StageManager) refreshProbeReceivers() {
	if m.probeSpacing != 0 {
		m.updateProbeReceivers()
	}
}

func (m *StageManager) updateProbeReceivers() {
	for _, e := range m.entities {
		sd := e.StageData.ShaderData
		if sd != nil && !sd.IsDestroyed() && e.StageData.Mesh != nil && e.TerrainSource() != nil && e.TerrainSource().IsLit {
			m.host.Drawings.SetProbeReceiver(sd, m.probeMesh(e))
		}
	}
}

// Keep the source mesh on StageData for editing, snapping and picking.
func (m *StageManager) probeMesh(e *StageEntity) *rendering.Mesh {
	mesh, sd := e.StageData.Mesh, e.StageData.ShaderData
	if m.probeSpacing == 0 || mesh == nil || sd == nil || sd.SkinningHeader() != nil || e.TerrainSource() == nil || !e.TerrainSource().IsLit || shaders.StandardShaderDataFlagsTest(sd, shaders.ShaderDataStandardFlagNoBakedGI) {
		return mesh
	}
	return m.host.MeshCache().ProbeReceiver(mesh, m.probeView.Options(), e.Transform.WorldMatrix(), func() ([]rendering.Vertex, []uint32) {
		data := decodeStageMesh(e.StageData.Description.Mesh, m.host, new(kaiju_mesh.MeshReader))
		return data.mesh.Verts, data.mesh.Indexes
	})
}
