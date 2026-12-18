// Package testdata provides independently calculated coordinates for projection,
// automation and game driver tests. Each case uses the same negative column.
package testdata

import (
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/matrix"
)

var Address = tilemap.Coord{X: -1, Y: 3}

// Width 4, height 2, origin (-2,-1), spacing (2,2). The origin cell is
// centered at zero, and one pitch is six units wide by four units tall.
var Projections = []struct {
	Projection, Orientation string
	Center                  matrix.Vec2
	Edges                   int
}{
	{"orthogonal", "", matrix.Vec2{-6, 12}, 4},
	{"isometric", "right", matrix.Vec2{6, 8}, 4},
	{"isometric", "left", matrix.Vec2{-6, 8}, 4},
	{"diamond", "right", matrix.Vec2{-12, 4}, 4},
	{"diamond", "left", matrix.Vec2{12, 4}, 4},
	{"staggered", "rows", matrix.Vec2{-3, 6}, 4},
	{"staggered", "columns", matrix.Vec2{-3, 14}, 4},
	{"hexagonal", "pointy", matrix.Vec2{-3, 9}, 6},
	{"hexagonal", "flat", matrix.Vec2{-4.5, 14}, 6},
}
