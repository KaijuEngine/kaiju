// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

// A tile may contain many placements. A group below always belongs to
// one original triangle, whose projection is convex. Test the actual
// finite contacts on this face before sharing any one of its pixels.
type visibleSupport struct {
	ramp                                                                      *visibleRamp
	refine                                                                    *visibleNear
	detail                                                                    *visibleDetail
	layout                                                                    Layout
	cuts                                                                      [][]spanLine
	uncertain                                                                 []bool
	tree                                                                      *tinybvh.BVH
	normals                                                                   []matrix.Vec3
	groups, singletons, maxGroup, maxRow, maxRelevant, sites, assigned        int
	rowTests, tests, visits, blocked, near, validationRays, validationBlocked int
	ambiguousFaces, coplanarFaces, uncertainHits, uncertainSites              int
}

func newVisibleSupport(t *testing.T, parts []Placement, l Layout) *visibleSupport {
	c, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	n := len(l.FaceChart)
	s := &visibleSupport{layout: l, cuts: make([][]spanLine, n), uncertain: make([]bool, n), ambiguousFaces: len(c.Ambiguous), coplanarFaces: len(c.Coplanar)}
	for _, pairs := range [][][2]uint32{c.Ambiguous, c.Coplanar} {
		for _, pair := range pairs {
			s.uncertain[pair[0]], s.uncertain[pair[1]] = true, true
		}
	}
	toPoint := func(v matrix.Vec2) patchPoint { return patchPoint{float64(float32(v[0])), float64(float32(v[1]))} }
	for _, cut := range c.Segments {
		s.cuts[cut.Face] = append(s.cuts[cut.Face], spanLine{toPoint(cut.A), toPoint(cut.B)})
	}
	vertices := make([]matrix.Vec3, 0, n*3)
	for _, part := range parts {
		for _, i := range part.Indices {
			vertices = append(vertices, part.Positions[i])
		}
	}
	for i := 0; i < len(vertices); i += 3 {
		u, v := vertices[i+1].Subtract(vertices[i]), vertices[i+2].Subtract(vertices[i])
		s.normals = append(s.normals, u.Cross(v).Normal())
	}
	s.tree, err = tinybvh.New(vertices, nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Assign actual covered pixels, not a synthetic surface at a tile center.
// The first pass uses FP32-quantized projected contacts and point positions.
// A separate, lifted BVH ray audits each accepted nontrivial segment against
// the original world geometry. The audit never changes an assignment.
func (s *visibleSupport) group(t *testing.T, face uint32, positions []matrix.Vec3, assignment []int) int {
	if len(positions) == 0 || len(positions) > 256 || len(assignment) != len(positions) {
		t.Fatal("invalid tile group")
	}
	var local [256]patchPoint
	var ids [256]int
	left := ids[:len(positions)]
	c := s.layout.Charts[s.layout.FaceChart[face]]
	lo, hi := patchPoint{math.Inf(1), math.Inf(1)}, patchPoint{math.Inf(-1), math.Inf(-1)}
	for i, p := range positions {
		left[i] = i
		v := c.Texel(p)
		for k := range 2 {
			x := float64(float32(v[k]))
			local[i][k] = x
			lo[k], hi[k] = min(lo[k], x-spanEpsilon), max(hi[k], x+spanEpsilon)
		}
		assignment[i] = -1
	}
	row := s.cuts[face]
	s.groups++
	s.rowTests += len(row)
	s.maxRow = max(s.maxRow, len(row))
	if s.rowTests > 1<<26 {
		t.Fatal("visible contact row work cap")
	}
	var storage [256]spanLine
	relevant := storage[:0]
	for _, e := range row {
		if min(e.a[0], e.b[0]) > hi[0] || max(e.a[0], e.b[0]) < lo[0] ||
			min(e.a[1], e.b[1]) > hi[1] || max(e.a[1], e.b[1]) < lo[1] {
			continue
		}
		if len(relevant) == cap(relevant) {
			t.Fatal("tile contact cap")
		}
		relevant = append(relevant, e)
	}
	s.maxRelevant = max(s.maxRelevant, len(relevant))
	start := s.sites
	if s.detail != nil {
		left = s.detail.prepare(t, face, positions, left, assignment)
		isolated := len(positions) - len(left)
		s.sites += isolated
		s.assigned += isolated
		s.singletons += isolated
	}
	for len(left) > 0 {
		var sum patchPoint
		for _, i := range left {
			sum = sum.Add(local[i])
		}
		center := sum.Scale(1 / float64(len(left)))
		best, dist := left[0], math.Inf(1)
		for _, i := range left {
			d := local[i].Subtract(center)
			if r := d[0]*d[0] + d[1]*d[1]; r < dist {
				best, dist = i, r
			}
		}
		next := left[:0]
		size := 0
		s.visits += len(left)
		if s.visits > 1<<24 {
			t.Fatal("tile regroup work limit")
		}
	pixels:
		for _, i := range left {
			if i != best {
				if s.detail != nil && s.detail.reject(t, positions[best], positions[i]) {
					next = append(next, i)
					continue pixels
				}
				for _, e := range relevant {
					s.tests++
					if s.tests > 1<<27 {
						t.Fatal("finite guard work cap")
					}
					cross, near := spanBarrier(local[best], local[i], e)
					if cross || near {
						if cross {
							s.blocked++
						} else {
							s.near++
						}
						next = append(next, i)
						continue pixels
					}
				}
			}
			assignment[i] = best
			size++
		}
		if size == 0 {
			t.Fatal("no progress")
		}
		if size == 1 {
			s.singletons++
		}
		s.maxGroup = max(size, s.maxGroup)
		s.assigned += size
		s.sites++
		left = next
	}
	if s.refine != nil {
		s.refine.split(t, s, face, positions, assignment, local[:len(positions)], relevant)
	}
	if s.ramp != nil {
		s.ramp.fit(t, s, face, positions, assignment, local[:len(positions)], relevant)
	}
	for j, i := range assignment {
		if i < 0 || assignment[i] != i {
			t.Fatal("missing anchor")
		}
		if i != j {
			s.validationRays++
			start := positions[i].Add(s.normals[face].Scale(1e-5))
			if s.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: positions[j].Subtract(positions[i]), Limit: 1}) {
				s.validationBlocked++
			}
		}
	}
	if s.uncertain[face] {
		s.uncertainHits += len(positions)
		s.uncertainSites += s.sites - start
	}
	return s.sites - start
}

