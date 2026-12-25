//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Area integrals over the original Vermilion triangles and the empirical
// receiver distribution (pixel count times tap weight). All quantities
// except total area are restricted to lit donor points. Geometry is
// cos(receiver) cos(donor) / (pi distance^2), V is exact visibility.
type balanceMoment struct {
	area, lit, L, G, V, LG, LGV, mis, capped float64
}

func (m *balanceMoment) add(area, L, G, V, GV, mis, capped float64) {
	m.area += area
	if L == 0 {
		return
	}
	m.lit += area
	m.L += area * L
	m.G += area * G
	m.V += area * V
	m.LG += area * L * G
	m.LGV += area * L * GV
	m.mis += area * L * mis
	m.capped += area * L * capped
}

// Product of the first six factors equals the unfiltered, unnormalised
// red integral. The final two factors apply MIS and the actual gain cap.
func (m balanceMoment) factors() [8]float64 {
	return [8]float64{m.lit, m.L / m.lit, m.G / m.lit, m.V / m.lit, m.LG * m.lit / (m.L * m.G), m.LGV * m.lit / (m.LG * m.V), m.mis / m.LGV, m.capped / m.mis}
}

type balancePatchRow struct {
	o, n    matrix.Vec3
	divisor float64
	weights [8]float64
}

type balancePatch struct {
	b                      *balanceReplay
	rows                   []balancePatchRow
	truth, actual, angular [8]float64
}

func newBalancePatch(t *testing.T, w *reflectorWorld, a *PieceAtlas, b *balanceReplay, from, to []int) *balancePatch {
	x := &balancePatch{b: b}
	row := make([]int, a.Width*a.Height)
	for i, at := range a.Taps {
		row[at] = i + 1
	}
	weights := make([][8]float64, len(a.Taps))
	for j, p := range balancePoses[1:9] {
		lamp := b.lamps[j+1]
		q, count := w.patch(t, p[0], p[1], lamp, false)
		ref, err := chartref.Evaluate(w.faces, []incident.Source{lamp}, w.delta, q, 4096, 0xbd651a4+uint64(p[0]))
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range q {
			v.Face = to[v.Face]
			scale := float64(count[i]) / float64(p[1])
			x.truth[j] += scale * float64(ref[i].RGB[0])
			pieceTransferTaps(a, v, func(at int, f matrix.Float) {
				if f <= 0 {
					return
				}
				if row[at] == 0 {
					t.Fatal("missing row", at)
				}
				weights[row[at]-1][j] += scale * float64(f)
			})
		}
	}
	for i, u := range weights {
		if u == ([8]float64{}) {
			continue
		}
		r := b.evaluate(i, a.Queries[i], from)
		id := a.Queries[i].Face
		x.rows = append(x.rows, balancePatchRow{r.receiver.Position.Add(b.lifts[id]), b.normals[id], float64(max(1, r.result.gain)), u})
		for j, f := range u {
			v := r.result.sum[j+1]
			x.actual[j] += f * float64(v.rgb[0]-v.black[0])
			x.angular[j] += f * float64(v.angularRed)
		}
	}
	t.Logf("public hidden patch union=%d receiver rows", len(x.rows))
	return x
}

func (x *balancePatch) add(out *[8]balanceMoment, s balanceEndpoint, area float64) {
	b := x.b
	var g, v, gv, m, c [8]float64
	for _, r := range x.rows {
		d := s.p.Subtract(r.o)
		rr := float64(d.LengthSquared())
		G := float64(max(0, d.Dot(r.n))) * float64(max(0, -d.Dot(b.normals[s.id]))) / (math.Pi * rr * rr)
		V := 0.
		if G > 0 {
			h, hit := b.tree.Intersect(tinybvh.Ray{Origin: r.o, Direction: d.Normal(), Limit: 4e6})
			if hit && int(h.Prim) == s.id {
				V = 1
			}
		}
		pdf := float64(b.density[s.id])
		M := G * V * pdf / (pdf + 32*G)
		for j, w := range r.weights {
			g[j] += w * G
			v[j] += w * V
			gv[j] += w * G * V
			m[j] += w * M
			c[j] += w * M / r.divisor
		}
	}
	for j := range out {
		out[j].add(area, float64(s.light[j+1][0]), g[j], v[j], gv[j], m[j], c[j])
	}
}

