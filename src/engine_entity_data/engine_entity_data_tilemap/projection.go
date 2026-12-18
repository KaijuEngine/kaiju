package engine_entity_data_tilemap

import (
	"cmp"
	"slices"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// position uses integer quarter-pitches. Ordering and batching remain exact
// even at negative chunk boundaries or with a fractional cell size.
func (g GridEntityData) position(p tilemap.Coord) (x, y int) {
	switch g.Projection {
	case "isometric":
		x, y = 2*(p.X+p.Y), 2*(p.Y-p.X)
	case "diamond":
		x, y = 2*(p.X-p.Y), 2*(p.X+p.Y)
	case "staggered", "hexagonal":
		step := 2
		if g.Projection == "hexagonal" {
			step = 3
		}
		if g.columns() {
			return step * p.X, 4*p.Y + 2*(p.X&1)
		}
		return 4*p.X + 2*(p.Y&1), step * p.Y
	default:
		return 4 * p.X, 4 * p.Y
	}
	if g.Orientation == "left" {
		x = -x
	}
	return
}

func (g GridEntityData) columns() bool    { return g.Orientation == "flat" || g.Orientation == "columns" }
func (g GridEntityData) orthogonal() bool { return g.Projection == "" || g.Projection == "orthogonal" }

func (g GridEntityData) Center(p tilemap.Coord) matrix.Vec2 {
	return g.Local(p).Add(g.CellSize.Scale(.5))
}

func (g GridEntityData) ProjectionName() string {
	if g.Projection == "" {
		return "orthogonal"
	}
	return g.Projection
}
func (g GridEntityData) WorldCorners(world matrix.Mat4, p tilemap.Coord) []matrix.Vec3 {
	points := g.Corners(p)
	out := make([]matrix.Vec3, len(points))
	for i, v := range points {
		out[i] = world.TransformPoint(matrix.Vec3{v[0], v[1], 0})
	}
	return out
}

// Cell returns an invalid coordinate when the point falls between footprints.
func (g GridEntityData) Cell(local matrix.Vec2) tilemap.Coord {
	invalid := tilemap.Coord{X: tilemap.MaxCoordinate + 1}
	if g.Validate() != nil {
		return invalid
	}
	pitch := g.CellSize.Add(g.Spacing)
	if g.orthogonal() {
		xy, ok := visual2d.CellAt(local, g.Origin, pitch)
		if !ok {
			return invalid
		}
		p := tilemap.Coord{X: int(xy[0]), Y: int(xy[1])}
		delta := local.Subtract(g.Local(p))
		for i := range 2 {
			if g.Spacing[i] > 0 && delta[i] >= g.CellSize[i] {
				return invalid
			}
		}
		return p
	}
	v := local.Subtract(g.Center(tilemap.Coord{}))
	x, y := v[0]/pitch[0], v[1]/pitch[1]
	if g.Orientation == "left" {
		x = -x
	}
	switch g.Projection {
	case "isometric":
		x, y = x-y, x+y
	case "diamond":
		x, y = x+y, y-x
	case "hexagonal", "staggered":
		step := matrix.Float(.5)
		if g.Projection == "hexagonal" {
			step = .75
		}
		if g.columns() {
			x /= step
		} else {
			y /= step
		}
	}
	if !(matrix.Abs(x) <= tilemap.MaxCoordinate+2 && matrix.Abs(y) <= tilemap.MaxCoordinate+2) {
		return invalid
	}
	// Odd rows/columns have a half-cell offset. Check adjacent candidates
	// against the polygon, breaking shared edges by higher logical Y then X.
	a, b := int(matrix.Floor(x)), int(matrix.Floor(y))
	for j := b + 1; j >= b-1; j-- {
		for i := a + 1; i >= a-1; i-- {
			p := tilemap.Coord{X: i, Y: j}
			delta := local.Subtract(g.Center(p))
			dx, dy := matrix.Abs(delta[0])/g.CellSize[0], matrix.Abs(delta[1])/g.CellSize[1]
			if g.Projection == "hexagonal" {
				if g.columns() {
					dx, dy = dy, dx
				}
				if dx <= .5 && dx*.5+dy <= .5 {
					return p
				}
			} else if dx+dy <= .5 {
				return p
			}
		}
	}
	return invalid
}

// Corners is a counterclockwise loop in the layer's local plane.
func (g GridEntityData) Corners(p tilemap.Coord) []matrix.Vec2 {
	var points []matrix.Vec2
	switch g.Projection {
	case "isometric", "diamond", "staggered":
		points = []matrix.Vec2{{0, -.5}, {.5, 0}, {0, .5}, {-.5, 0}}
	case "hexagonal":
		if g.columns() {
			points = []matrix.Vec2{{-.25, -.5}, {.25, -.5}, {.5, 0}, {.25, .5}, {-.25, .5}, {-.5, 0}}
		} else {
			points = []matrix.Vec2{{0, -.5}, {.5, -.25}, {.5, .25}, {0, .5}, {-.5, .25}, {-.5, -.25}}
		}
	default:
		points = []matrix.Vec2{{-.5, -.5}, {.5, -.5}, {.5, .5}, {-.5, .5}}
	}
	center := g.Center(p)
	for i, p := range points {
		points[i] = center.Add(matrix.Vec2{p[0] * g.CellSize[0], p[1] * g.CellSize[1]})
	}
	return points
}

// Outline encloses an inclusive logical selection. Only the extreme cells
// of each parity can change its convex hull, regardless of selection size.
func (g GridEntityData) Outline(a, b tilemap.Coord) []matrix.Vec2 {
	if a == b {
		return g.Corners(a)
	}
	xs := []int{min(a.X, b.X), max(a.X, b.X)}
	ys := []int{min(a.Y, b.Y), max(a.Y, b.Y)}
	if g.Projection == "staggered" || g.Projection == "hexagonal" {
		if g.columns() && xs[1]-xs[0] > 1 {
			xs = append(xs, xs[0]+1, xs[1]-1)
		}
		if !g.columns() && ys[1]-ys[0] > 1 {
			ys = append(ys, ys[0]+1, ys[1]-1)
		}
	}
	var points []matrix.Vec2
	for _, x := range xs {
		for _, y := range ys {
			points = append(points, g.Corners(tilemap.Coord{X: x, Y: y})...)
		}
	}
	slices.SortFunc(points, func(a, b matrix.Vec2) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	points = slices.Compact(points)
	if len(points) < 3 {
		return points
	}
	var hull []matrix.Vec2
	for range 2 {
		start := len(hull)
		for _, v := range points {
			for len(hull) >= start+2 {
				i := len(hull) - 1
				u, w := hull[i].Subtract(hull[i-1]), v.Subtract(hull[i])
				if u[0]*w[1] > u[1]*w[0] {
					break
				}
				hull = hull[:i]
			}
			hull = append(hull, v)
		}
		hull = hull[:len(hull)-1]
		slices.Reverse(points)
	}
	return hull
}
