//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"testing"
	"unsafe"
)

func TestWARPTexturedRanges(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	mesh, p, b := unlitTriangle(t, d)
	green, err := d.NewTexture([]byte{0, 255, 0, 255}, 1, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	defer green.Close()
	white := b.Textures[1][0]
	delete(b.Textures, 2)
	b.Cubes, b.Buffers = nil, nil
	b.Textured = []TexturedRange{{white, 2}, {green, 1}}
	var instances [3][25]float32
	for i := range instances {
		// Place three narrow triangles side by side. The first two use one
		// texture and different tints, the last changes texture and base instance.
		instances[i] = [25]float32{0: .14, 5: .5, 10: 1, 12: float32(i-1) * .625, 15: 1, 19: 1, 22: 1, 23: 1}
		instances[i][16+i] = 1
	}
	instances[2][17] = 1
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&instances)), unsafe.Sizeof(instances))
	for range 3 {
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if err := d.DrawProgram(&p, mesh, raw, 100, b); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
	}
	img, w, _, err := d.ScreenshotRGBA()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][3]byte{{255, 0, 0}, {0, 255, 0}, {0, 255, 0}} {
		at := 4 * (w*32 + 12 + 20*i)
		if got := [3]byte(img[at:]); got != want {
			t.Fatalf("instance %d got %v want %v", i, got, want)
		}
	}
}
