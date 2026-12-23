// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/incident"
)

func TestSurfaceGIAtlas(t *testing.T) {
	const n = 6
	faces := []incident.Triangle{
		{P: [3]matrix.Vec3{{1, 2, 3}, {2, 3, 3}, {2, 4, 5}}},
		{P: [3]matrix.Vec3{{1, 2, 4}, {2, 3, 4}, {2, 4, 6}}},
	}
	atlas, err := buildSurfaceAtlas(faces, n)
	if err != nil {
		t.Fatal(err)
	}
	w := atlas.words
	read := func(i int) matrix.Vec3 {
		var v matrix.Vec3
		for k := range v {
			v[k] = matrix.Float(math.Float32frombits(w[i+k]))
		}
		return v
	}
	values := make([]matrix.Vec3, len(faces)*gi.Stride(n))
	for i := range values {
		values[i] = matrix.Vec3{matrix.Float(i), .125, .5}
	}
	before := slices.Clone(w[:atlas.samples])
	atlas.update(values)
	if !slices.Equal(before, w[:atlas.samples]) {
		t.Fatal("publication changed chart addresses")
	}
	for face, f := range faces {
		for i := 0; i <= n; i++ {
			for j := 0; j <= n-i; j++ {
				p := f.P[0].Add(f.P[1].Subtract(f.P[0]).Scale(matrix.Float(i) / n)).Add(f.P[2].Subtract(f.P[0]).Scale(matrix.Float(j) / n))
				cell := p.Subtract(read(4)).Multiply(read(8))
				dim := int(w[2])
				key := 12 + int(cell[0]) + dim*(int(cell[1])+dim*int(cell[2]))
				found := false
				for _, addr := range w[w[key]:w[key+1]] {
					a := int(addr)
					d := p.Subtract(read(a))
					if matrix.Abs(d.Dot(read(a+4))) > .0002 {
						continue
					}
					if matrix.Abs(d.Dot(read(a+8))*n-matrix.Float(i)) > .0001 || matrix.Abs(d.Dot(read(a+12))*n-matrix.Float(j)) > .0001 {
						t.Fatal("incorrect barycentric basis")
					}
					if read(int(w[a+3])+3*gi.Index(n, i, j)) != values[face*gi.Stride(n)+gi.Index(n, i, j)] {
						t.Fatal("cross-chart tap")
					}
					found = true
				}
				if !found {
					t.Fatalf("directory missed face %d at %d,%d", face, i, j)
				}
			}
		}
	}
	if _, err := buildSurfaceAtlas([]incident.Triangle{{}}, 6); err == nil {
		t.Fatal("accepted degenerate face")
	}
	if _, err := buildSurfaceAtlas(faces, 1000); err == nil {
		t.Fatal("accepted unbounded atlas")
	}
}

func TestSurfaceGICaptureAndDisable(t *testing.T) {
	v := newRenderView(RenderViewOptions{}, 0)
	if v.Options().surfaceGI.Mode != SurfaceGIOff {
		t.Fatal("GI enabled by default")
	}
	v.SetSurfaceGI(SurfaceGISettings{Mode: SurfaceGILive})
	if s := v.Options().surfaceGI; s.Subdivisions != 6 || s.Directions != 32 {
		t.Fatal(s)
	}
	var c surfaceCapture
	c.objects = append(c.objects, surfacePlacement{model: matrix.Mat4Identity()})
	a := c.snapshot()
	if c.snapshot() != a {
		t.Fatal("rebuilt unchanged geometry")
	}
	c.objects[0].model[12] = 5
	if c.snapshot() == a || a.objects[0].model[12] != 0 {
		t.Fatal("mutated in-flight placement")
	}
	c.begin()
	if len(c.snapshot().objects) != 0 {
		t.Fatal("deleted surface survived capture")
	}
	v.SetSurfaceGI(SurfaceGISettings{})
	if v.Options().surfaceGI.Mode != SurfaceGIOff {
		t.Fatal("disable failed")
	}
}

func TestSurfaceGIReflectance(t *testing.T) {
	white := newRayImage(1, 1, []byte{255, 255, 255, 255})
	red := newRayImage(1, 1, []byte{255, 0, 0, 255})
	d := surfaceDonor{material: surfaceMaterial{tint: matrix.Vec3One(), base: red, orm: white}}
	if got := d.reflectance(.2, .3); got != (matrix.Vec3{.96, 0, 0}) {
		t.Fatal(got)
	}
	d.material.metal = 1
	if got := d.reflectance(.2, .3); got != (matrix.Vec3{}) {
		t.Fatal("metal reflected diffuse", got)
	}
}

func TestSurfaceGIPaintedDonor(t *testing.T) {
	s := latticeFixture(3)
	mesh := s.scene.objects[0].mesh
	for i := range mesh.corners {
		mesh.corners[i].color = matrix.Color{0, 0, 0, 1}
	}
	faces, black, err := s.scene.triangles()
	if err != nil {
		t.Fatal(err)
	}
	if x := black[0].reflectance(.2, .3); x != (matrix.Vec3{}) {
		t.Fatalf("painted black gave %v", x)
	}
	key := surfaceSolution{faces: faces, donors: black}
	mesh.corners[1].color = matrix.Color{1, 0, 0, 1}
	_, red, err := s.scene.triangles()
	if err != nil || key.matches(faces, red) {
		t.Fatal("paint edit reused lighting", err)
	}
	if x := red[0].reflectance(.25, .25); x != (matrix.Vec3{.24, 0, 0}) {
		t.Fatalf("painted red gave %v", x)
	}
}
