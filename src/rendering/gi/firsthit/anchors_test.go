// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestSecondaryScratch(t *testing.T) {
	f, m := emitterScene()
	for _, size := range []int{64, 256, 512} {
		r, _, err := PrepareRequests(f, m, []uint32{3, 0, 0, 0}, size, size, 256)
		if err != nil {
			t.Fatal(err)
		}
		if r.Header[13] != 0 {
			t.Fatal("secondary assignment enabled by default")
		}
		if r.EnableSecondary() != (size > 64) {
			t.Fatal("scratch eligibility", size)
		}
		if size == 64 {
			if r.Header[13] != 0 {
				t.Fatal("scratch aliases queries")
			}
			continue
		}
		if err := r.Update(matrix.Mat4Identity(), matrix.Mat4{0: 1, 5: -1, 11: -1, 14: -.2}, nil, 32); err != nil {
			t.Fatal(err)
		}
		if start := int(r.Header[13]); start != r.Owners+size*size || start+1+r.Bins+MaxQueries > r.Queries {
			t.Fatal("wrong scratch extent", start, r.Queries)
		}
	}
}

func TestAnchorRequests(t *testing.T) {
	// Rotate through all three longest-edge indices and include a
	// sub-cell face. No quantization can move an anchor to another bin.
	var f []incident.Triangle
	var m []MaterialFace
	for _, vertices := range [][3]matrix.Vec3{
		{{0, 0, 0}, {1.3, 0, 0}, {0, .9, 0}},
		{{0, .16, 0}, {.1, 0, .12}, {.05, -.01, .06}},
		{{-3, 0, 0}, {3, 0, 0}, {1, .2, 2.25}},
	} {
		for k := range 3 {
			f = append(f, incident.Triangle{P: [3]matrix.Vec3{vertices[k], vertices[(k+1)%3], vertices[(k+2)%3]}})
			m = append(m, ConstantFace(matrix.Vec3{.5, .5, .5}, matrix.Vec3{}))
		}
	}
	g := make([]uint32, len(f)+1)
	g[0] = uint32(len(f))
	r, p, err := PrepareRequests(f, m, g, 8, 8, 256)
	if err != nil {
		t.Fatal(err)
	}
	original := slices.Clone(p)
	if r.AnchorRequests(f, p[:len(p)-1]) == nil || r.AnchorRequests(f[1:], p) == nil {
		t.Fatal("accepted truncated inputs")
	}
	if err = r.AnchorRequests(f, p); err != nil {
		t.Fatal(err)
	}
	at := int(r.Camera[11])
	for i, face := range f {
		o, u, v, cols, rows := requestAxes(face)
		count := 0
		for j := range cols * rows {
			bits := p[at]
			p[at] &= 65535
			at++
			if bits>>16 == 0 {
				continue
			}
			a, b := int((bits>>16)&255), int(bits>>24)
			if int(bits&65535) != i || a < 1 || b < 1 || a+b >= 255 {
				t.Fatal(i, j, a, b)
			}
			world := face.P[0].Scale(matrix.Float(255-a-b) / 255).Add(face.P[1].Scale(matrix.Float(a) / 255)).Add(face.P[2].Scale(matrix.Float(b) / 255))
			d := world.Subtract(o)
			dx, dy := d.Dot(u)-matrix.Float(j%cols), d.Dot(v)-matrix.Float(j/cols)
			if !(dx > 0 && dx < 1 && dy > 0 && dy < 1) {
				t.Fatal("outside cell", i, j, dx, dy)
			}
			count++
		}
		if count == 0 {
			t.Fatal("no anchor", i)
		}
	}
	if !slices.Equal(original, p) {
		t.Fatal("changed non-anchor data")
	}
}
