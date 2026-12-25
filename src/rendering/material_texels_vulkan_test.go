// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
)

func texelFixture() (*Texture, textures.TextureData) {
	d := textures.TextureData{Width: 3, Height: 2, Dimensions: textures.TextureDimensions2, InternalFormat: textures.TextureInputTypeRgba8,
		Format: textures.TextureColorFormatRgbaUnorm, Type: textures.TextureMemTypeUnsignedByte, Mem: bytes.Repeat([]byte{3, 128, 254, 63}, 6)}
	id := TextureId{Width: d.Width, Height: d.Height, Format: gpu_types.FormatR8g8b8a8Unorm, Samples: gpu_types.SampleCount1Bit, LayerCount: 1, MipLevels: 2, Layout: gpu_types.ImageLayoutShaderReadOnlyOptimal}
	id.Image.Handle = unsafe.Pointer(new(int))
	id.View.Handle = unsafe.Pointer(new(int))
	id.Sampler.Handle = unsafe.Pointer(new(int))
	return &Texture{TextureId: id}, d
}

func testTexelDevice(size, alignment int) *GPUDevice {
	g := new(GPUDevice)
	g.EnableMaterialTexels()
	b := &geometryBlock{capacity: size, mapped: make([]byte, size)}
	b.buffer.Handle = unsafe.Pointer(new(int))
	g.LogicalDevice.materialTexels.initBlock(b, alignment)
	return g
}

func texelBound(inputs ...*Texture) []gpu_types.DescriptorImageInfo {
	out := make([]gpu_types.DescriptorImageInfo, len(inputs))
	for i, t := range inputs {
		if t != nil {
			out[i] = gpu_types.DescriptorImageInfo{ImageView: t.View, Sampler: t.Sampler, ImageLayout: t.Layout}
		}
	}
	return out
}

func TestMaterialTexelEligibility(t *testing.T) {
	tex, d := texelFixture()
	if !materialTexelInput(&d, tex.TextureId) || materialTexelInput(nil, tex.TextureId) {
		t.Fatal("bad upload classification")
	}
	for i, change := range []func(*textures.TextureData, *TextureId){
		func(d *textures.TextureData, id *TextureId) { d.Mem[len(d.Mem)-1]++ },
		func(d *textures.TextureData, id *TextureId) { d.Mem = nil },
		func(d *textures.TextureData, id *TextureId) { d.Mem = d.Mem[:20] },
		func(d *textures.TextureData, id *TextureId) { d.Mem = append(d.Mem, 1) },
		func(d *textures.TextureData, id *TextureId) { d.Dimensions = textures.TextureDimensionsCube },
		func(d *textures.TextureData, id *TextureId) { d.Width = math.MaxInt; id.Width = math.MaxInt },
		func(d *textures.TextureData, id *TextureId) { d.Format = textures.TextureColorFormatLuminance },
		func(d *textures.TextureData, id *TextureId) { d.Type = textures.TextureMemTypeFloat },
		func(d *textures.TextureData, id *TextureId) { d.InternalFormat = textures.TextureInputTypeRg8 },
		func(d *textures.TextureData, id *TextureId) { id.LayerCount = 2 },
		func(d *textures.TextureData, id *TextureId) { id.Format = gpu_types.FormatR8g8b8a8Srgb },
		func(d *textures.TextureData, id *TextureId) { id.Layout = gpu_types.ImageLayoutTransferDstOptimal },
		func(d *textures.TextureData, id *TextureId) { id.Sampler.Reset() },
		func(d *textures.TextureData, id *TextureId) { id.MipLevels = 0 },
	} {
		x, data := texelFixture()
		change(&data, &x.TextureId)
		if materialTexelInput(&data, x.TextureId) {
			t.Fatalf("accepted invalid input %d", i)
		}
	}
}

