//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

// z = squared disk radius and a = azimuth in turns. Dz Da is normalized
// cosine measure. A clipped kernel is a rectangle in these coordinates.
// Integrate its actual clipped area before normalizing. Wrap at a=0.
type guideRect struct{ z0, z1, a0, a1, density float64 }
type guideEdge struct{ at, change, lo, hi float64 }
type guideFrame struct {
	n, u, v, o      matrix.Vec3
	kernels         []guideRect
	radial, angular []guideEdge
	total           float64
	cosines, pilots int
}

func (f *guideFrame) spread(d matrix.Vec3, area, energy float64) {
	x, y := float64(d.Dot(f.u)), float64(d.Dot(f.v))
	cos := min(1, float64(d.Dot(f.n)))
	if cos <= 0 || energy <= 0 || area <= 0 {
		return
	}
	theta := math.Acos(cos)
	a := math.Atan2(y, x) / (2 * math.Pi)
	if a < 0 {
		a++
	}
	// A pilot with cosine mass m spans about pi*m/cos(theta) steradians.
	// Mix a core, a wide skirt and a thin azimuth kernel. The last
	// represents angular strips extending radially toward the horizon.
	width := min(math.Pi/2, math.Sqrt(math.Pi*area/cos))
	for _, k := range [...][3]float64{{.55, .55, .5}, {1.65, 1.65, .25}, {1.65, .22, .25}} {
		z0, z1 := math.Sin(max(0, theta-width*k[0])), math.Sin(min(math.Pi/2, theta+width*k[0]))
		z0, z1 = z0*z0, z1*z1
		h := min(.5, width*k[1]/(2*math.Pi*max(1e-15, math.Hypot(x, y))))
		mass := energy * k[2]
		if z1 <= z0 || h <= 0 {
			continue
		}
		density := mass / ((z1 - z0) * 2 * h)
		add := func(lo, hi float64) {
			if hi > lo {
				f.kernels = append(f.kernels, guideRect{z0, z1, lo, hi, density})
			}
		}
		add(max(0, a-h), min(1, a+h))
		if a < h {
			add(a-h+1, 1)
		}
		if a+h > 1 {
			add(0, a+h-1)
		}
		f.total += mass
	}
}

