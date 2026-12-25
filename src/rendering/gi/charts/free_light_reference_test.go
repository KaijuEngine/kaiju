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

// Optimistic continuous directional field. Exact first hits for each
// requested normal, no directional encoding or per-vertex approximation.
type airKey struct{ point, normal matrix.Vec3 }
type airField struct {
	*areaWorld
	lamp  incident.Source
	rhoAt func(int, matrix.Float, matrix.Float) matrix.Vec3
	cache map[airKey]matrix.Vec3
	shell airShell
}

func (w *airField) integral(t *testing.T, key airKey) matrix.Vec3 {
	if v, ok := w.cache[key]; ok {
		return v
	}
	n := key.normal
	u := n.Orthogonal().Normal()
	v := n.Cross(u)
	const rays = 16384
	var paths []areaSample
	for i := range rays {
		z := (matrix.Float(i) + .5) / rays
		phi := float64(i) * 2.399963229728653
		sine, cosine := math.Sincos(phi)
		d := u.Scale(matrix.Float(cosine)).Add(v.Scale(matrix.Float(sine))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		h, ok := w.tree.Intersect(tinybvh.Ray{Origin: key.point, Direction: d, Limit: 4e6})
		if !ok || w.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		f := int(h.Prim)
		p := w.faces[f].P
		pt := p[0].Add(p[1].Subtract(p[0]).Scale(h.U)).Add(p[2].Subtract(p[0]).Scale(h.V))
		paths = append(paths, areaSample{face: f, p: pt, rho: w.rhoAt(f, h.U, h.V)})
	}
	w.relight(t, paths, w.lamp)
	var sum matrix.Vec3
	for _, h := range paths {
		sum.AddAssign(h.light.Scale(1. / rays))
	}
	w.cache[key] = sum
	return sum
}

func (w *airField) read(t *testing.T, q chartref.Query) (matrix.Vec3, int) {
	if w.shell != nil {
		return w.shellRead(t, q)
	}
	const pitch = .5
	n, o := w.normals[q.Face], q.Position.Add(w.lifts[q.Face])
	var first, frac matrix.Vec3
	for i, v := range o {
		x := matrix.Float(math.Floor(float64(v / pitch)))
		first[i] = pitch * x
		frac[i] = v/pitch - x
	}
	var sum matrix.Vec3
	var weight matrix.Float
	used := 0
	for j := range 8 {
		point := first
		mass := matrix.Float(1)
		for k := range 3 {
			if j&(1<<k) != 0 {
				point[k] += pitch
				mass *= frac[k]
			} else {
				mass *= 1 - frac[k]
			}
		}
		delta := point.Subtract(o)
		if mass <= 0 || delta.Dot(n) <= 0 {
			continue
		}
		// Reject intersections at a grid point itself, too. A grid coincident
		// with another wall cannot silently integrate from the opposite room.
		if w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: delta, Limit: 1 + 1e-5}) {
			continue
		}
		sum.AddAssign(w.integral(t, airKey{point, n}).Scale(mass))
		weight += mass
		used++
	}
	// Only spatial interpolation weights are normalized. All hemisphere
	// directions, including rejected back faces, stay in the denominator.
	if used == 0 {
		return matrix.Vec3{}, 0
	}
	return sum.Shrink(weight), used
}

func TestFreeLight(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			w := newAreaWorld(t, faces, donors)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			var shell airShell
			if os.Getenv("KAIJU_GI_AIR_SHELL") == "1" {
				regions, _, _ := cacheFixture(t, parts, layout)
				shell = newAirShell(t, w, regions, name)
			}
			r := newVisibleRaster(t, parts, layout)
			s := newVisibleSupport(t, parts, layout)
			s.detail = newVisibleDetail(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, s)
			probes := make([]chartref.Query, len(weights))
			for i := range probes {
				probes[i] = pairs[2*i]
			}
			type record struct {
				reflectorStats
				missing, total, keys int
			}
			score := func(tick int, q []chartref.Query, weight []int, rho func(int, matrix.Float, matrix.Float) matrix.Vec3, rays int, seed uint64, out *record) {
				lamp, _ := visibleLamp(name, tick)
				field := airField{w, lamp, rho, make(map[airKey]matrix.Vec3), shell}
				ref, err := chartref.Evaluate(faces, []incident.Source{lamp}, rho, q, rays, seed)
				if err != nil {
					t.Fatal(err)
				}
				for i, p := range q {
					v, n := field.read(t, p)
					if n == 0 {
						out.missing++
					}
					out.total += n
					out.add(ref[i], v, visibleAlbedo(p, faces[p.Face], &donors[p.Face]), weight[i], 0, 0)
				}
				out.keys += len(field.cache)
			}
			report := func(label string, e record) {
				if e.ref <= 0 || e.err.truth <= 0 {
					t.Fatal("missing reference")
				}
				t.Logf("%s keys=%d taps=%d stranded=%d/%d Y NMAE=%.3f%% brightness=%.3f%% red=%.3f%% lost=%d/%d", label, e.keys, e.total, e.missing, e.queries, 100*e.err.absolute/e.err.truth, 100*e.err.estimate/e.err.truth, 100*e.got/e.ref, e.lost, e.positive)
			}
			var view, hidden record
			score(12, probes, weights, w.rho, 16384, 0xc5be3741, &view)
			report("tick12", view)
			if name != "gallery" {
				return
			}
			patch := newReflectorWorld(t, dir)
			for _, x := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
				lamp, _ := visibleLamp(name, x[0])
				q, weights := patch.patch(t, x[0], x[1], lamp, false)
				score(x[0], q, weights, patch.delta, 4096, 0xbd651a4+uint64(x[0]), &hidden)
			}
			report("hidden", hidden)
		})
	}
}