func TestMaterialTexelInitialUpload(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*GPUDevice, *Texture)
	}{
		{"unchanged", nil},
		{"raw before enable", func(g *GPUDevice, t *Texture) { g.noteRawImageWrite(t.Image) }},
		{"queued before enable", func(g *GPUDevice, t *Texture) {
			t.rayImage = newRayImage(3, 2, make([]byte, 24))
			g.TextureWritePixels(t, []GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{1, 2, 3, 4}}})
		}},
		{"borrowed before enable", func(g *GPUDevice, t *Texture) {
			g.TextureWritePixels(&Texture{TextureId: t.TextureId}, []GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{1, 2, 3, 4}}})
		}},
		{"raw after enable", func(g *GPUDevice, t *Texture) { g.EnableMaterialTexels(); g.noteRawImageWrite(t.Image) }},
		{"revision", func(g *GPUDevice, t *Texture) { t.contentRevision++ }},
		{"generation", func(g *GPUDevice, t *Texture) { t.uploadGeneration++ }},
		{"retired", func(g *GPUDevice, t *Texture) { g.LogicalDevice.materialTexels.forget(t.Image) }},
		{"sampler replaced", func(g *GPUDevice, t *Texture) { t.Sampler.Handle = unsafe.Pointer(new(int)) }},
		{"image replaced", func(g *GPUDevice, t *Texture) { t.Image.Handle = unsafe.Pointer(new(int)) }},
		{"placeholder replaced", func(g *GPUDevice, t *Texture) { g.Painter.fallbackShadowMap = &Texture{TextureId: t.TextureId} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := new(GPUDevice)
			p := &g.LogicalDevice.materialTexels
			x, d := texelFixture()
			id := x.TextureId
			x.TextureId = TextureId{}
			g.Painter.fallbackShadowMap = x
			defer x.replacePixels(nil)
			before := bytes.Clone(d.Mem)
			g.captureMaterialTexels(x, &d, id)
			clear(d.Mem)
			u := textureUpload{texture: x, id: id}
			if !u.publish(g) || p.initial == nil || g.MaterialTexelActive(x) {
				t.Fatal("invalid startup capture")
			}
			if tc.change != nil {
				tc.change(g, x)
			}
			g.EnableMaterialTexels()
			b := &geometryBlock{capacity: 4096, mapped: make([]byte, 4096)}
			b.buffer.Handle = unsafe.Pointer(new(int))
			p.initBlock(b, 64)
			info, ok := g.materialTexelDescriptor([]*Texture{x}, texelBound(x))
			want := tc.change == nil
			if !ok || (info.Offset != 0) != want || g.MaterialTexelActive(x) != want || p.initial != nil {
				t.Fatalf("wrong startup eligibility %+v", g.MaterialTexelStats())
			}
			if want {
				start := int(info.Offset) + 4*int(binary.LittleEndian.Uint32(b.mapped[info.Offset:]))
				if !bytes.Equal(before, b.mapped[start:start+len(before)]) {
					t.Fatal("lost original startup bytes")
				}
			}
		})
	}
}

func TestMaterialTexelStorage(t *testing.T) {
	g := testTexelDevice(16384, 256)
	p := &g.LogicalDevice.materialTexels
	a, da := texelFixture()
	b, db := texelFixture()
	c, dc := texelFixture()
	dc.Mem[4]++
	g.captureMaterialTexels(a, &da, a.TextureId)
	g.captureMaterialTexels(b, &db, b.TextureId)
	g.captureMaterialTexels(c, &dc, c.TextureId)
	clear(da.Mem)
	if !g.MaterialTexelActive(a) || !g.MaterialTexelActive(b) || g.MaterialTexelActive(c) {
		t.Fatal("eligible and varying input mismatch")
	}
	inputs := []*Texture{a, c, b, a}
	info, ok := g.materialTexelDescriptor(inputs, texelBound(inputs...))
	if !ok || info.Buffer == nil || info.Offset != 256 || info.Range+info.Offset != 16384 {
		t.Fatal("invalid relative binding", info)
	}
	little := binary.LittleEndian
	read := func(slot int) int {
		h := p.block.mapped[int(info.Offset)+slot*16:][:16]
		start := int(info.Offset) + int(little.Uint32(h))*4
		if little.Uint32(h[4:]) != 3 || little.Uint32(h[8:]) != 2 || little.Uint32(h[12:]) != 0 || !bytes.Equal(p.block.mapped[start:start+len(db.Mem)], db.Mem) {
			t.Fatalf("slot %d missing full original bytes at %d", slot, start)
		}
		return start
	}
	if read(0) == read(2) || read(0) != read(3) || !bytes.Equal(p.block.mapped[272:288], make([]byte, 16)) {
		t.Fatal("unexpected deduplication or mixed sampler mapping")
	}
	if next, ok := g.materialTexelDescriptor(inputs, texelBound(inputs...)); !ok || next != info {
		t.Fatal("header changed on repeat")
	}
	if s := g.MaterialTexelStats(); !s.Enabled || s.Images != 2 || s.CapturedBytes != 48 || s.Headers != 1 || s.ActiveGroups != 2 || s.ActiveSlots != 6 || s.ImageSlots != 2 || s.Rejected != 0 {
		t.Fatalf("bad storage stats %+v", s)
	}
}