func (x *balancePatch) measure(t *testing.T, from []int) {
	b := x.b
	var sparse, dense [8]balanceMoment
	t.Log("factors: lit area, mean lit radiance, mean geometric kernel, clear fraction, L×G covariance multiplier, LG×V covariance multiplier, MIS fraction, gain cap fraction")
	for i, red := range b.verm {
		if !red {
			continue
		}
		f := b.faces[i].P
		area := float64(f[1].Subtract(f[0]).Cross(f[2].Subtract(f[0])).Length()) * .5
		var beforeS, beforeD [8]float64
		for j := range sparse {
			beforeS[j] = sparse[j].capped
			beforeD[j] = dense[j].capped
		}
		n := 0
		for _, s := range b.points {
			if s.id == i {
				n++
			}
		}
		for _, s := range b.points {
			if s.id == i {
				x.add(&sparse, s, area/float64(n))
			}
		}
		// Uniform area. Use independent scrambled Hammersley batches
		// with transposed strata relative to the fixed proposal.
		const batches, size = 8, 8192
		rng := rand.New(rand.NewPCG(0x6ea31b, uint64(i)))
		for range batches {
			shift := rng.Uint64()
			for k := range size {
				r := math.Sqrt((float64(bits.Reverse32(uint32(k))^uint32(shift)) + .5) * 0x1p-32)
				v := (float64(k) + (float64(uint32(shift>>32))+.5)*0x1p-32) / size
				s := b.endpoint(i, matrix.Float(r*v), matrix.Float(r*(1-v)))
				x.add(&dense, s, area/(batches*size))
			}
		}
		for _, j := range []int{0, 6} {
			a, d := sparse[j].capped-beforeS[j], dense[j].capped-beforeD[j]
			if a > 0 || d > 0 {
				t.Logf("tick=%d Vermilion public=%d player=%d n=%d sparse=%.7g dense=%.7g deltaPublicR=%.4fpp", balancePoses[j+1][0], from[i], i, n, a, d, 100*(a-d)/x.truth[j])
			}
		}
	}
	for j, s := range sparse {
		d := dense[j]
		ratios, detailed := s.factors(), d.factors()
		product := 1.
		for k := range ratios {
			ratios[k] /= detailed[k]
			product *= ratios[k]
		}
		if math.Abs(product-s.capped/d.capped) > 1e-8 || math.Abs(x.actual[j]-x.angular[j]-s.capped) > 2e-7 {
			t.Fatal("factor identity", j, product, s, d, x.actual[j], x.angular[j])
		}
		t.Logf("tick=%d donorArea=%.7f sparseFactors=%.7f denseFactors=%.7f ratios=%.6f ratioProduct=%.6f", balancePoses[j+1][0], d.area, s.factors(), detailed, ratios, product)
		t.Logf("tick=%d publicR=%.7f relative%% denseAll=%.4f denseAreaMIS=%.4f denseAreaCapped=%.4f sparseAll=%.4f sparseAreaMIS=%.4f sparseAreaCapped=%.4f actualAngular=%.4f actualFull=%.4f", balancePoses[j+1][0], x.truth[j], 100*d.LGV/x.truth[j], 100*d.mis/x.truth[j], 100*d.capped/x.truth[j], 100*s.LGV/x.truth[j], 100*s.mis/x.truth[j], 100*s.capped/x.truth[j], 100*x.angular[j]/x.truth[j], 100*x.actual[j]/x.truth[j])
	}
}

