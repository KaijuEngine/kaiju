//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Use explicit independently fixed export limits. A selector change also
// changes receiver identities, even with the same mesh and donor ordering.
type texturedIntervalProfile struct {
	selector, sites, words int
	version                string
	ring                   bool
	build                  func([]Placement, Layout) (PieceAtlas, error)
}

func texturedIntervalMode(t *testing.T) texturedIntervalProfile {
	switch mode := os.Getenv("KAIJU_GI_FLUX"); mode {
	case "", "0":
		return texturedIntervalProfile{23, 37912, 5250000, "intervals/1", false, BuildExposedPieceAtlas}
	case "1":
		return texturedIntervalProfile{25, 34494, 6000000, "swept-flux/1", false, BuildSweptPieceAtlas}
	case "2":
		return texturedIntervalProfile{27, 34564, 6000000, "band-flux/1", false, BuildBandPieceAtlas}
	case "3":
		return texturedIntervalProfile{27, 31578, 6000000, "planar/1", false, BuildPlanarPieceAtlas}
	case "4":
		return texturedIntervalProfile{27, 31578, 6000000, "planar/2", false, BuildSeparatedPieceAtlas}
	case "5", "6":
		ring := mode == "6"
		return texturedIntervalProfile{27, 38874, 6000000, "planar/3", ring, func(parts []Placement, l Layout) (PieceAtlas, error) {
			a, err := BuildSeparatedPieceAtlas(parts, l)
			if err == nil {
				if ring {
					a.MatchRing()
				}
				err = a.PrepareFans(parts, l, nil, nil)
			}
			return a, err
		}}
	default:
		t.Fatal("expected KAIJU_GI_FLUX unset or 0 through 6")
		return texturedIntervalProfile{}
	}
}

