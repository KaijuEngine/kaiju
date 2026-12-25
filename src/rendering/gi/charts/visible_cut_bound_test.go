// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// For the two median trees of TestVisibleHierarchy only. A disjoint cut
// can drop all positive mass in a product, integrate the product perfectly
// with individual exceptions for every blocked sample, or split either
// tree. At price lambda per omitted unit, every such solution satisfies
// I + E + lambda*omitted >= C(root). The relaxation grants one global
// omission budget, with no local or per-receiver constraints.
type cutProduct struct {
	mass, peak     float64
	clear, blocked uint32
	cost           [24]float64
}

type cutProblem struct {
	hierarchyPairs
	power    []float64
	price    [24]float64
	relative bool
}

func (p *cutProblem) prices() {
	// Retain the broad 4x sweep and resolve the observed transition.
	p.price = [24]float64{1. / 4096, 1. / 1024, 1. / 256, 1. / 64, 1. / 16, .25, 1, 4, 16, 32, 64, 128, 256, 320, 384, 448, 512, 640, 768, 1024, 4096, 16384, 65536, 262144}
}

// Pure products need only the mass and the implicit min(1,lambda*m).
// A dark-only product costs zero. The arrays of pure products are never
// read. This keeps the streamed rows small in working set.
func (p *cutProblem) child(c *cutProduct, i int) float64 {
	if c.blocked == 0 {
		return min(1, p.price[i]*c.mass)
	}
	if c.clear == 0 {
		return 0
	}
	return c.cost[i]
}

// dst may alias a. If both axes split, the other two children have
// already been evaluated in the same postorder row.
func (p *cutProblem) join(dst, a, b, c, d *cutProduct) {
	mass, peak := a.mass+b.mass, max(a.peak, b.peak)
	clear, blocked := a.clear+b.clear, a.blocked+b.blocked
	if clear != 0 && blocked != 0 {
		for i, lambda := range p.price {
			best := min(lambda*mass, 1+float64(blocked), p.child(a, i)+p.child(b, i))
			if c != nil {
				best = min(best, p.child(c, i)+p.child(d, i))
			}
			dst.cost[i] = best
		}
	}
	dst.mass, dst.peak, dst.clear, dst.blocked = mass, peak, clear, blocked
}

func (p *cutProblem) pair(dst *cutProduct, a, b hierarchySite) {
	k := p.path(a, b)
	var mass float64
	if k.clear != 0 {
		// Same point estimate as areaWorld.gather, using the actual
		// split leaf area instead of a common area. Do not clamp near
		// singular connections or add a receiver albedo multiplier.
		d := b.p.Subtract(a.p)
		dir := d.Normal()
		u, v := min(1, a.n.Dot(dir)), min(1, -b.n.Dot(dir))
		mass = p.power[b.id] * float64(u) * float64(v) / float64(d.LengthSquared())
		if !(mass > 0 && mass < math.MaxFloat64) {
			panic("invalid visible point mass")
		}
	}
	dst.mass, dst.peak, dst.clear, dst.blocked = mass, mass, k.clear, k.blocked
}

func (p *cutProblem) combine(left, right []cutProduct) {
	for j, d := range p.dt {
		var x, y *cutProduct
		if d.left >= 0 {
			x, y = &left[d.left], &left[j-1]
		}
		p.join(&left[j], &left[j], &right[j], x, y)
	}
}

func (p *cutProblem) branchCut(i int, scratch []cutProduct) []cutProduct {
	receiver := p.rt[i]
	if receiver.left >= 0 {
		left := p.branchCut(receiver.left, scratch)
		right := p.branchCut(i-1, scratch[len(p.dt):])
		p.combine(left, right)
		return left
	}
	row := scratch[:len(p.dt)]
	var total float64
	for j, d := range p.dt {
		if d.left < 0 {
			p.pair(&row[j], p.r[receiver.site], p.d[d.site])
			total += row[j].mass
		}
	}
	for j, d := range p.dt {
		if d.left >= 0 {
			p.join(&row[j], &row[d.left], &row[j-1], nil, nil)
		} else if p.relative && total > 0 {
			row[j].mass /= total
			row[j].peak = row[j].mass
		}
	}
	return row
}

func (p *cutProblem) solveCut(i, split int) []cutProduct {
	if split == 0 || p.rt[i].left < 0 {
		scratch := make([]cutProduct, (bits.Len(uint(len(p.r)))+2)*len(p.dt))
		return p.branchCut(i, scratch)
	}
	done := make(chan []cutProduct, 1)
	go func() { done <- p.solveCut(p.rt[i].left, split-1) }()
	right := p.solveCut(i-1, split-1)
	left := <-done
	p.combine(left, right)
	return left
}

