package meshgi

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Give each candidate only the world. The prior Tight control needs the
// probes in advance. It is an accuracy comparator, never a shared solver.
func sharedAuditRun(t *testing.T, name string, w *Scene, s Screen, hits []Hit) func(Light) []vec {
	t.Helper()
	var evaluate func(Light, []vec)
	if name == "tight" {
		evaluate = compileLayout(name, w, s, hits).Relight
	} else {
		world := newSharedWorld(name, w, s)
		evaluate = func(l Light, out []vec) {
			world.Relight(l)
			for i, h := range hits {
				out[i] = world.Query(h)
			}
		}
	}
	return func(l Light) []vec {
		out := make([]vec, len(hits))
		evaluate(l, out)
		for i, p := range out {
			for _, v := range p {
				if !(v >= 0 && v < matrix.FloatMax) {
					t.Fatal("invalid radiance", name, l, i, p)
				}
			}
		}
		return out
	}
}

func TestSharedAudit(t *testing.T) {
	names, _, _, _, _ := experiment27(t)
	// Retain the exact crossing-face positions and sequence from areaTableDivider.
	const z = scalar(.083)
	for _, kind := range []string{"screen", "geometry"} {
		w, _ := closure27(t)
		var s Screen
		if kind == "screen" {
			s = Screen{Axis: 2, Plane: z, Width: 8, Low: -1, High: 4}
		} else {
			tr := matrix.Mat4Identity()
			tr.Translate(vec{0, 0, z})
			if err := w.SetTransform(1, tr); err != nil {
				t.Fatal(err)
			}
		}
		var hits []Hit
		for i := range 60 {
			for _, sign := range []scalar{-1, 1} {
				h, ok := w.Trace(vec{scalar(i)*.09 - 2.65, 1, z + sign*.1}, vec{0, -1, 0}, 2)
				if !ok || h.Instance != 0 {
					t.Fatal("missing floor")
				}
				hits = append(hits, h)
			}
		}
		for _, name := range names {
			run := sharedAuditRun(t, name, w, s, hits)
			_, l := pose(0)
			for step, sign := range []scalar{1, -1, 1} {
				l.Position = vec{.23, 1.41, z + sign*.03}
				var good, bad int
				var lit, leak, peak scalar
				for i, p := range run(l) {
					x := luminance(p)
					if (hits[i].Position[2]-z)*sign < 0 {
						if p != (vec{}) {
							bad++
						}
						leak += x
						peak = max(peak, x)
					} else {
						if x > 0 {
							good++
						}
						lit += x
					}
				}
				// Keep a dead positive control as a recorded failure, not a pass.
				t.Logf("SHAREDWALL,%s,%s,%d,%d,%d,%.9g,%.9g,%.9g", name, kind, step+1, good, bad, lit, leak, peak)
			}
		}
	}
	w, hits := sharedSlat(t)
	var refs [4][]sharedShadowTruth
	for step, l := range sharedShadowLights() {
		for _, h := range hits {
			refs[step] = append(refs[step], sharedShadowIntegral(h, l, 128))
		}
	}
	for _, name := range names {
		run := sharedAuditRun(t, name, w, Screen{}, hits)
		var frames [4][]vec
		// Collect motion uninterrupted by the separate photometric controls.
		for j, l := range sharedShadowLights() {
			frames[j] = run(l)
		}
		for j, l := range sharedShadowLights() {
			scale := vec{0, .375, .75}
			l.Power = l.Power.Multiply(scale)
			scaled := run(l)
			l.Power = vec{}
			dark := run(l)
			var ref, unmasked, total, err, mae, linear, black, bound, drift scalar
			for i, p := range frames[j] {
				r := refs[j][i]
				ref += luminance(r.rgb)
				unmasked += luminance(r.open)
				total += luminance(p)
				err += matrix.Abs(luminance(p) - luminance(r.rgb))
				mae += difference(p, r.rgb)
				for k, x := range p {
					linear = max(linear, matrix.Abs(scaled[i][k]-x*scale[k]))
					black = max(black, dark[i][k])
					bound = max(bound, x-r.ceiling[k])
					if j == 3 {
						drift = max(drift, matrix.Abs(frames[0][i][k]-x))
					}
				}
			}
			t.Logf("SHAREDSHADOW,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", name, j+1, len(hits), ref, total/ref, err/ref, mae/scalar(len(hits)), 1-ref/unmasked, linear, black, bound, drift)
		}
	}
}

const (
	sharedSlatY    = 1.36
	sharedSlatHalf = .055
)

var sharedCeilingColor = vec{.83, .51, .69}

func sharedShadowLights() [4]Light {
	var lights [4]Light
	for i, x := range []scalar{-.28, 0, .38, -.28} {
		lights[i] = Light{Position: vec{x, 1.14, .17}, Power: vec{7, 9, 6}}
	}
	return lights
}

