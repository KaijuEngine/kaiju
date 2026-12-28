package publish

import (
	"crypto/sha256"
	"fmt"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type waterItem struct {
	id, name, material string
}

func (s *surface) prepareWater(d *authoring.Document, meshes []km.KaijuMesh, water []mt.WaterSurface) ([]km.KaijuMesh, error) {
	for i := range water {
		body := &water[i]
		material, err := d.TerrainMaterial(body.Material)
		if err != nil {
			return nil, fmt.Errorf("water %q: %w", body.Name, err)
		}
		hash := sha256.Sum256([]byte(body.ID))
		s.water = append(s.water, waterItem{fmt.Sprintf("water/%x", hash[:12]), body.Name, material})
		meshes = append(meshes, SectionMesh(&body.Mesh))
	}
	return meshes, nil
}

// Surface vertices are terrain-local, with no baked section pivot. Preserve
// Stage adjustments across path edits without generating terrain colliders.
func (s *surface) appendWater(children []entity, old map[string]entity, prefix string) []entity {
	for i, body := range s.water {
		key := prefix + body.id
		e, found := old[key]
		if !found {
			e = entity{Id: key, Name: body.name, Scale: matrix.Vec3One()}
		}
		delete(old, key)
		setSurface(&e, s.WaterAssets[i], body.material)
		children = append(children, e)
	}
	return children
}
