// Copyright (c) 2015-present Brent Farris. MIT License.

package incident_test

import (
	"flag"
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/incident"
)

// Lower this for a diagnostic run at the intended runtime sampling budget.
// The same per-channel tolerance applies even if the chosen budget misses it.
var referenceRays = flag.Int("incident.rays", 4096, "cosine directions per site in TestIndependentFiniteDonor")

// Integrate over a finite donor directly, independent of the renderer's
// hemisphere sequence, ray queries, hit reconstruction and shading routines.
// The receiver lies at z=0, the donor spans [-1,1] x [-.75,.75] at z=1.5,
// and the lamp is at (1.75,-.25,1). Visibility is clipped analytically in u.
func donorIntegral(rx, ry, uMin float64, steps int) float64 {
	du, dv := (1-uMin)/float64(steps), 1.5/float64(steps)
	var sum float64
	for i := range steps {
		u := uMin + (float64(i)+.5)*du
		for j := range steps {
			v := -.75 + (float64(j)+.5)*dv
			r2 := (rx-u)*(rx-u) + (ry-v)*(ry-v) + 1.5*1.5
			d2 := (1.75-u)*(1.75-u) + (-.25-v)*(-.25-v) + .5*.5
			d := matrix.Sqrt(d2)
			// cos(receiver) cos(donor) / r², then lamp cosine and falloff.
			sum += (1.5 * 1.5 / (r2 * r2)) * (.5 / d) / (.25 + .125*d + .75*d2)
		}
	}
	// One pi for the Lambertian donor and one for incident irradiance / pi.
	return sum * du * dv / (math.Pi * math.Pi)
}

func TestIndependentFiniteDonor(t *testing.T) {
	finiteDonor(t, nil)
}

func TestAreaFiniteDonor(t *testing.T) {
	finiteDonor(t, incident.NewAreaLevels)
}

func TestRefinedFiniteDonor(t *testing.T) {
	finiteDonor(t, incident.NewRefinedLevels)
}

type areaConstructor func([]incident.Triangle, []uint8, int, func(int, matrix.Float, matrix.Float) matrix.Vec3) (*incident.Field, error)

func finiteDonor(t *testing.T, area areaConstructor) {
	t.Run("n4", func(t *testing.T) {
		checkFiniteDonor(t, 4, [3][2]int{{1, 1}, {2, 1}, {1, 2}}, area)
	})
	t.Run("n6", func(t *testing.T) {
		checkFiniteDonor(t, 6, [3][2]int{{1, 2}, {3, 2}, {2, 3}}, area)
	})
}

