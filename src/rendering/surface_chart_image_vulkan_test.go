// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestChartImageRequest(t *testing.T) {
	pixels := make([]byte, 512*256*8)
	// A finite little-endian 0x007c would be infinity if byte-swapped.
	copy(pixels, []byte{0x7c, 0, 0, 0x3c, 0xff, 0x7b, 0, 0x80})
	req, err := chartImageRequest(512, 256, pixels, 512)
	if err != nil {
		t.Fatal(err)
	}
	if req.Extent != (matrix.Vec3i{512, 256, 1}) || req.ImageType != gpu_types.ImageType2d ||
		req.Format != gpu_types.FormatR16g16b16a16Sfloat || req.MipLevels != 1 ||
		req.ArrayLayers != 1 || req.Samples != gpu_types.SampleCount1Bit ||
		req.Tiling != gpu_types.ImageTilingOptimal || req.Usage != gpu_types.ImageUsageTransferDstBit|gpu_types.ImageUsageSampledBit {
		t.Fatal("unexpected atlas image", req)
	}
	info := chartSamplerInfo()
	if info.SType != vc.StructureTypeSamplerCreateInfo || info.MinFilter != vc.FilterLinear || info.MagFilter != vc.FilterLinear ||
		info.MipmapMode != vc.SamplerMipmapModeNearest || info.MinLod != 0 || info.MaxLod != 0 || info.MipLodBias != 0 ||
		info.AnisotropyEnable != vc.False || info.CompareEnable != vc.False || info.UnnormalizedCoordinates != vc.False ||
		info.AddressModeU != vc.SamplerAddressModeClampToEdge || info.AddressModeV != vc.SamplerAddressModeClampToEdge ||
		info.AddressModeW != vc.SamplerAddressModeClampToEdge {
		t.Fatal("unsafe chart sampler", info)
	}
}

func TestChartImageInvalidInputs(t *testing.T) {
	for _, test := range []struct{ w, h, n int }{
		{0, 1, 0}, {1, 0, 0}, {-1, 1, 8}, {1, -1, 8}, {1, 1, 7}, {1, 1, 9},
		{math.MaxInt, 1, 0}, {2, math.MaxInt, 0}, {513, 256, 513 * 256 * 8}, {2048, 1, 2048 * 8},
	} {
		if _, err := chartImageRequest(test.w, test.h, make([]byte, test.n), 1024); err == nil {
			t.Fatal("accepted invalid image", test)
		}
	}
	for _, value := range []uint16{0x7c00, 0xfc00, 0x7fff, 0xffff, 0xbc00, 0x8001} {
		var pixels [16]byte
		binary.LittleEndian.PutUint16(pixels[12:], value)
		if _, err := chartImageRequest(2, 1, pixels[:], 1024); err == nil {
			t.Fatalf("accepted invalid irradiance %#x", value)
		}
	}
	for _, g := range []*GPUDevice{nil, {}} {
		if id, n, err := g.newChartTexture(1, 1, make([]byte, 8)); err == nil || id != nil || n != 0 {
			t.Fatal("published an atlas without a device")
		}
	}
}

func TestChartImageAllocationBytes(t *testing.T) {
	if n, err := chartAllocationBytes(4096, 256); n != 4352 || err != nil {
		t.Fatal("expected padded image and staging sizes", n, err)
	}
	for _, sizes := range [][2]uint64{{0, 1}, {1, 0}, {math.MaxUint64, 1}, {1, math.MaxUint64}, {math.MaxInt, 1}} {
		if n, err := chartAllocationBytes(sizes[0], sizes[1]); err == nil || n != 0 {
			t.Fatal("accepted invalid allocation total", sizes)
		}
	}
}

func TestChartImageRetirement(t *testing.T) {
	var p GPUPainter
	var polls, releases int
	p.retireChartResource(func() bool { polls++; return polls == 3 }, func() { releases++ })
	for frame := 1; frame <= 4; frame++ {
		p.drainCleanups(false)
		if frame < 3 && releases != 0 || frame >= 3 && releases != 1 || polls != min(frame, 3) {
			t.Fatal("incorrect fence retirement", frame, polls, releases)
		}
	}
	p.retireChartResource(func() bool { t.Fatal("polled after device idle"); return false }, func() { releases++ })
	p.drainCleanups(true)
	p.drainCleanups(true)
	if releases != 2 {
		t.Fatal("pending upload leaked or released twice at shutdown")
	}
}

func TestChartImageDetach(t *testing.T) {
	var g GPUDevice
	var id TextureId
	// Never drain this synthetic handle. Checking transfer of ownership
	// and duplicate retirement requires no Vulkan dispatch.
	id.Image.Handle = unsafe.Pointer(new(int))
	g.releaseChartTexture(&id, true)
	g.releaseChartTexture(&id, true)
	g.releaseChartTexture(nil, true)
	if id.IsValid() || len(g.Painter.preRuns) != 1 {
		t.Fatal("failed to detach a live image exactly once")
	}
}
