package virtual_texture

import "testing"

func TestRVTAssetCodec(t *testing.T) {
	a := DefaultAsset()
	a.Layout = LayoutSurface
	data, err := EncodeAsset(a)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeAsset(data)
	if err != nil || got != a {
		t.Fatal(got, err)
	}
	for _, bad := range [][]byte{append(data, '{'), []byte("{}"), append([]byte(`{"unused":1,`), data[1:]...)} {
		if _, err := DecodeAsset(bad); err == nil {
			t.Error("accepted malformed RVT")
		}
	}
	for i, change := range []func(*Asset){
		func(a *Asset) { a.WriterMode = "bogus" }, func(a *Asset) { a.Compression = true }, func(a *Asset) { a.Adaptive = true; a.VirtualSide = 1024 },
		func(a *Asset) { a.TileSize = 40 }, func(a *Asset) { a.VirtualSide = 512 }, func(a *Asset) { a.Border = 0 },
		func(a *Asset) { a.UploadsPerFrame = 0 }, func(a *Asset) { a.Layout = "unknown" }, func(a *Asset) { a.Version = 2 },
		func(a *Asset) { a.TileSize = 256; a.PhysicalSide = 16 }, func(a *Asset) { a.PhysicalSide = 33 },
	} {
		bad := a
		change(&bad)
		if _, err := EncodeAsset(bad); err == nil {
			t.Error("accepted invalid RVT", i)
		}
	}
}

func TestRVTWriterSettings(t *testing.T) {
	legacy := []byte(`{"version":1,"tileSize":64,"border":1,"virtualSide":32,"physicalSide":8,"layout":"color-height","uploadsPerFrame":8}`)
	a, err := DecodeAsset(legacy)
	if err != nil || a != DefaultAsset() || a.EffectiveWriterMode() != WriterAuto {
		t.Fatal(a, err)
	}
	for _, mode := range []string{WriterAuto, WriterGPU, WriterCPU} {
		for border := 1; border <= 8; border++ {
			a.WriterMode, a.Adaptive, a.VirtualSide, a.Compression, a.Border = mode, true, 512, true, border
			a.AlignBorder()
			if a.Border != border+border%2 {
				t.Fatal("wrong compression border", a.Border)
			}
			raw, err := EncodeAsset(a)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeAsset(raw)
			if err != nil || got != a {
				t.Fatal(got, err)
			}
		}
	}
}
