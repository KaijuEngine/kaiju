//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"testing"
	"unsafe"
)

func TestWARPSkyField(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	const n = 16
	const cells = n * n * n
	words := make([]uint32, 16+4*cells)
	words[0] = n
	for _, off := range []int{2, 9} {
		words[off+3], words[off+4], words[off+5], words[off+6] = n, n, n, cells
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), 4*len(words))
	field, err := d.NewSkyField(len(raw), false)
	if err != nil {
		t.Fatal(err)
	}
	defer field.Close()
	readback, err := d.buffer(4, heapReadback, resourceCopyDest)
	if err != nil {
		t.Fatal(err)
	}
	defer release(readback)
	for frame := range 2 {
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if frame == 1 {
			// A solid ceiling immediately above the sampled probe.
			for z := range n {
				for x := range n {
					words[16+2*cells+x+n*(1+n*z)] = 255
				}
			}
		}
		if err := d.UpdateSky(field, raw, cells/64); err != nil {
			t.Fatal(err)
		}
		r := field.data.resource
		d.transition(r, targetRead, resourceCopySource)
		call(d.list, 15, readback, 0, r, 64+4*(8+n*n*8), 4)
		d.transition(r, resourceCopySource, targetRead)
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		if err := d.WaitIdle(); err != nil {
			t.Fatal(err)
		}
		data, err := mapBuffer(readback, 4, true)
		if err != nil {
			t.Fatal(err)
		}
		got := data[3]
		call(readback, 9, 0, 0)
		if got != byte(255*(1-frame)) {
			t.Fatalf("frame %d visibility=%d", frame, got)
		}
	}
}
