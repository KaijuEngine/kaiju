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

// Extend TestVisibleSource's exhaustive arm to difficult public positions
// with the watertight control on both segments. Keep the original digital
// shifts, source counts and area measures. No receiver resampling.
type freshPool struct {
	*areaWorld
	geometry        chartref.Geometry
	l               incident.Source
	hits            []areaSample
	checks, blocked int
}

func (w *freshPool) hit(o, d matrix.Vec3) (areaSample, bool, bool) {
	h, ok := w.geometry.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax}, false)
	if !ok || w.normals[h.Prim].Dot(d) >= 0 {
		return areaSample{face: -1}, false, false
	}
	id := int(h.Prim)
	var p matrix.Vec3
	for k := range p {
		p[k] = matrix.Float(float64(o[k]) + float64(d[k])*h.T)
	}
	s := areaSample{face: id, p: p, rho: w.rho(id, h.U, h.V)}
	l := w.l
	v := l.Position.Subtract(p)
	r := v.Length()
	if r == 0 {
		return s, false, false
	}
	c := min(1, w.normals[id].Dot(v.Scale(1/r)))
	if c <= 0 {
		return s, false, false
	}
	start := p.Add(w.lifts[id])
	if _, blocked := w.geometry.Intersect(tinybvh.Ray{Origin: start, Direction: l.Position.Subtract(start), Limit: 1}, true); blocked {
		return s, true, true
	}
	att := 1 / max(.0001, l.Constant+r*(l.Linear+r*l.Quadratic))
	s.light = l.Radiance.Scale(c * att * (1 / math.Pi)).Multiply(s.rho)
	return s, true, false
}

func (w *freshPool) visible(o matrix.Vec3, p areaSample) bool {
	h, ok := w.geometry.Intersect(tinybvh.Ray{Origin: o, Direction: p.p.Subtract(o).Normal(), Limit: matrix.FloatMax}, false)
	return ok && int(h.Prim) == p.face
}

func newFreshPool(a *areaWorld, l incident.Source, seed uint64) *freshPool {
	w := &freshPool{areaWorld: a, geometry: chartref.Geometry{Tree: a.tree, Faces: a.faces}, l: l}
	scramble := rand.NewPCG(seed, 0xf647b129).Uint64()
	jitter := (float64(uint32(scramble)) + .5) * 0x1p-32
	for i := range sourceLampRays {
		y := 1 - 2*(float64(i)+jitter)/sourceLampRays
		r := math.Sqrt(1 - y*y)
		s, c := math.Sincos(2 * math.Pi * (float64(bits.Reverse32(uint32(i))^uint32(scramble>>32)) + .5) * 0x1p-32)
		p, checked, blocked := w.hit(l.Position, matrix.NewVec3(r*c, y, r*s))
		if checked {
			w.checks++
		}
		if blocked {
			w.blocked++
		}
		if p.face >= 0 {
			w.hits = append(w.hits, p)
		}
	}
	return w
}

type freshAnswer struct {
	raw, bounded                                                   matrix.Vec3
	gain, y, sum2, top, angular                                    float64
	checks, blocked, positive, shadow, dark, cosLight, reverseFail int
}

