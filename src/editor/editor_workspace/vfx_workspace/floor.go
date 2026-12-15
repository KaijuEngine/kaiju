package vfx_workspace

import (
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

// A single opaque drawing gives the projector depth, point lights a lit
// receiver, and refraction a pattern to displace even in an empty project.
// It never enters the stage hierarchy, asset database or document history.
type previewFloor struct {
	failed bool
	data   *shader_data_registry.ShaderDataPBR
	origin matrix.Vec3
}

func needsFloor(plan *vfx.Plan) bool {
	for i := range plan.Layers() {
		if plan.Decal(i) || plan.Light(i) || plan.Distortion(i) || plan.UsesDepthCollision(i) {
			return true
		}
	}
	return false
}

func (f *previewFloor) hide() {
	if f.data != nil {
		f.data.Deactivate()
	}
}

func (w *Workspace) syncFloor() {
	plan := w.player.plan
	if w.capture != nil {
		plan = w.capture.player.plan
	} else if w.original.preview != nil {
		plan = w.original.plan
	}
	f := &w.floor
	visible := plan != nil && (w.environment == environmentFloor || w.environment == environmentAuto && needsFloor(plan))
	if !visible {
		f.hide()
		return
	}
	if f.data == nil {
		if f.failed {
			return
		}
		mat, err := w.Host.MaterialCache().Material(assets.MaterialDefinitionPBR)
		if err != nil {
			f.failed = true
			w.fail(err)
			return
		}
		f.data = shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
		f.data.MeRoEmAo = matrix.Vec4{0, .92, 0, 1}
		w.Host.Drawings.AddDrawing(rendering.Drawing{
			Mesh: floorMesh(w.Host.MeshCache()), Material: mat,
			ShaderData: f.data, Layer: rendering.RenderLayerVFXPreview, SkipShadows: true,
		})
	} else if f.data.IsInView() && f.origin == w.origin {
		return
	}
	// Keep the surface just below the grid as a followed source moves.
	f.origin = w.origin
	m := matrix.Mat4Identity()
	m.Translate(w.origin.Add(matrix.Vec3{0, -.002, 0}))
	f.data.SetModel(m)
	f.data.MarkDataChanged()
	f.data.Activate()
}

func floorMesh(cache *rendering.MeshCache) *rendering.Mesh {
	const key = "editor:vfx-preview-floor"
	if mesh, ok := cache.FindMesh(key); ok {
		return mesh
	}
	const cells = 32
	quad, order := rendering.MeshPlaneData()
	verts := make([]rendering.Vertex, 0, cells*cells*4)
	indices := make([]uint32, 0, cells*cells*6)
	for row := range cells {
		for col := range cells {
			tint := matrix.Color{.25, .25, .25, 1}
			if (row+col)%2 == 0 {
				tint = matrix.Color{.55, .55, .55, 1}
			}
			offset := matrix.Vec3{matrix.Float(col) - (cells-1)*.5, 0, matrix.Float(row) - (cells-1)*.5}
			start := uint32(len(verts))
			for _, corner := range quad {
				corner.Position = corner.Position.Add(offset).Scale(.5)
				corner.Color = tint
				verts = append(verts, corner)
			}
			for _, index := range order {
				indices = append(indices, start+index)
			}
		}
	}
	return cache.Mesh(key, verts, indices)
}
