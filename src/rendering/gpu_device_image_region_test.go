// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestRawImageRegionValidation(t *testing.T) {
	var g GPUDevice
	_, id := uniformMapFixture()
	good := GPUImageWriteRequest{Region: matrix.Vec4i{1, 1, 1, 1}, Pixels: []byte{1, 2, 3, 4}}
	for _, bad := range []GPUImageWriteRequest{
		{Region: matrix.Vec4i{-1, 0, 1, 1}, Pixels: good.Pixels},
		{Region: matrix.Vec4i{0, -1, 1, 1}, Pixels: good.Pixels},
		{Region: matrix.Vec4i{0, 0, 0, 1}},
		{Region: matrix.Vec4i{0, 0, 1, 0}},
		{Region: matrix.Vec4i{0, 0, -1, -1}, Pixels: good.Pixels},
		{Region: matrix.Vec4i{math.MaxInt32, 0, 1, 1}, Pixels: good.Pixels},
		{Region: matrix.Vec4i{0, math.MaxInt32, 1, 1}, Pixels: good.Pixels},
		{Region: matrix.Vec4i{0, 0, math.MaxInt32, math.MaxInt32}, Pixels: good.Pixels},
		{Region: matrix.Vec4i{0, 0, 1 << 16, 1 << 16}, Pixels: good.Pixels},
		{Region: matrix.Vec4i{0, 0, 1, 1}},
		{Region: matrix.Vec4i{0, 0, 2, 1}, Pixels: make([]byte, 7)},
	} {
		// No Vulkan device. Even a bad final region must reject the whole
		// batch before creating the staging buffer.
		if err := g.writeBufferToImageRegionImpl(id.Image, []GPUImageWriteRequest{good, bad}); err == nil {
			t.Fatalf("accepted malformed region %+v", bad)
		}
	}
	if err := g.writeBufferToImageRegionImpl(gpu_types.Image{}, []GPUImageWriteRequest{good}); err == nil {
		t.Fatal("accepted nil image")
	}
	if end, ok := rawImageRegionEnd(math.MaxInt-4, good); !ok || end != math.MaxInt {
		t.Fatal("rejected last representable end offset")
	}
	if _, ok := rawImageRegionEnd(math.MaxInt-3, good); ok {
		t.Fatal("accepted overflowing aggregate size")
	}
}

func TestRawImageRegionsTightlyPacked(t *testing.T) {
	requests := []GPUImageWriteRequest{
		{Region: matrix.Vec4i{4, 5, 2, 1}, Pixels: []byte{1, 2, 3, 4, 5, 6, 7, 8, 99}},
		{Region: matrix.Vec4i{1, 2, 1, 2}, Pixels: []byte{9, 10, 11, 12, 13, 14, 15, 16}},
		{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{17, 18, 19, 20, 99, 99, 99}},
	}
	size := 0
	for _, req := range requests {
		end, ok := rawImageRegionEnd(size, req)
		if !ok {
			t.Fatalf("rejected valid region %+v", req)
		}
		size = end
	}
	if size != 20 {
		t.Fatalf("staging size = %d, want 20", size)
	}
	dst := bytes.Repeat([]byte{255}, size+1)
	regions := make([]vk.BufferImageCopy, len(requests))
	stageRawImageRegions(dst[:size], requests, regions)
	if !bytes.Equal(dst, []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 255}) {
		t.Fatalf("incorrect packed data or overwrite past end: %v", dst)
	}
	for i, got := range regions {
		rect := requests[i].Region
		want := vk.BufferImageCopy{
			BufferOffset: vk.DeviceSize(8 * i),
			ImageSubresource: vk.ImageSubresourceLayers{
				AspectMask: vk.ImageAspectFlags(vulkan_const.ImageAspectColorBit),
				LayerCount: 1,
			},
			ImageOffset: vk.Offset3D{X: rect.X(), Y: rect.Y()},
			ImageExtent: vk.Extent3D{Width: uint32(rect.Width()), Height: uint32(rect.Height()), Depth: 1},
		}
		if got != want {
			t.Fatalf("region %d = %+v, want %+v", i, got, want)
		}
	}
}

func TestRawImageRegionRejectedBatchInvalidates(t *testing.T) {
	var g GPUDevice
	_, id := uniformMapFixture()
	invalidated := g.LogicalDevice.surfaceImages.watch(id.Image)
	if err := g.WriteBufferToImageRegion(id.Image, nil); err != nil || invalidated.Load() {
		t.Fatal("empty write must leave the donor valid")
	}
	if err := g.WriteBufferToImageRegion(id.Image, []GPUImageWriteRequest{{}}); err == nil || !invalidated.Load() {
		t.Fatal("nonempty raw write must conservatively invalidate even on validation failure")
	}
}
