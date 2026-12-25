//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

// Only exact Solids certificates qualify. All faces, including uncertified
// shells and buried pieces, remain in the original trace and raster meshes.
func exposedVolumes(t *testing.T, parts []Placement, geo []contactFace) ([]exteriorSolid, []int) {
	solids, owner, err := Solids(parts)
	if err != nil {
		t.Fatal(err)
	}
	var volumes []exteriorSolid
	for i, s := range solids {
		if !s.Convex || !s.Closed || s.Uncertain {
			continue
		}
		v := exteriorSolid{owner: i, bounds: geo[s.Faces[0]].bounds()}
		for _, face := range s.Faces {
			f := geo[face]
			b := f.bounds()
			v.bounds.lo = matrix.Vec3Min(v.bounds.lo, b.lo)
			v.bounds.hi = matrix.Vec3Max(v.bounds.hi, b.hi)
			p := exteriorFace(f)
			n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
			v.planes = append(v.planes, exteriorPlane{p[0], n.Scale(1 / n.Length())})
		}
		volumes = append(volumes, v)
	}
	t.Logf("certified convex volumes %d / %d", len(volumes), len(solids))
	return volumes, owner
}

// All vertices must clear every plane of ONE other volume. A linear
// functional attains its maximum on a convex piece at a vertex. Include
// both the fixed reconstruction lift and the adaptive first-hit lift,
// plus a margin for finite precision. Partial overlaps stay allocated.
func exposedBuried(volumes []exteriorSolid, points []contactPoint, lift, adaptive contactPoint, pad float64) bool {
next:
	for _, v := range volumes {
		for _, plane := range v.planes {
			extra := max(0., lift.Dot(plane.normal), adaptive.Dot(plane.normal))
			for _, p := range points {
				if !(plane.distance(p)+extra < -pad) {
					continue next
				}
			}
		}
		return true
	}
	return false
}

type exposedCount struct {
	small, large, rect, rows, active, unique int
	area                                     float64
}

// Use the tested reader's actual UV diameter, clipping order, FP32 taps
// and fallback. A face/point belongs to one piece, so deduplication can
// be local once all stored points round-trip to their original key.
func (c *exposedCount) add(b *pieceField, frame cacheFrame, poly cachePoly, key uint32, area float64) bool {
	c.area += area
	lo, hi := poly.points[0], poly.points[0]
	var span float64
	for i, p := range poly.points[:poly.n] {
		for k := range 2 {
			lo[k] = min(lo[k], p[k])
			hi[k] = max(hi[k], p[k])
		}
		for _, q := range poly.points[:i] {
			d := p.Subtract(q)
			span = max(span, matrix.Vec2Dot(d, d))
		}
	}
	face := int(b.r.Faces[key])
	a := b.r.Anchors[key]
	if span <= 1 {
		if _, _, owner := b.region(chartref.Query{Face: face, Position: a}); owner != key {
			b.t.Fatal("constant owner", key)
		}
		c.small++
		c.unique++
		return false
	}
	c.large++
	x0, x1 := int(math.Floor(lo[0])), int(math.Ceil(hi[0]))
	y0, y1 := int(math.Floor(lo[1])), int(math.Ceil(hi[1]))
	c.rect += (x1 - x0 + 1) * (y1 - y0 + 1)
	c.rows += y1 - y0 + 1
	points := map[matrix.Vec3]bool{}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if !pieceLatticeOverlap(&poly, float64(x), float64(y)) {
				continue
			}
			c.active++
			h := poly.clip(cacheLine{1, 0, -float32(x - 1)}, false)
			h = h.clip(cacheLine{1, 0, -float32(x + 1)}, true)
			h = h.clip(cacheLine{0, 1, -float32(y - 1)}, false)
			h = h.clip(cacheLine{0, 1, -float32(y + 1)}, true)
			p, ok := matrix.Vec3{}, false
			if h.n >= 3 {
				p, ok = frame.anchor(&h, cacheUV{float64(x), float64(y)})
			}
			if !ok {
				p = a
			}
			if _, _, owner := b.region(chartref.Query{Face: face, Position: p}); owner != key {
				b.t.Fatal("lattice owner", key)
			}
			points[p] = true
		}
	}
	c.unique += len(points)
	return true
}

