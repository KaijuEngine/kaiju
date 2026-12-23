// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func adjacent() []Triangle {
	return []Triangle{
		{P: [3]matrix.Vec3{{0, -1, 0}, {0, 1, 0}, {-1, 0, 0}}},
		{P: [3]matrix.Vec3{{1, 0, 0}, {0, 1, 0}, {0, -1, 0}}},
	}
}

func TestSharedEdgeIncident(t *testing.T) {
	const n = 3
	stride := gi.Stride(n)
	f := field(t, append(adjacent(), facing()[1]), 8)
	if len(f.seams) != 3*(n+1) {
		t.Fatalf("expected %d pairs including corners, got %v", n+1, f.seams)
	}
	for _, x := range []matrix.Float{-.4, .7} {
		got := slices.Clone(sample(t, f, []Point{{Position: matrix.Vec3{x, 0, .2}, Radiance: matrix.Vec3One(), Quadratic: 1}}, true))
		// Recover the independent estimates and compare all sites against
		// a reference average computed without the edge lookup.
		f.shade(0, len(f.values))
		changed := false
		for k := 0; k <= n; k++ {
			a, b := gi.Index(n, k, 0), stride+gi.Index(n, k, n-k)
			changed = changed || f.values[a] != f.values[b]
			average := f.values[a].Add(f.values[b]).Scale(.5)
			f.values[a], f.values[b] = average, average
		}
		if !changed || !slices.Equal(f.values, got) {
			t.Fatal("shared edge mismatch or unrelated site changed")
		}
	}
}

func TestDisconnectedEdges(t *testing.T) {
	a, b := adjacent()[0], adjacent()[1]
	offset, folded, flipped := b, b, b
	for k := range offset.P {
		offset.P[k][2] = .000001
	}
	folded.P[0][2] = .01
	flipped.P[1], flipped.P[2] = flipped.P[2], flipped.P[1]
	wall := Triangle{P: [3]matrix.Vec3{{0, -3, -1}, {0, 3, -1}, {0, 0, 2}}}
	for name, faces := range map[string][]Triangle{
		"nearby": {a, offset}, "crease": {a, folded}, "back": {a, flipped},
		"coincident": {a, a}, "nonmanifold": {a, b, folded}, "divider": {a, b, wall},
	} {
		if f := field(t, faces, 2); len(f.seams) != 0 {
			t.Errorf("%s: unexpected seam %v", name, f.seams)
		}
	}
}

func TestSeamCornerFan(t *testing.T) {
	const n = 3
	stride := gi.Stride(n)
	ring := []matrix.Vec3{{1, 0, 0}, {0, 1, 0}, {-1, 0, 0}, {0, -1, 0}}
	faces := make([]Triangle, len(ring))
	for i, p := range ring {
		faces[i].P = [3]matrix.Vec3{{}, p, ring[(i+1)%len(ring)]}
	}
	// Adjacent corners can see each other around a narrow divider, but the
	// opposing corner pairs cannot. A transitive blend would leak.
	wall := Triangle{P: [3]matrix.Vec3{{0, -.001, -1}, {0, .001, -1}, {0, 0, 2}}}
	for _, blocked := range []bool{false, true} {
		if blocked {
			faces = append(faces, wall)
		}
		f := field(t, faces, 2)
		for i := range ring {
			f.values[i*stride][0] = matrix.Float(i + 1)
		}
		f.resolveSeams()
		for i := range ring {
			want := matrix.Float(2.5)
			if blocked {
				want = matrix.Float(i + 1)
			}
			if got := f.values[i*stride][0]; got != want {
				t.Errorf("blocked=%v corner %d: got %g, want %g", blocked, i, got, want)
			}
		}
	}
}
