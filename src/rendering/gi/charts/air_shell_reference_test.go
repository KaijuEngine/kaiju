//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

type airShell map[freeNode][]matrix.Vec3

func airBin(o matrix.Vec3) freeNode {
	var id freeNode
	for i, x := range o {
		id[i] = int32(math.Floor(float64(x) * 2))
	}
	return id
}

func (a airShell) near(w *areaWorld, o, n matrix.Vec3, first bool) ([4]matrix.Vec3, int) {
	var points [4]matrix.Vec3
	distances := [4]matrix.Float{.25, .25, .25, .25}
	count := 0
	b := airBin(o)
	for i := range 27 {
		cell := freeNode{b[0] + int32(i%3) - 1, b[1] + int32(i/3%3) - 1, b[2] + int32(i/9) - 1}
		for _, p := range a[cell] {
			d := p.Subtract(o)
			r := d.LengthSquared()
			if r >= distances[3] || d.Dot(n) <= 0 || w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: d, Limit: 1 + 1e-5}) {
				continue
			}
			if first {
				return points, 1
			}
			j := 3
			for j > 0 && r < distances[j-1] {
				distances[j] = distances[j-1]
				points[j] = points[j-1]
				j--
			}
			distances[j], points[j] = r, p
			count = min(4, count+1)
		}
	}
	return points, count
}

// Do not inspect camera samples when choosing origins. Keep the free-space
// point on the visible side even when a blocker is closer than the offset.
func newAirShell(t *testing.T, w *areaWorld, r CacheRegions, name string) airShell {
	a := airShell{}
	count, failed, positive := 0, 0, 0
	for i, f := range r.Faces {
		o, n := r.Anchors[i].Add(w.lifts[f]), w.normals[f]
		if _, k := a.near(w, o, n, true); k > 0 {
			continue
		}
		step := matrix.Float(.05)
		if h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: n, Limit: .1}); ok {
			step = .5 * h.T
		}
		p := o.Add(n.Scale(step))
		d := p.Subtract(o)
		if d.Dot(n) <= 0 || w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: d, Limit: 1 + 1e-5}) {
			failed++
			continue
		}
		b := airBin(p)
		a[b] = append(a[b], p)
		count++
	}
	// A positive sampled path can prove relevance. A zero cannot prove
	// irrelevance. Check the construction count before permitting pruning.
	lamp, _ := visibleLamp(name, 12)
	var candidates []areaSample
	for _, cell := range a {
		for _, p := range cell {
			for i := range 32 {
				z := (matrix.Float(i)+.5)/16 - 1
				r := matrix.Sqrt(1 - z*z)
				phi := matrix.Float(i) * 2.39996323
				d := matrix.Vec3{matrix.Cos(phi) * r, matrix.Sin(phi) * r, z}
				h, ok := w.tree.Intersect(tinybvh.Ray{Origin: p, Direction: d, Limit: 4e6})
				if !ok || d.Dot(w.normals[h.Prim]) >= 0 {
					continue
				}
				f := int(h.Prim)
				candidates = append(candidates, areaSample{face: f, p: p.Add(d.Scale(h.T)), rho: w.rho(f, h.U, h.V)})
			}
			w.relight(t, candidates, lamp)
			for _, c := range candidates {
				if c.light[0] > 0 {
					positive++
					break
				}
			}
			candidates = candidates[:0]
		}
	}
	t.Logf("sampled positive origins=%d", positive)
	t.Logf("anchors=%d shell origins=%d failed seeds=%d cap=8192", len(r.Faces), count, failed)
	return a
}

func (w *airField) shellRead(t *testing.T, q chartref.Query) (matrix.Vec3, int) {
	n, o := w.normals[q.Face], q.Position.Add(w.lifts[q.Face])
	points, count := w.shell.near(w.areaWorld, o, n, false)
	var sum matrix.Vec3
	var total matrix.Float
	for _, p := range points[:count] {
		weight := 1 / max(1e-10, p.Subtract(o).LengthSquared())
		sum.AddAssign(w.integral(t, airKey{p, n}).Scale(weight))
		total += weight
	}
	if count == 0 {
		return matrix.Vec3{}, 0
	}
	return sum.Shrink(total), count
}
