// Copyright (c) 2015-present Brent Farris. MIT License.

// Package firsthit prepares bounded, fixed-world inputs for GPU ray queries.
package firsthit

import (
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Geometry contains two independently addressable uint buffers. Each node is
// (low.xyz, escape, high.xyz, leaf). A hit descends to the next node. A miss
// skips to escape, an absolute node index one past this subtree. Leaf is zero
// for interior nodes, otherwise the original triangle index plus one. Each
// face is (p0.xyz, liftScale, p1.xyz, 0, p2.xyz, 0), in original input order.
// Coordinates and liftScale use IEEE-754 binary32 bits.
type Geometry struct {
	Nodes, Faces []uint32
}

type geometryBox struct {
	lo, hi matrix.Vec3T[float32]
}

type geometryRef struct {
	geometryBox
	face uint32
}

// Build packs 1..65536 opaque triangles in the same +/-1e6 domain as
// chartref. No references to the input survive. For n faces the result is
// 112*n-32 bytes, with 28*n temporary bytes plus bounded stack space.
func Build(faces []incident.Triangle) (Geometry, error) {
	n := len(faces)
	if n == 0 || n > 65536 {
		return Geometry{}, errors.New("firsthit: expected 1..65536 triangles")
	}
	refs := make([]geometryRef, n)
	g := Geometry{Faces: make([]uint32, 12*n)}
	if err := packGeometryFaces(faces, g.Faces, refs); err != nil {
		return Geometry{}, err
	}
	g.Nodes = make([]uint32, 8*(2*n-1))
	g.emit(0, refs, 0)
	return g, nil
}

// A nil destination validates the quantized triangles before allocation.
func packGeometryFaces(faces []incident.Triangle, words []uint32, refs []geometryRef) error {
	for i, face := range faces {
		var p [3]matrix.Vec3T[float32]
		for j, vertex := range face.P {
			for k, x := range vertex {
				if !(x >= -1e6 && x <= 1e6) {
					return fmt.Errorf("firsthit: invalid position in triangle %d", i)
				}
				p[j][k] = float32(x)
			}
		}
		// Test the quantized geometry. Even valid higher precision input
		// can collapse when uploaded. Lift along the unit geometric normal.
		normal := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
		if !(normal.LengthSquared() >= 1e-20) {
			return fmt.Errorf("firsthit: degenerate triangle %d", i)
		}
		if words == nil {
			continue
		}
		dst := words[12*i:][:12]
		for j, vertex := range p {
			for k, x := range vertex {
				dst[4*j+k] = math.Float32bits(x)
			}
			dst[4*j+3] = 0
		}
		normal.Normalize()
		ref := &refs[i]
		ref.face = uint32(i + 1)
		var extent matrix.Vec3T[float32]
		for k := range 3 {
			ref.lo[k] = min(p[0][k], p[1][k], p[2][k])
			ref.hi[k] = max(p[0][k], p[1][k], p[2][k])
			extent[k] = max(-ref.lo[k], ref.hi[k])
		}
		dst[3] = math.Float32bits(max(1e-6, 16*0x1p-23*normal.Abs().Dot(extent)))
	}
	return nil
}

func (b *geometryBox) include(other geometryBox) {
	for k := range 3 {
		b.lo[k] = min(b.lo[k], other.lo[k])
		b.hi[k] = max(b.hi[k], other.hi[k])
	}
}

func (g Geometry) emit(index int, refs []geometryRef, depth int) {
	box := refs[0].geometryBox
	for _, r := range refs[1:] {
		box.include(r.geometryBox)
	}
	node := g.Nodes[8*index:][:8]
	for k := range 3 {
		// Expand outwards on both sides, including flat axes. The same
		// monotone padding on parents keeps child bounds contained.
		pad := max(1e-6, 8*0x1p-23*max(-box.lo[k], box.hi[k]))
		node[k] = math.Float32bits(box.lo[k] - pad)
		node[4+k] = math.Float32bits(box.hi[k] + pad)
	}
	node[3] = uint32(index + 2*len(refs) - 1)
	if len(refs) == 1 {
		node[7] = refs[0].face
		return
	}
	node[7] = 0
	// Bound even adversarially skewed input to 32 spatial cuts followed
	// by at most 16 balanced cuts. Every leaf owns exactly one face.
	mid := len(refs) / 2
	if len(refs) > 2 && depth < 32 {
		mid = geometrySplit(refs)
	}
	g.emit(index+1, refs[:mid], depth+1)
	g.emit(index+2*mid, refs[mid:], depth+1)
}

type geometryBin struct {
	geometryBox
	n int
}

func (b *geometryBin) add(c geometryBin) {
	if c.n == 0 {
		return
	}
	if b.n == 0 {
		*b = c
		return
	}
	b.include(c.geometryBox)
	b.n += c.n
}

func (b geometryBin) cost() float32 {
	d := b.hi.Subtract(b.lo)
	return float32(b.n) * (d[0]*d[1] + d[1]*d[2] + d[2]*d[0])
}

// Eight-bin surface area heuristic. Partition references in place without
// duplicating primitives or allocating temporary trees. Use the same bin
// expression for scoring and partitioning, including at the upper endpoint.
func geometrySplit(refs []geometryRef) int {
	const bins = 8
	best, axis, cut := float32(math.MaxFloat32), -1, 0
	var lower, upper matrix.Vec3T[float32]
	lower = refs[0].lo.Add(refs[0].hi)
	upper = lower
	for _, r := range refs[1:] {
		for k, x := range r.lo.Add(r.hi) {
			lower[k], upper[k] = min(lower[k], x), max(upper[k], x)
		}
	}
	bin := func(r geometryRef, k int) int {
		x := (r.lo[k] + r.hi[k] - lower[k]) / (upper[k] - lower[k])
		return min(bins-1, int(x*bins))
	}
	for k := range 3 {
		if lower[k] == upper[k] {
			continue
		}
		var buckets, suffix [bins]geometryBin
		for _, r := range refs {
			buckets[bin(r, k)].add(geometryBin{r.geometryBox, 1})
		}
		suffix[bins-1] = buckets[bins-1]
		for j := bins - 2; j > 0; j-- {
			suffix[j] = suffix[j+1]
			suffix[j].add(buckets[j])
		}
		var left geometryBin
		for j := 1; j < bins; j++ {
			left.add(buckets[j-1])
			if cost := left.cost() + suffix[j].cost(); cost < best {
				best, axis, cut = cost, k, j
			}
		}
	}
	if axis < 0 {
		return len(refs) / 2
	}
	mid := 0
	for i, r := range refs {
		if bin(r, axis) < cut {
			refs[i], refs[mid] = refs[mid], refs[i]
			mid++
		}
	}
	if mid == 0 || mid == len(refs) {
		return len(refs) / 2
	}
	return mid
}
