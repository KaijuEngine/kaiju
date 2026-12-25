// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

// Compare convex reconstruction domains before changing any production mesh.
// Coordinates are in the actual projected texel space. A cut separates both
// sides even when lighting on one side is exactly black. Polygon vertices
// retain their input face, so barycentrics and coverage can be checked.
type domainPolygon struct {
	face   int
	points []matrix.Vec2
}
type domainPiece struct {
	chart    uint32
	polygons []domainPolygon
	edges    []Contact
}
type domainTest struct {
	pieces                  []domainPiece
	work, triangles, texels int
	boxes                   []rect
}

func domainDistance(c Contact, p matrix.Vec2) float64 {
	a, b := float64(c.B[0])-float64(c.A[0]), float64(c.B[1])-float64(c.A[1])
	return (a*(float64(p[1])-float64(c.A[1])) - b*(float64(p[0])-float64(c.A[0]))) / math.Hypot(a, b)
}

func domainPoint(a, b matrix.Vec2, x, y float64) matrix.Vec2 {
	var p matrix.Vec2
	for i := range p {
		p[i] = matrix.Float((float64(b[i])*x - float64(a[i])*y) / (x - y))
	}
	return p
}

// Split once per intersecting line. Bounds on CPU work and depth keep
// pathological input from turning into an unbounded preparation step.
func (d *domainTest) split(t *testing.T, p domainPiece, depth int) {
	if depth > 128 || d.work > 1<<26 || len(d.pieces) > maxPackRects {
		t.Fatal("domain preparation limit")
	}
	const tolerance = 0.00005 // texels at the 512-wide test resolution
	for i, c := range p.edges {
		if c.A == c.B {
			continue
		}
		var low, high bool
		for _, poly := range p.polygons {
			for _, v := range poly.points {
				x := domainDistance(c, v)
				low = low || x < -tolerance
				high = high || x > tolerance
				d.work++
			}
			if low && high {
				break
			}
		}
		if !low || !high {
			continue
		}
		var parts [2]domainPiece
		for k := range parts {
			child := &parts[k]
			child.chart = p.chart
			side := float64(2*k - 1)
			dist := func(v matrix.Vec2) float64 {
				x := side * domainDistance(c, v)
				if math.Abs(x) <= tolerance {
					return 0
				}
				return x
			}
			for _, poly := range p.polygons {
				vertices := make([]matrix.Vec2, 0, len(poly.points)+1)
				a := poly.points[len(poly.points)-1]
				x := dist(a)
				for _, b := range poly.points {
					y := dist(b)
					if x*y < 0 {
						vertices = append(vertices, domainPoint(a, b, x, y))
					}
					if y >= 0 {
						vertices = append(vertices, b)
					}
					a, x = b, y
				}
				if len(vertices) >= 3 {
					child.polygons = append(child.polygons, domainPolygon{poly.face, vertices})
				}
			}
			for _, e := range p.edges[i+1:] {
				x, y := dist(e.A), dist(e.B)
				if x <= 0 && y <= 0 {
					continue
				}
				if x < 0 {
					e.A = domainPoint(e.A, e.B, x, y)
				} else if y < 0 {
					e.B = domainPoint(e.A, e.B, x, y)
				}
				if e.A != e.B {
					child.edges = append(child.edges, e)
				}
			}
			if len(child.polygons) == 0 {
				t.Fatal("empty polygon after split")
			}
			d.split(t, *child, depth+1)
		}
		return
	}
	p.edges = nil
	d.pieces = append(d.pieces, p)
}

func (p domainPiece) bounds() (matrix.Vec2, matrix.Vec2) {
	lo := p.polygons[0].points[0]
	hi := lo
	for _, poly := range p.polygons {
		for _, v := range poly.points {
			for k := range v {
				lo[k] = min(lo[k], v[k])
				hi[k] = max(hi[k], v[k])
			}
		}
	}
	return lo, hi
}

func projectedArea(points []matrix.Vec2) float64 {
	var sum float64
	a := points[len(points)-1]
	for _, b := range points {
		sum += float64(a[0])*float64(b[1]) - float64(a[1])*float64(b[0])
		a = b
	}
	return sum * .5
}

