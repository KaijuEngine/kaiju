package materialstudio

import (
	"image"

	"kaijuengine.com/matrix"
)

// UVWarnings samples triangle interiors on the paint grid. Edges shared by
// adjacent triangles are excluded to avoid treating seams as overlaps.
func UVWarnings(uv []matrix.Vec2, indices []uint32) []string {
	_, warnings := InspectUV(uv, indices)
	return warnings
}

func InspectUV(uv []matrix.Vec2, indices []uint32) (bool, []string) {
	atlas, warnings := BuildUVAtlas(uv, indices)
	return atlas != nil, warnings
}

// BuildUVAtlas joins triangles along shared indexed edges. A common vertex
// alone does not let paint flow between distinct islands. A texel shared by
// overlapping charts belongs to the first covering triangle in index order.
func BuildUVAtlas(uv []matrix.Vec2, indices []uint32) (*UVAtlas, []string) {
	return BuildMaskUVAtlas(uv, indices, PaintMask{})
}

// BuildMaskUVAtlas clips triangles to the selected paint region in absolute
// UV coordinates. An indexed triangle can cross several tile boundaries.
func BuildMaskUVAtlas(uv []matrix.Vec2, indices []uint32, mask PaintMask) (*UVAtlas, []string) {
	g, err := mask.grid()
	if err != nil {
		return nil, []string{err.Error()}
	}
	if len(uv) < 3 || len(indices) < 3 || len(indices)%3 != 0 {
		return nil, []string{"UVs unavailable for this mesh."}
	}
	if len(indices) > 3*524288 {
		return nil, []string{"UV chart limit exceeded. Choose a mesh below 524,288 triangles."}
	}
	atlas := &UVAtlas{grid: g, owner: make([]uint32, g.width*g.height), bounds: make(map[uint32]image.Rectangle), clips: make(map[uint32]string)}
	origin := matrix.Vec2{matrix.Float(g.origin[0]), matrix.Float(g.origin[1])}
	size := matrix.Float(g.size)
	width, height := matrix.Float(g.width/g.size), matrix.Float(g.height/g.size)
	parent := make([]uint32, len(indices)/3+1)
	root := func(i uint32) uint32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	edges := make(map[[2]uint32]uint32)
	// The first texel owner includes edges. Track strict interior coverage
	// separately for overlap warnings, with one bit per texel on large masks.
	seen := make([]uint64, (len(atlas.owner)+63)/64)
	var warnings []string
	var outside, degenerate, overlap bool
	count := 0
	cross := func(a, b, p matrix.Vec2) matrix.Float { return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0]) }
	budget := 128 << 20
	for i := 0; i < len(indices); i += 3 {
		if uint64(indices[i]) >= uint64(len(uv)) || uint64(indices[i+1]) >= uint64(len(uv)) || uint64(indices[i+2]) >= uint64(len(uv)) {
			return nil, []string{"UVs unavailable for this mesh."}
		}
		a, b, c := uv[indices[i]], uv[indices[i+1]], uv[indices[i+2]]
		a, b, c = a.Subtract(origin), b.Subtract(origin), c.Subtract(origin)
		left, right := min(a[0], b[0], c[0]), max(a[0], b[0], c[0])
		top, bottom := min(a[1], b[1], c[1]), max(a[1], b[1], c[1])
		if !(left >= -65536 && right <= 65536 && top >= -65536 && bottom <= 65536) {
			return nil, []string{"UV coordinates must be finite and within ±65536."}
		}
		if left < 0 || right > width || top < 0 || bottom > height {
			outside = true
			left, right, top, bottom = max(0, left), min(width, right), max(0, top), min(height, bottom)
			if left >= right || top >= bottom {
				continue
			}
		}
		area := cross(a, b, c)
		if matrix.Abs(area) < 1e-10 {
			degenerate = true
			continue
		}
		count++
		id := uint32(i/3 + 1)
		parent[id] = id
		for k := range 3 {
			a, b := indices[i+k], indices[i+(k+1)%3]
			key := [2]uint32{min(a, b), max(a, b)}
			if other := edges[key]; other != 0 {
				x, y := root(id), root(other)
				parent[max(x, y)] = min(x, y)
			} else {
				edges[key] = id
			}
		}
		if area < 0 {
			a, b = b, a
		}
		x0, x1 := int(left*size), int(matrix.Ceil(right*size))
		y0, y1 := int(top*size), int(matrix.Ceil(bottom*size))
		budget -= (x1 - x0) * (y1 - y0)
		if budget < 0 {
			return nil, []string{"UV chart work budget exceeded. Choose a simpler mesh."}
		}
		for j := y0; j < y1; j++ {
			for k := x0; k < x1; k++ {
				p := matrix.Vec2{(matrix.Float(k) + .5) / size, (matrix.Float(j) + .5) / size}
				dist := min(cross(a, b, p), cross(b, c, p), cross(c, a, p))
				if dist < -1e-9 {
					continue
				}
				if atlas.owner[j*g.width+k] == 0 {
					atlas.owner[j*g.width+k] = id
				}
				if dist <= 1e-8 {
					continue
				}
				i := j*g.width + k
				bit := uint64(1) << (i % 64)
				if seen[i/64]&bit != 0 {
					overlap = true
				}
				seen[i/64] |= bit
			}
		}
	}
	covered := false
	for y := 0; y < g.height; y++ {
		row := atlas.owner[y*g.width : (y+1)*g.width]
		for x := 0; x < g.width; {
			if row[x] == 0 {
				x++
				continue
			}
			id := root(row[x])
			left := x
			for x < g.width && row[x] != 0 && root(row[x]) == id {
				row[x] = id
				x++
			}
			r := atlas.bounds[id]
			if r.Empty() {
				r = image.Rect(left, y, x, y+1)
			} else {
				r.Min.X = min(r.Min.X, left)
				r.Max.X = max(r.Max.X, x)
				r.Max.Y = y + 1
			}
			atlas.bounds[id] = r
			covered = true
		}
	}
	if count == 0 || !covered {
		return nil, []string{"No usable UV triangles in the selected UV tiles."}
	}
	if degenerate {
		warnings = append(warnings, "Some faces have zero UV area.")
	}
	if outside {
		warnings = append(warnings, "UVs outside the selected UV tiles cannot be painted.")
	}
	if overlap {
		warnings = append(warnings, "Overlapping UVs share painted marks.")
	}
	return atlas, warnings
}
