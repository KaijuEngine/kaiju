// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestCascadeMotion(t *testing.T) {
	var faces []Face
	for _, x := range []matrix.Float{0, 6, 12, 24, 50} {
		p := matrix.Vec3{x, 0, 0}
		faces = append(faces, Face{Points: [3]matrix.Vec3{p, p.Add(matrix.Vec3{0, 0, 1}), p.Add(matrix.Vec3{1, 0, 0})}})
	}
	var vertices []matrix.Vec3
	for _, f := range faces {
		vertices = append(vertices, f.Points[:]...)
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := Scene{}
	if _, err := s.Update([]tinybvh.Instance{{Transform: matrix.Mat4Identity(), BLAS: tree}}); err != nil {
		t.Fatal(err)
	}
	build := func(x matrix.Float) History {
		v, err := Around(matrix.Vec3{x, 0, 0}, .25, 4)
		if err != nil {
			t.Fatal(err)
		}
		grid, h, err := s.Cascades(faces, v, 2, 1)
		if err != nil {
			t.Fatal(err)
		}
		if grid.Words[2] != CascadeTag || grid.Words[1] != uint32(len(h.Sites)) {
			t.Fatal("invalid cascade header")
		}
		return h
	}
	h := build(0)
	var levels [4]int
	for _, key := range h.Sites {
		if key.Position[0] >= 50 {
			t.Fatal("off-volume surface cached")
		}
		levels[key.Level]++
	}
	t.Log("near to far", levels)
	for i, n := range levels {
		if n == 0 || i > 0 && levels[i-1] < n {
			t.Fatal("expected coarser coverage", levels)
		}
	}
	shifted := build(2)
	copies := 0
	shifted.Carry(h, func(from, to, words uint32) {
		for k := uint32(0); k < words; k += patchWords {
			if h.Sites[(from-h.Start+k)/patchWords] != shifted.Sites[(to-shifted.Start+k)/patchWords] {
				t.Fatal("history moved to another surface")
			}
			copies++
		}
	})
	if copies == 0 {
		t.Fatal("lost all history")
	}
	t.Log("sites matched", copies)
}
