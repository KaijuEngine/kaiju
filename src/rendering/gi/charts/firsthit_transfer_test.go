// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// Reconstruct the finite chart footprint in exported face order. This
// exercises the CPU operator with the actual texture inputs. It omits GPU
// half packing, raster precision, and the final material and camera response.
type transferReplay struct {
	layout  Layout
	width   int
	index   []int
	query   []firsthit.Query
	taps    []chartref.Query
	regions *CacheRegions
	axes    []CacheAxes
	base    []int
	t       *testing.T
}

func newTransferReplay(t *testing.T, parts []Placement) *transferReplay {
	if region := os.Getenv("KAIJU_GI_REGION_TRUTH"); region == "1" || region == "live" {
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		regions, axes, base := cacheFixture(t, parts, l)
		r := &transferReplay{layout: l, regions: &regions, axes: axes, base: base, t: t}
		for i, face := range regions.Faces {
			r.taps = append(r.taps, chartref.Query{Face: int(face), Position: regions.Anchors[i]})
		}
		return r
	}
	w, h := 256, 128
	l, err := BuildCompact(parts, w, h, 4)
	if err != nil {
		h = 256
		l, err = BuildCompact(parts, w, h, 2)
	}
	if err != nil {
		t.Fatal(err)
	}
	m, err := MapCenters(parts, l, w, h, false)
	if err != nil {
		t.Fatal(err)
	}
	support := SafeFootprints
	if mode := os.Getenv("KAIJU_GI_WEIGHTED"); os.Getenv("KAIJU_GI_INTERIOR") == "1" || mode == "variable" || mode == "quadrature" || mode == "patches" || mode == "shared" {
		support = InteriorFootprints
		t.Log("one-sided convex domains")
	}
	mask, err := support(parts, l, m, w, h)
	if err != nil {
		t.Fatal(err)
	}
	r := &transferReplay{layout: l, width: w, index: make([]int, len(mask))}
	for i, ok := range mask {
		if ok {
			p := m.Sites[i]
			u := p.Weights[1]
			r.query = append(r.query, firsthit.Query{Face: p.Face, U: u, V: min(1-u, p.Weights[2])})
			r.taps = append(r.taps, chartref.Query{Face: int(p.Face), Position: p.Position})
			r.index[i] = len(r.query)
		}
	}
	return r
}

// A zero tap loses its weight. Normalizing over surviving neighbors would
// silently score a different material from the hardware-filtered one.
func (r *transferReplay) sample(q chartref.Query, read func(int) matrix.Vec3) matrix.Vec3 {
	if r.regions != nil {
		i := r.regions.locate(r.t, r.axes[q.Face], r.base[q.Face], q.Position)
		if i == cacheUnknown {
			return matrix.Vec3{}
		}
		if int(r.regions.Faces[i]) != q.Face {
			r.t.Fatal("region owner changed")
		}
		return read(int(i))
	}
	c := r.layout.Charts[r.layout.FaceChart[q.Face]]
	uv := c.Texel(q.Position)
	lo, hi := c.Bounds()
	x, y := min(hi[0], max(lo[0], uv[0]))-.5, min(hi[1], max(lo[1], uv[1]))-.5
	var sum matrix.Vec3
	for k := range 4 {
		u, v := int(x)+k%2, int(y)+k/2
		w := (1 - matrix.Abs(x-matrix.Float(u))) * (1 - matrix.Abs(y-matrix.Float(v)))
		if w > 0 && r.index[v*r.width+u] != 0 {
			sum.AddAssign(read(r.index[v*r.width+u] - 1).Scale(w))
		}
	}
	return sum
}

func transferBarycentrics(faces []incident.Triangle, query []chartref.Query) []firsthit.Query {
	points := make([]firsthit.Query, len(query))
	for i, q := range query {
		p := faces[q.Face].P
		a := visibleWorld(p[0])
		u, v := visibleWorld(p[1]).Subtract(a), visibleWorld(p[2]).Subtract(a)
		n, w := u.Cross(v), visibleWorld(q.Position).Subtract(a)
		points[i] = firsthit.Query{Face: uint32(q.Face), U: matrix.Float(w.Cross(v).Dot(n) / n.LengthSquared()), V: matrix.Float(u.Cross(w).Dot(n) / n.LengthSquared())}
	}
	return points
}

