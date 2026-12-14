package jungle

import (
	"slices"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// SpatialSection describes a range in index units and its mesh-local bounds.
// Use the original prototype bounds for choosing a placement's detail band.
type SpatialSection struct {
	First, Count uint32
	Low, High    matrix.Vec3
}

// SpatialSections reorders one static material into independently cullable
// ranges sharing the original vertex buffer. Each range retains source
// triangle order and winding. The caller owns both outputs. Invalid input
// or a non-positive triangle limit returns nil slices.
func SpatialSections(vertices []vg.Vertex, indices []uint32, targetTriangles int) ([]uint32, []SpatialSection) {
	if len(indices) == 0 || len(indices)%3 != 0 || uint64(len(indices)) > uint64(^uint32(0)) || targetTriangles < 1 {
		return nil, nil
	}
	faces := make([]spatialFace, len(indices)/3)
	for i := range faces {
		box := matrix.NewVec3MinMax()
		for _, id := range indices[3*i : 3*i+3] {
			if uint64(id) >= uint64(len(vertices)) {
				return nil, nil
			}
			p := vertices[id].Position
			for _, x := range p {
				if !(matrix.Abs(x) <= matrix.FloatMax) {
					return nil, nil
				}
			}
			box.Min = matrix.Vec3Min(box.Min, p)
			box.Max = matrix.Vec3Max(box.Max, p)
		}
		faces[i] = spatialFace{first: 3 * i, center: box.Min.Scale(.5).Add(box.Max.Scale(.5))}
	}

	ordered := make([]uint32, 0, len(indices))
	var out []SpatialSection
	var split func([]spatialFace, []spatialFace)
	split = func(src, scratch []spatialFace) {
		if len(src) > targetTriangles {
			mid := splitSpatialFaces(src, scratch)
			split(scratch[:mid], src[:mid])
			split(scratch[mid:], src[mid:])
			return
		}
		first := uint32(len(ordered))
		box := matrix.NewVec3MinMax()
		for _, face := range src {
			for _, id := range indices[face.first : face.first+3] {
				ordered = append(ordered, id)
				box.Min = matrix.Vec3Min(box.Min, vertices[id].Position)
				box.Max = matrix.Vec3Max(box.Max, vertices[id].Position)
			}
		}
		out = append(out, SpatialSection{first, uint32(len(ordered)) - first, box.Min, box.Max})
	}
	split(faces, make([]spatialFace, len(faces)))
	return ordered, out
}

type spatialFace struct {
	first  int
	center matrix.Vec3
}

// Stable midpoint partition along the longest axis. Use the center of
// each triangle's box so the two halves of a rectangular card tend to stay
// together. The final bounds always include every referenced corner.
func splitSpatialFaces(src, dst []spatialFace) int {
	box := matrix.NewVec3MinMax()
	for _, f := range src {
		box.Min = matrix.Vec3Min(box.Min, f.center)
		box.Max = matrix.Vec3Max(box.Max, f.center)
	}
	axis := 0
	span := box.Max.Subtract(box.Min)
	for d := 1; d < 3; d++ {
		if span[d] > span[axis] {
			axis = d
		}
	}
	mid := box.Min[axis]*.5 + box.Max[axis]*.5
	left, right := 0, len(src)
	for _, face := range src {
		if face.center[axis] < mid {
			dst[left] = face
			left++
		} else {
			right--
			dst[right] = face
		}
	}
	// Coincident centers, or a midpoint rounded to the lower endpoint.
	if left == 0 || left == len(src) {
		copy(dst, src)
		return len(src) / 2
	}
	slices.Reverse(dst[left:])
	return left
}
