// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

func TestPlacementChanges(t *testing.T) {
	device := os.Getenv("KAIJU_TEST_VULKAN") == "1"
	vertices := map[*tinybvh.BVH][]matrix.Vec3{}
	mesh := func(width matrix.Float) *tinybvh.BVH {
		a, b, c, d := matrix.Vec3{-width, -1, 0}, matrix.Vec3{width, -1, 0}, matrix.Vec3{width, 1, 0}, matrix.Vec3{-width, 1, 0}
		v := []matrix.Vec3{a, b, c, c, d, a}
		tree, err := tinybvh.New(v, nil, tinybvh.Options{LeafSize: 1})
		if err != nil {
			t.Fatal(err)
		}
		vertices[tree] = v
		return tree
	}
	panel, chip := mesh(1), mesh(.2)
	place := func(tree *tinybvh.BVH, x, z, angle matrix.Float) tinybvh.Instance {
		m := matrix.Mat4Identity()
		m.Scale(matrix.Vec3{1, .875, 1.25})
		m.RotateY(angle)
		m[12], m[14] = x, z
		return tinybvh.Instance{BLAS: tree, Transform: m}
	}
	rear := place(panel, 0, -2, 0)
	wall := place(panel, 0, 0, 0)
	door := place(panel, 1.45, 0, 67)
	debris := place(chip, 0, 0, 0)
	extra := place(panel, 0, 1, 0)
	var scene Scene
	cases := []struct {
		name         string
		placements   []tinybvh.Instance
		rebuilt      bool
		refits       int
		center, edge matrix.Float
	}{
		{"closed", []tinybvh.Instance{rear, wall}, true, 0, 3, 3},
		{"unchanged", []tinybvh.Instance{rear, wall}, false, 0, 3, 3},
		{"swing", []tinybvh.Instance{rear, door}, false, 1, 5, 5},
		{"close", []tinybvh.Instance{rear, wall}, false, 1, 3, 3},
		{"insert", []tinybvh.Instance{rear, wall, extra}, true, 0, 2, 2},
		{"remove", []tinybvh.Instance{rear, wall}, true, 0, 3, 3},
		{"debris", []tinybvh.Instance{rear, debris}, false, 1, 3, 5},
		{"restore", []tinybvh.Instance{rear, wall}, false, 1, 3, 3},
		{"wall removed", []tinybvh.Instance{rear}, true, 0, 5, 5},
		{"wall restored", []tinybvh.Instance{rear, wall}, true, 0, 3, 3},
	}
	for _, c := range cases {
		changes, err := scene.Update(c.placements)
		if err != nil || changes.Rebuilt != c.rebuilt || changes.Refits != c.refits {
			t.Fatal(c.name, changes, err)
		}
		var faces []Face
		for _, p := range c.placements {
			for v := vertices[p.BLAS]; len(v) > 0; v = v[3:] {
				var f Face
				for i := range 3 {
					f.Points[i] = p.Transform.TransformPoint(v[i])
				}
				faces = append(faces, f)
			}
		}
		g, err := scene.Grid(faces, .25, 4, 1)
		if err != nil {
			t.Fatal(c.name, err)
		}
		w := g.Words
		if len(c.placements) > 1 {
			root := w[17]
			same := c.placements[0].BLAS == c.placements[1].BLAS
			if same != (w[root] == w[root+instanceWords]) {
				t.Fatal(c.name, "BLAS sharing")
			}
		}
		w[23] = uint32(len(w))
		var ids []uint32
		var depths []matrix.Float
		hits := 0
		// Tilted door, both faces of a thin replacement and open gaps.
		for j := -4; j <= 4; j++ {
			for k := -11; k <= 23; k++ {
				x := matrix.Float(k)*.1 + .037
				o := matrix.Vec3{x, matrix.Float(j)*.23 + .016, 3}
				d := matrix.Vec3{0, 0, -1}
				ray := tinybvh.Ray{Origin: o, Direction: d, Limit: 9}
				h, ok := scene.Tree.Intersect(ray)
				if ok && min(h.U, h.V, 1-h.U-h.V) < .002 {
					continue
				}
				id, depth := tinybvh.NoPrimitive, ray.Limit
				if ok {
					hits++
					id = h.Instance*2 + h.Prim
					depth = h.T
				}
				if j == 0 && ((k == 0 && matrix.Abs(depth-c.center) >= 1e-5) ||
					(k == 6 && matrix.Abs(depth-c.edge) >= 1e-5)) {
					t.Fatal(c.name, x, h, depth)
				}
				ids = append(ids, id)
				depths = append(depths, depth)
				at := len(w)
				w = append(w, make([]uint32, 8)...)
				put(w[at:], o)
				put(w[at+3:], d)
				w[at+6] = bits(ray.Limit)
			}
		}
		if !device {
			continue
		}
		push := [8]uint32{3: uint32(len(ids))}
		pass := offscreen.Pass{SPIRV: Shader, GroupsX: (push[3] + 63) / 64, GroupsY: 1}
		if err := offscreen.RunBindingsPushedWords([]offscreen.Pass{pass}, [][]uint32{w}, push[:]); err != nil {
			t.Fatal(err)
		}
		for i, id := range ids {
			at := int(w[23]) + 8*i
			distance := matrix.Float(math.Float32frombits(w[at+6]))
			if id != w[at+7] || !(matrix.Abs(distance-depths[i]) < 1e-5) {
				t.Fatalf("%s ray %d cpu %d %g gpu %d %g", c.name, i, id, depths[i], w[at+7], distance)
			}
		}
		t.Log(c.name, hits, "hits", len(ids)-hits, "misses", changes)
	}
}

func TestDeviceLamp(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	for _, blocked := range []bool{false, true} {
		faces := room()
		if blocked {
			// A shelf above the shaded receiver intercepts every path to the lamp.
			for _, f := range faces[:2] {
				for j := range f.Points {
					f.Points[j][1] = 3.25
				}
				faces = append(faces, f)
			}
		}
		grid, err := New(faces, .25, 16, 1)
		if err != nil {
			t.Fatal(err)
		}
		w := grid.Words
		l, err := Lights([]incident.Source{{Position: matrix.Vec3{0, 4, 0}, Radiance: matrix.Vec3{3, 3, 3}, Constant: 1, Quadratic: .1}})
		if err != nil {
			t.Fatal(err)
		}
		copy(w[LightOffset:], l.Local[:])
		pass := offscreen.Pass{SPIRV: Shader, GroupsX: (w[1] + 63) / 64, GroupsY: 1}
		if err := offscreen.RunBindingsPushedWords([]offscreen.Pass{pass}, [][]uint32{w}, l.Sun[:]); err != nil {
			t.Fatal(err)
		}
		var red matrix.Float
		for i := int(w[19]); i < len(w); i += patchWords {
			if w[i+5] == bits(1) {
				red += matrix.Float(math.Float32frombits(w[i+6]))
			}
		}
		if blocked && red != 0 || !blocked && !(red > 1) {
			t.Fatal(blocked, red)
		}
		t.Log("blocked", blocked, "wall red sum", red)
	}
}