// Test the specific raw support loss against actual closed geometry.
// A point strictly inside an outward convex solid can only hit its
// back faces first unless some other triangle also enters that solid.
func balanceBuriedSite(t *testing.T, w *reflectorWorld, q chartref.Query, lamp incident.Source) {
	parts := visibleParts(t, os.Getenv("KAIJU_GI_CHART_INPUT"), "gallery")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	shells, owner := exposedVolumes(t, parts, geo)
	o := q.Position.Add(w.lifts[q.Face])
	for _, shell := range shells {
		inside := true
		for _, plane := range shell.planes {
			if plane.distance(visibleWorld(o)) >= 0 {
				inside = false
				break
			}
		}
		if !inside {
			continue
		}
		var label string
		enter := 0
		for i, face := range geo {
			if owner[i] == shell.owner {
				label = w.names[i]
				continue
			}
			c := face.bounds()
			cross := true
			for k := range 3 {
				if c.hi[k] <= shell.bounds.lo[k] || c.lo[k] >= shell.bounds.hi[k] {
					cross = false
				}
			}
			if cross {
				enter++
			}
		}
		t.Logf("insideClosedConvex=%s lowClearanceUm=(%v) highClearanceUm=(%v) otherTrianglesWithInteriorAABBOverlap=%d", label, o.Subtract(shell.bounds.lo).Scale(1e6), shell.bounds.hi.Subtract(o).Scale(1e6), enter)
		if enter != 0 {
			t.Fatal("interior blocker unresolved")
		}
		// Replay chartref's exact original ray seed and show which
		// mathematically nearer shell intersection was skipped.
		n := w.normals[q.Face]
		u := matrix.Vec3{1, 0, 0}.Cross(n).Normal()
		v := n.Cross(u)
		key := uint64(q.Face)
		for _, p := range q.Position {
			key = (key ^ math.Float64bits(float64(p))) * 0x9e3779b97f4a7c15
			key ^= key >> 32
		}
		rng := rand.NewPCG(0xc5be3741, key)
		for batch := range 8 {
			shift := rng.Uint64()
			for j := range 2048 {
				z := (float64(j) + (float64(uint32(shift))+.5)*0x1p-32) / 2048
				ang := (float64(bits.Reverse32(uint32(j))^uint32(shift>>32)) + .5) * 0x1p-32
				s, c := math.Sincos(2 * math.Pi * ang)
				d := u.Scale(matrix.Float(math.Sqrt(z) * c)).Add(v.Scale(matrix.Float(math.Sqrt(z) * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
				h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax})
				if !ok || w.normals[h.Prim].Dot(d) >= 0 {
					continue
				}
				f := w.faces[h.Prim].P
				p := f[0].Add(f[1].Subtract(f[0]).Scale(h.U)).Add(f[2].Subtract(f[0]).Scale(h.V))
				if w.normals[h.Prim].Dot(lamp.Position.Subtract(p)) <= 0 {
					continue
				}
				start := p.Add(w.lifts[h.Prim])
				if w.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: lamp.Position.Subtract(start), Limit: 1}) {
					continue
				}
				exit := math.Inf(1)
				for _, plane := range shell.planes {
					den := plane.normal.Dot(visibleWorld(d))
					if den > 0 {
						exit = min(exit, -plane.distance(visibleWorld(o))/den)
					}
				}
				t.Logf("raw positive batch=%d sample=%d ray=(%v) firstBVH=%s face=%d t=%.10g shellExit=%.10g", batch, j, d, w.names[h.Prim], h.Prim, h.T, exit)
				geometry := chartref.Geometry{Tree: w.tree, Faces: w.faces}
				corrected, ok := geometry.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax}, false)
				if !ok || owner[corrected.Prim] != shell.owner || math.Abs(corrected.T-exit) > 1e-12 {
					t.Fatalf("reference disagrees with convex exit: %v want %g", corrected, exit)
				}
				t.Logf("corrected shell=%d t=%.10g u=%g v=%g", corrected.Prim, corrected.T, corrected.U, corrected.V)
				t.Logf("original ray origin=%g direction=%g exit=%g", [3]matrix.Float(o), [3]matrix.Float(d), [3]matrix.Float(o.Add(d.Scale(matrix.Float(exit)))))
				for k, f := range w.faces {
					if owner[k] != shell.owner || w.normals[k].Dot(d) <= 0 {
						continue
					}
					a := f.P
					distance := w.normals[k].Dot(a[0].Subtract(o)) / w.normals[k].Dot(d)
					if math.Abs(float64(distance)-exit) > 1e-9 {
						continue
					}
					tr, u, v, hit := tinybvh.IntersectTriangle(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax}, a[0], a[1], a[2])
					t.Logf("original scalar shell=%d vertices=%g t=%g u=%g v=%g hit=%v", k, [3][3]matrix.Float{a[0], a[1], a[2]}, tr, u, v, hit)
				}
			}
		}
		return
	}
	t.Fatal("missing candidate volume")
}

