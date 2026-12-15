package materialstudio

import "kaijuengine.com/matrix"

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
	if len(uv) < 3 || len(indices) < 3 || len(indices)%3 != 0 {
		return nil, []string{"UVs unavailable for this mesh."}
	}
	if len(indices) > 3*524288 {
		return nil, []string{"UV chart limit exceeded. Choose a mesh below 524,288 triangles."}
	}
	atlas := &UVAtlas{clips: make(map[uint32]string)}
	parent := make([]uint32, len(indices)/3+1)
	root := func(i uint32) uint32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	edges := make(map[[2]uint32]uint32)
	var seen [maskSize * maskSize]bool
	var warnings []string
	var outside, degenerate, overlap bool
	count := 0
	cross := func(a, b, p matrix.Vec2) matrix.Float { return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0]) }
	budget := 32 << 20
	for i := 0; i < len(indices); i += 3 {
		if uint64(indices[i]) >= uint64(len(uv)) || uint64(indices[i+1]) >= uint64(len(uv)) || uint64(indices[i+2]) >= uint64(len(uv)) {
			return nil, []string{"UVs unavailable for this mesh."}
		}
		a, b, c := uv[indices[i]], uv[indices[i+1]], uv[indices[i+2]]
		left, right := min(a[0], b[0], c[0]), max(a[0], b[0], c[0])
		top, bottom := min(a[1], b[1], c[1]), max(a[1], b[1], c[1])
		if !(left >= 0 && right <= 1 && top >= 0 && bottom <= 1) {
			outside = true
			continue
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
		x0, x1 := int(left*maskSize), int(matrix.Ceil(right*maskSize))
		y0, y1 := int(top*maskSize), int(matrix.Ceil(bottom*maskSize))
		budget -= (x1 - x0) * (y1 - y0)
		if budget < 0 {
			return nil, []string{"UV chart work budget exceeded. Choose a simpler mesh."}
		}
		for j := y0; j < y1; j++ {
			for k := x0; k < x1; k++ {
				p := matrix.Vec2{(matrix.Float(k) + .5) / maskSize, (matrix.Float(j) + .5) / maskSize}
				dist := min(cross(a, b, p), cross(b, c, p), cross(c, a, p))
				if dist < -1e-9 {
					continue
				}
				if atlas.owner[j*maskSize+k] == 0 {
					atlas.owner[j*maskSize+k] = id
				}
				if dist <= 1e-8 {
					continue
				}
				if seen[j*maskSize+k] {
					overlap = true
				}
				seen[j*maskSize+k] = true
			}
		}
	}
	covered := false
	for i, id := range atlas.owner {
		if id != 0 {
			atlas.owner[i] = root(id)
			covered = true
		}
	}
	if count == 0 || !covered {
		return nil, []string{"No usable UV triangles in the [0,1] tile."}
	}
	if degenerate {
		warnings = append(warnings, "Some faces have zero UV area.")
	}
	if outside {
		warnings = append(warnings, "UVs outside the [0,1] tile cannot be painted.")
	}
	if overlap {
		warnings = append(warnings, "Overlapping UVs share painted marks.")
	}
	return atlas, warnings
}
