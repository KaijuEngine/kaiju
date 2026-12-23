// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func TestAreaMarginals(t *testing.T) {
	for count := 1; count <= 4096; count++ {
		var seen [4096]bool
		for i := range count {
			rank := reversedRank(i, count)
			if rank < 0 || rank >= count || seen[rank] {
				t.Fatalf("invalid marginal rank %d for %d/%d", rank, i, count)
			}
			seen[rank] = true
		}
	}
}

// Integrate the tilted triangle (x,y,h+0.2x), projected onto a right
// triangle in XY. The receiver is at the origin, lamp at (0,0,0.1).
// In the projected integral the donor area Jacobian cancels one normal
// normalization, leaving h for the donor-to-origin dot product.
func tiltedIntegral(h float64) float64 {
	const steps = 512
	sum := 0.
	for i := range steps {
		u := (float64(i) + .5) / steps
		x := u - .5
		z := h + .2*x
		for j := range steps {
			y := (float64(j)+.5)*(1-u)/steps - .5
			xy := x*x + y*y
			r2 := xy + z*z
			lightCos := (h - .1) / math.Sqrt(1.04*(xy+(z-.1)*(z-.1)))
			sum += (1 - u) * h * z * lightCos / (r2 * r2)
		}
	}
	return sum / (steps * steps * math.Pi * math.Pi)
}

func TestAreaTilted(t *testing.T) {
	for _, h := range []matrix.Float{.4, 1.3} { // mixed and pure area proposals
		faces := facing()
		faces[1] = Triangle{P: [3]matrix.Vec3{{-.5, -.5, h - .1}, {-.5, .5, h - .1}, {.5, -.5, h + .1}}, Albedo: matrix.Vec3One()}
		build := func() *Field {
			t.Helper()
			f, err := NewAreaLevels(faces, []uint8{3, 3}, 168, nil)
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
		f := build()
		lights := []Point{{Position: matrix.Vec3{0, 0, .1}, Radiance: matrix.Vec3One(), Constant: 1}}
		values := slices.Clone(sample(t, f, lights, true))
		got := values[gi.Index(3, 1, 1)][0]
		want := tiltedIntegral(float64(h))
		t.Logf("h=%g actual=%g integral=%g", h, got, want)
		if !(math.Abs(float64(got)/want-1) <= .05) {
			t.Errorf("h=%g: got %g, want %g ±5%%", h, got, want)
		}
		sample(t, f, lights, false)
		dark(t, sample(t, f, nil, true))
		if err := f.ShareDonors(.0001); err != nil {
			t.Fatal(err)
		}
		sample(t, f, lights, true)
		// At 0.1 mm spacing hits near the horizon can still share a cell.
		if residual := f.DonorError(); !(residual >= 0 && residual < .0001) {
			t.Errorf("unexpected area sharing error %g", residual)
		}
		if err := f.ShareDonors(0); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(values, sample(t, f, lights, true)) {
			t.Error("failed to restore exact area samples")
		}
		faces[1].P[0], faces[1].P[1] = faces[1].P[1], faces[1].P[0]
		dark(t, sample(t, build(), lights, true))
	}
}

func TestAreaLimits(t *testing.T) {
	if _, err := NewAreaLevels(facing(), []uint8{128, 128}, 168, nil); err == nil {
		t.Fatal("accepted oversized area field")
	}
	if _, err := NewAreaLevels(facing(), []uint8{3, 3}, 168, func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{-1, 1, 1} }); err == nil {
		t.Fatal("accepted invalid material sample")
	}
}
