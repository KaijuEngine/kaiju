package meshgi

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

type areaTestView struct {
	scene   string
	w       *Scene
	v       heldView
	shifted bool
}

func areaSuite(t *testing.T, w *Scene, c Camera, l Light) []areaTestView {
	var out []areaTestView
	for _, x := range views27(c, l) {
		eye, lamp := c, l
		eye.Eye, eye.Target, lamp.Position = x.eye, x.target, x.light
		out = append(out, areaTestView{"gallery", w, heldView{x.name, eye, lamp}, false})
	}
	_, moved := moved27(c, l, "relight", 29)
	turn, _ := moved27(c, l, "orbit", 59)
	out = append(out, areaTestView{"gallery", w, heldView{"jump", c, moved}, false}, areaTestView{"gallery", w, heldView{"turn", turn, moved}, false})
	appendViews := func(name string, scene *Scene, vs []heldView) {
		for _, v := range vs {
			out = append(out, areaTestView{name, scene, v, true})
		}
	}
	appendViews("gallery", w, responseGallery(c))
	pleats, seed, vs := pleatedScene(t)
	checkPleats(t, pleats, seed, vs)
	appendViews("pleats", pleats, vs)
	held, vs := heldFixture(t)
	appendViews("held", held, vs)
	room, vs := adversaryScene(t, false)
	appendViews("fluted", room, vs)
	return out
}

type areaTruth struct {
	value vec
	noise scalar
}
type areaConcentration struct {
	top    [4]scalar
	count  int
	frozen vec
}

var areaPrefixes = [4]int{1, 4, 16, 64}

// Independent uniform disk rejection. No candidate sees these directions,
// hit addresses, RGB values or the offline visibility order statistics.
func areaReference(f *areaField, hits []Hit, n int, seed uint64, detail []areaConcentration) []areaTruth {
	points := make([]areaTruth, len(hits))
	solver := Solver{scene: f.W, Screen: f.S}
	parallel(len(hits), func(i int) {
		h := hits[i]
		rng := rand.New(rand.NewPCG(uint64(i), seed))
		var halves [2]vec
		var totals map[int]float64
		if detail != nil {
			totals = make(map[int]float64)
		}
		p := h.Position.Add(h.Normal.Scale(offset))
		a := vec{0, 0, 1}
		if matrix.Abs(h.Normal[2]) > .9 {
			a = vec{1, 0, 0}
		}
		x := h.Normal.Cross(a).Normal()
		y := h.Normal.Cross(x)
		for k := range halves {
			for j := 0; j < n/2; {
				u, v := 2*scalar(rng.Float32())-1, 2*scalar(rng.Float32())-1
				r2 := u*u + v*v
				if r2 >= 1 {
					continue
				}
				j++
				d := x.Scale(u).Add(y.Scale(v)).Add(h.Normal.Scale(matrix.Sqrt(1 - r2)))
				q, ok := f.W.Trace(p, d, matrix.FloatMax)
				if !ok || f.S.blocks(p, q.Position) {
					continue
				}
				rgb := h.Albedo.Multiply(solver.Direct(q, f.Lamp))
				halves[k].AddAssign(rgb)
				if detail != nil {
					face := f.Start[q.Instance] + q.Triangle
					lum := luminance(rgb)
					if lum > 0 {
						totals[face] += float64(lum)
					}
					g := &f.Faces[face]
					v := g.Front
					if g.N.Dot(q.Normal) < 0 {
						v = g.Back
					}
					detail[i].frozen.AddAssign(h.Albedo.Multiply(v))
				}
			}
			halves[k].ScaleAssign(2 / scalar(n))
		}
		points[i] = areaTruth{halves[0].Add(halves[1]).Scale(.5), matrix.Abs(luminance(halves[0])-luminance(halves[1])) * .5}
		if detail != nil {
			q := &detail[i]
			q.frozen.ScaleAssign(1 / scalar(n))
			vals := make([]float64, 0, len(totals))
			for _, v := range totals {
				vals = append(vals, v)
			}
			slices.Sort(vals)
			var sum float64
			for j, v := range vals {
				sum += v
				for k, prefix := range areaPrefixes {
					if len(vals)-j <= prefix {
						q.top[k] += scalar(v / float64(n))
					}
				}
			}
			need := .95 * sum
			for j := len(vals) - 1; j >= 0 && need > 0; j-- {
				need -= vals[j]
				q.count++
			}
		}
	})
	return points
}
func areaScore(t *testing.T, x areaTestView, kind, name string, f *areaField, hits []Hit, ref []areaTruth) {
	var clock chrono.HighResolutionTimer
	clock.Start()
	q := newAreaQuery(name, f)
	build := ms(clock.Elapsed())
	values := make([]vec, len(hits))
	costs := make([]areaCost, len(hits))
	clock.Start()
	parallel(len(hits), func(i int) { values[i], costs[i] = q.Query(hits[i]) })
	elapsed := ms(clock.Elapsed())
	var st areaCost
	var m heldMetric
	var mae, mass scalar
	var dark, over int
	for i, p := range values {
		r := ref[i]
		for _, c := range p {
			if !(c >= 0 && c < matrix.FloatMax) {
				t.Fatal(name, x.v.name, p)
			}
		}
		m.add(luminance(p), luminance(r.value), r.noise, p == (vec{}))
		mae += difference(p, r.value)
		if p == (vec{}) {
			dark++
		}
		a := costs[i]
		st.Rays += a.Rays
		st.Checks += a.Checks
		st.Regions += a.Regions
		st.Taps += a.Taps
		st.Shadows += a.Shadows
		if a.Mass > 1.00001 {
			over++
		}
		mass = max(mass, a.Mass)
	}
	if !(m.ref > 0) {
		t.Fatal("empty target", x.v.name)
	}
	t.Logf("AREASCORE,%s,%s,%s,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%d,%d,%d,%d,%d,%d,%.9g,%d,%.7f,%.7f", x.scene, x.v.name, kind, name, len(hits), dark, m.ref, m.estimate/m.ref, m.err/m.ref, mae/scalar(len(hits)), m.noise/m.ref, m.missing/m.ref, st.Rays, st.Shadows, st.Checks, st.Regions, st.Taps, over, mass, q.Bytes(), build, elapsed)
}