func texturedIntervalParts(t *testing.T) []Placement {
	path := os.Getenv("KAIJU_GI_INTERVAL_PLACEMENTS")
	if path == "" {
		t.Skip("set KAIJU_GI_INTERVAL_PLACEMENTS to the textured player's JSON")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parts []Placement
	if err := json.Unmarshal(b, &parts); err != nil {
		t.Fatal(err)
	}
	return parts
}

// Actual missing contact in the loaded textured tour. Keep both lit
// neighbors to distinguish a missing address from a hidden or dark donor.
func TestTexturedIntervalContact(t *testing.T) {
	path, prefix := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL"), os.Getenv("KAIJU_GI_TEXTURED_TOUR")
	if path == "" || prefix == "" {
		t.Skip("set KAIJU_GI_TEXTURED_INTERVAL and KAIJU_GI_TEXTURED_TOUR")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	l, err := BuildCompact(x.source, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.source, l)
	r.project(t, visibleTourView("textured", 12))
	var probes []chartref.Query
	for y := 640; y <= 652; y++ {
		k := y*visibleWidth + 267
		p := r.view.origin.Add(r.view.ray(267, y).Scale(r.depth[k]))
		q := chartref.Query{Face: int(r.owner[k] - 1), Position: matrix.NewVec3(p[0], p[1], p[2])}
		if q.Face != 6 {
			t.Fatal("wrong floor", y, q)
		}
		probes = append(probes, q)
	}
	delta := make([][3]int, len(probes))
	for i, arm := range []string{"off", "live"} {
		f, err := os.Open(prefix + "-" + arm + "-a/012.png")
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(f)
		f.Close()
		if err != nil || im.Bounds().Dx() != visibleWidth || im.Bounds().Dy() != visibleHeight {
			t.Fatal("bad PNG", err)
		}
		for j := range probes {
			a, b, c, _ := im.At(267, j+640).RGBA()
			for k, u := range []uint32{a, b, c} {
				delta[j][k] += (2*i - 1) * int(u>>8)
			}
		}
	}
	light, _ := visibleLamp("textured", 12)
	ref, err := chartref.Evaluate(x.original, []incident.Source{light}, func(i int, u, v matrix.Float) matrix.Vec3 { return x.donors[i].reflectance(u, v) }, probes, 16384, 0xc5be3741)
	if err != nil {
		t.Fatal(err)
	}
	missing := 0
	for i, q := range probes {
		q.Face = x.faceID[q.Face]
		leaf := x.a.owner(uint32(q.Face), q.Position, nil)
		taps, terms := 0, 0
		pieceTransferTaps(&x.a, q, func(at int, w matrix.Float) {
			if w == 0 {
				return
			}
			if row := slices.Index(x.a.Taps, uint32(at)); row >= 0 {
				taps++
				terms += int(x.offsets[row+1] - x.offsets[row])
			}
		})
		t.Logf("x=267 y=%d face=%d P=%v leaf=%08x taps=%d terms=%d delta=%v refR=%.6f SE=%.6f", 640+i, q.Face, q.Position, leaf, taps, terms, delta[i], ref[i].RGB[0], ref[i].StdErr[0])
		if ref[i].RGB[0] <= 5*ref[i].StdErr[0] {
			t.Fatal("missing reference", i)
		}
		if taps == 0 || terms == 0 || delta[i][0] <= 0 {
			missing++
		}
	}
	if missing != 0 {
		t.Errorf("missing %d of %d positive floor pixels", missing, len(probes))
	}
}

// Emulate the graphics queue's positive FP32 interval sums independently
// of CPU prefix subtraction. Device execution, texture filtering and the
// display transform need separate in-game checks.
func (x *texturedIntervalFixture) publish(t *testing.T, tick int, signals, values []matrix.Vec3) []uint32 {
	output := make([]matrix.Vec3, len(values))
	var delta float64
	for i, want := range values {
		var got matrix.Vec3
		for _, w := range x.words[x.offsets[i]:x.offsets[i+1]] {
			b, z, m := intervalReferenceDecode(w)
			var sum matrix.Vec3
			for _, v := range signals[b:z] {
				sum.AddAssign(v)
			}
			got.AddAssign(sum.Scale(matrix.Float(m) / matrix.Float(z-b)))
		}
		for k, v := range got {
			d := math.Abs(float64(v-want[k])) / max(1e-7, float64(want[k]))
			if !(v >= 0 && d <= .0001) || (v > 0) != (want[k] > 0) {
				t.Fatal("queue emulation disagrees", tick, i, k, d, got, want)
			}
			delta = max(delta, d)
		}
		output[i] = got
	}
	buf := make([]byte, 8*x.a.Width*x.a.Height)
	if !attributionPack(buf, x.a.Taps, output) {
		t.Fatal("invalid publication")
	}
	words := make([]uint32, len(buf)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(buf[4*i:])
	}
	t.Logf("tick=%d maxRelativeDirectSumDelta=%.5g", tick, delta)
	return words
}

func (x *texturedIntervalFixture) sample(q chartref.Query, pixels []uint32) matrix.Vec3 {
	q.Face = x.faceID[q.Face]
	var sample matrix.Vec3
	pieceTransferTaps(&x.a, q, func(at int, w matrix.Float) { sample.AddAssign(packetPublished(pixels, at).Scale(w)) })
	return sample
}

// Repeat the previously fixed occupied-pixel stratification from the
// finite flight test, keeping the original 48-query result separately.
func (x *texturedIntervalFixture) dense(t *testing.T, r *visibleRaster, tick int, pixels []uint32, lights []incident.Source) {
	var hits []int
	for i, face := range r.owner {
		if face != 0 {
			hits = append(hits, i)
		}
	}
	if len(hits) < pairedStrata {
		t.Fatal("insufficient hits")
	}
	var y, red, errY [pairedSeeds]float64
	var lost, positive int
	var byFace = make([]reflectorStats, len(x.original))
	var total reflectorStats
	for rep := range pairedSeeds {
		seed := uint64(0x19552de + rep)
		rng := rand.New(rand.NewPCG(0x5671f, seed))
		probes := make([]chartref.Query, pairedStrata)
		for i := range probes {
			lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
			at := hits[lo+rng.IntN(hi-lo)]
			p := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
			probes[i] = chartref.Query{Face: int(r.owner[at] - 1), Position: matrix.NewVec3(p[0], p[1], p[2])}
		}
		ref, err := chartref.Evaluate(x.original, lights, func(i int, u, v matrix.Float) matrix.Vec3 { return x.donors[i].reflectance(u, v) }, probes, pairedRays, seed)
		if err != nil {
			t.Fatal(err)
		}
		var s reflectorStats
		for i, q := range probes {
			w := (i+1)*len(hits)/pairedStrata - i*len(hits)/pairedStrata
			rho := visibleAlbedo(q, x.original[q.Face], &x.donors[q.Face])
			v := x.sample(q, pixels)
			for _, stat := range []*reflectorStats{&s, &total, &byFace[q.Face]} {
				stat.add(ref[i], v, rho, w, 0, 0)
			}
		}
		lost += s.lost
		positive += s.positive
		y[rep], red[rep], errY[rep] = 100*s.err.estimate/s.err.truth, 100*s.got/s.ref, 100*s.err.absolute/s.err.truth
	}
	b, db := pairedInterval(y)
	a, da := pairedInterval(errY)
	g, dg := pairedInterval(red)
	t.Logf("dense tick=%d Y=%.4f±%.4f%% NMAE=%.4f±%.4f%% red=%.4f±%.4f%% noise=%.4f%% lost=%d/%d seedY=%.3f", tick, b, db, a, da, g, dg, 100*total.err.noise/total.err.truth, lost, positive, y)
	for i, s := range byFace {
		if s.err.absolute > .1*total.err.absolute {
			t.Logf("dense tick=%d publicFace=%d playerFace=%d probes=%d errorShare=%.3f%% biasPP=%.4f", tick, i, x.faceID[i], s.queries, 100*s.err.absolute/total.err.absolute, 100*(s.err.estimate-s.err.truth)/total.err.truth)
		}
	}
	if lost > 0 || a-da > 15 || b+db < 95 || b-db > 105 || g+dg < 95 || g-dg > 105 {
		t.Error("dense miss", tick)
	}
}

// Replay only the player's textured interval geometry on the public
// camera path. Keep the original fixed probes, occupations, albedos and
// random sequence for tick 12, and repeat them at the other sparse poses.
func TestTexturedIntervalReference(t *testing.T) {
	path := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL")
	if path == "" {
		t.Skip("set KAIJU_GI_TEXTURED_INTERVAL to the prepared textured intervals")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	offsets, words := make([]uint32, len(x.offsets)), make([]uint32, len(x.words))
	copy(offsets, x.offsets)
	copy(words, x.words)
	field, err := firsthit.NewIntervalRanges(x.e.faces, x.materials, x.a.Queries, x.e.basis, offsets, words)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("CPU field bytes=%d", field.Bytes())
	l, err := BuildCompact(x.source, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	raster := newVisibleRaster(t, x.source, l)
	base, detail := newVisibleSupport(t, x.source, l), newVisibleDetail(t, x.source, l)
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return x.donors[i].reflectance(u, v) }
	var prior [3][]uint32
	var all, ceramic reflectorStats
	screen := func(s *reflectorStats, label string, tick int) {
		s.report(t, label, "tick", tick)
		t.Logf("%s tick=%d brightness=%.4f%% negative=%d", label, tick, 100*s.err.estimate/s.err.truth, s.negative)
		if s.positive == 0 || s.lost > 0 || !(s.err.absolute <= .15*s.err.truth && s.err.estimate >= .95*s.err.truth && s.err.estimate <= 1.05*s.err.truth && s.got >= .95*s.ref && s.got <= 1.05*s.ref) {
			t.Errorf("%s tick=%d outside interval reference limits", label, tick)
		}
	}
	for _, tick := range visibleTourSparse {
		lamp, power := visibleLamp("textured", tick)
		lights := []incident.Source{lamp}
		values := intervalReferenceUpdate(t, &x.e, field, x.materials, x.offsets, x.words, lights, tick)
		signals := field.AttributionSignals()
		pixels := x.publish(t, tick, signals, values)
		if slices.ContainsFunc(pixels, func(v uint32) bool { return v != 0 }) != (power != 0) {
			t.Fatal("blackout", tick)
		}
		if power == 0 {
			continue
		}
		if tick >= 10 && tick <= 12 {
			prior[tick-10] = pixels
		}
		if tick >= 370 && !slices.Equal(prior[tick-370], pixels) {
			t.Fatal("return changed", tick)
		}
		raster.project(t, visibleTourView("textured", tick))
		support, d := *base, *detail
		support.detail = &d
		pairs, weights, _ := raster.samples(t, &support)
		probes := make([]chartref.Query, len(weights))
		for i := range probes {
			probes[i] = pairs[2*i]
		}
		ref, err := chartref.Evaluate(x.original, lights, rho, probes, 16384, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		var s reflectorStats
		for i, q := range probes {
			id := q.Face
			r := visibleAlbedo(q, x.original[id], &x.donors[id])
			sample := x.sample(q, pixels)
			if ref[i].RGB[0] > 0 && sample[0] <= 0 {
				t.Logf("lost tick=%d pixel=%d publicFace=%d playerFace=%d point=%v want=%v", tick, i, id, x.faceID[id], q.Position, ref[i].RGB)
			}
			s.add(ref[i], sample, r, weights[i], 0, 0)
			all.add(ref[i], sample, r, weights[i], 0, 0)
			if id >= 276 {
				ceramic.add(ref[i], sample, r, weights[i], 0, 0)
			}
		}
		screen(&s, "queue16F", tick)
		if tick == 241 {
			t.Run("Dense241", func(t *testing.T) { x.dense(t, raster, tick, pixels, lights) })
		}
	}
	screen(&all, "tour16F", len(visibleTourSparse))
	if ceramic.positive > 0 {
		screen(&ceramic, "ceramic16F", len(visibleTourSparse))
	} else {
		t.Log("no positive ceramic probes")
	}
}

func TestTexturedIntervalFootprint(t *testing.T) {
	parts := texturedIntervalParts(t)
	mode := texturedIntervalMode(t)
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil || len(geo) != 916 {
		t.Fatal(len(geo), err)
	}
	a, err := mode.build(parts, l)
	if err != nil || len(a.Taps) != mode.sites {
		t.Fatal("wrong footprint", len(a.Taps), err)
	}
	failures, collapsed := 0, 0
	for i, q := range a.Queries {
		set, err := a.packetSamples(geo, i)
		if err != nil {
			if failures < 20 {
				t.Logf("row=%d tap=%d q=%+v err=%v", i, a.Taps[i], q, err)
			}
			failures++
		} else if set[0] == q && set[1] == q && set[2] == q && set[3] == q {
			collapsed++
		}
	}
	t.Logf("parts=%d faces=%d rows=%d collapsed=%d failures=%d", len(parts), len(geo), len(a.Taps), collapsed, failures)
	if failures > 0 {
		t.Fail()
	}
}

// Solve the point-to-donor segment against an alternate candidate in
// FP64. Reconstruct the endpoint on its actual face from U and V so
// rounding of a world-space endpoint cannot change the target plane.
func (x *texturedIntervalFixture) alternate(origin matrix.Vec3, q firsthit.Query, candidate uint32) (float64, float64, float64) {
	f := x.e.faces[q.Face].P
	o, a := cacheWorld(origin), cacheWorld(f[0])
	end := a.Add(cacheWorld(f[1]).Subtract(a).Scale(float64(q.U))).Add(cacheWorld(f[2]).Subtract(a).Scale(float64(q.V)))
	d := end.Subtract(o)
	g := x.e.faces[candidate].P
	b := cacheWorld(g[0])
	u, v := cacheWorld(g[1]).Subtract(b), cacheWorld(g[2]).Subtract(b)
	c := d.Cross(v)
	det := u.Dot(c)
	s := o.Subtract(b)
	n := s.Cross(u)
	return n.Dot(v) / det, s.Dot(c) / det, n.Dot(d) / det
}

func TestTexturedIntervalEndpoint(t *testing.T) {
	path := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL")
	if path == "" {
		t.Skip("set KAIJU_GI_TEXTURED_INTERVAL to the prepared textured intervals")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	var vertices []matrix.Vec3
	for _, f := range x.e.faces {
		vertices = append(vertices, f.P[:]...)
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if x.profile.selector == 23 {
		t.Run("OriginalRow4016", func(t *testing.T) { x.originalEndpoint(t, geo, vertices, tree) })
	} else {
		t.Log("selector 25 changes receiver order. Row 4016 is specific to the selector 23 export")
	}
	x.checkRows(t, l, geo, tree)
}

// Only valid with the original address map. The same-face audit above
// always reconstructs samples from the actual selected export.
func (x *texturedIntervalFixture) originalEndpoint(t *testing.T, geo []contactFace, vertices []matrix.Vec3, tree *tinybvh.BVH) {
	const row, id = 4016, 9776
	qs, err := x.a.packetSamples(geo, row)
	if err != nil {
		t.Fatal(err)
	}
	b := x.e.basis[id]
	if b.Face != 84 {
		t.Fatal("fixture donor changed", b)
	}
	p, _, lift := x.e.data(qs[2])
	s, u, v := x.alternate(p.Add(lift), b, 15)
	if !(s > 1 && s < 1.0000002 && u >= 0 && v >= 0 && u+v <= 1) {
		t.Fatal("rear candidate regression", s, u, v)
	}
	// Reverse the one-ULP separation without changing the row or the
	// donor. This must become a strictly interior blocker.
	candidate := x.e.faces[15]
	for i := range x.e.faces[15].P {
		x.e.faces[15].P[i][0] = matrix.Float(math.Nextafter32(float32(x.e.faces[84].P[0][0]), 0))
	}
	s, u, v = x.alternate(p.Add(lift), b, 15)
	modified := slices.Clone(vertices)
	copy(modified[45:48], x.e.faces[15].P[:])
	front, err := tinybvh.New(modified, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	x.e.faces[15] = candidate
	if !(s < 1 && s > .9999998 && u >= 0 && v >= 0 && u+v <= 1) {
		t.Fatal("front candidate regression", s, u, v)
	}
	for i, q := range qs {
		p, _, lift := x.e.data(q)
		dst, _, _ := x.e.data(b)
		o := p.Add(lift)
		r := tinybvh.Ray{Origin: o, Direction: dst.Subtract(o), Limit: 1.0001}
		h, ok := tree.Intersect(r)
		k, ok2 := x.e.tree.Intersect(r)
		j, found := front.Intersect(r)
		t.Logf("row=%d child=%d donor=%d wide=%+v default=%+v reversed=%+v", row, i, id, h, k, j)
		if !found || j.Prim != 15 {
			t.Errorf("front blocker missed child=%d", i)
		}
		if ok2 && ok && k.Prim != h.Prim {
			s, u, v := x.alternate(o, b, k.Prim)
			t.Logf("candidate=%d s=%.15g u=%.15g v=%.15g position=%v donor=%v", k.Prim, s, u, v, x.e.faces[k.Prim].P, x.e.faces[b.Face].P)
			if s > 0 && s < 1 && u >= 0 && v >= 0 && u+v <= 1 {
				t.Errorf("interior blocker at %.12g", s)
			}
		}
	}
}

// Rebuild projected coefficients independently. Resolve traversal
// disagreements against the actual donor plane instead of accepting any
// near-unit hit, which could admit a thin blocker directly in front.
func (x *texturedIntervalFixture) checkRows(t *testing.T, l Layout, geo []contactFace, tree *tinybvh.BVH) {
	e := &x.e
	generated, _, err := visitPieceDonors(x.parts, l, 16384, true, func(p exteriorPolygon) { e.poly = append(e.poly, slices.Clone(p)) })
	if err != nil || !slices.Equal(generated, e.basis) {
		t.Fatal("donors", err)
	}
	weight, tmp := make([]float64, len(generated)), make([]float64, len(generated))
	var members, terms, ties, rear, outside, unknown, matched, blocked, missing int
	var total, loss, blockedMass float64
	for i := 0; i < len(x.a.Taps); i += 251 {
		set, err := x.a.packetSamples(geo, i)
		if err != nil {
			t.Fatal(err)
		}
		clear(weight)
		for _, q := range set {
			p, n, lift := e.data(q)
			o := p.Add(lift)
			clear(tmp)
			sum := 0.
			for j, b := range generated {
				u, v, _ := e.data(b)
				d := u.Subtract(o)
				if b.Face == q.Face || n.Dot(d) <= 0 || v.Dot(d) >= 0 {
					continue
				}
				r := tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001}
				h, ok := tree.Intersect(r)
				if !ok || h.Prim != b.Face {
					continue
				}
				tmp[j] = panelFactor(e.poly[j], cacheWorld(o), cacheWorld(n))
				sum += tmp[j]
				k, ok := e.tree.Intersect(r)
				if !ok {
					unknown++
					continue
				}
				if k.Prim == h.Prim {
					matched++
					continue
				}
				s, a, c := x.alternate(o, b, k.Prim)
				coplanar := true
				for _, vertex := range e.faces[k.Prim].P {
					coplanar = coplanar && vertex.Subtract(e.faces[b.Face].P[0]).Dot(v) == 0
				}
				switch {
				case coplanar:
					ties++
				case s >= 1:
					rear++
				case a < 0 || c < 0 || a+c > 1 || s <= 0:
					outside++
				case s > 0 && s < 1:
					if blocked < 5 {
						t.Logf("front blocker row=%d donor=%d q=%v b=%v candidate=%d s=%.15g mass=%.7g", i, j, q, b, k.Prim, s, tmp[j])
					}
					blocked++
					blockedMass += tmp[j] * .25
				default:
					unknown++
				}
			}
			scale := .25 / max(1, sum)
			for j, w := range tmp {
				weight[j] += scale * w
			}
		}
		for _, word := range x.words[x.offsets[i]:x.offsets[i+1]] {
			b, z, m := intervalReferenceDecode(word)
			sum := 0.
			for j := b; j < z; j++ {
				if !(weight[j] > 0) {
					t.Fatal("unproven interval member", i, j)
				}
				sum += weight[j]
				weight[j] = 0
			}
			if !(m <= sum+1e-15 && sum-m < max(0x1p-37, sum/128)+1e-15) {
				t.Fatal("mass mismatch", i, m, sum)
			}
			terms++
			members += z - b
			total += sum
			loss += sum - m
		}
		for _, w := range weight {
			if w >= 0x1p-37 {
				missing++
			}
		}
	}
	t.Logf("every 251st row intervals=%d members=%d recomputedMass=%.8g roundingLoss=%.8g missing=%d matching=%d coincident=%d rear=%d outside=%d front=%d frontMassUpper=%.8g unknown=%d", terms, members, total, loss, missing, matched, ties, rear, outside, blocked, blockedMass, unknown)
	if missing+blocked+unknown > 0 {
		t.Error("sampled visibility or mass mismatch")
	}
}

// The archive is geometry-only. Recover the exact player's face order
// separately from the public mesh attributes and unpermuted oracle.
type texturedIntervalFixture struct {
	profile        texturedIntervalProfile
	sha            string
	parts, source  []Placement
	faceID         []int
	publicID       []int
	original       []incident.Triangle
	donors         []visibleDonor
	materials      []firsthit.MaterialFace
	e              panelExchange
	key            [32]byte
	a              PieceAtlas
	offsets, words []uint32
}

func newTexturedIntervalFixture(t *testing.T) *texturedIntervalFixture {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 charts")
	}
	x := &texturedIntervalFixture{profile: texturedIntervalMode(t), parts: texturedIntervalParts(t), source: visibleParts(t, dir, "textured")}
	x.original, x.donors = visibleDonors(t, dir, "textured", x.source)
	if len(x.original) != 916 || len(x.parts) != len(x.source) {
		t.Fatal("wrong textured fixture")
	}
	x.faceID = make([]int, len(x.original))
	var order []int
	var materials []visibleDonor
	var vertices []matrix.Vec3
	h := sha256.New()
	io.WriteString(h, "kaiju/exposed-32/1")
	for i, p := range x.parts {
		j := slices.IndexFunc(x.source, func(q Placement) bool {
			return slices.Equal(p.Positions, q.Positions) && slices.Equal(p.Indices, q.Indices)
		})
		if j < 0 || slices.Contains(order, j) {
			t.Fatal("unmatched or repeated placement", i, j)
		}
		order = append(order, j)
		start := 0
		for _, prev := range x.source[:j] {
			start += len(prev.Indices) / 3
		}
		for k := range len(p.Indices) / 3 {
			n := start + k
			x.faceID[n] = len(x.e.faces)
			x.publicID = append(x.publicID, n)
			f := x.original[n]
			x.e.faces = append(x.e.faces, f)
			vertices = append(vertices, f.P[:]...)
			materials = append(materials, x.donors[n])
		}
		binary.Write(h, binary.LittleEndian, [2]uint64{uint64(len(p.Positions)), uint64(len(p.Indices))})
		binary.Write(h, binary.LittleEndian, p.Positions)
		binary.Write(h, binary.LittleEndian, p.Indices)
	}
	base := h.Sum(nil)
	if x.profile.version == "planar/1" || x.profile.version == "planar/2" || x.profile.version == "planar/3" {
		key := sha256.Sum256(append(base, "band-flux/1"...))
		base = key[:]
	}
	x.key = sha256.Sum256(append(base, x.profile.version...))
	t.Logf("selector=%d player to public=%v key=%x", x.profile.selector, order, x.key)
	x.materials = firstMaterials(materials)
	var err error
	x.e.tree, err = tinybvh.New(vertices, nil, tinybvh.Options{Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func (x *texturedIntervalFixture) read(t *testing.T, path string) {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	digest := sha256.New()
	r := bufio.NewReader(io.TeeReader(f, digest))
	read := func(v any) {
		if err := binary.Read(r, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	var key [32]byte
	read(&key)
	if key != x.key {
		t.Fatalf("wrong prepared geometry %x", key)
	}
	reader := ReadPrepared
	if x.profile.selector == 27 {
		reader = ReadBandPrepared
	}
	x.a, err = reader(r, len(x.e.faces))
	if err == nil && x.profile.version == "planar/3" {
		if x.profile.ring {
			x.a.MatchRing()
		}
		err = x.a.PrepareFans(x.parts, Layout{}, r, nil)
		t.Logf("perimeter mean=%t fanSites=%d", x.a.ring, x.a.nFan)
	}
	if err != nil || len(x.a.Taps) != x.profile.sites {
		t.Fatal("wrong atlas", len(x.a.Taps), err)
	}
	var n uint32
	read(&n)
	if n == 0 || n > 16384 {
		t.Fatal("bad donor count", n)
	}
	x.e.basis = make([]firsthit.Query, n)
	read(x.e.basis)
	var delta matrix.Float
	var ceramic [2]int
	for i, q := range x.e.basis {
		if int(q.Face) >= len(x.publicID) {
			t.Fatal("invalid donor", i)
		}
		src := x.publicID[q.Face]
		want := x.donors[src].reflectance(q.U, q.V)
		got, emission := x.materials[q.Face].Sample(q.U, q.V)
		if emission != (matrix.Vec3{}) {
			t.Fatal("unexpected emission", i)
		}
		for k, v := range got {
			d := matrix.Abs(v - want[k])
			if !(d <= 2e-6) {
				t.Fatal("material mismatch", i, q, got, want)
			}
			delta = max(delta, d)
		}
		if src >= 276 {
			ceramic[(src-276)/320]++
		}
	}
	t.Logf("stock/studio ceramic donors=%v sampled diffuse max delta=%.5g", ceramic, delta)
	x.offsets = make([]uint32, len(x.a.Taps)+1)
	read(x.offsets)
	size := x.offsets[len(x.a.Taps)]
	if x.offsets[0] != 0 || size > uint32(x.profile.words) {
		t.Fatal("invalid offset bounds")
	}
	x.words = make([]uint32, size)
	read(x.words)
	if _, err := r.ReadByte(); err != io.EOF {
		t.Fatal("trailing bytes", err)
	}
	sha := fmt.Sprintf("%x", digest.Sum(nil))
	x.sha = sha
	if want := os.Getenv("KAIJU_GI_INTERVAL_SHA"); want != "" && want != sha {
		t.Fatalf("wrong prepared file hash %s", sha)
	}
	var peak, empty, members int
	var gain float64
	for i := range x.a.Taps {
		start, end := x.offsets[i], x.offsets[i+1]
		if end < start || end > size || end-start > 1024 {
			t.Fatal("invalid row", i)
		}
		peak = max(peak, int(end-start))
		if end == start {
			empty++
		}
		total, last := 0., 0
		for _, w := range x.words[start:end] {
			b, z, m := intervalReferenceDecode(w)
			if b < last || z > len(x.e.basis) || !(m > 0) {
				t.Fatal("invalid or overlapping interval", i, w)
			}
			for _, q := range x.e.basis[b:z] {
				if q.Face != x.e.basis[b].Face {
					t.Fatal("mixed face interval", i, w)
				}
			}
			last = z
			members += z - b
			total += m
		}
		gain = max(gain, total)
	}
	t.Logf("sha256=%s rows=%d intervals=%d members=%d donors=%d maxRow=%d empty=%d peakGain=%.9f", sha, len(x.a.Taps), len(x.words), members, n, peak, empty, gain)
	if gain > 1 {
		t.Fatal("nonpassive row")
	}
}

// Reproduce the first failed 512-word row from the textured writer and
// measure storage without discarding any donor. This is independent of
// the selected scratch stride and does not alter the stored geometry.
func TestTexturedIntervalCapacity(t *testing.T) {
	x := newTexturedIntervalFixture(t)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := x.profile.build(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	basis, err := BuildPieceDonors(x.parts, l, 16384)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Taps) != x.profile.sites {
		t.Fatal(len(a.Taps))
	}
	stride, mode := 2048, intervalRows
	if x.profile.selector == 25 || x.profile.selector == 27 {
		stride, mode = 1024, fluxRows
	}
	var sum, sum2 float64
	var peak, peakID, big, single, members, ceramic, cutoff int
	var mass, ceramicMass float64
	err = writePanelBatches(x.parts, l, &a, basis, stride, mode, func(first int, rows []uint32) error {
		for j := range len(rows) / stride {
			n := 0
			for _, w := range rows[j*stride : (j+1)*stride] {
				if w != 0 {
					n++
					b, z, m := intervalReferenceDecode(w)
					mass += m
					members += z - b
					if z == b+1 {
						single++
					}
					if x.publicID[basis[b].Face] >= 276 {
						ceramic++
						ceramicMass += m
					}
				}
			}
			if x.profile.selector == 23 && first+j == 8597 {
				t.Logf("row=8597 face=%d needs=%d", a.Queries[8597].Face, n)
			}
			sum += float64(n)
			sum2 += float64(n * n)
			if sum > float64(x.profile.words) && cutoff == 0 {
				cutoff = first + j
			}
			if n > peak {
				peak, peakID = n, first+j
			}
			if n > 512 {
				big++
			}
		}
		if first%4096 == 0 {
			t.Logf("rows=%d words=%.0f peak=%d", first+len(rows)/stride, sum, peak)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	count := float64(len(a.Taps))
	t.Logf("rows=%.0f over512=%d peak=%d at=%d mean=%.2f sd=%.2f words=%.0f cap=%d firstOverflow=%d members=%d singletons=%d ceramicWords=%d ceramicMassFraction=%.7f", count, big, peak, peakID, sum/count, math.Sqrt(sum2/count-sum*sum/(count*count)), sum, x.profile.words, cutoff, members, single, ceramic, ceramicMass/mass)
	if peak > 1024 || cutoff != 0 {
		t.Error("device interval capacity exceeded")
	}
}