func compareDomains(t *testing.T, parts []Placement, l Layout) domainTest {
	corners, err := Addresses(parts, l, 512, 256)
	if err != nil {
		t.Fatal(err)
	}
	cuts, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := Boundaries(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	groups := make([]domainPiece, len(l.Charts))
	area := make([]float64, len(l.FaceChart))
	for i, id := range l.FaceChart {
		g := &groups[id]
		g.chart = id
		v := []matrix.Vec2{corners[3*i].Texel, corners[3*i+1].Texel, corners[3*i+2].Texel}
		area[i] = projectedArea(v)
		g.polygons = append(g.polygons, domainPolygon{i, v})
	}
	for _, list := range [][]Contact{cuts.Segments, edges} {
		for _, c := range list {
			groups[c.Chart].edges = append(groups[c.Chart].edges, c)
		}
	}
	var d domainTest
	for _, g := range groups {
		d.split(t, g, 0)
	}
	remaining := append([]float64(nil), area...)
	flips := 0
	for _, p := range d.pieces {
		lo, hi := p.bounds()
		axis := func(k int) int { return 1 + max(1, int(math.Ceil(float64(hi[k]-lo[k])-1e-5))) }
		w, h := axis(0), axis(1)
		d.boxes = append(d.boxes, rect{w: w, h: h})
		d.texels += w * h
		for _, poly := range p.polygons {
			a := projectedArea(poly.points)
			if a*area[poly.face] <= 0 {
				flips++
			}
			remaining[poly.face] -= a
			d.triangles += len(poly.points) - 2
		}
	}
	var worst float64
	for i, r := range remaining {
		worst = max(worst, math.Abs(r/area[i]))
	}
	t.Logf("%d faces -> %d triangles, %d charts -> %d regions, %d texels pack=%v, %d tests, worst relative area residual %.7g, %d flips, %d ambiguous and %d coplanar pairs", len(area), d.triangles, len(groups), len(d.pieces), d.texels, pack(d.boxes, 512, 256), d.work, worst, flips, len(cuts.Ambiguous), len(cuts.Coplanar))
	return d
}

// Use a distinct interior limit on each side of the cut. Sampling exactly
// on a wall would give the origin of a shadow ray no definite owner.
func TestDomainEmitter(t *testing.T) {
	for _, sealed := range []bool{true, false} {
		var num, den, total, leak, peakSE float64
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			cut := phase / 32
			parts, faces, q := worldEmitter(cut, sealed)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			d := compareDomains(t, parts, l)
			ref, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, q, 16384, 71)
			if err != nil {
				t.Fatal(err)
			}
			count := make([]int, len(q))
			for j, p := range d.pieces {
				if p.chart != 0 {
					continue
				}
				c := l.Charts[p.chart]
				lo, hi := p.bounds()
				w, h := d.boxes[j].w, d.boxes[j].h
				var taps []chartref.Query
				for y := range h {
					for x := range w {
						var v matrix.Vec3
						for k, u := range []matrix.Float{matrix.Float(x) / matrix.Float(w-1), matrix.Float(y) / matrix.Float(h-1)} {
							u = max(.0001, min(.9999, u))
							v[(c.axis+1+k)%3] = c.Origin[k] + (lo[k]+u*(hi[k]-lo[k])-matrix.Float([]int{c.X, c.Y}[k])-.5)/c.Scale[k]
						}
						f := 0
						if v[0] > v[2] {
							f = 1
						}
						taps = append(taps, chartref.Query{Face: f, Position: v})
					}
				}
				a, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, taps, 16384, 89)
				if err != nil {
					t.Fatal(err)
				}
				for i, r := range q {
					v := c.Texel(r.Position)
					if v[0] < lo[0] || v[1] < lo[1] || v[0] > hi[0] || v[1] > hi[1] {
						continue
					}
					count[i]++
					u := float64((v[0]-lo[0])/(hi[0]-lo[0])) * float64(w-1)
					z := float64((v[1]-lo[1])/(hi[1]-lo[1])) * float64(h-1)
					var light float64
					for y := min(h-2, int(z)); y <= min(h-1, int(z)+1); y++ {
						for x := min(w-2, int(u)); x <= min(w-1, int(u)+1); x++ {
							value := a[x+y*w]
							light += (1 - math.Abs(u-float64(x))) * (1 - math.Abs(z-float64(y))) * float64(value.RGB[0])
							peakSE = max(peakSE, float64(value.StdErr[0]))
						}
					}
					truth := float64(ref[i].RGB[0])
					if sealed && r.Position[0] > cut {
						leak = max(leak, light)
						if truth != 0 {
							t.Fatal("reference leaked")
						}
					} else if light <= 0 {
						t.Fatal("lost positive")
					}
					den += truth
					num += math.Abs(truth - light)
					total += light
				}
			}
			for i, n := range count {
				if n != 1 {
					t.Fatalf("probe %d covered %d times", i, n)
				}
			}
		}
		t.Logf("sealed=%v, 120 samples: peak leak %g, L1 %.4f, energy %.4f, peak tap SE %.6g", sealed, leak, num/den, total/den, peakSE)
		if leak != 0 || den <= 0 || num/den > .15 || total/den < .95 || total/den > 1.05 {
			t.Error("domain quality missed")
		}
	}
}
