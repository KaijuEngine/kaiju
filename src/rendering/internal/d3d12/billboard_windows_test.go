//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"bytes"
	"fmt"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

// Use identical mesh/instance inputs, root layout and additive blending.
// Verify the actual DXIL outputs against the regular stock billboard path.
func TestWARPBillboardShaders(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	_, base, bindings := unlitTriangle(t, d)
	mesh, err := d.NewMesh([]Vertex{
		{Position: [3]float32{-.5, -.5}, UV: [2]float32{0, 0}},
		{Position: [3]float32{.5, -.5}, UV: [2]float32{1, 0}},
		{Position: [3]float32{.5, .5}, UV: [2]float32{1, 1}},
		{Position: [3]float32{-.5, .5}, UV: [2]float32{0, 1}},
	}, []uint32{0, 1, 2, 2, 3, 0})
	if err != nil {
		t.Fatal(err)
	}
	defer mesh.Close()
	b := Bindings{Globals: bindings.Globals, Textures: map[uint32][]*Texture{1: bindings.Textures[1], 2: bindings.Textures[1]}}
	render := func(shape int, vertex, fragment string) []byte {
		t.Helper()
		p := Program{VS: dxil.LookupName(vertex), PS: dxil.LookupName(fragment), Inputs: base.Inputs[:12], Additive: true}
		inst := [16]float32{0, 0, .5, .254, 1, .5, .3, .8, 1.3, 1.1, .27, float32(shape), .6, .9, 0, .3}
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if err := d.DrawProgram(&p, mesh, unsafe.Slice((*byte)(unsafe.Pointer(&inst)), 64), 64, b); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		raw, _, _, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for mode := range 4 {
		orig := render(mode, "vfx.vert.spv", "vfx_additive.frag.spv")
		stem := fmt.Sprintf("vfx_billboard_%d.", mode)
		got := render(mode, stem+"vert.spv", stem+"frag.spv")
		if !bytes.Equal(orig, got) || got[4*(32*64+32)] == 0 {
			t.Errorf("shape %d output differs or is empty", mode)
		}
	}
}
