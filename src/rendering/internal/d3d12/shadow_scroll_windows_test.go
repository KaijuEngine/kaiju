//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"encoding/binary"
	"math"
	"syscall"
	"testing"
	"unsafe"
)

func TestWARPShadowScroll(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	var scratch ShadowScroll
	defer scratch.Close()
	depth, err := d.NewTarget(512, 256, true)
	if err != nil {
		t.Fatal(err)
	}
	defer depth.Close()
	for _, step := range [][2]int{{128, 0}, {-128, 64}, {128, -64}, {0, 64}} {
		if err := d.Begin(80, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if err := d.BeginShadow(depth, nil); err != nil {
			t.Fatal(err)
		}
		rect := [4]int32{256, 128, 257, 129}
		syscall.SyscallN(method(d.list, 47), d.list, cpuStart(depth.views), 1, uintptr(math.Float32bits(.25)), 0, 1, uintptr(unsafe.Pointer(&rect)))
		if err := d.EndTarget(nil, depth); err != nil {
			t.Fatal(err)
		}
		if scratch.Move(depth, 1, 0) || !scratch.Move(depth, step[0], step[1]) {
			t.Fatal("incorrect footprint alignment check")
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		pix, err := d.ReadTexture(depth.Sample(), 256+step[0], 128+step[1], 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if got := math.Float32frombits(binary.LittleEndian.Uint32(pix)); got != .25 {
			t.Fatalf("shift %v got depth %v", step, got)
		}
	}
}
