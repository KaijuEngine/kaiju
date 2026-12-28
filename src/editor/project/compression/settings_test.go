// Copyright (c) 2015-present Brent Farris. MIT License.
package compression

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/textures"
)

func fixtureTexture() db.CachedContent {
	return db.CachedContent{Path: "Content/Rocks/A/stone.png", Config: db.ContentConfig{ID: "stone", Type: "Texture"}}
}
func TestLayeredOverrides(t *testing.T) {
	root, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.MkdirAll("database", 0755); err != nil {
		t.Fatal(err)
	}
	p, err := Load(&root)
	if err != nil {
		t.Fatal(err)
	}
	a := fixtureTexture()
	assets := []db.CachedContent{a}
	for _, target := range Targets {
		e := p.Resolve(a, target)
		if e.Values["resolution"] != "original" || e.Values["quality"] != "auto" {
			t.Fatal(e)
		}
	}
	changes := []Change{
		{Project, "web", Fields{"delivery": "specialized", "quality": "compact"}},
		{"Content/Rocks", "all", Fields{"quality": "lossless"}},
		{"Content/Rocks/A", "web", Fields{"resolution": "512"}},
		{"stone", "all", Fields{"format": "raster"}},
		{"stone", "web", Fields{"resolution": "1024"}},
	}
	next, err := p.With(changes, assets)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := next.Save(&root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Save(&root); err == nil {
		t.Fatal("accepted stale save")
	}
	disk, err := Load(&root)
	if err != nil || disk.Revision != saved.Revision {
		t.Fatal(err)
	}
	e := disk.Resolve(a, "web")
	if e.Values["resolution"] != "1024" || e.Values["quality"] != "lossless" || e.Sources["format"] != "stone / all" || e.Values["delivery"] != "specialized" {
		t.Fatal(e)
	}
	for _, target := range []string{"android", "ios"} {
		if mobile := disk.Resolve(a, target); mobile.Values["priority"] != "memory" || mobile.Values["resolution"] != "original" {
			t.Fatal(target, mobile)
		}
	}
	next, err = disk.With([]Change{{"stone", "web", Fields{"resolution": "inherit"}}}, assets)
	if err != nil {
		t.Fatal(err)
	}
	if next.Resolve(a, "web").Values["resolution"] != "512" {
		t.Fatal("did not restore folder value")
	}
	if _, err = next.Save(&root); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Change{{"no such asset", "all", Fields{"usage": "color"}}, {Project, "all", Fields{"delivery": "specialized"}}, {"stone", "web", Fields{"resolution": "320"}}} {
		if _, err := disk.With([]Change{bad}, assets); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestPreserveAndResize(t *testing.T) {
	a := fixtureTexture()
	src := image.NewNRGBA(image.Rect(0, 0, 512, 256))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i] = byte(i / 8)
		src.Pix[i+1] = 128
		src.Pix[i+3] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	policy := Policy{Rules: Rules{Project: {"web": Fields{"resolution": "256", "quality": "lossless"}}}}
	for _, use := range []string{"unknown", "mixed", "ui", "mutable", "mask", "data"} {
		r := Inspect(a, policy, "web", use, raw)
		result, data, err := Cook(t.Context(), r, raw, true)
		if err != nil || !bytes.Equal(raw, data) || result.OutputWidth != 512 || result.Review != (use == "unknown" || use == "mixed") {
			t.Fatalf("%s: %+v %v", use, result, err)
		}
	}
	r := Inspect(a, policy, "web", "color", raw)
	result, data, err := Cook(t.Context(), r, raw, true)
	if err != nil || result.OutputWidth != 256 || result.OutputHeight != 128 || bytes.Equal(raw, data) {
		t.Fatal(result, err)
	}
	img, err := Raster(data, 0)
	if err != nil || img.Rect.Dx() != 256 {
		t.Fatal(err)
	}
	policy.Rules[Project]["web"]["mips"] = "base"
	r = Inspect(a, policy, "web", "color", raw)
	result, data, err = Cook(t.Context(), r, raw, true)
	if err != nil || result.GPU != 256*128*4 || result.MipLevels != 1 {
		t.Fatal(result, err)
	}
	decoded, err := textures.ReadImage(data, "")
	if err != nil || !decoded.BaseOnly || decoded.Width != 256 {
		t.Fatal("missing base-only marker", err)
	}
	r = Inspect(a, Policy{}, "web", "normal", raw)
	if r.OutputWidth != 512 {
		t.Fatal("silently resized")
	}
}

func TestPackedChain(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	chain, _, err := encodeBlocks(t.Context(), img, "color", false)
	if err != nil || chain == nil {
		t.Fatal(err)
	}
	b := pack(chain)
	if b[7] != 1 {
		t.Fatal("expected deflation")
	}
	c, err := textures.ParseBlocks(b)
	if err != nil || !bytes.Equal(c.Pixels(0), img.Pix) {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{b[:len(b)-1], append(bytes.Clone(b), 0), b[:10]} {
		if _, err := textures.ParseBlocks(bad); err == nil {
			t.Fatal("accepted invalid stream")
		}
	}
}