// A continuous floor faces a colored ceiling. The black strip runs the
// full depth of the gap. It masks different parts of the ceiling along
// the two path segments as the light moves. No other donor contributes.
func sharedSlat(t *testing.T) (*Scene, []Hit) {
	t.Helper()
	plate := func(y, half scalar, color vec) Instance {
		return placed(&Mesh{Positions: []vec{{-half, y, -1.5}, {half, y, -1.5}, {half, y, 1.5}, {-half, y, 1.5}}, Indices: []uint32{0, 1, 2, 0, 2, 3}, Albedo: color}, 0)
	}
	w, err := NewScene([]Instance{plate(0, 2, vec{.57, .68, .76}), plate(2, 2, sharedCeilingColor), plate(sharedSlatY, sharedSlatHalf, vec{})})
	if err != nil {
		t.Fatal(err)
	}
	var hits []Hit
	for i := range 60 {
		h, ok := w.Trace(vec{-1.73 + .38*scalar(i%10), 1, -1.21 + .48*scalar(i/10)}, vec{0, -1, 0}, 2)
		if !ok || h.Instance != 0 {
			t.Fatal("floor", i)
		}
		hits = append(hits, h)
	}
	return w, hits
}

type sharedShadowTruth struct{ rgb, open, ceiling vec }

// Independent surface-area quadrature. Project the strip onto the ceiling
// twice and partition at all four boundaries so no cell straddles a shadow.
// The projected kernel between the parallel plates is H²/(pi*r⁴). Each
// visible site reflects the lamp with its own inverse-square cosine factor.
func sharedShadowIntegral(h Hit, l Light, n int) sharedShadowTruth {
	x, z := float64(h.Position[0]), float64(h.Position[2])
	lx, lz := float64(l.Position[0]), float64(l.Position[2])
	height := 2. - offset
	dy := height - float64(l.Position[1])
	a := (sharedSlatY - offset) / height
	b := (sharedSlatY - float64(l.Position[1])) / dy
	edges := []float64{-2, 2}
	for _, v := range []float64{-sharedSlatHalf, sharedSlatHalf} {
		edges = append(edges, x+(v-x)/a, lx+(v-lx)/b)
	}
	slices.Sort(edges)
	var masked, open float64
	for j := 1; j < len(edges); j++ {
		left, right := max(-2, edges[j-1]), min(2, edges[j])
		if left >= right {
			continue
		}
		center := (left + right) / 2
		visible := math.Abs(x+a*(center-x)) > sharedSlatHalf && math.Abs(lx+b*(center-lx)) > sharedSlatHalf
		dx, dz := (right-left)/float64(n), 3./float64(n)
		var sum float64
		for i := range n {
			px := left + (float64(i)+.5)*dx
			for k := range n {
				pz := -1.5 + (float64(k)+.5)*dz
				r2 := height*height + (px-x)*(px-x) + (pz-z)*(pz-z)
				d2 := dy*dy + (px-lx)*(px-lx) + (pz-lz)*(pz-lz)
				sum += 1 / (r2 * r2 * d2 * math.Sqrt(d2))
			}
		}
		e := sum * dx * dz * height * height * dy / (math.Pi * math.Pi)
		open += e
		if visible {
			masked += e
		}
	}
	rho := l.Power.Multiply(sharedCeilingColor).Multiply(h.Albedo)
	// Donor radiance peaks directly above the lamp. Projected hemisphere
	// measure is at most one, even with both masks removed.
	return sharedShadowTruth{rho.Scale(scalar(masked)), rho.Scale(scalar(open)), rho.Scale(scalar(1 / (math.Pi * dy * dy)))}
}

func TestSharedShadowFixture(t *testing.T) {
	w, hits := sharedSlat(t)
	lights := sharedShadowLights()
	for _, l := range lights[:3] {
		for _, h := range hits {
			r := sharedShadowIntegral(h, l, 32)
			fine := sharedShadowIntegral(h, l, 64)
			if !(luminance(r.rgb) > 0 && luminance(r.rgb) < luminance(r.open) && luminance(r.open) < luminance(r.ceiling)) || difference(r.rgb, fine.rgb) > .001*luminance(fine.rgb) {
				t.Fatal("quadrature", r, fine)
			}
		}
		// Cross-check strip projection against real intersections on a subset.
		var sample []Hit
		for i := range 6 {
			sample = append(sample, hits[i*11])
		}
		ref := areaReference(newAreaField(w, Screen{}, l), sample, 4096, 0x7337, nil)
		var err, total scalar
		for i, p := range ref {
			v := luminance(sharedShadowIntegral(hits[i*11], l, 64).rgb)
			err += matrix.Abs(luminance(p.value) - v)
			total += v
		}
		if err > .1*total {
			t.Fatal("ray cross-check", l, err, total)
		}
	}
}