func TestAreaQuality(t *testing.T)   { areaStudy(t, "main") }
func TestAreaChoice(t *testing.T)    { areaStudy(t, "choice") }
func TestAreaReference(t *testing.T) { areaStudy(t, "reference") }

func areaStudy(t *testing.T, group string) {
	names, w, c, l, _ := experiment27(t)
	for _, x := range areaSuite(t, w, c, l) {
		hits := areaPack(x.w, x.v.c, x.shifted)
		n, seed := 4096, uint64(0x728a53)
		if group == "choice" {
			// Take a fixed prefix of a random permutation, including dark receivers.
			rand.New(rand.NewPCG(71, 41)).Shuffle(len(hits), func(i, j int) { hits[i], hits[j] = hits[j], hits[i] })
			hits = hits[:min(48, len(hits))]
			n, seed = 16384, 0x817fb6
		}
		f := newAreaField(x.w, Screen{}, x.v.l)
		var clock chrono.HighResolutionTimer
		samples := 16
		if group == "reference" {
			n, seed, samples = 8192, 0x6423dd, 128
		}
		clock.Start()
		f.Illuminate(samples)
		prep := ms(clock.Elapsed())
		var detail []areaConcentration
		if group != "choice" {
			detail = make([]areaConcentration, len(hits))
		}
		ref := areaReference(f, hits, n, seed, detail)
		t.Logf("AREAFIELD,%s,%s,%d,%d,%d,%d,%d,%.7f", x.scene, x.v.name, len(hits), len(f.Faces), f.Bytes(), n, samples, prep)
		if detail != nil {
			var totals [4]scalar
			var m heldMetric
			counts := make([]int, len(ref))
			for i, r := range ref {
				z := detail[i]
				m.add(luminance(z.frozen), luminance(r.value), r.noise, false)
				for k, p := range z.top {
					totals[k] += p
				}
				counts[i] = z.count
			}
			slices.Sort(counts)
			t.Logf("AREAORACLE,%s,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%d,%d", x.scene, x.v.name, n, samples, m.ref, m.noise/m.ref, m.estimate/m.ref, m.err/m.ref, totals[0]/m.ref, totals[1]/m.ref, totals[2]/m.ref, totals[3]/m.ref, counts[len(ref)/2], counts[(len(ref)*95-1)/100])
		}
		for _, name := range names {
			f.Exact = true
			areaScore(t, x, "exact", name, f, hits, ref)
			if group == "choice" || group == "main" && (strings.HasSuffix(name, "1024") || name == "poly512") {
				f.Exact = false
				areaScore(t, x, "face", name, f, hits, ref)
			}
		}
	}
}
