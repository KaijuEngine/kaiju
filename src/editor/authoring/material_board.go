// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// StudioBoard is shared by the live editor and isolated diagnostic replays.
func StudioBoard(cache *rendering.MeshCache) *rendering.Mesh {
	const key = "editor:material-studio-floor"
	if m, ok := cache.FindMesh(key); ok {
		return m
	}
	const cells = 48
	quad, order := rendering.MeshPlaneData()
	verts := make([]rendering.Vertex, 0, cells*cells*4)
	indices := make([]uint32, 0, cells*cells*6)
	for row := range cells {
		for col := range cells {
			tint := matrix.Color{.135, .15, .18, 1}
			if (row+col)%2 == 0 {
				tint = matrix.Color{.20, .225, .26, 1}
			}
			pos := matrix.Vec3{matrix.Float(col) - (cells-1)*.5, 0, matrix.Float(row) - (cells-1)*.5}
			start := uint32(len(verts))
			for _, v := range quad {
				v.Position = v.Position.Add(pos).Scale(.46)
				v.Position[1] = -1.035
				v.Color = tint
				verts = append(verts, v)
			}
			for _, i := range order {
				indices = append(indices, i+start)
			}
		}
	}
	return cache.Mesh(key, verts, indices)
}
