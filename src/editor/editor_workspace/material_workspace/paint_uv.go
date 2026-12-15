package material_workspace

import (
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type paintUVCheck struct {
	atlas     *ms.UVAtlas
	available bool
	warnings  []string
}

// Inspect once when entering the brush for a new mesh. The procedural
// sphere, capsule and bottle each have one contiguous chart.
func (p *studioPreview) checkUV() paintUVCheck {
	if p.paintUV != nil {
		return *p.paintUV
	}
	if p.shape == nil {
		return paintUVCheck{warnings: []string{"Choose a preview mesh first."}}
	}
	if p.meshID == "sphere" || p.meshID == "capsule" || p.meshID == "bottle" {
		return paintUVCheck{available: true}
	}
	key := p.shape.Key()
	vertices, indices, builtin := rendering.BuiltInMeshData(key)
	if !builtin && p.ed != nil {
		if p.meshID == "selected" {
			stage := p.ed.StageView().Manager()
			if stage.HasSelection() && stage.LastSelected().StageData.Mesh == p.shape {
				key = stage.LastSelected().StageData.Description.Mesh
			}
		}
		if src, err := kaiju_mesh.ReadMesh(key, p.ed.Host()); err == nil {
			vertices, indices = src.Verts, src.Indexes
		}
	}
	uv := make([]matrix.Vec2, len(vertices))
	for i, v := range vertices {
		uv[i] = v.UV0
	}
	atlas, warnings := ms.BuildUVAtlas(uv, indices)
	p.paintUV = &paintUVCheck{available: atlas != nil, warnings: warnings, atlas: atlas}
	return *p.paintUV
}
