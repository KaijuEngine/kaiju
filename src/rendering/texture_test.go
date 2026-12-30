/******************************************************************************/
/* texture_test.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"sync"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

func testPNG(t *testing.T, pixels []color.RGBA, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i, p := range pixels {
		img.Pix[i*4+0] = p.R
		img.Pix[i*4+1] = p.G
		img.Pix[i*4+2] = p.B
		img.Pix[i*4+3] = p.A
	}
	var buff bytes.Buffer
	if err := png.Encode(&buff, img); err != nil {
		t.Fatalf("failed to encode PNG: %v", err)
	}
	return buff.Bytes()
}

func TestTextureKeys(t *testing.T) {
	textures := []*Texture{{Key: "albedo"}, {Key: "normal"}, {Key: "roughness"}}
	keys := TextureKeys(textures)
	want := []string{"albedo", "normal", "roughness"}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("TextureKeys[%d] = %q, want %q", i, keys[i], want[i])
		}
	}
}

func TestReadRawTextureDataPNG(t *testing.T) {
	data, err := textures.ReadImage(testPNG(t, []color.RGBA{
		{R: 10, G: 20, B: 30, A: 255},
		{R: 50, G: 60, B: 70, A: 255},
	}, 2, 1), textures.FileFormatPng)
	if err != nil {
		t.Fatalf("ReadImage returned error: %v", err)
	}
	if data.Width != 2 || data.Height != 1 {
		t.Fatalf("PNG dimensions = %dx%d, want 2x1", data.Width, data.Height)
	}
	if data.InputType != textures.FileFormatPng ||
		data.InternalFormat != textures.TextureInputTypeRgba8 ||
		data.Format != textures.TextureColorFormatRgbaUnorm ||
		data.Type != textures.TextureMemTypeUnsignedByte {
		t.Fatalf("unexpected PNG metadata: %+v", data)
	}
	if got := data.Mem[:8]; !bytes.Equal(got, []byte{10, 20, 30, 255, 50, 60, 70, 255}) {
		t.Fatalf("decoded pixels = %v", got)
	}
}

func TestReadRawTextureDataJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 200, G: 40, B: 20, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 20, G: 80, B: 200, A: 255})
	var buff bytes.Buffer
	if err := jpeg.Encode(&buff, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	data, err := textures.ReadImage(buff.Bytes(), textures.FileFormatJpeg)
	if err != nil {
		t.Fatalf("ReadImage returned error: %v", err)
	}
	if data.Width != 2 || data.Height != 1 {
		t.Fatalf("JPEG dimensions = %dx%d, want 2x1", data.Width, data.Height)
	}
	if data.InputType != textures.FileFormatJpeg || data.InternalFormat != textures.TextureInputTypeRgba8 || len(data.Mem) != 8 {
		t.Fatalf("unexpected JPEG metadata: %+v", data)
	}
	for pixel := 0; pixel < 2; pixel++ {
		if data.Mem[pixel*4+3] != 255 {
			t.Fatalf("JPEG pixel %d alpha = %d, want 255", pixel, data.Mem[pixel*4+3])
		}
	}
}

func TestTextureFileFormatDetectsJPEGByNameAndSignature(t *testing.T) {
	if got := textures.InferFileFormat("sample.JPG", nil); got != textures.FileFormatJpeg {
		t.Fatalf("JPG extension format = %s, want %s", got, textures.FileFormatJpeg)
	}
	if got := textures.InferFileFormat("sample", []byte{0xff, 0xd8, 0xff, 0xe0}); got != textures.FileFormatJpeg {
		t.Fatalf("JPEG signature format = %s, want %s", got, textures.FileFormatJpeg)
	}
}

func TestReadRawTextureDataRaw(t *testing.T) {
	mem := []byte{1, 2, 3, 4}
	data, err := textures.ReadImage(mem, textures.FileFormatRaw)
	if err != nil {
		t.Fatalf("ReadImage returned error: %v", err)
	}
	if !bytes.Equal(data.Mem, mem) {
		t.Fatalf("raw data was not passed through")
	}
	if data.Width != 0 || data.Height != 0 ||
		data.InternalFormat != textures.TextureInputTypeRgba8 ||
		data.Format != textures.TextureColorFormatRgbaUnorm ||
		data.Type != textures.TextureMemTypeUnsignedByte {
		t.Fatalf("unexpected raw metadata: %+v", data)
	}
}

func TestRawPixelsSurviveUploadAndResetOnReload(t *testing.T) {
	tex, err := NewTextureFromMemory("sprite", []byte{128, 0, 0, 128}, 1, 1, textures.TextureFilterLinear)
	if err != nil {
		t.Fatal(err)
	}
	tex.pendingData = nil // The renderer releases this after uploading.
	if !tex.UsesRawPixels() {
		t.Fatal("lost the origin of generated pixels")
	}
	png := testPNG(t, []color.RGBA{{R: 128, A: 128}}, 1, 1)
	if err := tex.Reload(assets.NewMockDB(map[string][]byte{"sprite": png})); err != nil {
		t.Fatal(err)
	}
	if tex.UsesRawPixels() {
		t.Fatal("decoded replacement still marked as raw")
	}
}

func TestReadRawTextureDataASTC(t *testing.T) {
	mem := make([]byte, 20)
	mem[4], mem[5] = 5, 4
	mem[7], mem[8], mem[9] = 0x34, 0x12, 0x00
	mem[10], mem[11], mem[12] = 0x78, 0x56, 0x00
	copy(mem[16:], []byte{9, 8, 7, 6})
	data, err := textures.ReadImage(mem, textures.FileFormatAstc)
	if err != nil {
		t.Fatalf("ReadImage returned error: %v", err)
	}
	if data.InternalFormat != textures.TextureInputTypeCompressedRgbaAstc5x4 {
		t.Fatalf("ASTC format = %v", data.InternalFormat)
	}
	if data.Width != 0x1234 || data.Height != 0x5678 {
		t.Fatalf("ASTC dimensions = %dx%d", data.Width, data.Height)
	}
	if !bytes.Equal(data.Mem, []byte{9, 8, 7, 6}) {
		t.Fatalf("ASTC payload = %v", data.Mem)
	}
}

func TestSizedTextureUsesRawPixels(t *testing.T) {
	// The first two pixels happen to match an encoded PNG signature.
	data := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	tex, err := NewTextureFromMemory("water.png", data, 2, 1, textures.TextureFilterLinear)
	if err != nil {
		t.Fatal(err)
	}
	raw := tex.takePendingData()
	if raw == nil || raw.Width != 2 || raw.Height != 1 || raw.InputType != textures.FileFormatRaw ||
		raw.InternalFormat != textures.TextureInputTypeRgba8 || raw.Format != textures.TextureColorFormatRgbaUnorm ||
		!bytes.Equal(raw.Mem, data) {
		t.Fatalf("lost raw pixels: %+v", raw)
	}
}

func TestMemoryTextureDecodesEncodedBytes(t *testing.T) {
	// Some callers pass fallback dimensions alongside an encoded image.
	data := testPNG(t, []color.RGBA{{R: 80, G: 29, A: 255}}, 1, 1)
	for _, size := range []int{0, 1, 32} {
		tex, err := NewTextureFromMemory("opaque-id", data, size, size, textures.TextureFilterLinear)
		if err != nil {
			t.Fatal(err)
		}
		decoded := tex.takePendingData()
		if decoded == nil || decoded.Width != 1 || decoded.Height != 1 ||
			!bytes.Equal(decoded.Mem, []byte{80, 29, 0, 255}) {
			t.Fatalf("expected a decoded image with fallback size %d, got %+v", size, decoded)
		}
	}
}

func TestNewTextureFromMemory(t *testing.T) {
	tex, err := NewTextureFromMemory("raw", []byte{1, 2, 3, 4}, 7, 9, textures.TextureFilterNearest)
	if err != nil {
		t.Fatalf("NewTextureFromMemory returned error: %v", err)
	}
	if tex.Key != "raw" || tex.Width != 7 || tex.Height != 9 || tex.Filter != textures.TextureFilterNearest {
		t.Fatalf("unexpected texture: %+v", tex)
	}
	if tex.pendingData == nil || !bytes.Equal(tex.pendingData.Mem, []byte{1, 2, 3, 4}) {
		t.Fatalf("pending raw data not set correctly")
	}
	a, err := NewTextureFromMemory(textures.GenerateUniqueTextureKey, []byte{1, 2, 3, 4}, 1, 1, textures.TextureFilterLinear)
	if err != nil {
		t.Fatalf("first generated texture returned error: %v", err)
	}
	b, err := NewTextureFromMemory(textures.GenerateUniqueTextureKey, []byte{1, 2, 3, 4}, 1, 1, textures.TextureFilterLinear)
	if err != nil {
		t.Fatalf("second generated texture returned error: %v", err)
	}
	if a.Key == "" || b.Key == "" || a.Key == b.Key {
		t.Fatalf("generated keys should be non-empty and unique: %q %q", a.Key, b.Key)
	}
}

func TestTextureReadPendingDataForTransparency(t *testing.T) {
	tex := Texture{}
	if tex.ReadPendingDataForTransparency() {
		t.Fatalf("nil pending data should not report transparency")
	}
	tex.pendingData = &textures.TextureData{Mem: []byte{255, 1, 1, 255, 255, 2, 2, 255}}
	if tex.ReadPendingDataForTransparency() {
		t.Fatalf("fully opaque data should not report transparency")
	}
	tex.pendingData.Mem[3] = 0
	if tex.ReadPendingDataForTransparency() {
		t.Fatalf("transparency state should not be recalculated after first read")
	}
	tex = Texture{pendingData: &textures.TextureData{Mem: []byte{0, 1, 1, 255}}}
	if tex.ReadPendingDataForTransparency() {
		t.Fatal("opaque pixels with no red must not signal transparency")
	}
	tex = Texture{pendingData: &textures.TextureData{Mem: []byte{255, 1, 1, 128}}}
	if !tex.ReadPendingDataForTransparency() {
		t.Fatal("translucent red pixels must signal transparency")
	}
}

func TestTextureReadPendingDataForTransparencyConcurrentUpload(t *testing.T) {
	const iterations = 100
	for range iterations {
		tex := Texture{pendingData: &textures.TextureData{Mem: bytes.Repeat([]byte{0, 1, 1, 255}, 256)}}
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			tex.ReadPendingDataForTransparency()
		}()
		go func() {
			defer wg.Done()
			<-start
			tex.takePendingData()
		}()
		close(start)
		wg.Wait()
	}
}

func TestTextureSize(t *testing.T) {
	tex := Texture{TextureId: TextureId{Width: 13, Height: 21}}
	if got := tex.Size(); got != (matrix.Vec2{13, 21}) {
		t.Fatalf("Size = %v, want 13x21", got)
	}
}

func TestTextureSetPendingDataDimensions(t *testing.T) {
	tex := Texture{}
	tex.SetPendingDataDimensions(textures.TextureDimensionsCube)
	tex.pendingData = &textures.TextureData{}
	tex.SetPendingDataDimensions(textures.TextureDimensionsCube)
	if tex.pendingData.Dimensions != textures.TextureDimensionsCube {
		t.Fatalf("Dimensions = %v, want cube", tex.pendingData.Dimensions)
	}
}

func TestTextureReadBeforeFirstUse(t *testing.T) {
	var g GPUDevice
	var tex Texture
	tex.Width, tex.Height = 2, 2
	tex.Format = gpu_types.FormatR8g8b8a8Unorm
	for _, layout := range []gpu_types.ImageLayout{gpu_types.ImageLayoutUndefined, gpu_types.ImageLayoutPreinitialized} {
		tex.Layout = layout
		if data, err := g.TextureRead(&tex); err == nil || len(data) != 0 {
			t.Fatalf("layout %v read %d bytes, err %v", layout, len(data), err)
		}
		if data, err := g.TextureReadRegion(&tex, matrix.Vec4i{0, 0, 1, 1}); err == nil || len(data) != 0 {
			t.Fatalf("layout %v read %d region bytes, err %v", layout, len(data), err)
		}
		if got := g.TextureReadPixel(&tex, 0, 0); got != (matrix.Color{}) || tex.Layout != layout {
			t.Fatalf("layout %v read %v, now %v", layout, got, tex.Layout)
		}
	}
}

func TestTextureReadRegionBufferSizeClamps(t *testing.T) {
	id := TextureId{Width: 10, Height: 5, Format: gpu_types.FormatR32Uint}
	rect, size, err := textureReadRegionBufferSize(&id, matrix.Vec4i{-2, 1, 5, 9})
	if err != nil {
		t.Fatalf("textureReadRegionBufferSize returned error: %v", err)
	}
	if rect != (matrix.Vec4i{0, 1, 3, 4}) {
		t.Fatalf("clamped rect = %v, want {0 1 3 4}", rect)
	}
	if size != 3*4*4 {
		t.Fatalf("buffer size = %d, want 48", size)
	}
}

func TestTextureReadRegionBufferSizeValidates(t *testing.T) {
	id := TextureId{Width: 10, Height: 5, Format: gpu_types.FormatR32Uint}
	cases := []matrix.Vec4i{
		{0, 0, 0, 1},
		{0, 0, 1, -1},
		{10, 0, 1, 1},
		{0, 5, 1, 1},
	}
	for _, tc := range cases {
		if _, _, err := textureReadRegionBufferSize(&id, tc); err == nil {
			t.Fatalf("textureReadRegionBufferSize(%v) should return an error", tc)
		}
	}
}

func TestTextureReadRegionFullReadByteSize(t *testing.T) {
	for _, f := range bakedGPUFormats {
		id := TextureId{Width: 7, Height: 3, Format: f.gpu}
		_, size, err := textureReadFullBufferSize(&id)
		if err != nil {
			t.Fatalf("textureReadFullBufferSize returned error: %v", err)
		}
		if want := uintptr(id.Width * id.Height * textures.BakedPixelBytes(f.name)); size != want {
			t.Fatalf("%s full read size = %d, want %d", f.name, size, want)
		}
	}
}

func TestBakedTextureCache(t *testing.T) {
	raw, err := textures.EncodeBaked("rg16f", 1, 1, []float32{8, -2, 0, 1})
	if err != nil {
		t.Fatal(err)
	}
	const id = "36b48162-ae7b-4905-b6d5-86585d2fdf8a"
	db := assets.NewMockDB(map[string][]byte{id: raw})
	cache := NewTextureCache(nil, &filterDatabase{Database: db, filter: "Nearest"})
	for _, key := range []string{id, textures.BakedData + id, textures.EmbedBaked(raw)} {
		tex, err := cache.Texture(key, textures.TextureFilterLinear)
		if err != nil {
			t.Fatal(err)
		}
		if tex.Filter == textures.TextureFilterNearest && key != id {
			t.Fatal("bake filter overridden")
		}
		for range 2 {
			d, err := cache.TexturePixels(key, textures.TextureFilterLinear)
			if err != nil || d.InternalFormat != textures.TextureInputTypeRg16F || !bytes.Equal(d.Mem, []byte{0, 72, 0, 192}) {
				t.Fatal("unexpected KTX payload", d, err)
			}
			tex.takePendingData()
		}
		if err = cache.ReloadTexture(key, textures.TextureFilterLinear); err != nil {
			t.Fatal(err)
		}
		if tex.pendingDataSize() != 4 {
			t.Fatal("unexpected staging size after reload")
		}
	}
	db.AddFile(id, raw[:len(raw)-1])
	if err := cache.ReloadTexture(id, textures.TextureFilterLinear); err == nil {
		t.Fatal("accepted truncated KTX")
	}
	if tex, ok := cache.Find(id, textures.TextureFilterLinear); !ok || tex.pendingDataSize() != 4 {
		t.Fatal("invalid reload dropped previous content")
	}
}

func TestTexturePixelsFromAsset(t *testing.T) {
	pngData := testPNG(t, []color.RGBA{{R: 1, G: 2, B: 3, A: 255}}, 1, 1)
	db := assets.NewMockDB(map[string][]byte{
		"tex.png": pngData,
		"empty":   {},
	})
	data, err := TexturePixelsFromAsset(db, "tex.png")
	if err != nil {
		t.Fatalf("TexturePixelsFromAsset returned error: %v", err)
	}
	if data.Width != 1 || data.Height != 1 || !bytes.Equal(data.Mem[:4], []byte{1, 2, 3, 255}) {
		t.Fatalf("unexpected asset texture data: %+v", data)
	}
	if _, err := TexturePixelsFromAsset(db, "missing.png"); err == nil {
		t.Fatalf("missing asset should return an error")
	}
	if _, err := TexturePixelsFromAsset(db, "empty"); err == nil {
		t.Fatalf("empty asset should return an error")
	}
}
