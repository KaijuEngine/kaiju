//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// Replay the five-micron gap on the whole triangle. No boundary from
// the former grid can hide a failure to split at a lifted obstruction.
func TestPieceLiftedGap(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	for _, gap := range []matrix.Float{5e-6, .001} {
		parts := []Placement{
			{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
			{[]matrix.Vec3{{.4, -1, gap}, {.4, 1, gap}, {.4, 0, 1}}, []uint32{0, 1, 2}},
		}
		for _, busy := range []bool{false, true} {
			if busy {
				// Force the spatial builder past its four-obstacle fallback.
				// Both probes stay in the left child of the x=.5 split.
				for _, x := range []matrix.Float{.55, .6, .65, .7, .75} {
					parts = append(parts, Placement{[]matrix.Vec3{{x, -1, 0}, {x, 1, 0}, {x, 0, 1}}, []uint32{0, 1, 2}})
				}
			}
			l, _ := contactFixture(t, parts)
			_, axes, _ := cacheFixture(t, parts, l)
			a := axes[0]
			a.Cols, a.Rows = 1, 1
			s := newVisibleSupport(t, parts, l)
			for _, spatial := range []bool{false, true} {
				r, err := buildRegionPartition(parts, l, axes, cacheLifted, &pieceStats{spatial: spatial})
				if err != nil || len(r.Roots) != len(parts) {
					t.Fatal("piece roots", err, len(r.Roots))
				}
				if busy && spatial {
					root := r.Roots[0]
					if root == cacheUnknown || root&cacheBranch == 0 {
						t.Fatal("missing spatial branch", gap)
					}
					node := r.Nodes[root&^cacheBranch:]
					// Receiver axes map world x to u=4*x.
					if math.Float32frombits(node[0]) != 1 || math.Float32frombits(node[1]) != 0 || math.Float32frombits(node[2]) != -2 {
						t.Fatal("expected spatial midpoint split", gap)
					}
				}
				x, y := matrix.Vec3{.375, .125, 0}, matrix.Vec3{.43, .13, 0}
				left, right := r.locate(t, a, 0, x), r.locate(t, a, 0, y)
				if left == cacheUnknown || right == cacheUnknown || (left != right) != (gap < 1e-5) ||
					secondaryBlocked(s, 0, x, r.Anchors[left]) || secondaryBlocked(s, 0, y, r.Anchors[right]) {
					t.Fatal("wrong lifted split", gap, busy, spatial, left, right)
				}
			}
		}
	}
}

// Traverse the packed branches and reconstruct their actual convex
// polygons. Count unknown area, including whole subtrees collapsed to
// one unknown key. Areas sum the mesh surfaces, not screen coverage.
func TestPieceCost(t *testing.T) {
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
			faces, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			axes := make([]CacheAxes, len(faces))
			for i, f := range faces {
				a := newPrimitiveAddress(f)
				axes[i] = CacheAxes{a.o, a.u.Scale(4), a.v.Scale(4), a.cols, a.rows}
			}
			stats := pieceStats{spatial: os.Getenv("KAIJU_GI_SPATIAL_PIECES") == "1"}
			r, err := buildRegionPartition(parts, l, axes, cacheLifted, &stats)
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Roots) != len(faces) || len(r.Nodes)%5 != 0 || len(r.Anchors) != len(r.Faces) {
				t.Fatal("invalid streams")
			}
			s := newVisibleSupport(t, parts, l)
			var unknownRoots, unknown, split, small, large, peak, visits, skips, blocked int
			var total, smallArea, largeArea, lost float64
			for i, a := range axes {
				frame, err := makeCacheFrame(a, faces[i])
				if err != nil {
					t.Fatal(err)
				}
				a.Cols, a.Rows = 1, 1
				root := r.Roots[i]
				if root == cacheUnknown {
					unknownRoots++
				} else if root&cacheBranch != 0 {
					split++
				}
				tri := exteriorFace(faces[i])
				total += tri[1].Subtract(tri[0]).Cross(tri[2].Subtract(tri[0])).Length() / 2
				var visit func(uint32, cachePoly, int)
				visit = func(k uint32, p cachePoly, depth int) {
					if depth > cacheMaxDepth {
						t.Fatal("depth limit exceeded")
					}
					peak = max(peak, depth)
					if k != cacheUnknown && k&cacheBranch != 0 {
						node := r.Nodes[k&^cacheBranch:]
						line := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
						visit(node[3], p.clip(line, true), depth+1)
						visit(node[4], p.clip(line, false), depth+1)
						return
					}
					var points [len(p.points)]contactPoint
					var area, diameter2 float64
					for j, uv := range p.points[:p.n] {
						x := frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
						points[j] = x
						for _, y := range points[:j] {
							diameter2 = max(diameter2, x.Subtract(y).LengthSquared())
						}
						if j >= 2 {
							area += points[j-1].Subtract(points[0]).Cross(x.Subtract(points[0])).Length() / 2
						}
					}
					if k == cacheUnknown {
						unknown++
						lost += area
						return
					}
					q := r.Anchors[k]
					if r.Faces[k] != uint32(i) || r.locate(t, a, i, q) != k {
						t.Fatal("anchor round trip", i, k)
					}
					if diameter2 < .25*.25 {
						small++
						smallArea += area
					} else {
						large++
						largeArea += area
					}
					// Probe strictly inside the edges, accepting only packed
					// points that round-trip. No all-segments inference.
					for _, v := range points[:p.n] {
						x := v.Scale(.98).Add(cacheWorld(q).Scale(.02))
						w := matrix.NewVec3(x[0], x[1], x[2])
						if r.locate(t, a, i, w) != k {
							skips++
							continue
						}
						visits++
						if secondaryBlocked(s, uint32(i), w, q) {
							blocked++
						}
					}
				}
				visit(root, frame.triangle, 0)
			}
			// Two affine FP32 projections per primitive in addition to
			// the root ID. One RGBA16F value on small pieces, three
			// coefficients on large ones. No staging or mesh duplication.
			stream := 4 * (len(r.Roots) + len(r.Nodes))
			support := stream + 32*len(faces)
			t.Logf("roots %d split %d wholly unknown %d, nodes %d max depth %d exhausted before collapse %d, unknown terminals %d", len(r.Roots), split, unknownRoots, len(r.Nodes)/5, peak, stats.depthExhausted, unknown)
			t.Logf("anchors %d diameter <25 cm %d (%.4f m2), larger %d (%.4f m2), unknown %.4f / %.4f m2 (%.4f%%). Witnesses %d skipped %d blocked %d",
				len(r.Anchors), small, smallArea, large, largeArea, lost, total, 100*lost/total, visits, skips, blocked)
			t.Logf("logical B: roots+nodes %d, support with axes %d, separate CPU positions+IDs %d, publication (1 or 3 RGBA16F) %d",
				stream, support, len(r.Faces)*16, 8*(small+3*large))
			if small+large != len(r.Faces) || math.Abs(smallArea+largeArea+lost-total) > 1e-6*total || blocked != 0 {
				t.Fatal("piece audit failed")
			}
		})
	}
}