func checkFiniteDonor(t *testing.T, n int, sites [3][2]int, area areaConstructor) {
	// Rotate and translate the complete scene. Reference clipping and
	// integration remain in the original coordinate system.
	world := func(x, y, z matrix.Float) matrix.Vec3 {
		return matrix.Vec3{7.25 + .6*x + .8*z, -2.5 + y, -4.875 - .8*x + .6*z}
	}
	lamp := incident.Point{
		Position: world(1.75, -.25, 1), Radiance: matrix.Vec3{3, 8, 5},
		Constant: .25, Linear: .125, Quadratic: .75,
	}
	for _, mode := range []string{"open", "sampled donor", "half screen", "lamp shadow", "sealed"} {
		t.Run(mode, func(t *testing.T) {
			faces := []incident.Triangle{{
				P: [3]matrix.Vec3{world(-1, -1, 0), world(1, -1, 0), world(0, 2, 0)},
				// The receiver color must not affect incident light.
				Albedo: matrix.Vec3{0, .8, .1},
			}}
			quad := func(a, b, c, d, color matrix.Vec3) {
				faces = append(faces,
					incident.Triangle{P: [3]matrix.Vec3{a, b, c}, Albedo: color},
					incident.Triangle{P: [3]matrix.Vec3{a, c, d}, Albedo: color})
			}
			quad(world(-1, -.75, 1.5), world(-1, .75, 1.5), world(1, .75, 1.5), world(1, -.75, 1.5), matrix.Vec3{.75, .125, .375})
			switch mode {
			case "half screen", "sealed":
				end := matrix.Float(0)
				if mode == "sealed" {
					end = 2
				}
				quad(world(-2, -2, .75), world(end, -2, .75), world(end, 2, .75), world(-2, 2, .75), matrix.Vec3{})
			case "lamp shadow":
				quad(world(1.25, -2, .75), world(1.25, 2, .75), world(1.25, 2, 1.2), world(1.25, -2, 1.2), matrix.Vec3{})
			}
			var sample func(int, matrix.Float, matrix.Float) matrix.Vec3
			if mode == "sampled donor" {
				// Only the right half reflects blue. The two triangles use
				// different barycentric coordinates for the same physical u.
				sample = func(face int, b, c matrix.Float) matrix.Vec3 {
					color := faces[face].Albedo
					if face == 1 && c < .5 || face == 2 && b+c < .5 {
						color[2] = 0
					}
					return color
				}
			}
			var f *incident.Field
			var err error
			if area != nil {
				levels := make([]uint8, len(faces))
				for i := range levels {
					levels[i] = uint8(n)
				}
				f, err = area(faces, levels, 168, sample)
			} else {
				f, err = incident.NewSampled(faces, n, *referenceRays, sample)
			}
			if err != nil {
				t.Fatal(err)
			}
			values, _, err := f.Update([]incident.Point{lamp})
			if err != nil {
				t.Fatal(err)
			}
			for _, site := range sites {
				i, j := site[0], site[1]
				x := float64(2*i+j-n) / float64(n)
				y := float64(3*j-n) / float64(n)
				got := values[gi.Index(n, i, j)]
				uMin := -1.0
				switch mode {
				case "sealed":
					// Every path intersects a black surface. No roundoff
					// allowance is needed for summing zero contributions.
					if got != (matrix.Vec3{}) {
						t.Errorf("site %+v leaked %v", site, got)
					}
					continue
				case "half screen":
					// The segment crosses z=.75 at x=(u+receiver.x)/2.
					uMin = -x
				case "lamp shadow":
					// At x=1.25 the lamp ray crosses z=1+.25/(1.75-u).
					// It clears the screen at z=1.2 only for u > .5.
					uMin = .5
				}
				reference := func(start float64) float64 {
					base := donorIntegral(x, y, start, 512)
					check := donorIntegral(x, y, start, 256)
					if !(base > 0 && math.Abs(check/base-1) <= .00005) {
						t.Fatalf("unresolved reference at %+v: %g vs %g", site, check, base)
					}
					return base
				}
				// Lamp radiance times donor reflectance in linear RGB.
				base := reference(uMin)
				want := [3]float64{2.25 * base, base, 1.875 * base}
				if mode == "sampled donor" {
					want[2] = 1.875 * reference(0)
				}
				var worst float64
				for c, expected := range want {
					err := math.Abs(float64(got[c])/expected - 1)
					worst = max(worst, err)
					if !(err <= .05) {
						t.Errorf("site %+v channel %d: got %g, want %g ±5%%", site, c, got[c], expected)
					}
				}
				t.Logf("site (%g,%g) got %v reference %v worst RGB error %.4f%%", x, y, got, want, 100*worst)
			}
		})
	}
}

// A lateral translation must not increase a normal offset through a wall.
// All z coordinates and local triangle extents are represented exactly.
func TestTranslatedPartition(t *testing.T) {
	for _, x := range []matrix.Float{0, 131072} {
		plane := func(z matrix.Float) incident.Triangle {
			return incident.Triangle{P: [3]matrix.Vec3{
				{x - 2, -2, z}, {x + 2, -2, z}, {x, 4, z},
			}}
		}
		receiver, donor := plane(0), plane(1.5)
		donor.P[1], donor.P[2] = donor.P[2], donor.P[1]
		donor.Albedo = matrix.Vec3One()
		lamp := incident.Point{Position: matrix.Vec3{x, 0, 1}, Radiance: matrix.Vec3One(), Constant: 1}
		sample := func(faces ...incident.Triangle) matrix.Vec3 {
			t.Helper()
			f, err := incident.New(faces, 3, 128)
			if err != nil {
				t.Fatal(err)
			}
			values, _, err := f.Update([]incident.Point{lamp})
			if err != nil {
				t.Fatal(err)
			}
			return values[gi.Index(3, 1, 1)]
		}
		if got := sample(receiver, donor); !(got[0] > 0) {
			t.Errorf("x=%g: no light with partition removed: %v", x, got)
		}
		// Block the receiver segment without altering the donor lighting.
		if got := sample(receiver, donor, plane(.125)); got != (matrix.Vec3{}) {
			t.Errorf("x=%g: light crossed receiver partition: %v", x, got)
		}
		// Shift the lamp to the side and cover every shadow ray at one
		// quarter of its length, leaving the donor's left half visible.
		lamp.Position[0] += 8
		cover := incident.Triangle{P: [3]matrix.Vec3{
			{x + .25, -4, 1.375}, {x + 8, -4, 1.375}, {x + .25, 8, 1.375},
		}}
		if got := sample(receiver, donor); !(got[0] > 0) {
			t.Errorf("x=%g: no light with lamp exposed: %v", x, got)
		}
		if got := sample(receiver, donor, cover); got != (matrix.Vec3{}) {
			t.Errorf("x=%g: light crossed lamp cover: %v", x, got)
		}
	}
}
