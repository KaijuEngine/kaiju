// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// StudioBottle revolves a cross section from the inside of the lip down to
// the foot. Arc-length UVs keep a single continuous chart over the shoulder.
func StudioBottle(cache *rendering.MeshCache) *rendering.Mesh {
	const key = "editor:material-studio-bottle"
	if m, ok := cache.FindMesh(key); ok {
		return m
	}
	v, i := bottleGeometry()
	return cache.Mesh(key, v, i)
}

func bottleGeometry() ([]rendering.Vertex, []uint32) {
	profile := []matrix.Vec2{
		{0, .86}, {.132, .86}, {.147, .88}, {.15, .983}, {.17, 1}, {.25, 1},
		{.28, .985}, {.29, .953}, {.29, .87}, {.278, .843}, {.204, .824}, {.19, .8},
		{.19, .65}, {.2, .598}, {.24, .558}, {.315, .516}, {.424, .452}, {.54, .36},
		{.635, .25}, {.706, .11}, {.758, -.04}, {.778, -.22}, {.76, -.408}, {.7, -.58},
		{.605, -.731}, {.52, -.81}, {.46, -.86}, {.451, -.88}, {.47, -.917}, {.47, -.963},
		{.45, -.99}, {.414, -1}, {.30, -1}, {.235, -.964}, {0, -.94},
	}
	arc := make([]matrix.Float, len(profile))
	for i := 1; i < len(profile); i++ {
		arc[i] = arc[i-1] + profile[i].Subtract(profile[i-1]).Length()
	}
	const sides = 96
	verts := make([]rendering.Vertex, 0, len(profile)*(sides+1))
	ids := make([]uint32, 0, (len(profile)-1)*sides*6)
	for row, p := range profile {
		d := profile[min(row+1, len(profile)-1)].Subtract(profile[max(row-1, 0)]).Normal()
		for col := 0; col <= sides; col++ {
			angle := matrix.Float(col%sides) * (2 * math.Pi / sides)
			c, s := matrix.Cos(angle), matrix.Sin(angle)
			k := uint32(len(verts))
			verts = append(verts, rendering.Vertex{
				Position: matrix.Vec3{p[0] * c, p[1], p[0] * s},
				Normal:   matrix.Vec3{-d[1] * c, d[0], -d[1] * s},
				Tangent:  matrix.Vec4{-s, 0, c, 1}, Color: matrix.ColorWhite(),
				UV0: matrix.Vec2{matrix.Float(col) / sides, arc[row] / arc[len(arc)-1]},
			})
			if col == sides || row == len(profile)-1 {
				continue
			}
			b := k + sides + 1
			if row > 0 {
				ids = append(ids, k, k+1, b)
			}
			if row < len(profile)-2 {
				ids = append(ids, b, k+1, b+1)
			}
		}
	}
	return verts, ids
}