func TestVisibleCutBoundTiny(t *testing.T) {
	// [blocked,1/8;1,1] and its transpose. At lambda=1 retain
	// only the all-clear row (or column) and drop the 1/8. At
	// lambda=16 the isolated blocked exception costs one more.
	for _, transpose := range []bool{false, true} {
		var p cutProblem
		p.prices()
		p.dt = hierarchyTree(make([]hierarchySite, 2))
		a, b := cutProduct{mass: 1.0 / 8, clear: 1}, cutProduct{mass: 1, clear: 1}
		if transpose {
			a, b = b, a
		}
		left := []cutProduct{{blocked: 1}, a, {}}
		right := []cutProduct{b, {mass: 1, clear: 1}, {}}
		p.join(&left[2], &left[0], &left[1], nil, nil)
		p.join(&right[2], &right[0], &right[1], nil, nil)
		p.combine(left, right)
		c := left[2]
		if c.clear != 3 || c.blocked != 1 || c.mass != 2.125 || c.cost[5] != 2.125/4 || c.cost[6] != 1.125 || c.cost[8] != 2 {
			t.Fatal("cut", transpose, c)
		}
	}
}

func TestVisibleCutBound(t *testing.T) { visibleCutBound(t, false) }

// Sensitivity only. If each receiver must individually retain 95% of
// its light then the sum of the omitted fractions is at most 5% of the
// count of nonblack receivers. Even this necessary condition still allows
// some receivers to lose everything. This is a different constraint from
// the global incident-energy experiment and cannot strengthen that bound.
func TestVisibleCutBoundRelative(t *testing.T) { visibleCutBound(t, true) }

func visibleCutBound(t *testing.T, relative bool) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("requires public FP32 charts and KAIJU_GI_VISIBLE_REF=1")
	}
	if os.Getenv("KAIJU_GI_POLYGON_LIGHT") == "1" {
		t.Fatal("area split control required")
	}
	for _, name := range []string{"gallery", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			s := newVisibleSupport(t, parts, layout)
			s.detail = newVisibleDetail(t, parts, layout)
			q := activeFirstQueries(t, r, s)
			lamp, _ := visibleLamp(name, 12)
			w := newAreaWorld(t, faces, donors)
			pool := polygonRoots(t, w, parts)
			pool.build(t, 32768, lamp.Position)
			work := w.relight(t, pool.pool, lamp)
			p := cutProblem{hierarchyPairs: hierarchyPairs{w: w}, power: make([]float64, len(pool.pool))}
			p.relative = relative
			for i, x := range q {
				n := w.normals[x.Face]
				if donors[x.Face].tint == (matrix.Vec3{}) {
					n = matrix.Vec3{}
				}
				p.r = append(p.r, hierarchySite{x.Position.Add(w.lifts[x.Face]), n, x.Face, i})
			}
			for i, x := range pool.pool {
				if x.light == (matrix.Vec3{}) {
					continue
				}
				p.d = append(p.d, hierarchySite{x.p, w.normals[x.face], x.face, i})
				p.power[i] = pool.leaves[i].area * (.2126*float64(x.light[0]) + .7152*float64(x.light[1]) + .0722*float64(x.light[2])) / math.Pi
			}
			p.prices()
			p.rt, p.dt = hierarchyTree(p.r), hierarchyTree(p.d)
			if len(p.d) != work.lit || len(p.r)*len(p.d) > 1<<28 || s.validationBlocked != 0 {
				t.Fatal("invalid active matrix")
			}
			t.Logf("tick 12 relative=%t receivers=%d lit=%d pairs=%d", relative, len(p.r), len(p.d), len(p.r)*len(p.d))
			c := p.solveCut(len(p.rt)-1, 2)[len(p.dt)-1]
			want := [2]uint32{39774140, 11271385}
			if name == "nocturne" {
				want = [2]uint32{20948258, 40831371}
			}
			if [2]uint32{c.clear, c.blocked} != want {
				t.Fatal("changed visibility control", c.clear, c.blocked)
			}
			t.Logf("clear=%d blocked=%d mass=%.10g maxPair=%.8g peakShare=%.6f%%", c.clear, c.blocked, c.mass, c.peak, 100*c.peak/c.mass)
			var best, at float64
			for i, lambda := range p.price {
				bound := c.cost[i] - .05*lambda*c.mass
				if bound > best {
					best, at = bound, lambda
				}
				t.Logf("lambda=%g C=%.6f lowerIplusE=%.6f", lambda, c.cost[i], bound)
			}
			// Round down with a margin for FP64 addition across the two
			// balanced trees. Spend the single 2048 allowance only once.
			lower := max(0, int(math.Floor(best-1e-4))-2048)
			t.Logf("sampled disjoint cuts only: relative=%t 5%% omission bestLambda=%g IplusE=%.5f lowerI=%d after 2048 residuals rejected=%t", relative, at, best, lower, lower > 30000)
		})
	}
}
