//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"bytes"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"kaijuengine.com/engine/display"
)

func TestWARPFenceRechecksCompletion(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	if err := d.WaitIdle(); err != nil {
		t.Fatal(err)
	}
	// Simulate a late notification, then keep the next serial incomplete
	// across at least one timed wait. No pending GPU work uses this value.
	if err := windows.SetEvent(d.fenceEvent); err != nil {
		t.Fatal(err)
	}
	d.serial++
	fence, serial := d.fence, d.serial
	done := make(chan error, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		done <- check(scalarCall(fence, 10, serial), "Fence.Signal")
	}()
	err := d.waitFor(serial)
	completed := scalarCall(fence, 8)
	if signalErr := <-done; signalErr != nil {
		t.Fatal(signalErr)
	}
	if err != nil || completed != serial {
		t.Fatalf("wait returned at %d, wanted %d: %v", completed, serial, err)
	}
}

// Keep both frames in flight across draws and resize. Reading back every
// frame would drain the queue and hide premature recycling.
func TestWARPFrameRetirement(t *testing.T) {
	w, h := 79, 67
	d, _ := warpWindow(t, w, h)
	white := [4]float32{1, 1, 1, 1}
	tex, err := d.NewTexture([]byte{255, 255, 255, 255}, 1, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer tex.Close()
	vertices := []Vertex{
		{Position: [3]float32{-1, -1, 0.25}, Color: white},
		{Position: [3]float32{3, -1, 0.25}, Color: white},
		{Position: [3]float32{-1, 3, 0.25}, Color: white},
	}
	identity := [16]float32{0: 1, 5: 1, 10: 1, 15: 1}
	var pages [2][2]uintptr
	for frame := range 24 {
		if frame == 12 {
			w, h = 97, 73
		}
		if err := d.Begin(w, h, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		i := d.FrameSlot()
		slot := &d.slots[i]
		if i != frame%2 || slot.serial != 0 || len(slot.retired) != 0 {
			t.Fatalf("frame %d did not reclaim slot %d", frame, i)
		}
		if d.WaitIdle() == nil {
			t.Fatal("allowed an idle wait during recording")
		}
		mesh, err := d.NewMesh(vertices, nil)
		if err != nil {
			t.Fatal(err)
		}

		color := [4]float32{3: 1}
		color[frame%3] = 1
		if err := d.Draw(mesh, tex, identity, color, [4]float32{0, 0, 1, 1}); err != nil {
			t.Fatal(err)
		}
		if len(d.graphics.tables) != 1 || d.graphics.tables[0].used != 1 {
			t.Fatal("descriptor page not reset")
		}
		pair := [2]uintptr{d.graphics.uploads[0].resource, d.graphics.tables[0].heaps[0]}
		if frame >= 2 && pair != pages[i] {
			t.Fatal("did not reuse retired pages")
		}
		pages[i] = pair
		if pair[0] == pages[1-i][0] || pair[1] == pages[1-i][1] {
			t.Fatal("in-flight slots share pages")
		}
		buffer := mesh.buffer
		if frame%2 == 0 {
			mesh.Close()
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		mesh.Close()
		if slot.serial == 0 || len(slot.retired) != 1 || slot.retired[0] != buffer {
			t.Fatalf("frame %d did not defer mesh release", frame)
		}
		if frame == 6 || frame == 22 {
			want := [4]byte{3: 255}
			want[frame%3] = 255
			for range 2 {
				data, cw, ch, err := d.ScreenshotRGBA()
				if err != nil {
					t.Fatal(err)
				}
				if w != cw || h != ch || len(data) != w*h*4 {
					t.Fatal("wrong screenshot dimensions")
				}
				if got := [4]byte(data[4*((h/2)*w+w/2):]); got != want {
					t.Fatalf("frame %d: got %v, want %v", frame, got, want)
				}
			}
		}
	}
	if err := d.WaitIdle(); err != nil {
		t.Fatal(err)
	}
	for i := range d.slots {
		if d.slots[i].serial != 0 || len(d.slots[i].retired) != 0 {
			t.Fatalf("slot %d did not drain", i)
		}
	}
}

// Meshes, texture patches and mip draws preceding Begin must share the frame
// list. Alternate the contribution of vertex data and image data to verify
// both updates and the original index stream survive repeated reuse.
func TestWARPFrameUploads(t *testing.T) {
	const w, h = 73, 61
	d, _ := warpWindow(t, w, h)
	vertices := []Vertex{
		{Position: [3]float32{-1, -1, 0.25}},
		{Position: [3]float32{3, -1, 0.25}},
		{Position: [3]float32{-1, 3, 0.25}},
	}
	mesh, err := d.NewMesh(vertices, []uint32{0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	defer mesh.Close()
	if d.UpdateVertices(mesh, vertices[:2]) == nil {
		t.Fatal("accepted a different vertex count")
	}
	tex, err := d.NewTextureLevels(make([]byte, 64), 4, 4, RGBA8UNorm, true, false, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer tex.Close()
	white := [4]float32{1, 1, 1, 1}
	identity := [16]float32{0: 1, 5: 1, 10: 1, 15: 1}
	check := func(want [4]byte) {
		t.Helper()
		data, _, _, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		if got := [4]byte(data[4*((h/2)*w+w/2):]); got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	for i := range 12 {
		serial := d.serial
		color := [4]float32{3: 1}
		color[i%3] = 1
		pixel := [4]byte{255, 255, 255, 255}
		for j := range vertices {
			vertices[j].Color = color
		}
		if i%2 == 1 {
			for j := range vertices {
				vertices[j].Color = white
			}
			pixel = [4]byte{3: 255}
			pixel[i%3] = 255
		}
		if err := d.UpdateVertices(mesh, vertices); err != nil {
			t.Fatal(err)
		}
		if err := d.WriteTexture(tex, []Update{{Width: 4, Height: 4, Pixels: bytes.Repeat(pixel[:], 16)}}); err != nil {
			t.Fatal(err)
		}
		if err := d.Begin(w, h, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if err := d.Draw(mesh, tex, identity, white, [4]float32{0, 0, 1, 1}); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		if d.serial != serial+1 {
			t.Fatalf("extra submission at frame %d: serial %d", i, d.serial)
		}
		if i == 6 {
			check([4]byte{255, 0, 0, 255})
		}
	}
	check([4]byte{0, 0, 255, 255})
	// Readback before Begin must observe queued copies, while a screenshot
	// continues to show the last submitted frame.
	if err := d.WriteTexture(tex, []Update{{Width: 4, Height: 4, Pixels: bytes.Repeat([]byte{255}, 64)}}); err != nil {
		t.Fatal(err)
	}
	mip := *tex
	mip.firstMip, mip.width, mip.height = 2, 1, 1
	got, err := d.ReadTexture(&mip, 0, 0, 1, 1)
	if err != nil || !bytes.Equal(got, []byte{255, 255, 255, 255}) {
		t.Fatalf("queued mip readback %v: %v", got, err)
	}
	check([4]byte{0, 0, 255, 255})
}

func TestWARPDisableTearing(t *testing.T) {
	t.Setenv("KAIJU_D3D12_TEARING", "0")
	d, _ := warpWindow(t, 64, 64)
	if d.ConfigurePresentation(display.PresentModeNoVSync) != display.PresentationDXGIFlip {
		t.Fatal("tearing opt-out did not fall back to Auto")
	}
	if d.swapFlags != 0 || d.presentFlags != 0 {
		t.Fatal("tearing enabled despite opt-out")
	}
	if err := d.Begin(81, 65, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
}

func TestPresentationArguments(t *testing.T) {
	for _, flags := range []uintptr{0, swapAllowTearing} {
		d := Device{swapFlags: flags}
		for _, mode := range []display.PresentMode{display.PresentModeVSync, display.PresentModeNoVSync, display.PresentModeMailbox, display.PresentModeAuto} {
			want := display.PresentationDXGIFlip
			var interval, presentFlags uintptr
			if mode == display.PresentModeVSync {
				want, interval = display.PresentationDXGIVSync, 1
			} else if mode == display.PresentModeNoVSync && flags != 0 {
				want, presentFlags = display.PresentationDXGITearing, presentAllowTearing
			}
			if got := d.ConfigurePresentation(mode); got != want || d.swapFlags != flags || d.syncInterval != interval || d.presentFlags != presentFlags {
				t.Fatalf("capability %x request %v: %s Present(%d, %x)", flags, mode, got, d.syncInterval, d.presentFlags)
			}
		}
	}
}

func TestWARPPresentationSwitch(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	swap, flags := d.swap, d.swapFlags
	for i, mode := range []display.PresentMode{display.PresentModeVSync, display.PresentModeNoVSync, display.PresentModeMailbox, display.PresentModeAuto} {
		if err := d.Begin(64+i/2, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		d.ConfigurePresentation(mode)
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		if d.swap != swap || d.swapFlags != flags {
			t.Fatal("switch replaced swapchain or changed creation flags")
		}
	}
}