func (w *freshPool) gather(q chartref.Query, rho matrix.Vec3, hidden []string) freshAnswer {
	var r freshAnswer
	var sum bundleSum
	n, x := w.normals[q.Face], q.Position.Add(w.lifts[q.Face])
	add := func(p areaSample, cosine bool) {
		if p.face < 0 {
			return
		}
		pc, pl := bundlePDF(w.areaWorld, x, n, w.l, p, true)
		if pc <= 0 {
			return
		}
		if cosine {
			if pl > 0 && !w.visible(w.l.Position, p) {
				pl = 0
				r.reverseFail++
			}
		} else {
			r.checks++
			if !w.visible(x, p) {
				r.blocked++
				return
			}
		}
		// Same geometric gain for lit and black reflector controls.
		if hidden != nil && hidden[p.face] != "Vermilion" {
			p.light = matrix.Vec3{}
		}
		weight := pc / (sourceCosines*pc + sourceLampRays*pl)
		sum.add(p, weight)
		a := p.light.Multiply(rho)
		y := (.2126*float64(a[0]) + .7152*float64(a[1]) + .0722*float64(a[2])) * weight
		if y > 0 {
			if cosine {
				r.angular += y
				r.cosLight++
			} else {
				r.positive++
			}
			r.y += y
			r.sum2 += y * y
			r.top = max(r.top, y)
		}
	}
	for _, p := range w.hits {
		add(p, false)
	}
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	shift := uint32(29)
	shift *= 0x7feb352d
	shift ^= shift >> 15
	for j := range sourceCosines {
		z := (matrix.Float(j) + .5) / sourceCosines
		a := matrix.Float(bits.Reverse32(uint32(j))^shift) * 1.46291808e-9
		d := u.Scale(matrix.Cos(a)).Add(v.Scale(matrix.Sin(a))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		p, checked, blocked := w.hit(x, d)
		if checked {
			r.shadow++
		}
		if blocked {
			r.dark++
		}
		add(p, true)
	}
	r.gain = sum.gain
	r.raw = bandVec(sum.rgb)
	r.bounded = bandVec(sum.rgb.Scale(1 / max(1, sum.gain)))
	return r
}

func TestFreshReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires public geometry")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	w := newAreaWorld(t, c.srcFaces, c.srcDonors)
	t.Logf("4096 sphere + 16 cosine, seeds %x / 29. Compare exact world positions with dense reference. SE bounds direction noise only. Effective count=(sum Y)^2/sum Y^2. Gain includes black.", areaSeed)
	var hiddenTotals reflectorStats
	screen := func(label string, a *areaWorld, v compactView, hidden *reflectorWorld) {
		scene := "nocturne"
		rays, reps, seed := 16384, 1, uint64(0xc5be3741)
		sample := a.rho
		var names []string
		if hidden != nil {
			scene = "gallery"
			sample = hidden.delta
			names = hidden.names
			rays, seed = 4096, 0xbd651a4+uint64(v.tick)
		} else if label == "slit" || v.tick >= 213 {
			rays, reps = 65536, 16
		}
		l, power := visibleLamp(scene, v.tick)
		if power <= 0 || l.ClusterRange != 0 || l.Kind != incident.PointSource {
			t.Fatal("wrong source")
		}
		pool := newFreshPool(a, l, areaSeed)
		ref := make([]chartref.Estimate, len(v.probes))
		for j := range reps {
			truth, err := chartref.Evaluate(a.faces, []incident.Source{l}, sample, v.probes, rays, seed+uint64(j))
			if err != nil {
				t.Fatal(err)
			}
			for i, e := range truth {
				ref[i].RGB.AddAssign(e.RGB.Scale(1 / matrix.Float(reps)))
				noise := e.StdErr.Scale(1 / matrix.Float(reps))
				ref[i].StdErr.AddAssign(noise.Multiply(noise))
			}
		}
		var raw, bounded reflectorStats
		var checks, blocked, positive, shadow, dark, cosLight, capped, reverseFail int
		var y, angular, top, ess float64
		for i, q := range v.probes {
			for k, x := range ref[i].StdErr {
				ref[i].StdErr[k] = matrix.Sqrt(x)
			}
			rho := visibleAlbedo(q, a.faces[q.Face], &a.donors[q.Face])
			r := pool.gather(q, rho, names)
			checks += r.checks
			blocked += r.blocked
			positive += r.positive
			shadow += r.shadow
			dark += r.dark
			cosLight += r.cosLight
			reverseFail += r.reverseFail
			if r.gain > 1 {
				capped++
			}
			k := float64(v.weights[i]) / max(1, r.gain)
			y += k * r.y
			angular += k * r.angular
			top += k * r.top
			if r.sum2 > 0 {
				ess += r.y * r.y / r.sum2
			}
			raw.add(ref[i], r.raw, rho, v.weights[i], 0, 0)
			bounded.add(ref[i], r.bounded, rho, v.weights[i], 0, 0)
			if hidden != nil {
				hiddenTotals.add(ref[i], r.bounded, rho, v.weights[i], 0, 0)
			}
			if label == "slit" || ref[i].RGB[0] > 0 && r.bounded[0] == 0 {
				t.Logf("%s tick=%d probe=%d face=%d ref=%g SE=%g estimate=%g candidates=%d blocked=%d gain=%.5f", label, v.tick, i, q.Face, [3]matrix.Float(ref[i].RGB), [3]matrix.Float(ref[i].StdErr), [3]matrix.Float(r.bounded), r.checks, r.blocked, r.gain)
			}
		}
		base := bounded.err.truth
		t.Logf("%s tick=%d queries=%d lampFront=%d liftedBlocked=%d/%d cosineShadowBlocked=%d/%d reverseFail=%d connectionBlocked=%d/%d positiveLamp=%d positiveCosine=%d cap=%d meanEffective=%.3f weightedPeakY=%.3f%% angularY=%.3f%% lost=%d/%d refSE=%.3f%% rawY=%.3f%% rawNMAE=%.3f%% red=%.3f%% Y=%.3f%% NMAE=%.3f%%", label, v.tick, len(v.probes), len(pool.hits), pool.blocked, pool.checks, dark, shadow, reverseFail, blocked, checks, positive, cosLight, capped, ess/float64(len(v.probes)), 100*top/max(1e-300, y), 100*angular/max(1e-300, y), bounded.lost, bounded.positive, 100*bounded.err.noise/base, 100*raw.err.estimate/base, 100*raw.err.absolute/base, 100*bounded.got/bounded.ref, 100*bounded.err.estimate/base, 100*bounded.err.absolute/base)
		if label == "slit" {
			var losses int
			for j := range 16 {
				q := v.probes[0]
				r := newFreshPool(a, l, areaSeed+uint64(j)).gather(q, visibleAlbedo(q, a.faces[q.Face], &a.donors[q.Face]), nil)
				if r.bounded[0] == 0 {
					losses++
				}
				t.Logf("slit seed=%x lampPositive=%d cosinePositive=%d red=%.3f%%", areaSeed+j, r.positive, r.cosLight, 100*r.bounded[0]/ref[0].RGB[0])
			}
			t.Logf("slit lost=%d/16 fixed cosine with varied lamp shift", losses)
		}
	}
	screen("slit", w, compactView{181, []chartref.Query{c.openingProbe(t, dir)}, []int{1}}, nil)
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen("nocturne", w, v, nil)
		}
	}
	g := newReflectorWorld(t, dir)
	for _, pose := range balancePoses {
		if pose[1] == 0 {
			continue
		}
		l, _ := visibleLamp("gallery", pose[0])
		q, weights := g.patch(t, pose[0], pose[1], l, false)
		screen("hidden", g.areaWorld, compactView{pose[0], q, weights}, g)
	}
	hiddenTotals.report(t, "hidden", "poses", 8)
	t.Logf("hidden Y=%.3f%%", 100*hiddenTotals.err.estimate/hiddenTotals.err.truth)
}

func TestFreshDivider(t *testing.T) {
	l := incident.Source{Position: matrix.Vec3{-.625, .375, 0}, Radiance: matrix.Vec3One(), Constant: 1, Linear: .05, Quadratic: .45}
	for _, sealed := range []bool{true, false} {
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			cut := phase / 32
			_, faces, queries := worldEmitter(cut, sealed)
			donors := make([]visibleDonor, len(faces))
			for _, i := range []int{2, 3} {
				donors[i].tint = matrix.Vec3One()
				for k := range 3 {
					donors[i].paint[k] = matrix.Vec3One()
				}
			}
			pool := newFreshPool(newAreaWorld(t, faces, donors), l, areaSeed)
			for i, q := range queries {
				v := pool.gather(q, matrix.Vec3One(), nil).bounded
				if (v[0] > 0) != (!sealed || q.Position[0] < cut) || v[0] != v[1] || v[0] != v[2] {
					t.Fatal("incorrect divider response", sealed, cut, i, v)
				}
			}
		}
	}
}
