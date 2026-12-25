//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type freeNode [3]int32

type freeMask struct {
	base freeNode
	mask uint8
}

func (m freeMask) corner(i int) freeNode {
	p := m.base
	for k := range p {
		p[k] += int32((i >> k) & 1)
	}
	return p
}

// Bits of m which survive in the other stencil. The same physical
// corner can have a different local bit across a grid boundary.
func (m freeMask) common(other freeMask) uint8 {
	if m.base == other.base {
		return m.mask & other.mask
	}
	var result uint8
next:
	for i := range 8 {
		if m.mask&(1<<i) == 0 {
			continue
		}
		j := 0
		for k, x := range m.corner(i) {
			d := x - other.base[k]
			if d < 0 || d > 1 {
				continue next
			}
			j |= int(d) << k
		}
		if other.mask&(1<<j) != 0 {
			result |= 1 << i
		}
	}
	return result
}

// Keep the lifted origin, trilinear weights, outward test and closed
// endpoint guard identical to airField.read, before normalization.
func freeStencil(s *areaWorld, face uint32, p matrix.Vec3) (freeMask, int, matrix.Float) {
	n := s.normals[face]
	o := p.Add(s.lifts[face])
	var m freeMask
	var frac matrix.Vec3
	var weight matrix.Float
	for k, x := range o {
		m.base[k] = int32(math.Floor(float64(x) * 2))
		frac[k] = x*2 - matrix.Float(m.base[k])
	}
	outward := 0
	for i := range 8 {
		var node matrix.Vec3
		mass := matrix.Float(1)
		for k, x := range m.corner(i) {
			node[k] = matrix.Float(x) * .5
			if i&(1<<k) != 0 {
				mass *= frac[k]
			} else {
				mass *= 1 - frac[k]
			}
		}
		d := node.Subtract(o)
		if mass <= 0 || n.Dot(d) <= 0 {
			continue
		}
		outward++
		if !s.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: d, Limit: 1 + 1e-5}) {
			m.mask |= 1 << i
			weight += mass
		}
	}
	return m, outward, weight
}

// Traverse the actual projected contact tree, including both children
// of every split. The anchor and near-vertex witnesses are inside the
// convex leaf and must round-trip through the original address function.
// Differences disprove a constant support set. Agreement over finitely
// many samples does not certify the whole region.
func TestFreeSpaceCost(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r, axes, base := cacheFixture(t, parts, l)
			faces, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			triangles, donors := visibleDonors(t, dir, name, parts)
			s := newAreaWorld(t, triangles, donors)
			nodes := map[freeNode]bool{}
			anchors := make([]freeMask, len(r.Faces))
			record := func(m freeMask, anchor bool) {
				for i := range 8 {
					if m.mask&(1<<i) != 0 {
						p := m.corner(i)
						nodes[p] = anchor || nodes[p]
					}
				}
			}
			var leaves, links, noOutward, blocked, weak, witnesses, missing, roundMiss int
			var changed, maskSplit, cellSplit, sameCellSplit, lostCommon, gainedSupport int
			for i, a := range axes {
				frame, err := makeCacheFrame(a, faces[i])
				if err != nil {
					t.Fatal(err)
				}
				var visit func(uint32, cachePoly)
				visit = func(k uint32, p cachePoly) {
					if k == cacheUnknown {
						return
					}
					if k&cacheBranch != 0 {
						node := r.Nodes[k&^cacheBranch:]
						line := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
						visit(node[3], p.clip(line, true))
						visit(node[4], p.clip(line, false))
						return
					}
					if p.n < 3 || r.Faces[k] != uint32(i) || r.locate(t, a, base[i], r.Anchors[k]) != k {
						t.Fatal("invalid leaf", k)
					}
					leaves++
					m, outward, weight := freeStencil(s, uint32(i), r.Anchors[k])
					anchors[k] = m
					record(m, true)
					links += bits.OnesCount8(m.mask)
					if outward == 0 {
						noOutward++
					} else if m.mask == 0 {
						blocked++
					} else if weight < .20 {
						weak++
					}
					var center cacheUV
					for _, q := range p.points[:p.n] {
						center = center.Add(q)
					}
					center = center.Scale(1 / float64(p.n))
					common := m.mask
					var different, mask, cell, same bool
					for _, q := range p.points[:p.n] {
						uv := q.Scale(.98).Add(center.Scale(.02))
						w := frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
						v := matrix.NewVec3(w[0], w[1], w[2])
						if r.locate(t, a, base[i], v) != k {
							roundMiss++
							continue
						}
						other, _, _ := freeStencil(s, uint32(i), v)
						record(other, false)
						witnesses++
						if other.mask == 0 {
							missing++
						}
						mask = mask || m.mask != other.mask
						cell = cell || m.base != other.base
						same = same || m.base == other.base && m.mask != other.mask
						match := m.common(other)
						common &= match
						different = different || match != m.mask || bits.OnesCount8(m.mask) != bits.OnesCount8(other.mask)
					}
					if different {
						changed++
					}
					if mask {
						maskSplit++
					}
					if cell {
						cellSplit++
					}
					if same {
						sameCellSplit++
					}
					if common == 0 && m.mask != 0 {
						lostCommon++
					}
					if different && m.mask == 0 {
						gainedSupport++
					}
				}
				for y := range a.Rows {
					row := frame.triangle.clip(cacheLine{0, 1, -float32(y)}, false)
					row = row.clip(cacheLine{0, 1, -float32(y + 1)}, true)
					for x := range a.Cols {
						cell := row.clip(cacheLine{1, 0, -float32(x)}, false)
						cell = cell.clip(cacheLine{1, 0, -float32(x + 1)}, true)
						visit(r.Roots[base[i]+y*a.Cols+x], cell)
					}
				}
			}
			anchorNodes := 0
			for _, a := range nodes {
				if a {
					anchorNodes++
				}
			}
			// A pairwise disjoint subset needs at least one distinct
			// node each even if all other valid weights may be dropped.
			used := map[freeNode]bool{}
			disjoint := 0
			for size := 1; size <= 8; size++ {
			next:
				for _, m := range anchors {
					if bits.OnesCount8(m.mask) != size {
						continue
					}
					for i := range 8 {
						if m.mask&(1<<i) != 0 && used[m.corner(i)] {
							continue next
						}
					}
					for i := range 8 {
						if m.mask&(1<<i) != 0 {
							used[m.corner(i)] = true
						}
					}
					disjoint++
				}
			}
			if leaves != len(r.Faces) || name == "nocturne" && leaves != 227463 || disjoint > anchorNodes {
				t.Fatal("fixture or count mismatch", leaves)
			}
			t.Logf("anchors %d links %d unique nodes %d (budget 8192), disjoint nonempty sets %d. Stranded %d = no outward %d + blocked %d",
				leaves, links, anchorNodes, disjoint, noOutward+blocked, noOutward, blocked)
			t.Logf("positive weight below 0.20 at %d anchors. Including stranded anchors %d near-contact cases", weak, weak+noOutward+blocked)
			t.Logf("additional witnesses %d missing %d round-trip skips %d combined unique nodes %d. Leaves with changed physical set %d, split bit mask %d, changed grid cell %d, same-cell mask split %d, supported anchor with no common node %d, stranded anchor with supported witness %d",
				witnesses, missing, roundMiss, len(nodes), changed, maskSplit, cellSplit, sameCellSplit, lostCommon, gainedSupport)
		})
	}
}
