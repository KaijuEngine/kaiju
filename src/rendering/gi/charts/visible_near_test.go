// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

// One deterministic comparison. Test only original non-singleton anchors,
// never a newly added anchor. Two or more hits among eight cosine-stratified
// rays exceed the 12.5% proximity threshold in the dense control.
type visibleNear struct {
	eligible, rays, splits, visits, guards, moved int
}

var visibleNearDirections = func() (dirs [8]matrix.Vec3) {
	for i := range dirs {
		u := (float64(i) + .5) / 8
		s, c := math.Sincos(2 * math.Pi * (float64((3*i)%8) + .5) / 8)
		dirs[i] = matrix.NewVec3(math.Sqrt(u)*c, math.Sqrt(u)*s, math.Sqrt(1-u))
	}
	return
}()

func (n *visibleNear) close(tree *tinybvh.BVH, p, normal matrix.Vec3) bool {
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(normal[0]) > .8 {
		axis = matrix.Vec3{0, 1, 0}
	}
	tangent := axis.Cross(normal).Normal()
	bitangent := normal.Cross(tangent)
	start := p.Add(normal.Scale(1e-5))
	hits := 0
	n.eligible++
	for i, d := range visibleNearDirections {
		direction := tangent.Scale(d[0]).Add(bitangent.Scale(d[1])).Add(normal.Scale(d[2]))
		n.rays++
		if tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: direction, Limit: .25}) {
			hits++
		}
		if hits >= 2 {
			return true
		}
		if hits+7-i < 2 {
			return false
		}
	}
	return false
}

// Intrusive lists need two bytes per tile pixel per list. Slot 0 is the
// sentinel. Group membership and the farthest donor use original indices.
// The geometric guard and final lifted visibility audit are unchanged.
func (n *visibleNear) split(t *testing.T, s *visibleSupport, face uint32, p []matrix.Vec3, owner []int, coordinates []patchPoint, cuts []spanLine) {
	if s.detail == nil {
		t.Fatal("missing extent guards")
	}
	var head, next [256]uint16
	for i := len(owner) - 1; i >= 0; i-- {
		root := owner[i]
		if i != root {
			next[i] = head[root]
			head[root] = uint16(i + 1)
		}
	}
	for root, h := range head[:len(owner)] {
		if h == 0 || !n.close(s.tree, p[root], s.normals[face]) {
			continue
		}
		farthest, distance := 0, matrix.Float(0)
		size := 1
		for j := h; j != 0; j = next[j-1] {
			i := int(j - 1)
			n.visits++
			size++
			if d := p[i].Subtract(p[root]).LengthSquared(); d > distance {
				farthest, distance = i, d
			}
		}
		if distance == 0 {
			continue
		}
		n.splits++
		s.sites++
		owner[farthest] = farthest
		added := 1
	pixel:
		for j := h; j != 0; j = next[j-1] {
			i := int(j - 1)
			n.visits++
			if i == farthest || p[i].Subtract(p[farthest]).LengthSquared() >= p[i].Subtract(p[root]).LengthSquared() || s.detail.reject(t, p[farthest], p[i]) {
				continue
			}
			for _, cut := range cuts {
				n.guards++
				if n.guards > 1<<27 {
					t.Fatal("extra finite guard limit")
				}
				if cross, near := spanBarrier(coordinates[farthest], coordinates[i], cut); cross || near {
					continue pixel
				}
			}
			owner[i] = farthest
			added++
		}
		if added == 1 {
			s.singletons++
		}
		if size-added == 1 {
			s.singletons++
		}
		n.moved += added
	}
	if n.rays > 8*visibleSiteLimit || s.sites > visibleSiteLimit {
		t.Fatal("near split work or site limit", n.rays, s.sites)
	}
}

func TestVisibleNearProof(t *testing.T) {
	checkVisibleThinAndConcave(t, true, true, false)
	checkVisibleEmitter(t, true, true)
}

// Match the original emitter positions, phases and support exactly, then
// increase only the Monte Carlo density. Compare per-seed ratios against
// the same unsplit reference, retaining both estimates on rejection.
func TestVisibleNearConfidence(t *testing.T) {
	if os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_VISIBLE_REF=1")
	}
	for _, sealed := range []bool{true, false} {
		var absolute, energy [2][pairedSeeds]float64
		var truth [pairedSeeds]float64
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			parts, faces, q := worldEmitter(phase/32, sealed)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			var ids [2][]int
			for i, h := range q {
				ids[h.Face] = append(ids[h.Face], i)
			}
			var mapping [2][]int
			for mode := range 2 {
				s := newVisibleSupport(t, parts, l)
				s.detail = newVisibleDetail(t, parts, l)
				if mode == 1 {
					s.refine = &visibleNear{}
				}
				mapping[mode] = make([]int, len(q))
				for face, indices := range ids {
					points := make([]matrix.Vec3, len(indices))
					for i, index := range indices {
						points[i] = q[index].Position
					}
					owners := make([]int, len(points))
					s.group(t, uint32(face), points, owners)
					for i, j := range owners {
						mapping[mode][indices[i]] = indices[j]
					}
				}
				if s.assigned != len(q) || s.validationBlocked != 0 || s.validationRays+s.sites != len(q) {
					t.Fatal("incomplete or blocked support")
				}
			}
			for seed := range pairedSeeds {
				values, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, q, 65536, uint64(0xd4050+seed))
				if err != nil {
					t.Fatal(err)
				}
				for i, value := range values {
					want := float64(value.RGB[0])
					truth[seed] += want
					if (want > 0) != (!sealed || q[i].Position[0] < phase/32) {
						t.Fatal("incorrect positive support")
					}
					for mode := range 2 {
						got := float64(values[mapping[mode][i]].RGB[0])
						if (got == 0) != (want == 0) {
							t.Fatal("lost positive or leak")
						}
						absolute[mode][seed] += math.Abs(got - want)
						energy[mode][seed] += got
					}
				}
			}
		}
		for mode := range 2 {
			for seed, total := range truth {
				if total <= 0 {
					t.Fatal("empty control")
				}
				absolute[mode][seed] *= 100 / total
				energy[mode][seed] *= 100 / total
			}
			e, de := pairedInterval(absolute[mode])
			b, db := pairedInterval(energy[mode])
			rejected := e-de > 15 || b+db < 95 || b-db > 105
			t.Logf("sealed %v split %v: absolute %.3f +/- %.3f%% energy %.3f +/- %.3f%% confirmed rejection %v", sealed, mode == 1, e, de, b, db, rejected)
		}
	}
}
