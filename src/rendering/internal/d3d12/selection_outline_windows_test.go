//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"testing"
	"unsafe"
)

func TestWARPSelectionFootprint(t *testing.T) {
	for _, tc := range []struct {
		name                                     string
		width, height, rasterWidth, rasterHeight int
	}{
		{"landscape", 65, 49, 65, 49},
		{"portrait", 47, 71, 47, 71},
		{"upscaled", 65, 49, 31, 23},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, h, rw, rh := tc.width, tc.height, tc.rasterWidth, tc.rasterHeight
			d, _ := warpWindow(t, w, h)
			// Isolated selections exercise the full five-texel footprint,
			// including its partially covered corners and all four borders.
			selected := [][2]int{{0, 0}, {rw - 1, rh - 1}, {0, rh / 2}, {rw - 1, rh / 2}, {rw / 2, 0}, {rw / 2, rh - 1}, {rw / 2, rh / 2}}
			pos := make([][4]uint32, w*h)
			for i, p := range selected {
				// Occupancy + selection, with and without group and ray payload bits.
				pos[p[1]*w+p[0]][3] = []uint32{0x40000001, 0xc07fff03, 0xe0000101}[i%3]
			}
			pos[5*w+5][3] = 0x40000100 // group alone is not selected
			pos[6*w+6][3] = 1          // selection without occupancy is ignored
			flags, err := d.NewTexture2D(unsafe.Slice((*byte)(unsafe.Pointer(&pos[0])), len(pos)*16), w, h, RGBA32Float, false, false)
			if err != nil {
				t.Fatal(err)
			}
			defer flags.Close()
			black, err := d.NewTexture([]byte{0, 0, 0, 255}, 1, 1, false)
			if err != nil {
				t.Fatal(err)
			}
			defer black.Close()

			var globals [4096]float32
			// postRuntime.xy holds the active raster rectangle in std140.
			globals[15296/4], globals[15296/4+1] = -float32(rw), -float32(rh)
			b := Bindings{Globals: unsafe.Slice((*byte)(unsafe.Pointer(&globals)), unsafe.Sizeof(globals)),
				Textures: map[uint32][]*Texture{1: {black, flags, black}}, Buffers: map[uint32][]byte{9: nil}}
			instance := [20]float32{0: 1, 5: 1, 10: 1, 15: 1, 16: 1, 17: 1, 18: 1, 19: 2}
			raw := unsafe.Slice((*byte)(unsafe.Pointer(&instance)), 80)
			if err := d.Begin(w, h, [4]float32{}); err != nil {
				t.Fatal(err)
			}
			if err := d.BeginWorld(); err != nil {
				t.Fatal(err)
			}
			if err := d.EndWorld(b.Globals); err != nil {
				t.Fatal(err)
			}
			if err := d.DrawProgram(&d.world.resolve, &d.world.triangle, raw, 80, b); err != nil {
				t.Fatal(err)
			}
			if err := d.End(); err != nil {
				t.Fatal(err)
			}
			pixels, _, _, err := d.ScreenshotRGBA()
			if err != nil {
				t.Fatal(err)
			}

			isSelected := func(x, y int) bool {
				u, v := (2*x+1)*rw/(2*w), (2*y+1)*rh/(2*h)
				return pos[v*w+u][3]&0x40000001 == 0x40000001
			}
			for y := range h {
				for x := range w {
					// Only the immediate neighbors soften the inner edge.
					// On the outside even a diagonal two texels away contributes.
					center := isSelected(x, y)
					reach := 2
					if center {
						reach = 1
					}
					want := false
					for v := max(0, y-reach); v <= min(h-1, y+reach); v++ {
						for u := max(0, x-reach); u <= min(w-1, x+reach); u++ {
							if isSelected(u, v) != center {
								want = true
							}
						}
					}
					got := pixels[4*(y*w+x)] != 0
					if got != want {
						t.Fatalf("outline at (%d,%d) = %t, want %t", x, y, got, want)
					}
				}
			}
		})
	}
}
