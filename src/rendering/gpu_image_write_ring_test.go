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
