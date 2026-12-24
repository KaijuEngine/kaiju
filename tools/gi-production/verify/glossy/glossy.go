// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
	"log"
	"math"
	"os"
)

func must(ok bool, what string) {
	if !ok {
		log.Fatal(what)
	}
}

func checkBRDF() {
	n := vec{0, 1, 0}
	// Unit radiance and F=1, alpha=1, normal incidence.
	// Integral of u/(1+u) from 0 to 1 equals 1-ln(2).
	c := coating{white, 1, 1}
	sum := 0.
	for i := range 65536 {
		_, w := c.direction(n, (float64(i)+.5)/65536, .25)
		sum += w[0] / 65536
	}
	must(math.Abs(sum-(1-math.Log(2))) < 1e-8, "white furnace mismatch")
	d, s := c.direct(n, n, n, lamp{power: 1, constant: 1})
	must(d == (vec{}) && math.Abs(s[0]-1/(4*math.Pi)) < 1e-12, "metal BRDF mismatch")
	c.metal = 0
	d, s = c.direct(n, n, n, lamp{power: 1, constant: 1})
	must(math.Abs(d[0]-.96/math.Pi) < 1e-12 && math.Abs(s[0]-.04/(4*math.Pi)) < 1e-12, "dielectric BRDF mismatch")
	// Compare solid-angle quadrature with importance sampling at oblique
	// incidence. The uniform integral never uses the half-vector PDF.
	c = coating{vec{.58, .66, .78}, .55, 1}
	eye := vec{.6, .8, 0}
	var uniform, sampled vec
	const rows, cols = 256, 512
	for i := range rows {
		u := (float64(i) + .5) / rows
		r := math.Sqrt(1 - u*u)
		for j := range cols {
			v := (float64(j) + .5) / cols
			sin, cos := math.Sincos(2 * math.Pi * v)
			_, spec := c.direct(n, eye, vec{r * sin, u, r * cos}, lamp{power: 1, constant: 1})
			uniform.AddAssign(spec.Scale(2 * math.Pi / (rows * cols)))
			_, w := c.direction(eye, u, v)
			sampled.AddAssign(w.Shrink(rows * cols))
		}
	}
	diff := sampled.Subtract(uniform).Length()
	must(diff < 1e-4, "oblique furnace mismatch")
	fmt.Printf("analytic furnace %.10f direct lobes checked, oblique RGB L2 difference %.6g\n", sum, diff)
}

func (g *glossyWorld) setup() {
	s := &g.Gallery
	s.prepare(false)
	im, err := png.Decode(bytes.NewReader(s.Stone))
	must(err == nil && im.Bounds().Dx() == 128 && im.Bounds().Dy() == 128, "invalid limestone tile")
	for i := range s.texels {
		r, g, b, a := im.At(i%128, i/128).RGBA()
		must(r == g && g == b && a == 65535, "invalid limestone texture")
		s.texels[i] = float64(r) / 65535
	}
	faces, _, err := s.inputs(true)
	if err != nil {
		log.Fatal(err)
	}
	vertices := make([]matrix.Vec3, 0, len(faces)*3)
	for _, f := range faces {
		vertices = append(vertices, f.P[:]...)
	}
	g.bvh, err = tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("triangle control: vertices=%d bvhStorage=%d bytes\n", len(vertices), g.bvh.StorageBytes())
}

// Eight rotations measure the error of a single budgeted update. Never
// give the low-count control credit for averaging eight successive frames.
type totals struct {
	work               workload
	sumError, maxError float64
	missing, observed  int
}

