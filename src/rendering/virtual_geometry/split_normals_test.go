package virtual_geometry_test

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// A gently undulating grid with a separate vertex and flat-shaded normal
// per corner. A 45 degree crease intersects an independent UV seam.
func TestSplitNormalHierarchy(t *testing.T) {
	const side = 40
	pos := func(x, z int) matrix.Vec3 {
		y := matrix.Float(max(0, x-side/2)) + matrix.Float((x*x+z*z)%7)*.01
		return matrix.Vec3{matrix.Float(x), y, matrix.Float(z)}
	}
	var verts []vg.Vertex
	var indices []uint32
	triangle := func(a, b, c matrix.Vec3) {
		n := b.Subtract(a).Cross(c.Subtract(a)).Normal()
		var offset matrix.Float
		if min(a[2], b[2], c[2]) >= side/2 {
			offset = 1
		}
		for _, p := range [3]matrix.Vec3{a, b, c} {
			indices = append(indices, uint32(len(verts)))
			verts = append(verts, vg.Vertex{Position: p, Normal: n, UV0: matrix.Vec2{p[0] / side, p[2]/side + offset}})
		}
	}
	for z := range side {
		for x := range side {
			a, b, c, d := pos(x, z), pos(x, z+1), pos(x+1, z), pos(x+1, z+1)
			triangle(a, b, c)
			triangle(c, b, d)
		}
	}
	lock := pos(16, 21)
	locked := map[matrix.Vec3]bool{lock: true}
	original := slices.Clone(verts)
	source := slices.Clone(indices)
	h, err := vg.Build(verts, indices, locked)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Validate(len(verts)); err != nil {
		t.Fatal(err)
	}
	again, err := vg.Build(verts, indices, locked)
	if err != nil || !bytes.Equal(h.Encode(), again.Encode()) || !slices.Equal(verts, original) || !slices.Equal(indices, source) {
		t.Fatal("non-deterministic or destructive split-normal cook", err)
	}

	type edge [2]matrix.Vec3
	for mask := 0; mask <= 8; mask++ {
		cut := selection(h, mask)
		edges := make(map[edge]int)
		normals := make(map[matrix.Vec3]matrix.Vec3)
		hasSplit := false
		var crease, seam [side + 1][2]bool
		seen := make(map[uint32]bool)
		for i := 0; i < len(cut); i += 3 {
			if mask == 8 {
				id := cut[i]
				if seen[id] || id%3 != 0 || cut[i+1] != id+1 || cut[i+2] != id+2 {
					t.Fatalf("finest cut changed a source triangle %v", cut[i:i+3])
				}
				seen[id] = true
			}
			for k := range 3 {
				a, b := verts[cut[i+k]], verts[cut[i+(k+1)%3]]
				x, z := int(a.Position[0]), int(a.Position[2])
				if x == side/2 {
					if a.Normal[0] < -.4 {
						crease[z][1] = true
					} else {
						crease[z][0] = true
					}
				}
				if z == side/2 {
					seam[x][int(a.UV0[1])] = true
				}
				if n, ok := normals[a.Position]; ok && n != a.Normal && x != side/2 && z != side/2 {
					hasSplit = true
				}
				normals[a.Position] = a.Normal
				edges[edge{a.Position, b.Position}]++
			}
		}
		if mask == 8 && len(cut) != len(indices) {
			t.Fatal("incomplete finest cut")
		}
		if mask == 0 && (len(cut) >= len(indices)/2 || !hasSplit) {
			t.Fatalf("coarse cut has %d of %d triangles, retained normal splits: %t", len(cut)/3, len(indices)/3, hasSplit)
		}
		if _, ok := normals[lock]; !ok {
			t.Fatalf("mask %d dropped locked point", mask)
		}
		for i := range crease {
			if crease[i] != [2]bool{true, true} || seam[i] != [2]bool{true, true} {
				t.Fatalf("mask %d lost a side of the crease or UV seam at %d", mask, i)
			}
		}
		// Remove every expected directed border edge. All remaining
		// edges must pair one-to-one, even at mixed levels of detail.
		for i := range side {
			for _, e := range []edge{
				{pos(0, i), pos(0, i+1)}, {pos(i, side), pos(i+1, side)},
				{pos(side, i+1), pos(side, i)}, {pos(i+1, 0), pos(i, 0)},
			} {
				if edges[e] != 1 {
					t.Fatalf("mask %d changed boundary %v", mask, e)
				}
				delete(edges, e)
			}
		}
		for e, n := range edges {
			if n != 1 || e[0] == e[1] || edges[edge{e[1], e[0]}] != 1 {
				t.Fatalf("mask %d has a crack or overlap at %v", mask, e)
			}
		}
	}
}
