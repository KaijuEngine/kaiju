package mesh_terrain

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// SurfaceProjection samples the same triangle that a ray intersects, even
// under overhangs or on disconnected surfaces. Indices and Face start at 1.
type SurfaceProjection struct {
	Hit                                         bool
	Face, Section                               int
	Indices                                     [3]uint32
	Barycentric, Position, Normal, VertexNormal matrix.Vec3
	UV                                          matrix.Vec2
	Color                                       matrix.Color
	Distance                                    matrix.Float
	Weights                                     map[string]matrix.Float
}

// Project builds one hierarchy for the entire batch. A miss leaves an empty
// entry at the original point index, so callers can retain point identity.
func (m *Mesh) Project(origins []matrix.Vec3, direction matrix.Vec3, limit matrix.Float, channels []string, frontOnly bool) ([]SurfaceProjection, error) {
	if len(origins) < 1 || len(origins) > 4096 {
		return nil, errors.New("provide 1 to 4096 origins")
	}
	if !validVector(direction) || !validNumber(direction.LengthSquared()) || direction.LengthSquared() < 1e-18 || !validNumber(limit) || limit <= 0 {
		return nil, errors.New("use a finite nonzero direction and positive distance limit")
	}
	if len(channels) == 0 {
		channels = slices.Collect(maps.Keys(m.Weights))
	}
	if len(channels) > 128 {
		return nil, errors.New("too many trace channels")
	}
	for _, name := range channels {
		if _, ok := m.Weights[name]; !ok {
			return nil, fmt.Errorf("unknown terrain channel %q", name)
		}
	}
	for i, p := range origins {
		if !validVector(p) {
			return nil, fmt.Errorf("invalid ray origin %d", i+1)
		}
	}
	out := make([]SurfaceProjection, len(origins))
	if len(m.Indices) == 0 {
		return out, nil
	}
	tree, err := tinybvh.New(m.Positions, m.Indices, tinybvh.Options{Builder: tinybvh.Quick})
	if err != nil {
		return nil, err
	}
	ray := tinybvh.Ray{Direction: direction.Normal(), Limit: limit}
	for i, p := range origins {
		ray.Origin = p
		var h tinybvh.Hit
		var ok bool
		if frontOnly {
			h, ok = tree.IntersectFront(ray, false)
		} else {
			h, ok = tree.Intersect(ray)
		}
		if !ok {
			continue
		}
		sample := &out[i]
		sample.Hit, sample.Face, sample.Distance = true, int(h.Prim)+1, h.T
		sample.Position = p.Add(ray.Direction.Scale(h.T))
		sample.Barycentric = matrix.Vec3{1 - h.U - h.V, h.U, h.V}
		face, _ := m.InspectFace(sample.Face)
		sample.Indices, sample.Section = face.Corners, face.Section
		a, b, c := m.Positions[face.Corners[0]-1], m.Positions[face.Corners[1]-1], m.Positions[face.Corners[2]-1]
		sample.Normal = b.Subtract(a).Cross(c.Subtract(a)).Normal()
		sample.Weights = make(map[string]matrix.Float, len(channels))
		for _, name := range channels {
			data := m.Weights[name]
			// Use differences so constant fields stay exact at threshold values.
			x := data[face.Corners[0]-1]
			sample.Weights[name] = x + (data[face.Corners[1]-1]-x)*h.U + (data[face.Corners[2]-1]-x)*h.V
		}
		for k, bary := range sample.Barycentric {
			n := sample.Indices[k] - 1
			uv := m.Positions[n].XZ()
			if len(m.UVs) != 0 {
				uv = m.UVs[n]
			}
			sample.UV = sample.UV.Add(uv.Scale(bary))
			if len(m.Normals) != 0 {
				sample.VertexNormal = sample.VertexNormal.Add(m.Normals[n].Scale(bary))
			}
			if len(m.Colors) == 0 {
				sample.Color = matrix.ColorWhite()
			} else {
				for j, col := range m.Colors[n] {
					sample.Color[j] += col * float32(bary)
				}
			}
		}
		if sample.VertexNormal.LengthSquared() < 1e-12 {
			sample.VertexNormal = sample.Normal
		} else {
			sample.VertexNormal = sample.VertexNormal.Normal()
		}
	}
	return out, nil
}
