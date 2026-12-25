//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

type apertureMoment struct {
	near, far [3]float64
	m         float64
}

func apertureBatch(w *areaWorld, l incident.Source, q chartref.Query, shift uint64, count int) (a apertureMoment) {
	n := w.normals[q.Face]
	o := q.Position.Add(w.lifts[q.Face])
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	g := chartref.Geometry{Tree: w.tree, Faces: w.faces}
	for j := range count {
		z := (float64(j) + (float64(uint32(shift))+.5)*0x1p-32) / float64(count)
		t := (float64(bits.Reverse32(uint32(j))^uint32(shift>>32)) + .5) * 0x1p-32
		s, c := math.Sincos(2 * math.Pi * t)
		d := u.Scale(matrix.Float(math.Sqrt(z) * c)).Add(v.Scale(matrix.Float(math.Sqrt(z) * s))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
		h, ok := g.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax}, false)
		far := !ok || h.T >= .25
		if far {
			a.m++
		}
		if !ok || w.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		var p matrix.Vec3
		for k := range p {
			p[k] = matrix.Float(float64(o[k]) + h.T*float64(d[k]))
		}
		delta := l.Position.Subtract(p)
		r := delta.Length()
		if r == 0 {
			continue
		}
		cos := min(1, w.normals[h.Prim].Dot(delta.Shrink(r)))
		if cos <= 0 {
			continue
		}
		start := p.Add(w.lifts[h.Prim])
		if _, blocked := g.Intersect(tinybvh.Ray{Origin: start, Direction: l.Position.Subtract(start), Limit: 1}, true); blocked {
			continue
		}
		scale := 1 / max(.0001, l.Constant+l.Linear*r+l.Quadratic*r*r)
		rgb := l.Radiance.Scale(cos * scale).Multiply(w.rho(int(h.Prim), h.U, h.V)).Scale(1 / math.Pi)
		for k, x := range rgb {
			if far {
				a.far[k] += float64(x)
			} else {
				a.near[k] += float64(x)
			}
		}
	}
	return
}

func apertureMean(a []apertureMoment, skip, count int) (near, far matrix.Vec3, m matrix.Float) {
	var sum apertureMoment
	for i, x := range a {
		if i == skip {
			continue
		}
		sum.m += x.m
		for k := range x.far {
			sum.near[k] += x.near[k]
			sum.far[k] += x.far[k]
		}
	}
	n := len(a)
	if skip >= 0 {
		n--
	}
	d := float64(n * count)
	for k := range near {
		near[k] = matrix.Float(sum.near[k] / d)
		far[k] = matrix.Float(sum.far[k] / d)
	}
	return near, far, matrix.Float(sum.m / d)
}

func TestApertureReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires original Nocturne placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	w := newAreaWorld(t, c.srcFaces, c.srcDonors)
	lut := make([]int, c.atlas.Width*c.atlas.Height)
	for i, j := range c.atlas.Taps {
		lut[j] = i + 1
	}
	from := make([]int, len(c.toPlayer))
	for i, j := range c.toPlayer {
		from[j] = i
	}
	t.Log("Aperture 25cm, dense half old vs FP32 interpolated near + exact escape * interpolated conditional far. Paired delete-one-batch jackknife SE includes sampling error only.")
	var unavailable []compactView
	screen := func(v compactView, opening bool) {
		single := len(v.probes) == 1
		lamp, _ := visibleLamp("nocturne", v.tick)
		type tap struct {
			at     int
			weight matrix.Float
		}
		weights := make([][]tap, len(v.probes))
		queries := slices.Clone(v.probes)
		addr := map[int]int{}
		for i, q := range v.probes {
			q.Face = c.toPlayer[q.Face]
			var support matrix.Float
			pieceTransferTaps(&c.atlas, q, func(at int, f matrix.Float) {
				if f <= 0 || lut[at] == 0 {
					return
				}
				k, ok := addr[at]
				if !ok {
					req := c.atlas.Queries[lut[at]-1]
					p, _, _ := c.exchange.data(req)
					k = len(queries)
					addr[at] = k
					queries = append(queries, chartref.Query{Face: from[req.Face], Position: p})
				}
				weights[i] = append(weights[i], tap{k, f})
				support += f
			})
			if matrix.Abs(support-1) > 1e-6 {
				t.Fatal("missing support", v.tick, i, support)
			}
		}

		if lamp.Kind != incident.PointSource || lamp.ClusterRange != 0 {
			t.Fatal("unexpected light")
		}
		batches, count := 8, 2048
		if single || v.tick >= 213 {
			batches, count = 128, 8192
		}
		data := make([][]apertureMoment, len(queries))
		workers := min(4, runtime.GOMAXPROCS(0))
		var wg sync.WaitGroup
		for worker := range workers {
			wg.Go(func() {
				for i := worker; i < len(queries); i += workers {
					q := queries[i]
					key := uint64(q.Face)
					for _, p := range q.Position {
						key = (key ^ math.Float64bits(float64(p))) * 0x9e3779b97f4a7c15
						key ^= key >> 32
					}
					data[i] = make([]apertureMoment, batches)
					for rep := range batches / 8 {
						rng := rand.NewPCG(0xc5be3741+uint64(rep), key)
						for k := range 8 {
							data[i][8*rep+k] = apertureBatch(w, lamp, q, rng.Uint64(), count)
						}
					}
				}
			})
		}
		wg.Wait()
		var losses, positive, unsupported int
		type metrics [5]float64
		score := func(skip int) metrics {
			var old, ap visibleError
			for i, q := range v.probes {
				n, f, m := apertureMean(data[i], skip, count)
				ref := chartref.Estimate{RGB: n.Add(f)}
				var oldRGB, newN, conditional matrix.Vec3
				missing := false
				for _, k := range weights[i] {
					a, b, z := apertureMean(data[k.at], skip, count)
					oldRGB.AddAssign(compactPublish(t, a.Add(b)).Scale(k.weight))
					newN.AddAssign(a.Scale(k.weight))
					if z > 0 {
						conditional.AddAssign(b.Shrink(z).Scale(k.weight))
					} else if m > 0 {
						missing = true
					}
					if single && skip < 0 {
						t.Logf("tap=%v weight=%g escape=%g nearR=%g farR=%g", queries[k.at].Position, k.weight, z, a[0], b[0])
					}
				}
				got := newN.Add(conditional.Scale(m))
				if missing {
					got = matrix.Vec3{}
				}
				if skip < 0 {
					if ref.RGB[0] > 0 {
						positive++
						if got[0] <= 0 {
							losses++
						}
					}
					if missing {
						unsupported++
						if !single {
							t.Logf("retry unsupported tick=%d probe=%d face=%d", v.tick, i, q.Face)
							unavailable = append(unavailable, compactView{tick: v.tick, probes: []chartref.Query{q}, weights: []int{1}})
						}
					}
					if single {
						t.Logf("query=%v escape=%g nearR=%g farR=%g truthR=%g oldR=%g newR=%g", q.Position, m, n[0], f[0], ref.RGB[0], oldRGB[0], got[0])
					}
				}
				rho := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
				old.add(ref, chartref.Estimate{RGB: oldRGB}, rho, v.weights[i])
				ap.add(ref, chartref.Estimate{RGB: got}, rho, v.weights[i])
			}
			return metrics{100 * old.estimate / ap.truth, 100 * old.absolute / ap.truth, 100 * ap.estimate / ap.truth, 100 * ap.absolute / ap.truth, ap.truth}
		}
		result := score(-1)
		var mu, se metrics
		for j := range batches {
			x := score(j)
			for k, v := range x {
				d := v - mu[k]
				mu[k] += d / float64(j+1)
				se[k] += d * (v - mu[k])
			}
		}
		for k, v := range se {
			se[k] = math.Sqrt(v * float64(batches-1) / float64(batches))
		}
		t.Logf("tick=%d opening=%v rays=%d refSE=%.4f%% oldY=%.4f±%.4f oldNMAE=%.4f±%.4f apertureY=%.4f±%.4f apertureNMAE=%.4f±%.4f unsupported=%d lost=%d/%d", v.tick, opening, count*batches, 100*se[4]/result[4], result[0], se[0], result[1], se[1], result[2], se[2], result[3], se[3], unsupported, losses, positive)
	}
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
	screen(compactView{tick: 181, probes: []chartref.Query{c.openingProbe(t, dir)}, weights: []int{1}}, true)
	for _, v := range unavailable {
		screen(v, false)
	}
}
