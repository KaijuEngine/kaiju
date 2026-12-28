package rendering

import (
	"bytes"
	"image"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestPhysicalAtlasDevices(t *testing.T) {
	const all = gpu_types.FormatFeatureSampledImageBit | gpu_types.FormatFeatureSampledImageFilterLinearBit | gpu_types.FormatFeatureTransferDstBit | gpu_types.FormatFeatureTransferSrcBit
	supported := func(gpu_types.Format) gpu_types.FormatFeatureFlags { return all }
	if chooseAtlasFormat(false, false, supported) != textures.AtlasRGBA || chooseAtlasFormat(true, true, supported) != textures.AtlasBC3 || chooseAtlasFormat(false, true, supported) != textures.AtlasASTC {
		t.Fatal("device family mismatch")
	}
	failBC := func(f gpu_types.Format) gpu_types.FormatFeatureFlags {
		if f == gpu_types.FormatBc3UnormBlock {
			return all &^ gpu_types.FormatFeatureSampledImageFilterLinearBit
		}
		return all
	}
	if chooseAtlasFormat(true, false, failBC) != textures.AtlasRGBA || chooseAtlasFormat(true, true, failBC) != textures.AtlasASTC {
		t.Fatal("ignored missing filter support")
	}
	var g GPUDevice
	if g.VirtualTextureFormat() != textures.AtlasRGBA {
		t.Fatal("zero device supports compression")
	}
}

func TestPhysicalAtlasPatchRing(t *testing.T) {
	for _, format := range []string{textures.AtlasBC3, textures.AtlasASTC} {
		var g GPUDevice
		table := &Texture{}
		table.Width, table.Height, table.Format = 1, 1, gpu_types.FormatR8g8b8a8Unorm
		table.Image.Handle = unsafe.Pointer(new(int))
		if err := g.queueTextureWritePixels(table, []GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: make([]byte, 4)}}); err != nil {
			t.Fatal(err)
		}
		tex := &Texture{atlasFormat: format}
		tex.Width, tex.Height, tex.MipLevels, tex.Format = 12, 8, 1, atlasGPUFormat(format)
		tex.Image.Handle = unsafe.Pointer(new(int))
		src := image.NewNRGBA(image.Rect(2, 3, 14, 11))
		for i := range src.Pix {
			src.Pix[i] = byte(i)
		}
		patch := image.Rect(6, 7, 14, 11)
		if err := tex.WriteRegions(&g, src, []image.Rectangle{patch, image.Rect(3, 3, 7, 7)}); err == nil || len(g.pendingImageWrites) != 1 {
			t.Fatal("accepted partial block update")
		}
		if err := tex.WriteRegions(&g, src, []image.Rectangle{patch}); err != nil {
			t.Fatal(err)
		}
		if size := g.pendingImageWriteBytes(); size != 48 {
			t.Fatal("expected 4 + 12 padding + two blocks", size)
		}
		want, err := textures.EncodeAtlasRegion(src, patch, format)
		clear(src.Pix)
		req := g.pendingImageWrites[1].requests[0]
		if err != nil || req.offset != 16 || req.Region != (matrix.Vec4i{4, 4, 8, 4}) || !bytes.Equal(req.Pixels, want) {
			t.Fatal("invalid block staging", req, err)
		}
	}
}

func TestStreamingBudgetPhysicalPools(t *testing.T) {
	var streams streamingTextures
	views := make([]RenderViewFrame, 3)
	for i := range views {
		views[i].Enabled = true
		p := &views[i].Options.Lighting
		p.StreamingCompression = true
		p.StreamingPoolMiB = 1
		p.StreamingCompressedPoolMiB = 3 - i
	}
	views[2].Options.NativeUI = true
	streams.configure(views)
	b := streams.budget
	if !b.compression || b.poolFor(textures.AtlasASTC) != 2<<20 || b.poolFor(textures.AtlasRGBA) != 1<<20 || b.sideFor(1024, 1024, 1, textures.AtlasBC3) != 8 || b.sideFor(1024, 1024, 1, textures.AtlasRGBA) != 2 {
		t.Fatal(b)
	}
	streams.entries = map[string]*streamingTexture{"one": {stats: StreamingTextureStats{Format: textures.AtlasRGBA, AtlasBytes: 1 << 20}}}
	if !streams.hasRoomFor(8, textures.AtlasASTC) || streams.hasRoomFor(2, textures.AtlasRGBA) {
		t.Fatal("separate pools overlap")
	}
	streams.budget.compressedPoolMiB = 0
	if streams.hasRoomFor(2, textures.AtlasBC3) {
		t.Fatal("zero compressed pool should share RGBA budget")
	}
}

func TestStreamingBudgetLiveFormatChange(t *testing.T) {
	var g GPUDevice
	g.PhysicalDevice.Features.FragmentStoresAndAtomics = true
	g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = virtualFeedbackBytes
	data, err := vt.Encode(image.NewNRGBA(image.Rect(0, 0, 513, 256)), vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{vt.AssetKey("cliff"): data})
	tc := NewTextureCache(&g, db)
	defer tc.releaseVirtualTextures()
	v, err := tc.streamingTexture("cliff")
	if err != nil {
		t.Fatal(err)
	}
	atlas, table, before := v.atlas, v.table, v.stats
	tc.virtual.compressedFormat = textures.AtlasBC3
	tc.virtual.budget.compression = true
	if !tc.balanceStream("cliff", v, 1) || v.stats.AtlasBytes*4 != before.AtlasBytes || v.stats.Format != textures.AtlasBC3 || v.stats.Bytes-v.stats.AtlasBytes != before.Bytes-before.AtlasBytes {
		t.Fatal(v.stats, before)
	}
	if atlas != v.atlas || table != v.table || atlas.PhysicalFormat() != textures.AtlasBC3 || table.PhysicalFormat() != textures.AtlasRGBA {
		t.Fatal("invalid binding migration")
	}
	tc.virtual.budget.compression = false
	if !tc.balanceStream("cliff", v, 1) || v.stats.Format != textures.AtlasRGBA || v.stats.Bytes != before.Bytes {
		t.Fatal("failed to restore", v.stats)
	}
}
