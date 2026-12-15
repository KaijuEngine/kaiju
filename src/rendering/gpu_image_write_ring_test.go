/******************************************************************************/
/* gpu_image_write_ring_test.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

func TestPendingImageWritesMixedFormats(t *testing.T) {
	var g GPUDevice
	var handles [4]int
	makeTexture := func(i int, format gpu_types.Format) *Texture {
		tex := &Texture{TextureId: TextureId{Format: format, Width: 4, Height: 2}}
		tex.Image.Handle = unsafe.Pointer(&handles[i])
		return tex
	}
	mask := makeTexture(0, gpu_types.FormatR8Unorm)
	half := makeTexture(1, gpu_types.FormatR16g16b16a16Sfloat)
	full := makeTexture(2, gpu_types.FormatR32g32b32a32Sfloat)
	write := func(tex *Texture, x int32, value byte) {
		t.Helper()
		px := bytes.Repeat([]byte{value}, textureReadBytesPerPixel(tex.Format))
		if err := g.queueTextureWritePixels(tex, []GPUImageWriteRequest{
			{Region: matrix.Vec4i{x, 0, 1, 1}, Pixels: px},
		}); err != nil {
			t.Fatal(err)
		}
	}
	write(mask, 0, 11)
	write(half, 0, 22)
	write(mask, 1, 33)
	write(mask, -1, 99)
	write(mask, 4, 99)
	write(full, 0, 44)
	if n := g.pendingImageWriteBytes(); n != 32 {
		t.Fatalf("mixed staging size = %d, want 32", n)
	}
	var got, want [32]byte
	g.stagePendingImageWrites(unsafe.Pointer(&got[0]))
	want[0], want[4] = 11, 33
	copy(want[8:], bytes.Repeat([]byte{22}, 8))
	copy(want[16:], bytes.Repeat([]byte{44}, 16))
	if got != want {
		t.Fatalf("unexpected staging layout %v", got)
	}
	// Replace a live image between queueing the write and the next frame.
	full.Image.Handle = unsafe.Pointer(&handles[3])
	full.Format = gpu_types.FormatR8Unorm
	write(full, 0, 55)
	if n := g.pendingImageWriteBytes(); n != 17 {
		t.Fatalf("stale payload copied into replacement image, got size %d", n)
	}
	g.clearPendingImageWrites()
	if g.pendingImageWrites[:1][0].texture != nil || g.pendingImageWrites[:1][0].requests != nil {
		t.Fatal("pending writes retained texture or slab")
	}
}

func TestTextureFilteringFallback(t *testing.T) {
	const linear = gpu_types.FormatFeatureSampledImageFilterLinearBit
	if supportedTextureFilter(gpu_types.FilterLinear, 0) != gpu_types.FilterNearest ||
		supportedTextureFilter(gpu_types.FilterLinear, linear) != gpu_types.FilterLinear ||
		supportedTextureFilter(gpu_types.FilterNearest, linear) != gpu_types.FilterNearest {
		t.Fatal("filter must honor the requested mode when supported, otherwise use nearest")
	}
}

func TestPendingImageWritesCoalesceAndClonePayloads(t *testing.T) {
	dev := &GPUDevice{}

	// Nil/invalid texture and empty request slice are safe no-ops.
	if err := dev.queueTextureWritePixels(nil, nil); err != nil {
		t.Fatalf("nil texture should not error: %v", err)
	}
	invalidTex := &Texture{}
	if err := dev.queueTextureWritePixels(invalidTex, []GPUImageWriteRequest{
		{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{1, 2, 3, 4}},
	}); err != nil {
		t.Fatalf("invalid texture should not error: %v", err)
	}
	if len(dev.pendingImageWrites) != 0 {
		t.Fatalf("expected 0 pending writes for invalid texture, got %d", len(dev.pendingImageWrites))
	}

	var dummyImageA, dummyImageB int
	texA := &Texture{
		TextureId: TextureId{
			Image:  gpu_types.Image{GpuHandle: gpu_types.GpuHandle{Handle: unsafe.Pointer(&dummyImageA)}},
			Format: gpu_types.FormatR8g8b8a8Unorm,
			Width:  4,
			Height: 4,
		},
	}
	texB := &Texture{
		TextureId: TextureId{
			Image:  gpu_types.Image{GpuHandle: gpu_types.GpuHandle{Handle: unsafe.Pointer(&dummyImageB)}},
			Format: gpu_types.FormatR8g8b8a8Srgb,
			Width:  4,
			Height: 4,
		},
	}

	buf1 := []byte{10, 20, 30, 40}
	buf2 := []byte{50, 60, 70, 80}
	if err := dev.queueTextureWritePixels(texA, []GPUImageWriteRequest{
		{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: buf1},
	}); err != nil {
		t.Fatalf("first queue failed: %v", err)
	}
	// Mutating caller slice after queue must not mutate staged payload.
	buf1[0] = 255

	if err := dev.queueTextureWritePixels(texA, []GPUImageWriteRequest{
		{Region: matrix.Vec4i{1, 0, 1, 1}, Pixels: buf2},
	}); err != nil {
		t.Fatalf("second queue failed: %v", err)
	}
	if err := dev.queueTextureWritePixels(texB, []GPUImageWriteRequest{
		{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{1, 2, 3, 4}},
	}); err != nil {
		t.Fatalf("third queue failed: %v", err)
	}

	if len(dev.pendingImageWrites) != 2 {
		t.Fatalf("expected 2 coalesced texture entries, got %d", len(dev.pendingImageWrites))
	}
	if len(dev.pendingImageWrites[0].requests) != 2 {
		t.Fatalf("expected texA to coalesce 2 requests, got %d", len(dev.pendingImageWrites[0].requests))
	}
	if !bytes.Equal(dev.pendingImageWrites[0].requests[0].Pixels, []byte{10, 20, 30, 40}) {
		t.Fatalf("caller mutation leaked into staged payload: %v", dev.pendingImageWrites[0].requests[0].Pixels)
	}
	if dev.pendingImageWriteBytes() != 12 {
		t.Fatalf("expected 12 total pending bytes, got %d", dev.pendingImageWriteBytes())
	}

	// Verify SetPendingColorFormat sets linear UNORM cleanly.
	rawTex, err := NewTextureFromMemory("linear_test.raw", []byte{1, 2, 3, 4}, 1, 1, textures.TextureFilterLinear)
	if err != nil {
		t.Fatalf("NewTextureFromMemory failed: %v", err)
	}
	rawTex.SetPendingColorFormat(textures.TextureColorFormatRgbaUnorm)
	if rawTex.pendingData == nil || rawTex.pendingData.Format != textures.TextureColorFormatRgbaUnorm {
		t.Fatalf("expected pending format RgbaUnorm, got %+v", rawTex.pendingData)
	}
}
