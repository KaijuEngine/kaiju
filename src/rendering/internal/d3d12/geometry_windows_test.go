//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"testing"
	"unsafe"
)

func TestGeometryCommands(t *testing.T) {
	if unsafe.Sizeof(geometryCommand{}) != 56 || unsafe.Offsetof(geometryCommand{}.indexAddress) != 16 || unsafe.Offsetof(geometryCommand{}.count) != 32 || unsafe.Offsetof(geometryCommand{}.instance) != 48 {
		t.Fatal("incorrect indirect geometry layout")
	}
	// Two ranges separated by an omitted cluster, repeated for three instances.
	g := GeometryDraw{}
	mesh := &Mesh{buffer: 1, address: 1024, vertexCount: 5, indexCount: 12}
	if g.Add(mesh, 10, 3, 0) == nil {
		t.Fatal("out-of-bounds cluster")
	}
	for i := uint32(0); i < 5; i++ {
		start := g.Len()
		if i != 3 {
			for _, first := range []uint32{0, 3, 9} {
				if err := g.Add(mesh, first, 3, i); err != nil {
					t.Fatal(err)
				}
			}
		}
		g.EndInstance(start)
	}
	if g.Len() != 4 || g.commands[0].count != 6 || g.commands[0].instances != 3 || g.commands[1].instances != 3 || g.commands[2].instance != 4 || g.commands[2].instances != 1 {
		t.Fatalf("incorrect instance batches %+v", g.commands)
	}
	g.Reset()
	if g.Len() != 0 || g.previous != 0 || g.Add(&Mesh{}, 0, 1, 0) == nil {
		t.Fatal("invalid geometry reset or validation")
	}
	for i := range uint32(3) {
		start := g.Len()
		if err := g.Add(mesh, 0, 3, i); err != nil {
			t.Fatal(err)
		}
		g.EndInstance(start)
	}
	if g.Indirect(3) || !g.Indirect(4) {
		t.Fatal("single-range draw ignored instance coverage")
	}
}

func TestWARPGeometryPages(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	mesh, p, b := unlitTriangle(t, d)
	if err := d.Begin(80, 64, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	white := [4]float32{1, 1, 1, 1}
	page, err := d.NewMesh([]Vertex{
		{Position: [3]float32{-1, -1, 0.4}, Color: white},
		{Position: [3]float32{3, -1, 0.4}, Color: white},
		{Position: [3]float32{-1, 3, 0.4}, Color: white},
	}, []uint32{0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(page.Close)
	var cut GeometryDraw
	if err := cut.Add(mesh, 3, 3, 0); err != nil {
		t.Fatal(err)
	}
	if err := cut.Add(page, 0, 3, 1); err != nil {
		t.Fatal(err)
	}
	id := [16]float32{0: 1, 5: 1, 10: 1, 15: 1}
	inst := [3]struct {
		Model     [16]float32
		Color, UV [4]float32
		Flags     uint32
	}{}
	for i := range inst {
		inst[i].Model = id
		inst[i].Color[i], inst[i].Color[3] = 1, 1
		inst[i].UV = [4]float32{0, 0, 1, 1}
	}
	inst[1].Model[12] = 1
	inst[2].Model[12], inst[2].Model[14] = 1.5, -.25
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&inst)), 300)
	if err := d.DrawGeometry(&p, &cut, raw[:100], 100, b); err == nil {
		t.Fatal("accepted missing instance")
	}
	// Prime the mesh binding cache with an offscreen draw.
	inst[0].Model[12] = 4
	if err := d.DrawProgram(&p, mesh, raw[:100], 100, b); err != nil {
		t.Fatal(err)
	}
	inst[0].Model[12] = 0
	if err := d.DrawGeometry(&p, &cut, raw[:200], 100, b); err != nil {
		t.Fatal(err)
	}
	// The indirect signature resets the mesh bindings. A following direct
	// draw using the first mesh must rebind it.
	if err := d.DrawProgram(&p, mesh, raw[200:], 100, b); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	img, w, h, err := d.ScreenshotRGBA()
	if err != nil {
		t.Fatal(err)
	}
	for i, x := range []int{20, 50, 70} {
		var want [4]byte
		want[i], want[3] = 255, 255
		if got := [4]byte(img[4*(w*(h/2)+x):]); got != want {
			t.Errorf("x=%d: got %v, want %v", x, got, want)
		}
	}
}
