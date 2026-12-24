// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

func uniformMapFixture() (textures.TextureData, TextureId) {
	d := textures.TextureData{InternalFormat: textures.TextureInputTypeRgba8,
		Mem: bytes.Repeat([]byte{1, 2, 3, 127}, 4)}
	id := TextureId{Width: 2, Height: 2, LayerCount: 1, Format: gpu_types.FormatR8g8b8a8Unorm}
	id.Image.Handle = unsafe.Pointer(new(int))
	id.View.Handle = unsafe.Pointer(new(int))
	id.Sampler.Handle = unsafe.Pointer(new(int))
	return d, id
}

func TestTextureConstantMapEligibility(t *testing.T) {
	var g GPUDevice
	d, id := uniformMapFixture()
	check := func(want uint32, ok bool) {
		t.Helper()
		m := g.uniformTextureMap(&d, &id)
		if m.image.IsValid() != ok || m.rgba != want {
			t.Fatalf("got %08x, %v, want %08x, %v", m.rgba, m.image.IsValid(), want, ok)
		}
	}
	check(0, false)
	g.uniformMapInputs.Store(true)
	check(0x7f030201, true)
	id.Format = gpu_types.FormatR8g8b8a8Srgb
	d.Format = textures.TextureColorFormatRgbaSrgb
	check(0, false)
	d.Mem = bytes.Repeat([]byte{255, 0, 255, 127}, 4)
	check(0x7fff00ff, true)
	d.Mem[len(d.Mem)-1]++
	check(0, false)
	id.Width, id.Height, d.Mem = 1, 1, make([]byte, 4)
	check(0, true)

	d, id = uniformMapFixture()
	d.Mem = d.Mem[:12]
	check(0, false)
	d, id = uniformMapFixture()
	d.Mem = append(d.Mem, 1)
	check(0, false)
	d, id = uniformMapFixture()
	id.Format = gpu_types.FormatB8g8r8a8Unorm
	check(0, false)
	d, id = uniformMapFixture()
	d.Format = textures.TextureColorFormatLuminance
	check(0, false)
	d, id = uniformMapFixture()
	d.Dimensions = textures.TextureDimensionsCube
	check(0, false)
	d, id = uniformMapFixture()
	id.LayerCount = 2
	check(0, false)
}

func TestTextureConstantMapLifetime(t *testing.T) {
	var g GPUDevice
	g.uniformMapInputs.Store(true)
	d, id := uniformMapFixture()
	tex := &Texture{}
	defer tex.replacePixels(nil) // Disarm cleanup for the simulated handles.
	u := textureUpload{texture: tex, id: id, uniform: g.uniformTextureMap(&d, &id)}
	expect := func(want bool) {
		t.Helper()
		if rgba, ok := tex.constantMap(); ok != want || ok && rgba != 0x7f030201 {
			t.Fatalf("got %08x, %v, want eligibility %v", rgba, ok, want)
		}
	}
	expect(false)
	if !u.publish(&g) {
		t.Fatal("rejected initial upload")
	}
	expect(true)
	slots := []*Texture{nil, tex, {}, tex}
	if got := uniformMapWords(slots); got != [5]uint32{0, 0x7f030201, 0, 0x7f030201, 10} {
		t.Fatalf("incorrect per-draw constants %x", got)
	}
	if got := uniformMapWords(slots[:3]); got != [5]uint32{} {
		t.Fatalf("incomplete descriptor set gave %x", got)
	}
	tex.Image.Handle = unsafe.Pointer(new(int))
	expect(false)
	if got := uniformMapWords(slots); got != [5]uint32{} {
		t.Fatalf("reused constants for different image %x", got)
	}
	tex.TextureId = id
	tex.View.Reset()
	expect(false)
	tex.TextureId = id
	tex.replacePixels(&d)
	expect(false)
	if u.publish(&g) {
		t.Fatal("accepted superseded constant")
	}
	tex.takePendingData()
	u.generation = tex.uploadGeneration
	if !u.publish(&g) {
		t.Fatal("rejected replacement upload")
	}
	expect(true)
	write := GPUImageWriteRequest{Region: matrix.Vec4i{1, 1, 1, 1}}
	tex.WritePixels(&g, []GPUImageWriteRequest{write})
	expect(true) // Short payload ignored.
	write.Pixels = []byte{0, 0, 0, 255}
	tex.WritePixels(&g, []GPUImageWriteRequest{write})
	expect(false)
	if g.pendingImageWriteBytes() != 4 {
		t.Fatal("missing partial write")
	}
	// A driver can recycle the very same handle after an in-place reload.
	tex.replacePixels(&d)
	tex.takePendingData()
	u.generation = tex.uploadGeneration
	if !u.publish(&g) || g.pendingImageWriteBytes() != 0 {
		t.Fatal("stale write can overwrite the replacement image")
	}
	expect(true)
}

func TestTextureConstantMapRawImageWrite(t *testing.T) {
	if !CookUniformMaps {
		t.Skip("raw image tracking requires uniformmaps")
	}
	var g GPUDevice
	g.uniformMapInputs.Store(true)
	d, id := uniformMapFixture()
	visible, pending := &Texture{}, &Texture{}
	defer visible.replacePixels(nil)
	defer pending.replacePixels(nil)
	first := textureUpload{texture: visible, id: id, uniform: g.uniformTextureMap(&d, &id)}
	_, next := uniformMapFixture()
	second := textureUpload{texture: pending, id: next, uniform: g.uniformTextureMap(&d, &next)}
	if !first.publish(&g) {
		t.Fatal("rejected initial upload")
	}
	if err := g.WriteBufferToImageRegion(id.Image, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := visible.constantMap(); !ok {
		t.Fatal("empty region list invalidated verified pixels")
	}
	// Simulate a raw handle write between verification and publication.
	// An unrelated texture can safely fall back to ordinary sampling.
	invalidateUniformMaps()
	if !second.publish(&g) {
		t.Fatal("rejected pending upload")
	}
	if words := uniformMapWords([]*Texture{visible, pending, visible, pending}); words != [5]uint32{} {
		t.Fatalf("stale constants after raw write: %x", words)
	}
	visible.replacePixels(nil)
	first.generation = visible.uploadGeneration
	first.uniform = g.uniformTextureMap(&d, &id)
	if !first.publish(&g) {
		t.Fatal("rejected fresh upload")
	}
	if rgba, ok := visible.constantMap(); !ok || rgba != 0x7f030201 {
		t.Fatalf("fresh upload lost eligibility: %08x, %v", rgba, ok)
	}
}
