//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestAreaSamples(t *testing.T) {
	// Same unit triangle split into many more original faces than nodes.
	// The density on angular hits must remain independent of tessellation.
	const count = 16384
	f := make([]incident.Triangle, count)
	for i := range f {
		x := matrix.Float(i) / count
		y := matrix.Float(i+1) / count
		f[i].P = [3]matrix.Vec3{{}, {1 - x, x, 0}, {1 - y, y, 0}}
	}
	single := []incident.Triangle{{P: [3]matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}}}}
	a, pdf, err := AreaSamples(single, 1)
	if err != nil || len(a) != CubatureDonors || pdf != 2*CubatureDonors {
		t.Fatal(len(a), pdf, err)
	}
	b, density, err := AreaSamples(f, 1)
	if err != nil || len(b) != CubatureDonors || density != pdf {
		t.Fatal(len(b), density, err)
	}
	c, _, _ := AreaSamples(f, 1)
	d, _, _ := AreaSamples(f, 2)
	if !slices.Equal(c, b) || slices.Equal(b, d) {
		t.Fatal("invalid area scramble")
	}
	for _, faces := range [][]incident.Triangle{f, append(single, f[:1]...), append(single, f[:count/3]...)} {
		samples, _, err := AreaSamples(faces, 1)
		if err != nil || len(samples) != CubatureDonors {
			t.Fatal(len(faces), err)
		}
		for _, q := range samples {
			if int(q.Face) >= len(faces) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
				t.Fatal("invalid barycentrics", q)
			}
		}
	}
	for _, bad := range [][]incident.Triangle{nil, {{}}, make([]incident.Triangle, 65537)} {
		if _, _, err := AreaSamples(bad, 0); err == nil {
			t.Fatal("accepted invalid geometry")
		}
	}
}
