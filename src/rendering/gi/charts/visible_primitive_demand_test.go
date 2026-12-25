// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Keep addresses fixed to the original primitive. A square contributes one
// regular site, chosen from covered positions by distance to its centre.
// Charge each failed guard separately. The CPU oracle does not provide a
// fast fragment mapping for such exceptions or prove adequate filtering.
type primitiveAddress struct {
	o, u, v    matrix.Vec3
	cols, rows int
}

func newPrimitiveAddress(f contactFace) primitiveAddress {
	best := 0
	edge := func(i int) matrix.Vec3 { return f.p[(i+1)%3].Subtract(f.p[i]) }
	for i := 1; i < 3; i++ {
		if edge(i).LengthSquared() > edge(best).LengthSquared() {
			best = i
		}
	}
	p := f.p[best]
	d := edge(best)
	u := d.Normal()
	c := f.p[(best+2)%3].Subtract(p)
	v := d.Cross(c).Normal().Cross(u)
	return primitiveAddress{p, u, v, max(1, int(math.Ceil(4*float64(d.Length())))), max(1, int(math.Ceil(4*float64(c.Dot(v)))))}
}

func (a primitiveAddress) bin(p matrix.Vec3) (int, matrix.Float) {
	d := p.Subtract(a.o)
	u, v := 4*d.Dot(a.u), 4*d.Dot(a.v)
	x, y := max(0, min(int(u), a.cols-1)), max(0, min(int(v), a.rows-1))
	u -= matrix.Float(x) + .5
	v -= matrix.Float(y) + .5
	return y*a.cols + x, u*u + v*v
}

type primitiveBin struct {
	nearest  int
	delta    matrix.Float
	occupied bool
	guards   []spanLine
	prisms   []visiblePrism
}

func TestVisiblePrimitiveDemand(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT for public FP32 inputs")
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			guards := newVisibleDetail(t, parts, l)
			bases := make([]int, len(r.faces))
			axes := make([]primitiveAddress, len(r.faces))
			count := 0
			for i, face := range r.faces {
				bases[i] = count
				a := newPrimitiveAddress(face)
				axes[i] = a
				count += a.cols * a.rows
				if count > 1<<22 {
					t.Fatal("primitive index cap")
				}
			}
			bins := make([]primitiveBin, count)
			positions := make([]matrix.Vec3, len(r.owner))
			keys := make([]int, len(r.owner))
			var above, peak, raw, peakTick, audited, blocked int
			var results [len(visibleTourSparse)][5]int
			for i, tick := range visibleTourSparse {
				view := visibleTourView(name, tick)
				r.project(t, view)
				clear(bins)
				n := 0
				for j, f := range r.owner {
					if f == 0 {
						continue
					}
					p := view.origin.Add(r.x[j%visibleWidth].Add(r.y[j/visibleWidth]).Scale(r.depth[j]))
					pos := matrix.NewVec3(p[0], p[1], p[2])
					positions[j] = pos
					id, delta := axes[f-1].bin(pos)
					keys[j] = bases[f-1] + id
					b := &bins[keys[j]]
					if !b.occupied {
						n++
						b.guards = s.cuts[f-1]
						b.prisms = guards.rows[f-1]
					}
					if !b.occupied || delta < b.delta {
						b.nearest, b.delta, b.occupied = j, delta, true
					}
				}
				var radius, contacts, uncertain, ok int
			next:
				for j, f := range r.owner {
					if f == 0 {
						continue
					}
					b := &bins[keys[j]]
					if b.nearest == j {
						continue
					}
					if r.owner[b.nearest] != f {
						t.Fatal("crossed primitive")
					}
					p, q := positions[j], positions[b.nearest]
					if p.Subtract(q).LengthSquared() > .25*.25 {
						radius++
						continue
					}
					for _, prism := range b.prisms {
						if prism.intersects(visibleWorld(p), visibleWorld(q)) {
							uncertain++
							continue next
						}
					}
					if len(b.guards) != 0 {
						c := l.Charts[l.FaceChart[f-1]]
						x, y := c.Texel(p), c.Texel(q)
						a, d := patchPoint{float64(x[0]), float64(x[1])}, patchPoint{float64(y[0]), float64(y[1])}
						for _, g := range b.guards {
							if min(g.a[0], g.b[0]) > max(a[0], d[0])+spanEpsilon || max(g.a[0], g.b[0]) < min(a[0], d[0])-spanEpsilon || min(g.a[1], g.b[1]) > max(a[1], d[1])+spanEpsilon || max(g.a[1], g.b[1]) < min(a[1], d[1])-spanEpsilon {
								continue
							}
							if cross, near := spanBarrier(a, d, g); cross || near {
								contacts++
								continue next
							}
						}
					}
					start := q.Add(s.normals[f-1].Scale(1e-5))
					if s.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: p.Subtract(q), Limit: 1}) {
						blocked++
					}
					ok++
				}
				sites := n + radius + contacts + uncertain
				if sites+ok == 0 {
					t.Fatal("empty pose")
				}
				results[i] = [5]int{n, radius, contacts, uncertain, ok}
				audited += ok
				raw = max(raw, n)
				if sites > peak {
					peak, peakTick = sites, tick
				}
				if sites > 32768 {
					above++
				}
				if tick == 12 {
					t.Logf("tick 12 raw/radius/contact/uncertain/accepted %v", results[i])
				}
			}
			for i := range 3 {
				if results[i] != results[len(results)-3+i] {
					t.Fatal("inconsistent return")
				}
			}
			t.Logf("static slots %d, raw peak %d, peak with exceptions %d at %d, over 32768 in %d poses, %d/%d accepted rays blocked", count, raw, peak, peakTick, above, blocked, audited)
		})
	}
}