func TestExposedPieceCost(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	t.Setenv("KAIJU_GI_SPATIAL_PIECES", "1")
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			b := newPieceField(t, parts, l)
			r := &b.r
			volumes, owner := exposedVolumes(t, parts, b.geo)
			// Audit the public tour separately, never using it to choose
			// volumes. Look for one separating plane per solid for the
			// entire eye-to-near-plane pyramid, and separately for the lamp.
			// This cannot establish safety for other eye or light origins.
			var cameraRisk, lampRisk int
			for tick := 10; tick <= 372; tick++ {
				v := visibleTourView(name, tick)
				light, _ := visibleLamp(name, tick)
				var corners [4]contactPoint
				for j := range corners {
					x := (float64(j%2) - .5) * float64(v.width) / v.focal
					y := (float64(j/2) - .5) * float64(v.height) / v.focal
					dir := v.forward.Add(v.right.Scale(x)).Add(v.down.Scale(y))
					corners[j] = v.origin.Add(dir.Scale(v.near))
				}
				for _, solid := range volumes {
					var cameraOut, lampOut bool
					for _, plane := range solid.planes {
						d := plane.distance(v.origin)
						for _, p := range corners {
							d = min(d, plane.distance(p))
						}
						cameraOut = cameraOut || d > contactTolerance
						lampOut = lampOut || plane.distance(cacheWorld(light.Position)) > contactTolerance
						if cameraOut && lampOut {
							break
						}
					}
					if !cameraOut {
						cameraRisk++
					}
					if !lampOut {
						lampRisk++
					}
				}
			}
			t.Logf("363 public poses: unresolved solid/eye-near pairs %d, solid/lamp pairs %d", cameraRisk, lampRisk)
			var keep, remove exposedCount
			var dropped, prunedRoots, subtrees, unary, noAxes, unknown int
			var uncertainArea float64
			var candidates []exteriorSolid
			for i, f := range b.geo {
				frame, err := makeCacheFrame(b.axes[i], f)
				if err != nil {
					t.Fatal(err)
				}
				candidates = candidates[:0]
				box := f.bounds()
				for _, v := range volumes {
					if owner[i] != v.owner && box.overlaps(v.bounds) {
						candidates = append(candidates, v)
					}
				}
				n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
				extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
				lift := cacheLift(f)
				adaptive := cacheWorld(n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent))))
				pad := contactTolerance + 8*float64(matrix.FloatEpsilon)*max(1., frame.scale)
				var visit func(uint32, cachePoly) (live, needsAxes bool)
				visit = func(key uint32, p cachePoly) (bool, bool) {
					if key != cacheUnknown && key&cacheBranch != 0 {
						node := r.Nodes[key&^cacheBranch:]
						line := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
						left, _ := visit(node[3], p.clip(line, true))
						right, _ := visit(node[4], p.clip(line, false))
						if !left && !right {
							dropped++
							return false, false
						}
						// An empty child cannot be bypassed: its side must
						// still reject shading. Count a possible unary encoding.
						if left != right {
							unary++
							if !left && node[3] != cacheUnknown && node[3]&cacheBranch != 0 ||
								!right && node[4] != cacheUnknown && node[4]&cacheBranch != 0 {
								subtrees++
							}
						}
						return true, true
					}
					var points [len(p.points)]contactPoint
					var area float64
					for j, q := range p.points[:p.n] {
						points[j] = frame.o.Add(frame.u.Scale(q[0])).Add(frame.v.Scale(q[1]))
						if j >= 2 {
							area += points[j-1].Subtract(points[0]).Cross(points[j].Subtract(points[0])).Length() / 2
						}
					}
					if key == cacheUnknown {
						unknown++
						uncertainArea += area
						return false, false
					}
					if exposedBuried(candidates, points[:p.n], lift, adaptive, pad) {
						remove.add(b, frame, p, key, area)
						return false, false
					}
					return true, keep.add(b, frame, p, key, area)
				}
				root := r.Roots[i]
				live, usesAxes := visit(root, frame.triangle)
				if !live && root != cacheUnknown {
					prunedRoots++
					if root&cacheBranch != 0 {
						subtrees++
					}
				}
				if !usesAxes {
					noAxes++
				}
			}
			if keep.small+keep.large+remove.small+remove.large != len(r.Faces) ||
				keep.unique+remove.unique != map[string]int{"gallery": 33095, "textured": 34986, "nocturne": 404206}[name] {
				t.Fatal("changed unpruned census", keep, remove)
			}
			// Same layouts as TestPieceLatticeCost, one RGBA16F copy.
			base := 36*len(r.Roots) + 4*len(r.Nodes) - 20*dropped
			dense := base + 8*keep.large
			clipped := dense + 4*(keep.large+keep.rows)
			dedup := clipped + 4*keep.large + 2*keep.active
			t.Logf("buried constants %d lattices %d distinct taps %d area %.4f m2. Remaining constants %d lattices %d distinct %d area %.4f m2. Unchanged unknown terminals %d area %.4f m2",
				remove.small, remove.large, remove.unique, remove.area, keep.small, keep.large, keep.unique, keep.area, unknown, uncertainArea)
			t.Logf("newly empty roots %d, maximal prunable branch subtrees %d, removed nodes %d/%d. Remaining unary nodes %d, direct constants or empty roots %d",
				prunedRoots, subtrees, dropped, len(r.Nodes)/5, unary, noAxes)
			t.Logf("saved B: tree %d, dense headers %d, dedup publication %d, CPU query stream %d. Remaining B support/publication dense %d/%d clipped %d/%d dedup %d/%d. Dedup margins vs 5/3 MB %+d/%+d",
				20*dropped, 8*remove.large, 8*remove.unique, 16*remove.unique, dense, 8*(keep.rect+keep.small), clipped, 8*(keep.active+keep.small), dedup, 8*keep.unique, 5_000_000-dedup, 3_000_000-8*keep.unique)
			t.Logf("alternative savings before indirection or packing overhead: unary child words %d B, unused axes %d B", 4*unary, 32*noAxes)
		})
	}
}
