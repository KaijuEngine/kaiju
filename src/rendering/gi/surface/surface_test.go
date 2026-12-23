package surface

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gi"
)

func TestPack(t *testing.T) {
	s := Surface{count: 1, pixels: make([]byte, 4)}
	v := gi.Sample{Direct: matrix.Vec3{.1, .2, .3}, Indirect: matrix.Vec3{.4, .3, .01}}
	for mode, want := range []matrix.Vec3{v.Direct.Add(v.Indirect), v.Direct, v.Indirect} {
		if err := s.Pack([]gi.Sample{v}, Mode(mode)); err != nil {
			t.Fatal(err)
		}
		step := math.Ldexp(1, int(s.pixels[3])-128) / 255
		for c, x := range want {
			if math.Abs(float64(x)-float64(s.pixels[c])*step) > .501*step {
				t.Fatalf("bad %d channel %d", mode, c)
			}
		}
	}
	if err := s.Pack([]gi.Sample{{}}, Combined); err != nil || s.pixels[0]|s.pixels[1]|s.pixels[2] != 0 {
		t.Fatal("blackout retained light")
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), -1} {
		v.Direct[0] = matrix.Float(bad)
		if s.Pack([]gi.Sample{v}, Direct) == nil {
			t.Fatal("accepted invalid light")
		}
	}
	if s.Pack(nil, Direct) == nil || s.Pack([]gi.Sample{v}, 99) == nil {
		t.Fatal("accepted invalid request")
	}
}

func TestSetGeometry(t *testing.T) {
	s := Surface{vertices: make([]rendering.Vertex, 6)}
	if s.GeometryBytes() != 648 {
		t.Fatal("unexpected vertex payload")
	}
	for i := range s.vertices {
		s.vertices[i].Color[0] = float32(i / 3 * gi.Stride(4))
		s.vertices[i].UV0 = matrix.Vec2{matrix.Float(i % 3), 1}
	}
	face := gi.Triangle{P: [3]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}}
	tris := []gi.Triangle{face, face}
	if err := s.SetGeometry(tris); err != nil || !s.geometryDirty {
		t.Fatal("pose was not staged", err)
	}
	s.geometryDirty = false
	tris[1].Albedo[0] = .8
	if err := s.SetGeometry(tris); err != nil || s.geometryDirty {
		t.Fatal("albedo-only change modified geometry")
	}
	tris[0] = gi.Triangle{}
	tris[1].P[0][0] = matrix.Float(math.NaN())
	if s.SetGeometry(tris) == nil || s.geometryDirty || s.vertices[1].Position != face.P[1] {
		t.Fatal("accepted partial invalid geometry")
	}
	tris[1] = face
	tris[1].P[1], tris[1].P[2] = tris[1].P[2], tris[1].P[1]
	if err := s.SetGeometry(tris); err != nil || !s.geometryDirty {
		t.Fatal("motion ignored", err)
	}
	for i, v := range s.vertices {
		if v.Position != tris[i/3].P[i%3] || v.Color[0] != float32(i/3*gi.Stride(4)) || v.UV0 != (matrix.Vec2{matrix.Float(i % 3), 1}) {
			t.Fatal("address changed", i)
		}
		if i < 3 && v.Normal != (matrix.Vec3{}) || i >= 3 && v.Normal != (matrix.Vec3{0, 0, -1}) {
			t.Fatal("wrong normal", v.Normal)
		}
	}
	if s.SetGeometry(tris[:1]) == nil || new(Surface).SetGeometry(tris) == nil {
		t.Fatal("wrong geometry size accepted")
	}
	if allocs := testing.AllocsPerRun(100, func() {
		tris[1].P[1][2] = 1 - tris[1].P[1][2]
		if err := s.SetGeometry(tris); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Fatal("per-edit allocations", allocs)
	}
}
