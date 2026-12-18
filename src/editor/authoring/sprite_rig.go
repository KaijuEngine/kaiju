package authoring

import (
	"fmt"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// RigMeshEdit acts on one mesh in a detached sprite preview. Generation is
// additive so existing vertex tracks cannot silently point to a new grid.
type RigMeshEdit struct {
	ID                    string
	Layer, Region         string
	Columns, Rows         int
	AutoWeight, Normalize bool
	Paint                 []struct {
		Vertex int
		Bone   string
		Weight matrix.Float
	}
}

func (e *SpriteEditor) PreviewRigMesh(d v.SpriteDocument, edit RigMeshEdit) (*v.Rig, error) {
	r := d.Rig.Clone()
	if r == nil {
		r = &v.Rig{}
	}
	d.Rig = r
	var m *v.RigMesh
	for i := range r.Meshes {
		if r.Meshes[i].ID == edit.ID {
			m = &r.Meshes[i]
			break
		}
	}
	if edit.Layer != "" || edit.Region != "" || edit.Columns != 0 || edit.Rows != 0 {
		if m != nil {
			return nil, fmt.Errorf("mesh %q already exists", edit.ID)
		}
		var size matrix.Vec2i
		if edit.Layer != "" {
			for _, l := range d.Layers {
				if l.ID != edit.Layer {
					continue
				}
				if l.Texture != "" {
					_, dims, err := e.cache.SpriteTexture(e.files, l.Texture)
					if err != nil {
						return nil, err
					}
					size = dims
				} else if reg, ok := d.Region(l.Region); ok {
					size = matrix.Vec2i{reg.Source[2], reg.Source[3]}
				}
				break
			}
		} else if reg, ok := d.Region(edit.Region); ok {
			size = matrix.Vec2i{reg.Source[2], reg.Source[3]}
		}
		if size == (matrix.Vec2i{}) {
			return nil, fmt.Errorf("mesh %q needs a valid region or layer", edit.ID)
		}
		grid, err := v.NewRigGrid(edit.ID, edit.Layer, edit.Region, matrix.Vec2FromArray(size), edit.Columns, edit.Rows)
		if err != nil {
			return nil, err
		}
		r.Meshes = append(r.Meshes, grid)
		m = &r.Meshes[len(r.Meshes)-1]
	}
	if m == nil {
		return nil, fmt.Errorf("unknown rig mesh %q", edit.ID)
	}
	r.SyncOrigins(d)
	if edit.AutoWeight {
		if err := m.AutoWeight(r.Bones); err != nil {
			return nil, err
		}
	}
	if edit.Normalize {
		if err := m.Normalize(); err != nil {
			return nil, err
		}
	}
	for _, p := range edit.Paint {
		if err := m.Paint(p.Vertex, p.Bone, p.Weight); err != nil {
			return nil, err
		}
	}
	if err := d.Validate(e.size); err != nil {
		return nil, err
	}
	return r, nil
}
