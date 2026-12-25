//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Diagnostic only. Grant free, full-precision recovery of each endpoint
// from the direction and triangle. The selected point is an actual hit.
// The material features are those of the original scene, held fixed for
// the black-reflector difference so no other point can change contribution.
const quadDirections = 4096

type quadHit struct {
	areaSample
	key [9]matrix.Float
}
type quadBin struct {
	hits  []quadHit
	axis  int
	mean  [9]matrix.Float
	score matrix.Float
}

func quadPartition(h []quadHit) quadBin {
	b := quadBin{hits: h}
	for i := range h {
		for k, v := range h[i].key {
			b.mean[k] += v
		}
	}
	for i := range b.mean {
		b.mean[i] /= matrix.Float(len(h))
	}
	var err [9]matrix.Float
	for i := range h {
		for k, v := range h[i].key {
			d := v - b.mean[k]
			err[k] += d * d
		}
	}
	for k, v := range err {
		if v > b.score {
			b.axis, b.score = k, v
		}
	}
	return b
}
func quadReduce(h []quadHit, limit int) []quadBin {
	if len(h) == 0 {
		return nil
	}
	bins := []quadBin{quadPartition(h)}
	for len(bins) < limit {
		j := -1
		for i, b := range bins {
			if b.score > 0 && (j < 0 || b.score > bins[j].score) {
				j = i
			}
		}
		if j < 0 {
			break
		}
		b := bins[j]
		n := 0
		for i := range b.hits {
			if b.hits[i].key[b.axis] < b.mean[b.axis] {
				b.hits[n], b.hits[i] = b.hits[i], b.hits[n]
				n++
			}
		}
		if n == 0 || n == len(b.hits) {
			bins[j].score = 0
			continue
		}
		bins[j] = quadPartition(b.hits[:n])
		bins = append(bins, quadPartition(b.hits[n:]))
	}
	return bins
}
func (b quadBin) sample() areaSample {
	best := matrix.FloatMax
	var s areaSample
	for i := range b.hits {
		var d matrix.Float
		for k, x := range b.hits[i].key {
			d += (x - b.mean[k]) * (x - b.mean[k])
		}
		if d < best {
			best = d
			s = b.hits[i].areaSample
		}
	}
	return s
}
func (w *areaWorld) quadRow(t *testing.T, q chartref.Query, lamp incident.Source, rho func(int, matrix.Float, matrix.Float) matrix.Vec3, limit int) [2]matrix.Vec3 {
	p, n := q.Position.Add(w.lifts[q.Face]), w.normals[q.Face]
	u := n.Orthogonal().Normal()
	v := n.Cross(u)
	var seed uint32
	for _, x := range p {
		seed = (seed ^ math.Float32bits(float32(x))) * 0x9e3779b9
		seed ^= seed >> 16
	}
	phase := matrix.Float(seed>>8) * (2 * math.Pi / (1 << 24))
	h := make([]quadHit, 0, quadDirections)
	var full []areaSample
	for j := range quadDirections {
		z := (matrix.Float(j) + .5) / quadDirections
		phi := phase + 2.39996322973*matrix.Float(j)
		d := u.Scale(matrix.Cos(phi)).Add(v.Scale(matrix.Sin(phi))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		hit, ok := w.tree.Intersect(tinybvh.Ray{Origin: p, Direction: d, Limit: 4e6})
		if !ok || w.normals[hit.Prim].Dot(d) >= 0 {
			continue
		}
		i := int(hit.Prim)
		tri := w.faces[i].P
		pt := tri[0].Add(tri[1].Subtract(tri[0]).Scale(hit.U)).Add(tri[2].Subtract(tri[0]).Scale(hit.V))
		s := areaSample{face: i, p: pt, rho: rho(i, hit.U, hit.V)}
		full = append(full, s)
		a := quadHit{areaSample: s}
		// One unit of normal variation corresponds to two metres.
		// Keep diffuse chromatic boundaries distinct even on one plane.
		normal, color := w.normals[i], w.rho(i, hit.U, hit.V)
		for k := range 3 {
			a.key[k] = pt[k]
			a.key[k+3] = 2 * normal[k]
			a.key[k+6] = 4 * color[k]
		}
		h = append(h, a)
	}
	bins := quadReduce(h, limit)
	selected := make([]areaSample, len(bins))
	for i, b := range bins {
		selected[i] = b.sample()
	}
	w.relight(t, full, lamp)
	w.relight(t, selected, lamp)
	var sum [2]matrix.Vec3
	for _, s := range full {
		sum[0].AddAssign(s.light.Scale(1. / quadDirections))
	}
	for i, s := range selected {
		sum[1].AddAssign(s.light.Scale(matrix.Float(len(bins[i].hits)) / quadDirections))
	}
	return sum
}

func TestHitQuadrature(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			w := newAreaWorld(t, faces, donors)
			limit := 48
			if name == "nocturne" {
				limit = 17
				t.Setenv("KAIJU_GI_REGION_TRUTH", "1")
			} else {
				t.Setenv("KAIJU_GI_REGION_TRUTH", "")
				t.Setenv("KAIJU_GI_INTERIOR", "1")
			}
			a := newTransferReplay(t, parts)
			r := newVisibleRaster(t, parts, a.layout)
			s := newVisibleSupport(t, parts, a.layout)
			s.detail = newVisibleDetail(t, parts, a.layout)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, s)
			q := make([]chartref.Query, len(weights))
			for i := range q {
				q[i] = pairs[2*i]
			}
			score := func(tick int, probes []chartref.Query, weight []int, rho func(int, matrix.Float, matrix.Float) matrix.Vec3, rays int, seed uint64, stats *[4]reflectorStats) {
				lamp, _ := visibleLamp(name, tick)
				ref, err := chartref.Evaluate(faces, []incident.Source{lamp}, rho, probes, rays, seed)
				if err != nil {
					t.Fatal(err)
				}
				cache := map[int][2]matrix.Vec3{}
				for i, p := range probes {
					m := visibleAlbedo(p, faces[p.Face], &donors[p.Face])
					for j := range 2 {
						v := a.sample(p, func(id int) matrix.Vec3 {
							c, ok := cache[id]
							if !ok {
								c = w.quadRow(t, a.taps[id], lamp, rho, limit)
								cache[id] = c
							}
							return c[j]
						})
						stats[j].add(ref[i], v, m, weight[i], 0, 0)
					}
					if tick == 12 {
						for j, v := range w.quadRow(t, p, lamp, rho, limit) {
							stats[2+j].add(ref[i], v, m, weight[i], 0, 0)
						}
					}
				}
			}
			var views [4]reflectorStats
			score(12, q, weights, w.rho, 16384, 0xc5be3741, &views)
			for i, k := range []string{"tap full", "tap sparse", "probe full", "probe sparse"} {
				e := views[i]
				if !(e.err.truth > 0) {
					t.Fatal("missing reference")
				}
				t.Logf("%s width=%d Y NMAE=%.3f%% brightness=%.3f%% lost=%d/%d", k, limit, 100*e.err.absolute/e.err.truth, 100*e.err.estimate/e.err.truth, e.lost, e.positive)
			}
			if name != "gallery" {
				return
			}
			patch := newReflectorWorld(t, dir)
			var hidden [4]reflectorStats
			for _, x := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
				lamp, _ := visibleLamp(name, x[0])
				probes, weight := patch.patch(t, x[0], x[1], lamp, false)
				score(x[0], probes, weight, patch.delta, 4096, 0xbd651a4+uint64(x[0]), &hidden)
			}
			for j, k := range []string{"full", "sparse"} {
				hidden[j].report(t, k, "hidden", limit)
			}
		})
	}
}