func checkVisibleSupport(t *testing.T, parts []Placement, l Layout, f visibleFrame, size int) {
	s := newVisibleSupport(t, parts, l)
	v := f.view
	stats := f.count(t, size, func(id uint32, pixels []int) int {
		var points [256]matrix.Vec3
		var assignment [256]int
		for i, j := range pixels {
			p := v.origin.Add(v.ray(j%v.width, j/v.width).Scale(f.depth[j]))
			points[i] = matrix.NewVec3(p[0], p[1], p[2])
		}
		return s.group(t, id, points[:len(pixels)], assignment[:len(pixels)])
	})
	if s.assigned != f.hits || stats.sites != s.sites || s.validationRays+s.sites != f.hits {
		t.Fatal("incomplete receiver assignment")
	}
	t.Logf("%d px finite: %d pixels, %d groups -> %d sites, %d singletons, peak %d/tile, max %d pixels/site. %d row tests, %d visits, %d finite tests (max %d cuts per face, %d relevant), %d blocked and %d inside guard", size, s.assigned, s.groups, s.sites, s.singletons, stats.peak, s.maxGroup, s.rowTests, s.visits, s.tests, s.maxRow, s.maxRelevant, s.blocked, s.near)
	t.Logf("audit: %d occluded / %d accepted lifted segments, %d ambiguous + %d coplanar pairs affect %d pixels in %d sites. Charging one per affected pixel costs %d sites", s.validationBlocked, s.validationRays, s.ambiguousFaces, s.coplanarFaces, s.uncertainHits, s.uncertainSites, s.sites-s.uncertainSites+s.uncertainHits)
	if s.validationBlocked != 0 || s.sites > visibleSiteLimit {
		t.Fatal("finite visible sharing rejected")
	}
}

func TestVisibleEmitter(t *testing.T) {
	checkVisibleEmitter(t, false, false)
}

func checkVisibleEmitter(t *testing.T, detail, refine bool) {
	// Force the original 120 probes per state into one tile to exercise
	// same-face sharing across a thin wall at five offsets. Light values
	// come from the independent emitter oracle, never the partitioner.
	for _, sealed := range []bool{true, false} {
		var errorSum, estimate, truth float64
		n, positive, sites := 0, 0, 0
		var stats visibleNear
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			parts, faces, q := worldEmitter(phase/32, sealed)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			s := newVisibleSupport(t, parts, l)
			if detail {
				s.detail = newVisibleDetail(t, parts, l)
			}
			if refine {
				s.refine = &stats
			}
			light, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, q, 16384, 71)
			if err != nil {
				t.Fatal(err)
			}
			blackout, err := chartref.EvaluateEmissive(faces, nil, nil, func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{} }, q, 16384, 71)
			if err != nil {
				t.Fatal(err)
			}
			for face := range 2 {
				var points []matrix.Vec3
				var ids []int
				for i, h := range q {
					if h.Face == face {
						points = append(points, h.Position)
						ids = append(ids, i)
					}
				}
				owner := make([]int, len(points))
				sites += s.group(t, uint32(face), points, owner)
				for i, anchor := range owner {
					if blackout[ids[i]] != (chartref.Estimate{}) || blackout[ids[anchor]] != (chartref.Estimate{}) {
						t.Fatal("nonzero blackout")
					}
					want, got := float64(light[ids[i]].RGB[0]), float64(light[ids[anchor]].RGB[0])
					if (want == 0) != (got == 0) || (want > 0) != (!sealed || points[i][0] < phase/32) {
						t.Fatal("incorrect emitter support", want, got)
					}
					if want > 0 {
						positive++
					}
					n++
					truth += want
					estimate += got
					errorSum += math.Abs(got - want)
				}
			}
			if s.validationBlocked != 0 || s.uncertainHits != 0 {
				t.Fatal("uncertified sharing", s.validationBlocked, s.uncertainHits)
			}
		}
		if n != 120 || truth <= 0 || sealed && positive != 60 || !sealed && positive != 120 {
			t.Fatal("missing controls")
		}
		if refine {
			t.Logf("sealed %v: %+v", sealed, stats)
		}
		t.Logf("sealed %v, %d probes, %d positive, %d sites, zero leaks or lost positives, adversarial single-tile absolute error %.2f%% energy %.2f%%", sealed, n, positive, sites, 100*errorSum/truth, 100*estimate/truth)
	}
}