func main() {
	log.SetFlags(0)
	var g glossyWorld
	if err := json.NewDecoder(os.Stdin).Decode(&g); err != nil {
		log.Fatal(err)
	}
	checkBRDF()
	g.setup()
	var comparison guideComparison
	if g.Guided {
		checkGuide()
	}
	if g.Partition {
		checkPartition()
	}
	if donorDiagnostic != nil {
		donorDiagnostic.check(&g)
	}
	if g.Check {
		return
	}
	s := &g.Gallery
	var groups [3]totals
	var referenceWork workload
	var totalY, maxDrift, maxSE, panelY float64
	budgets := [3]int{1, 8, 32}
	fmt.Printf("FP64 box reference %d batches, coarse %d² fine %d². RGB and Y are linear.\n", batches, g.N/2, g.N)
	for _, label := range []string{"tour", "fixed", "sealed", "blackout"} {
		for _, tick := range []int{1, 46, 101} {
			q := probe{name: label, object: "Atrium", frame: tick, point: vec{.3, 0, -1.6}, face: 2}
			l := q.lamp()
			if label == "fixed" {
				q.frame = 1
				q.point = vec{-1.9, 0, 1.25}
			}
			if label == "sealed" {
				q.object, q.point, q.vault = "VaultFloor", vec{5.2, 0, .22}, true
			}
			if label == "blackout" {
				l.power = 0
			}
			s.validate(&q)
			angle := float64(q.frame-1) * math.Pi / 180
			camera := vec{.8 * math.Sin(angle), 1.55, 3.5 - .8*(1-math.Cos(angle))}
			if q.vault {
				camera = vec{5.7, 1.55, 2.6}
			}
			if label == "fixed" {
				outside := false
				for i := range s.Parts {
					b := &s.Parts[i]
					if b.Name != "Vermilion" {
						continue
					}
					pitch := -8 * math.Pi / 180
					far := (b.lo[1]-camera[1])*math.Sin(pitch) - (b.lo[2]-camera[2])*math.Cos(pitch)
					outside = b.hi[0]-camera[0] < -far*math.Tan(math.Pi/6)*16/9
				}
				must(outside, "reflector enters fixed camera")
			}
			eye := camera.Subtract(q.point).Normal()
			for _, finish := range []string{"polished", "authored", "gunmetal"} {
				c := g.surface(q.id, q.face, q.point)
				if finish == "polished" {
					c.rough = .18
				}
				if finish == "gunmetal" {
					metal := s.Materials["Gunmetal"]
					c = coating{metal.Tint, g.Roughness["Gunmetal"], metal.Metal}
				}
				direct := func() vec {
					if !s.visible(q.point, l.p, q.id) {
						return vec{}
					}
					_, spec := c.direct(vec{0, 1, 0}, eye, l.p.Subtract(q.point), l)
					return spec
				}
				base := direct()
				coarse, _ := g.integrate(q, eye, l, c, g.N/2, false, &workload{}).stats()
				ref, se := g.integrate(q, eye, l, c, g.N, false, &referenceWork).stats()
				if g.Guided {
					comparison.add(&g, trialPoint{q, eye, l, c, tick, finish, ref}, false)
				}
				y := Y(ref.rgb)
				control := label == "sealed" || label == "blackout"
				must(!math.IsNaN(y) && !math.IsInf(y, 0) && y >= 0, "nonfinite reference")
				if control {
					must(ref.rgb == (vec{}) && base == (vec{}), "nonzero sealed or dark reference")
				}
				if label == "fixed" {
					panelY += ref.panel
				}
				totalY += y
				maxDrift = max(maxDrift, math.Abs(y-Y(coarse.rgb)))
				maxSE = max(maxSE, se)
				fmt.Printf("%s %3d %-9s directSpecY=%.8g glossyRGB=%s Y=%.8g drift=%+.3g SE=%.3g panelY=%.8g", label, tick, finish, Y(base), rgb(ref.rgb), y, y-Y(coarse.rgb), se, ref.panel)
				for j, count := range budgets {
					summary := &groups[j]
					vals := g.integrate(q, eye, l, c, count, true, &summary.work)
					var mae float64
					for _, v := range vals {
						if control {
							must(v.rgb == (vec{}), "nonzero sealed or dark trial")
						}
						err := math.Abs(Y(v.rgb) - y)
						summary.maxError = max(summary.maxError, err)
						mae += err / batches
						if label == "fixed" && ref.panel > 0 {
							summary.observed++
							if v.panel == 0 {
								summary.missing++
							}
						}
					}
					summary.sumError += mae
					fmt.Printf(" MAE%d=%.4g", count, mae)
				}
				must(base == direct(), "direct lobe changed")
				fmt.Println()
			}
		}
	}
	must(totalY > 0 && panelY > 0, "no glossy or offscreen signal")
	fmt.Printf("reference fine %+v sumY=%.8g maxDrift=%.5g maxSE=%.5g\n", referenceWork, totalY, maxDrift, maxSE)
	for j, g := range groups {
		fmt.Printf("paths=%d %+v normalizedMAE=%.5f%% worstAbsY=%.8g missingPanel=%d/%d\n", budgets[j], g.work, 100*g.sumError/totalY, g.maxError, g.missing, g.observed)
	}
	if g.Guided {
		comparison.holdout(&g)
		comparison.report(&g, groups[2])
	}
}