// Probe the same directional estimator directly at the reference points.
// With fewer sampled rays than donor slots, all front hits are retained.
func transferExactHits(t *testing.T, faces []incident.Triangle, donors []visibleDonor, light incident.Source, query []chartref.Query) []matrix.Vec3 {
	points := transferBarycentrics(faces, query)
	field, err := firsthit.NewTransfer(faces, firstMaterials(donors), points, 32)
	if err != nil {
		t.Fatal(err)
	}
	if field.Unsupported() != 0 || len(points)*32 > 16384 {
		t.Fatal("not an exact-hit control")
	}
	v, _, err := field.Update([]incident.Source{light})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// The second arm replaces only the incident signal at supported centers
// with independent high-sample light. It is never fed to the game.
func (r *transferReplay) score(t *testing.T, faces []incident.Triangle, donors []visibleDonor, light incident.Source, reflectance func(int, matrix.Float, matrix.Float) matrix.Vec3, q []chartref.Query, weights []int, live, exact []matrix.Vec3, seed uint64, rays int, stats *[3]reflectorStats) {
	ids := map[int]int{}
	var unique []chartref.Query
	for _, p := range q {
		r.sample(p, func(i int) matrix.Vec3 {
			if _, ok := ids[i]; !ok {
				ids[i] = len(unique)
				unique = append(unique, r.taps[i])
			}
			return matrix.Vec3{}
		})
	}
	refs, err := chartref.Evaluate(faces, []incident.Source{light}, reflectance, q, rays, seed)
	if err != nil {
		t.Fatal(err)
	}
	var taps []chartref.Estimate
	if len(unique) > 0 {
		taps, err = chartref.Evaluate(faces, []incident.Source{light}, reflectance, unique, rays, seed+0xe571)
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, p := range q {
		rho := visibleAlbedo(p, faces[p.Face], &donors[p.Face])
		if live != nil {
			a := r.sample(p, func(j int) matrix.Vec3 { return live[j] })
			stats[0].add(refs[i], a, rho, weights[i], 0, 0)
		}
		b := r.sample(p, func(j int) matrix.Vec3 { return taps[ids[j]].RGB })
		stats[1].add(refs[i], b, rho, weights[i], 0, 0)
		stats[2].add(refs[i], exact[i], rho, weights[i], 0, 0)
	}
}

func TestTransferEnergy(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("requires public FP32 chart exports and KAIJU_GI_VISIBLE_REF=1")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			replay := newTransferReplay(t, parts)
			if replay.regions != nil && os.Getenv("KAIJU_GI_REGION_TRUTH") == "live" {
				replay.query = transferBarycentrics(faces, replay.taps)
				for i, q := range replay.query {
					f := faces[q.Face].P
					p := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
					if replay.regions.locate(t, replay.axes[q.Face], replay.base[q.Face], p) != uint32(i) {
						t.Fatalf("barycentric receiver left region %d", i)
					}
				}
			}
			build := func(materials []visibleDonor) *firsthit.Transfer {
				if replay.regions != nil && replay.query == nil {
					return nil // optimistic ceiling, no live solver
				}
				solver := firsthit.NewTransfer
				if os.Getenv("KAIJU_GI_WEIGHTED") == "1" {
					t.Log("weighted first hits, 1024 incident directions, 32 links")
					solver = firsthit.NewWeightedTransfer
				} else if os.Getenv("KAIJU_GI_WEIGHTED") == "stratified" {
					t.Log("stratified first hits, 1024 incident directions, 32 links")
					solver = firsthit.NewStratifiedTransfer
				} else if os.Getenv("KAIJU_GI_WEIGHTED") == "groups" {
					t.Log("shared donor groups, 1024 incident directions, 32 links")
					solver = firsthit.NewGroupTransfer
				} else if os.Getenv("KAIJU_GI_WEIGHTED") == "variable" {
					t.Log("variable width, 1024 incident directions")
					solver = firsthit.NewVariableTransfer
				} else if os.Getenv("KAIJU_GI_WEIGHTED") == "quadrature" {
					t.Log("real first hits, 4096 incident directions, rebuild on black")
					solver = firsthit.NewQuadratureTransfer
				} else if os.Getenv("KAIJU_GI_WEIGHTED") == "patches" {
					t.Log("connected geometric patches, 4096 incident directions, rebuild on black")
					solver = firsthit.NewPatchTransfer
				} else if os.Getenv("KAIJU_GI_WEIGHTED") == "shared" {
					t.Log("area basis with shared averages, rebuild on black")
					solver = firsthit.NewSharedTransfer
				}
				field, err := solver(faces, firstMaterials(materials), replay.query, 32)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("atlas width=%d sites=%d donors=%d unsupported=%d links=%d bytes=%d", replay.width, len(replay.query), field.Donors(), field.Unsupported(), field.EdgeCount(), field.Bytes())
				return field
			}
			update := func(field *firsthit.Transfer, light incident.Source) []matrix.Vec3 {
				if field == nil {
					return nil
				}
				values, _, err := field.Update([]incident.Source{light})
				if err != nil {
					t.Fatal(err)
				}
				return values
			}
			field := build(donors)
			r := newVisibleRaster(t, parts, replay.layout)
			s := newVisibleSupport(t, parts, replay.layout)
			s.detail = newVisibleDetail(t, parts, replay.layout)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, s)
			q := make([]chartref.Query, len(weights))
			for i := range q {
				q[i] = pairs[2*i]
			}
			light, _ := visibleLamp(name, 12)
			live := update(field, light)
			methods := []string{"live transfer", "reference taps", "exact-hit32 at probe"}
			var views [3]reflectorStats
			exact := transferExactHits(t, faces, donors, light, q)
			replay.score(t, faces, donors, light, func(i int, u, v matrix.Float) matrix.Vec3 { return donors[i].reflectance(u, v) }, q, weights, live, exact, 0xc5be3741, 16384, &views)
			for k, method := range methods {
				if k == 0 && field == nil {
					continue
				}
				e := views[k]
				if !(e.err.truth > 0) {
					t.Fatal("missing reference")
				}
				t.Logf("tick12 %s Y NMAE=%.3f%% brightness=%.3f%% ref SE=%.3f%% missing red=%d/%d", method, 100*e.err.absolute/e.err.truth, 100*e.err.estimate/e.err.truth, 100*e.err.noise/e.err.truth, e.lost, e.positive)
			}
			if name != "gallery" {
				return
			}
			w := newReflectorWorld(t, dir)
			black := build(w.black)
			var hidden [3]reflectorStats
			for _, sample := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
				tick := sample[0]
				lamp, _ := visibleLamp(name, tick)
				probes, weight := w.patch(t, tick, sample[1], lamp, false)
				lit, unlit := update(field, lamp), update(black, lamp)
				var delta []matrix.Vec3
				if lit != nil {
					delta = make([]matrix.Vec3, len(lit))
				}
				for i := range lit {
					delta[i] = lit[i].Subtract(unlit[i])
				}
				positive := transferExactHits(t, faces, donors, lamp, probes)
				negative := transferExactHits(t, faces, w.black, lamp, probes)
				exactDelta := make([]matrix.Vec3, len(positive))
				for i := range exactDelta {
					exactDelta[i] = positive[i].Subtract(negative[i])
				}
				replay.score(t, faces, donors, lamp, w.delta, probes, weight, delta, exactDelta, 0xbd651a4+uint64(tick), 4096, &hidden)
			}
			for k, method := range methods {
				if k == 0 && field == nil {
					continue
				}
				e := hidden[k]
				if e.pixels != 37373 || e.ref <= 0 {
					t.Fatal("hidden reference coverage")
				}
				t.Logf("hidden %s red energy=%.3f%% receiver Y NMAE=%.3f%% nonpositive red=%d/%d negative=%d minimum=%g", method, 100*e.got/e.ref, 100*e.err.absolute/e.err.truth, e.lost, e.positive, e.negative, e.minRed)
			}
		})
	}
}