func TestVisibleThinAndConcave(t *testing.T) {
	checkVisibleThinAndConcave(t, false, false, false)
}

func checkVisibleThinAndConcave(t *testing.T, detail, refine, ramp bool) {
	// Place all original thin-wall and U probes in one synthetic tile.
	// Even when both arms lie in one chart they must keep distinct owners.
	const x, half, gap = .125, 1. / 256, 1. / 64
	floor := func(x0, x1, z0, z1 matrix.Float) isolationQuad {
		return isolationQuad{matrix.Vec3{x0, 0, z0}, matrix.Vec3{x0, 0, z1}, matrix.Vec3{x1, 0, z0}}
	}
	arms := []isolationQuad{floor(-1, x-gap, -.5, 1), floor(x+gap, 1, -.5, 1)}
	for _, name := range []string{"walls", "separate", "courtyard"} {
		t.Run(name, func(t *testing.T) {
			quads := arms
			var probes []isolationProbe
			if name == "walls" {
				quads = []isolationQuad{
					{matrix.Vec3{x - half, 0, -1}, matrix.Vec3{x - half, 0, 1}, matrix.Vec3{x - half, 1, -1}},
					{matrix.Vec3{x + half, 0, 1}, matrix.Vec3{x + half, 0, -1}, matrix.Vec3{x + half, 1, 1}},
				}
				for _, z := range []matrix.Float{-.75, .0625, .625} {
					for _, y := range []matrix.Float{0, .125, .5, 1} {
						probes = append(probes, isolationProbe{0, matrix.Vec3{x - half, y, z}}, isolationProbe{1, matrix.Vec3{x + half, y, z}})
					}
				}
			} else {
				if name == "courtyard" {
					quads = append(quads, floor(-1, x-gap, -1, -.5), floor(x-gap, x+gap, -1, -.5), floor(x+gap, 1, -1, -.5))
				}
				for _, z := range []matrix.Float{-.25, .0625, .625} {
					for _, d := range []matrix.Float{.0625, 1. / 32, 1. / 8, 1. / 4} {
						probes = append(probes, isolationProbe{0, matrix.Vec3{x - d, 0, z}}, isolationProbe{1, matrix.Vec3{x + d, 0, z}})
					}
				}
			}
			parts := []Placement{isolationPlacement(quads...)}
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			s := newVisibleSupport(t, parts, l)
			if detail {
				s.detail = newVisibleDetail(t, parts, l)
			}
			if refine {
				s.refine = &visibleNear{}
			}
			if ramp {
				s.ramp = &visibleRamp{}
			}
			var groups [4][]matrix.Vec3
			for _, probe := range probes {
				q := quads[probe.quad]
				d := probe.point.Subtract(q.start)
				u, v := q.endU.Subtract(q.start), q.endV.Subtract(q.start)
				face := 2 * probe.quad
				if d.Dot(v)/v.LengthSquared() > d.Dot(u)/u.LengthSquared() {
					face++
				}
				groups[face] = append(groups[face], probe.point)
			}
			for face, points := range groups {
				if len(points) == 0 {
					continue
				}
				assignment := make([]int, len(points))
				s.group(t, uint32(face), points, assignment)
				for i, j := range assignment {
					if (points[i][0] < x) != (points[j][0] < x) {
						t.Fatal("shared opposite sides")
					}
					if ramp {
						b := s.ramp.blend[i]
						for _, id := range [2]int{b.a, b.b} {
							if (points[i][0] < x) != (points[id][0] < x) {
								t.Fatal("ramp crossed sides")
							}
						}
					}
				}
			}
			if s.validationBlocked != 0 || s.assigned != 24 || s.uncertainHits != 0 {
				t.Fatal("unresolved support", s.validationBlocked, s.assigned, s.uncertainHits)
			}
		})
	}
}
