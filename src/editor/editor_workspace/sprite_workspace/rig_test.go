package sprite_workspace

import (
	"image"
	"image/color"
	"slices"
	"testing"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func TestRigStrokeCoversFastPointerBetweenEvents(t *testing.T) {
	m, err := v.NewRigGrid("mesh", "layer", "", matrix.Vec2{100, 40}, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	m.Origin = matrix.Vec2{-80, 130}
	for i := range m.Vertices {
		if err := m.Paint(i, "root", 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := paintWeights(&m, "tip", matrix.Vec2{-81, 150}, matrix.Vec2{25, 150}, 0.25, 4); err != nil {
		t.Fatal(err)
	}
	for i, p := range m.Vertices {
		want := matrix.Float(0)
		if p[1] == 20 {
			want = .25
		}
		s := rigEditor{vertex: i}
		if got := s.weight(&m, "tip"); got != want || got+s.weight(&m, "root") != 1 {
			t.Fatal(i, p, m.Weights[i])
		}
	}
}

func TestRigKeysSortedReplacedRemoved(t *testing.T) {
	r := v.Rig{Clips: []v.RigClip{{ID: "clip", Duration: 1}}, Bones: []v.RigBone{{ID: "bone", End: matrix.Vec2{1, 2}}}}
	m := v.RigMesh{ID: "mesh"}
	s := rigEditor{page: "rigMotion"}
	i := rigInput{get: func(id string) string { return "3" }}
	for _, time := range []float64{1, 0, .3, .3} {
		s.time = time
		for _, id := range []string{"rigBoneSet", "rigVertexSet"} {
			if err := s.channel(&r, &m, id, &i); err != nil {
				t.Fatal(err)
			}
		}
	}
	c := &r.Clips[0]
	if len(c.Bones) != 1 || len(c.Vertices) != 1 || len(c.Bones[0].Keys) != 3 || len(c.Vertices[0].Keys) != 3 {
		t.Fatal(c)
	}
	for k, time := range []float64{0, .3, 1} {
		if c.Bones[0].Keys[k].Time != time || c.Vertices[0].Keys[k].Time != time {
			t.Fatal(c)
		}
	}
	for _, time := range []float64{1, .3, 0} {
		s.time = time
		for _, id := range []string{"rigBoneClear", "rigVertexClear"} {
			if err := s.channel(&r, &m, id, &i); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(c.Bones) != 0 || len(c.Vertices) != 0 {
		t.Fatal("empty tracks", c)
	}
}

func TestRigPreviewTrimmedAlphaAndManualTriangle(t *testing.T) {
	m, err := v.NewRigGrid("mesh", "", "region", matrix.Vec2{4, 4}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(m.Triangles)
	state := rigEditor{}
	input := rigInput{get: func(string) string { return "2" }}
	if err := state.geometry(&v.Rig{}, &m, "rigTriangleSet", &input); err == nil || !slices.Equal(before, m.Triangles) {
		t.Fatal("invalid manual triangle replaced bind topology")
	}
	dst := image.NewRGBA(image.Rect(0, 0, 10, 10))
	src := image.NewNRGBA(image.Rect(0, 0, 7, 7))
	for y := 3; y < 7; y++ {
		for x := 3; x < 7; x++ {
			src.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 128})
		}
	}
	c := canvas{scale: 1}
	pose := slices.Clone(m.Vertices)
	for j := range pose {
		pose[j] = pose[j].Add(matrix.Vec2{2, 5})
	}
	drawRigMesh(dst, &c, src, v.SpriteLayer{Tint: matrix.ColorWhite(), Opacity: 1}, v.Frame{Source: matrix.Vec4i{3, 3, 4, 4}}, &m, pose)
	for y := range 10 {
		for x := range 10 {
			want := uint8(0)
			if image.Pt(x, y).In(image.Rect(2, 5, 6, 9)) {
				want = 128
			}
			if got := dst.RGBAAt(x, y); got.R != want {
				t.Fatalf("gap or double alpha at %v,%v: %v", x, y, got)
			}
		}
	}
}