func newGuide(t *testing.T, pool *freshPool, q chartref.Query, rho matrix.Vec3) *guideFrame {
	n := pool.normals[q.Face]
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	f := &guideFrame{n: n, u: u, v: n.Cross(u), o: q.Position.Add(pool.lifts[q.Face])}
	add := func(p areaSample, d matrix.Vec3, cosine bool) {
		if p.face < 0 || p.light == (matrix.Vec3{}) {
			return
		}
		pc, pl := bundlePDF(pool.areaWorld, f.o, n, pool.l, p, true)
		if pc <= 0 {
			return
		}
		if cosine {
			f.cosines++
			if !pool.visible(pool.l.Position, p) {
				pl = 0
			}
		} else {
			if !pool.visible(f.o, p) {
				return
			}
			f.pilots++
		}
		m := pc / (sourceCosines*pc + sourceLampRays*pl)
		x := p.light.Multiply(rho)
		f.spread(d, m, m*(.2126*float64(x[0])+.7152*float64(x[1])+.0722*float64(x[2])))
	}
	for _, p := range pool.hits {
		add(p, p.p.Subtract(f.o).Normal(), false)
	}
	shift := uint32(29)
	shift *= 0x7feb352d
	shift ^= shift >> 15
	for i := range sourceCosines {
		z := (matrix.Float(i) + .5) / sourceCosines
		a := matrix.Float(bits.Reverse32(uint32(i))^shift) * 1.46291808e-9
		d := u.Scale(matrix.Cos(a)).Add(f.v.Scale(matrix.Sin(a))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		p, _, _ := pool.hit(f.o, d)
		add(p, d, true)
	}
	if f.total > 0 {
		for i := range f.kernels {
			f.kernels[i].density *= .875 / f.total
		}
		f.kernels = append(f.kernels, guideRect{0, 1, 0, 1, .125})
	} else {
		f.kernels = []guideRect{{0, 1, 0, 1, 1}}
	}
	var integral float64
	for _, r := range f.kernels {
		h := r.density * (r.a1 - r.a0)
		integral += h * (r.z1 - r.z0)
		f.radial = append(f.radial, guideEdge{r.z0, h, 0, 1}, guideEdge{r.z1, -h, 0, 1})
		f.angular = append(f.angular, guideEdge{r.a0, r.density, r.z0, r.z1}, guideEdge{r.a1, -r.density, r.z0, r.z1})
	}
	if math.Abs(integral-1) > 1e-9 {
		t.Fatal("bad guide normalization", integral)
	}
	for _, e := range [][]guideEdge{f.radial, f.angular} {
		slices.SortFunc(e, func(a, b guideEdge) int { return cmp.Compare(a.at, b.at) })
	}
	return f
}

// Piecewise exact inverse conditional CDF. The azimuth target includes
// the marginal so its returned density is the joint proposal density.
func guideInvert(edges []guideEdge, x, mass float64) (float64, float64) {
	var prev, pdf float64
	for _, e := range edges {
		if x < e.lo || x >= e.hi {
			continue
		}
		span := (e.at - prev) * pdf
		if span > mass {
			return prev + mass/pdf, pdf
		}
		mass -= span
		prev = e.at
		pdf += e.change
	}
	panic("incomplete conditional CDF")
}

func (f *guideFrame) solve(t *testing.T, pool *freshPool, count int, seed uint64) (matrix.Vec3, int, int) {
	rng := rand.NewPCG(seed, 0x4a138c7)
	shift := rng.Uint64()
	jitter := (float64(uint32(shift)) + .5) * 0x1p-32
	var sum contactPoint
	lit, shadow := 0, 0
	for j := range count {
		x := (float64(j) + jitter) / float64(count)
		y := (float64(bits.Reverse32(uint32(j))^uint32(shift>>32)) + .5) * 0x1p-32
		z, marginal := guideInvert(f.radial, 0, x)
		a, pdf := guideInvert(f.angular, z, y*marginal)
		if !(pdf >= .125-1e-8 && z >= 0 && z < 1 && a >= 0 && a < 1) {
			t.Fatal("bad guide draw", pdf, z, a)
		}
		s, c := math.Sincos(2 * math.Pi * a)
		d := f.u.Scale(matrix.Float(c * math.Sqrt(z))).Add(f.v.Scale(matrix.Float(s * math.Sqrt(z)))).Add(f.n.Scale(matrix.Float(math.Sqrt(1 - z))))
		p, checked, _ := pool.hit(f.o, d)
		if checked {
			shadow++
		}
		if p.light != (matrix.Vec3{}) {
			lit++
		}
		sum = sum.Add(visibleWorld(p.light).Scale(1 / (pdf * float64(count))))
	}
	return bandVec(sum), lit, shadow
}

func TestGuideReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires compact Nocturne placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	w := newAreaWorld(t, c.srcFaces, c.srcDonors)
	t.Log("Grant 4096 lamp + 16 cosine pilot tests, projected directions only. 1/8 uniform, 7/8 MIS-energy kernel mixture. New draws, inverse joint PDF, no interpolation, no cap. Two digital shifts with common pilot guide. SE includes dense reference only.")
	screen := func(view compactView, opening bool) {
		l, _ := visibleLamp("nocturne", view.tick)
		pool := newFreshPool(w, l, areaSeed)
		ref := make([]chartref.Estimate, len(view.probes))
		rays, reps := 16384, 1
		if opening || view.tick >= 213 {
			rays, reps = 65536, 16
		}
		for j := range reps {
			x, err := chartref.Evaluate(w.faces, []incident.Source{l}, w.rho, view.probes, rays, 0xc5be3741+uint64(j))
			if err != nil {
				t.Fatal(err)
			}
			for i, e := range x {
				ref[i].RGB.AddAssign(e.RGB.Scale(1 / matrix.Float(reps)))
				se := e.StdErr.Scale(1 / matrix.Float(reps))
				ref[i].StdErr.AddAssign(se.Multiply(se))
			}
		}
		var guides []*guideFrame
		var pilots, cosines, empty int
		for i, q := range view.probes {
			for j, x := range ref[i].StdErr {
				ref[i].StdErr[j] = matrix.Sqrt(x)
			}
			g := newGuide(t, pool, q, visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face]))
			guides = append(guides, g)
			pilots += g.pilots
			cosines += g.cosines
			if g.total == 0 {
				empty++
			}
		}
		t.Logf("tick=%d slit=%v probes=%d pilots=%d cosines=%d empty=%d", view.tick, opening, len(view.probes), pilots, cosines, empty)
		for _, seed := range []uint64{0xbaad7821, 0x534140ea} {
			for _, count := range []int{64, 128} {
				var score reflectorStats
				var lit, shadow int
				for i, q := range view.probes {
					p, n, s := guides[i].solve(t, pool, count, seed)
					lit += n
					shadow += s
					score.add(ref[i], p, visibleAlbedo(q, w.faces[q.Face], &w.donors[q.Face]), view.weights[i], 0, 0)
				}
				e := score.err
				t.Logf("tick=%d slit=%v seed=%x count=%d lit=%d shadows=%d lost=%d/%d refSE=%.3f%% red=%.3f%% Y=%.3f%% NMAE=%.3f%%", view.tick, opening, seed, count, lit, shadow, score.lost, score.positive, 100*e.noise/e.truth, 100*score.got/score.ref, 100*e.estimate/e.truth, 100*e.absolute/e.truth)
			}
		}
	}
	screen(compactView{181, []chartref.Query{c.openingProbe(t, dir)}, []int{1}}, true)
	for _, v := range c.views {
		if slices.Contains([]int{61, 91, 123, 124, 181, 213, 214}, v.tick) {
			screen(v, false)
		}
	}
}
