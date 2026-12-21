//go:build windows && amd64

package d3d12

import (
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

func TestWARPCompute(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	// Queue a texture and a mip draw before the standalone dispatch.
	// Dispatch must preserve those commands while switching descriptor heaps.
	tex, err := d.NewTextureLevels([]byte{255, 255, 255, 255, 255, 255, 255, 255}, 2, 1, RGBA8UNorm, true, false, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer tex.Close()
	code := dxil.LookupName("sky_visibility.comp.spv")
	// One uncovered voxel at each level. The output is a normalized
	// upward bent normal with full visibility, packed as RGBA8.
	field := [20]uint32{0: 1, 5: 1, 6: 1, 7: 1, 8: 1, 12: 1, 13: 1, 14: 1, 15: 1}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&field)), unsafe.Sizeof(field))
	if err := d.Dispatch(code, raw, [3]uint32{1, 2, 1}); err != nil {
		t.Fatal(err)
	}
	if d.serial != 1 || d.preparing {
		t.Fatal("dispatch did not drain pending uploads in one submission")
	}
	mip := *tex
	mip.firstMip, mip.width = 1, 1
	px, err := d.ReadTexture(&mip, 0, 0, 1, 1)
	if err != nil || len(px) != 4 || [4]byte(px) != [4]byte{255, 255, 255, 255} {
		t.Fatalf("dispatch lost mip update: %v (%v)", px, err)
	}
	for _, i := range []int{16, 17} {
		if field[i]&0xff00ff00 != 0xff00ff00 || field[i]&255 < 127 || field[i]&255 > 128 || (field[i]>>16)&255 < 127 || (field[i]>>16)&255 > 128 {
			t.Errorf("sky visibility at %d = %#08x", i, field[i])
		}
	}
	if err := d.Dispatch(code, raw, [3]uint32{}); err == nil {
		t.Fatal("accepted empty dispatch")
	}
}
