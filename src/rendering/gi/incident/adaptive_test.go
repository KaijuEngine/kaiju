// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func TestAdaptiveThresholds(t *testing.T) {
	var faces []Triangle
	for i, area := range []matrix.Float{.125, .25, 1.99, 2, 12, 12.01} {
		z := matrix.Float(i)
		faces = append(faces, Triangle{P: [3]matrix.Vec3{{0, 0, z}, {area, 0, z}, {0, 2, z}}})
	}
	levels, err := AdaptiveLevels(faces)
	if err != nil || !slices.Equal(levels, []uint8{2, 4, 4, 6, 6, 13}) {
		t.Fatalf("levels=%v error=%v", levels, err)
	}
	// A chart promotion may push the whole field over the 32-ray budget.
	large := make([]Triangle, (1<<20)/32/gi.Stride(13)+1)
	for i := range large {
		large[i] = faces[5]
	}
	if _, err := AdaptiveLevels(large); err == nil {
		t.Fatal("accepted too many adaptive rays")
	}
	if _, err := AdaptiveLevels(large[:len(large)-1]); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]uint8{nil, {1}, {0, 4}, {1, 129}, {4, 6}} {
		if _, err := NewSampledLevels(adjacent(), bad, 1, nil); err == nil {
			t.Fatalf("accepted invalid or discontinuous levels %v", bad)
		}
	}
	if _, err := NewSampledLevels(facing(), []uint8{128, 128}, 64, nil); err == nil {
		t.Fatal("ray limit ignored")
	}
}

func TestAdaptiveComponents(t *testing.T) {
	a, b := adjacent()[0], adjacent()[1]
	b.P[0][0] = 13
	// c touches only a. The high density of b must reach it transitively.
	c := Triangle{P: [3]matrix.Vec3{{0, -1, 0}, {-1, 0, 0}, {-1, -1, 0}}}
	fold := c
	fold.P[2][2] = .2
	back := c
	back.P[0], back.P[1] = back.P[1], back.P[0]
	near := c
	for k := range near.P {
		near.P[k][2] = .00001
	}
	check := func(faces []Triangle, want []uint8) {
		t.Helper()
		got, err := AdaptiveLevels(faces)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("got %v (%v), want %v", got, err, want)
		}
	}
	check([]Triangle{b, a, c}, []uint8{13, 13, 13})
	check([]Triangle{c, a, b}, []uint8{13, 13, 13})
	for _, separate := range []Triangle{fold, back, near} {
		check([]Triangle{a, separate, b}, []uint8{13, 4, 13})
	}
	check([]Triangle{a, b, c, fold}, []uint8{13, 13, 4, 4}) // ambiguous edge
}

func TestAdaptiveMatchesUniformFaces(t *testing.T) {
	// The first 13-level panel shifts the offsets of both lower-resolution
	// faces. Their samples must still match the uniform four-level control.
	faces := append([]Triangle{facing()[1]}, adjacent()...)
	levels, err := AdaptiveLevels(faces)
	if err != nil || !slices.Equal(levels, []uint8{13, 4, 4}) {
		t.Fatal(levels, err)
	}
	reflectance := func(face int, u, v matrix.Float) matrix.Vec3 { return matrix.Vec3{u, v, .5} }
	mixed, err := NewSampledLevels(faces, levels, 32, reflectance)
	if err != nil {
		t.Fatal(err)
	}
	base, stride := gi.Stride(13), gi.Stride(4)
	if len(mixed.values) != base+2*stride || len(mixed.seams) != 3*5 {
		t.Fatal("incorrectly packed field or seam")
	}
	for _, n := range []int{4, 13} {
		control, err := NewSampled(faces, n, 32, reflectance)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []matrix.Float{-.4, .7} {
			lamps := []Point{{Position: matrix.Vec3{x, 0, .2}, Radiance: matrix.Vec3One(), Quadratic: 1}}
			got, _, err := mixed.Update(lamps)
			if err != nil {
				t.Fatal(err)
			}
			ref, _, err := control.Update(lamps)
			if err != nil {
				t.Fatal(err)
			}
			if n == 4 && !slices.Equal(got[base:], ref[stride:]) || n == 13 && !slices.Equal(got[:base], ref[:base]) {
				t.Fatalf("adaptive values diverged from n=%d control", n)
			}
			if got[base][2] <= 0 {
				t.Fatal("missing positive receiver control")
			}
			for k := 0; k <= 4; k++ {
				if got[base+gi.Index(4, k, 0)] != got[base+stride+gi.Index(4, k, 4-k)] {
					t.Fatal("split seam")
				}
			}
		}
	}
	wall := Triangle{P: [3]matrix.Vec3{{0, -3, -1}, {0, 3, -1}, {0, 0, 2}}}
	faces = append(faces, wall)
	levels, err = AdaptiveLevels(faces)
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := NewSampledLevels(faces, levels, 32, reflectance)
	if err != nil || len(blocked.seams) != 0 {
		t.Fatal("blended across a divider", err)
	}
}
