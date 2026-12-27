package engine_entity_data_physics

import (
	"fmt"
	"strconv"
	"strings"

	"kaijuengine.com/box3d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// MeshSurface binds one vertex color component to a Box3D mesh material.
type MeshSurface struct {
	Channel  int
	Material box3d.SurfaceMaterial
	Minimum  float32
}

func ParseMeshSurfaces(text string) ([]MeshSurface, error) {
	if text == "" {
		return nil, nil
	}
	if strings.Count(text, ",") >= 4 {
		return nil, fmt.Errorf("at most four mesh surfaces fit RGBA")
	}
	used := [4]bool{}
	var rules []MeshSurface
	for _, raw := range strings.Split(text, ",") {
		fields := strings.Split(strings.TrimSpace(raw), ":")
		channel := strings.Index("RGBA", strings.ToUpper(fields[0]))
		if (len(fields) != 4 && len(fields) != 5) || len(fields[0]) != 1 || channel < 0 || used[channel] {
			return nil, fmt.Errorf("expected unique channel:id:friction:restitution values like R:1:0.6:0, got %q", raw)
		}
		used[channel] = true
		id, e1 := strconv.ParseUint(fields[1], 10, 32)
		friction, e2 := strconv.ParseFloat(fields[2], 32)
		bounce, e3 := strconv.ParseFloat(fields[3], 32)
		if e1 != nil || id == 0 || e2 != nil || !nonnegative(float32(friction)) || e3 != nil || !nonnegative(float32(bounce)) || bounce > 1 {
			return nil, fmt.Errorf("mesh surface %q needs positive ID, nonnegative friction and restitution in [0,1]", raw)
		}
		mat := box3d.DefaultSurfaceMaterial()
		mat.UserMaterialId, mat.Friction, mat.Restitution = id, float32(friction), float32(bounce)
		var minimum float32
		if len(fields) == 5 {
			value, err := strconv.ParseFloat(fields[4], 32)
			if err != nil || !nonnegative(float32(value)) || value > 1 {
				return nil, fmt.Errorf("minimum weight for %q must be in [0,1]", raw)
			}
			minimum = float32(value)
		}
		rules = append(rules, MeshSurface{channel, mat, minimum})
	}
	return rules, nil
}

// DominantSurface uses the average face weight. Ties favor the earlier
// mapping. Index zero is always the body's fallback material.
func DominantSurface(rules []MeshSurface, a, b, c matrix.Color) uint8 {
	var best float32
	var result uint8
	for i, r := range rules {
		k := r.Channel
		if sum := a[k] + b[k] + c[k]; sum > best && sum >= r.Minimum*3 {
			best, result = sum, uint8(i+1)
		}
	}
	return result
}

func applyMeshSurfaces(text string, mesh *kaiju_mesh.KaijuMesh, data *box3d.MeshDef, shape *box3d.ShapeDef) error {
	rules, err := ParseMeshSurfaces(text)
	if err != nil || len(rules) == 0 {
		return err
	}
	shape.Materials = []box3d.SurfaceMaterial{shape.BaseMaterial}
	for _, r := range rules {
		shape.Materials = append(shape.Materials, r.Material)
	}
	data.MaterialIndices = make([]uint8, len(mesh.Indexes)/3)
	for i := range data.MaterialIndices {
		f := mesh.Indexes[i*3 : i*3+3]
		data.MaterialIndices[i] = DominantSurface(rules, mesh.Verts[f[0]].Color, mesh.Verts[f[1]].Color, mesh.Verts[f[2]].Color)
	}
	return nil
}