func TestMaterialTexelWriteAndRetirement(t *testing.T) {
	g := testTexelDevice(16384, 256)
	p := &g.LogicalDevice.materialTexels
	a, d := texelFixture()
	b, _ := texelFixture()
	g.captureMaterialTexels(a, &d, a.TextureId)
	g.captureMaterialTexels(b, &d, b.TextureId)
	draw := func() vk.DescriptorBufferInfo {
		t.Helper()
		info, ok := g.materialTexelDescriptor([]*Texture{a, b}, texelBound(a, b))
		if !ok {
			t.Fatal("missing descriptor")
		}
		return info
	}
	first := draw()
	saved := bytes.Clone(p.block.mapped[first.Offset : first.Offset+64])
	if err := g.WriteBufferToImageRegion(a.Image, nil); err != nil || !g.MaterialTexelActive(a) {
		t.Fatal("empty raw update invalidated texture")
	}
	other := new(GPUDevice)
	other.EnableMaterialTexels()
	other.noteRawImageWrite(a.Image)
	if !g.MaterialTexelActive(a) {
		t.Fatal("other device invalidated material")
	}
	write := GPUImageWriteRequest{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{4, 3, 2, 1}}
	a.rayImage = newRayImage(3, 2, d.Mem)
	if err := g.queueTextureWritePixels(a, []GPUImageWriteRequest{write}); err != nil {
		t.Fatal(err)
	}
	second := draw()
	if g.MaterialTexelActive(a) || !g.MaterialTexelActive(b) || second.Offset == first.Offset || second.Offset == 0 ||
		binary.LittleEndian.Uint32(p.block.mapped[second.Offset:]) != 0 || !bytes.Equal(saved, p.block.mapped[first.Offset:first.Offset+64]) {
		t.Fatal("edit retained stale mirror or changed an in-flight header")
	}
	if err := g.WriteBufferToImageRegion(b.Image, []GPUImageWriteRequest{{}}); err == nil || g.MaterialTexelActive(b) {
		t.Fatal("raw update did not conservatively invalidate")
	}
	g.noteRawImageWrite(b.Image)
	zero := draw()
	if zero.Offset != 0 || zero.Range != 64 || zero.Buffer == nil || !bytes.Equal(p.block.mapped[:64], make([]byte, 64)) {
		t.Fatal("bad ordinary fallback", zero)
	}
	var cache DescriptorWriteCache
	for _, info := range []vk.DescriptorBufferInfo{first, second, zero} {
		s := NewDescriptorWriteSignature()
		addMaterialTexelSignature(&s, info)
		if !cache.ShouldWrite(0, s) || cache.ShouldWrite(0, s) {
			t.Fatal("descriptor cache failed to recognize storage change")
		}
	}
	if s := g.MaterialTexelStats(); s.Invalidations != 2 || s.Images != 0 || s.CapturedBytes != 0 || s.Headers != 2 {
		t.Fatal("bad retirement stats", s)
	}
	p.forget(a.Image)
	p.forget(b.Image)
	if len(p.headers) != 0 || len(p.images) != 0 || len(p.block.free) != 1 || p.block.free[0].size != 16384-p.headerEnd {
		t.Fatal("retired ranges leaked")
	}
	// A new allocation may legally receive every old Vulkan handle.
	next := &Texture{TextureId: a.TextureId, uploadGeneration: 2}
	g.captureMaterialTexels(next, &d, next.TextureId)
	if !g.MaterialTexelActive(next) || g.MaterialTexelActive(a) {
		t.Fatal("handle reuse captured stale identity")
	}
	next.uploadGeneration++
	if g.MaterialTexelActive(next) {
		t.Fatal("stale generation")
	}
}

func TestMaterialTexelFallback(t *testing.T) {
	a, d := texelFixture()
	b, _ := texelFixture()
	var off GPUDevice
	off.captureMaterialTexels(a, &d, a.TextureId)
	if off.MaterialTexelStats() != (MaterialTexelStats{}) {
		t.Fatal("disabled capture did work")
	}
	if _, ok := off.materialTexelDescriptor(nil, nil); ok {
		t.Fatal("published missing fallback")
	}
	g := testTexelDevice(4096, 256) // only one active header fits
	g.captureMaterialTexels(a, &d, a.TextureId)
	g.captureMaterialTexels(b, &d, b.TextureId)
	get := func(src, bound *Texture) vk.DescriptorBufferInfo {
		t.Helper()
		info, ok := g.materialTexelDescriptor([]*Texture{src}, texelBound(bound))
		if !ok {
			t.Fatal("missing fallback")
		}
		return info
	}
	if get(nil, b).Offset != 0 || get(a, b).Offset != 0 || get(a, a).Offset != 256 || get(b, b).Offset != 0 || g.MaterialTexelStats().Rejected != 1 {
		t.Fatal("invalid fallback or header capacity")
	}
	p := &g.LogicalDevice.materialTexels
	p.forget(a.Image)
	if get(b, b).Offset != 256 {
		t.Fatal("retired header not reused")
	}
	huge, data := texelFixture()
	data.Width, data.Height = 32, 32
	data.Mem = make([]byte, 32*32*4)
	huge.TextureId.Width, huge.TextureId.Height = data.Width, data.Height
	g.captureMaterialTexels(huge, &data, huge.TextureId)
	if g.MaterialTexelActive(huge) || g.MaterialTexelStats().Rejected != 2 || get(huge, huge).Offset != 0 {
		t.Fatal("over-capacity image should use its sampler")
	}
}