func balanceLostSite(t *testing.T, w *reflectorWorld, a *PieceAtlas, b *balanceReplay, from []int) {
	var q []chartref.Query
	var rows []balanceRow
	for i := 0; i < len(a.Taps); i += 251 {
		r := b.evaluate(i, a.Queries[i], from)
		q = append(q, r.receiver)
		rows = append(rows, r)
	}
	lamp := b.lamps[0]
	ref, err := chartref.Evaluate(w.faces, []incident.Source{lamp}, w.rho, q, 16384, 0xc5be3741)
	if err != nil {
		t.Fatal(err)
	}
	lost := 0
	replayed := false
	for i, r := range rows {
		if ref[i].RGB[0] > 0 && r.result.sum[0].rgb[0] == 0 {
			lost++
		}
		// The historical FP32 witness remains in the original public stride,
		// even when the corrected reference no longer reports a positive.
		if 251*i != 29367 {
			continue
		}
		replayed = true
		v := r.receiver
		t.Logf("historical witness row=%d tap=%d public=%d player=%d object=%s pos=(%v) normal=(%v) visibleArea=%d blocked=%d angular=%d blackTerms=%d gain=%.7f ref=(%v) sigma=(%v)", 251*i, a.Taps[251*i], v.Face, a.Queries[251*i].Face, w.names[v.Face], v.Position, w.normals[v.Face], r.area, r.blocked, r.angular, r.black, r.result.gain, ref[i].RGB, ref[i].StdErr)
		c := conditionalTrace{byFace: map[int]int{}, shadowByObject: map[int]int{}}
		pw := pairedWorld{tree: w.tree, faces: w.faces, donors: w.donors, normals: w.normals, lifts: w.lifts, object: make([]int, len(w.faces)), light: lamp}
		for j := range pw.object {
			pw.object[j] = j / 12
		}
		cr := conditionalResult{trace: &c}
		cr.evaluate(&pw, v, make([]conditionalHit, 0, 65536))
		t.Logf("independent cosine RGB=(%v) visible=%d/%d first=%d", cr.full, cr.visible, cr.pool, c.first)
		byFace := map[int]int{}
		var positive []int
		for _, p := range c.positive {
			if byFace[p.face] == 0 {
				positive = append(positive, p.face)
			}
			byFace[p.face]++
		}
		slices.Sort(positive)
		for _, id := range positive {
			t.Logf("lost receiver donor=%d %s hits=%d", id, w.names[id], byFace[id])
		}
		var estimates []float64
		for j := range 8 {
			est, err := chartref.Evaluate(w.faces, []incident.Source{lamp}, w.rho, []chartref.Query{v}, 65536, 0x19ed20+uint64(j))
			if err != nil {
				t.Fatal(err)
			}
			estimates = append(estimates, float64(est[0].RGB[0]))
		}
		t.Logf("independent red at 65536 directions per seed=%g", estimates)
		balanceBuriedSite(t, w, v, lamp)
		if ref[i] != (chartref.Estimate{}) || slices.Max(estimates) != 0 {
			t.Fatal("reference leaked from inside certified volume")
		}
	}
	if !replayed || lost != 0 {
		t.Fatalf("replayed=%v lost=%d", replayed, lost)
	}
}

func TestBalanceGalleryCause(t *testing.T) {
	dir, path, placements := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_INTERVAL_INPUT"), os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS")
	if dir == "" || path == "" || placements == "" || matrix.FloatBits != 32 {
		t.Skip("requires Gallery ring replay")
	}
	w := newReflectorWorld(t, dir)
	a, from, to := hitGalleryGeometry(t, dir, path, placements)
	b := newBalanceReplay(t, w, from)
	balanceLostSite(t, w, &a, b, from)
	patch := newBalancePatch(t, w, &a, b, from, to)
	patch.measure(t, from)
}
