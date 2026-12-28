package content_database

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestVirtualTextureCompileFailureLeavesSettingUntouched(t *testing.T) {
	root, dir := newConfigFS(t)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 30, 24))); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "Content/stone.png", b.Bytes())
	const broken = `{"Textures":[{"Texture":"stone.png"}],"Studio":{},"Program":{}}`
	writeFile(t, dir, "Content/Look.material", []byte(broken))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	var texture CachedContent
	for _, entry := range c.List() {
		if entry.CanSetVirtualTexture() {
			texture = entry
		}
	}
	before, _ := root.ReadFile("Content/.kaiju.json")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.SetVirtualTexture(ctx, root, texture.Id(), "linear"); err != context.Canceled {
		t.Fatal("expected cancellation", err)
	}
	if _, err := c.SetVirtualTexture(t.Context(), root, texture.Id(), "linear"); err == nil || !strings.Contains(err.Error(), "Look.material") {
		t.Fatal("expected a Studio recook failure", err)
	}
	after, _ := root.ReadFile("Content/.kaiju.json")
	material, _ := root.ReadFile("Content/Look.material")
	cc, err := c.Read(texture.Id())
	if err != nil || cc.VirtualTextureMode() != "off" || !bytes.Equal(before, after) || string(material) != broken {
		t.Fatal("failed recook changed persistent state", err)
	}
}

func TestVirtualTextureUDIMSparseReimport(t *testing.T) {
	root, dir := newConfigFS(t)
	const src = "Content/Stone.1001.png"
	write := func(name string, w, h int) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, name, b.Bytes())
		return b.Bytes()
	}
	base := write(src, 61, 23)
	write("Content/Stone.1013.png", 17, 97)
	write("Content/Stone.1000.png", 200, 200)
	write("Content/Stone.Extra.1021.png", 200, 200)
	write("Content/Other/Stone.1011.png", 200, 200)
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	var id string
	for _, cc := range c.List() {
		if cc.Path == src {
			id = cc.Id()
		}
	}
	if _, err := c.SetVirtualTexture(t.Context(), root, id, "udim-normal"); err != nil {
		t.Fatal(err)
	}
	first, _ := c.Read(id)
	layout, err := first.UDIMInfo(root)
	if err != nil || layout.Columns != 3 || layout.Rows != 2 || layout.Width != 183 || layout.Height != 194 || !slices.Equal(layout.Tiles, []int{1001, 1013}) {
		t.Fatal(layout, err)
	}
	write("Content/Stone.1013.png", 67, 81)
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	next, err := c.Read(id)
	if err != nil || next.VirtualTextureProduct == "" || next.VirtualTextureProduct == first.VirtualTextureProduct {
		t.Fatal("sibling reimport did not invalidate product", err)
	}
	settings, err := c.VirtualTextures(root)
	if err != nil || len(settings) != 3 || settings[id].Width != 201 || settings[id].Height != 162 || settings[id].UDIMCols != 3 || settings[id].UDIMRows != 2 || !settings[id].Linear {
		t.Fatal(settings, err)
	}
	raw, err := root.ReadFile(src)
	if err != nil || !bytes.Equal(raw, base) {
		t.Fatal("UDIM import replaced source", err)
	}
}

func TestVirtualTextureProductsAndReimport(t *testing.T) {
	root, dir := newConfigFS(t)
	const path = "Content/Rocks/Layer.png"
	write := func(w int) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, 21))
		img.SetNRGBA(0, 0, color.NRGBA{193, 52, 15, 22})
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, path, b.Bytes())
		return b.Bytes()
	}
	raw := write(161)
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	cc := c.List()[0]
	if cc.VirtualTextureMode() != "off" || cc.VirtualTextureProduct != "" {
		t.Fatal("not opt-in")
	}
	if err := c.SetTextureFilter(root, cc.Id(), "Nearest"); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, mode := range []string{"srgb", "linear", "normal"} {
		if _, err := c.SetVirtualTexture(t.Context(), root, cc.Id(), mode); err != nil {
			t.Fatal(err)
		}
		fresh := New()
		if err := fresh.Build(root); err != nil {
			t.Fatal(err)
		}
		cc, err := fresh.Read(cc.Id())
		if err != nil || cc.VirtualTextureMode() != mode || cc.Filter() != "Nearest" || cc.ContentPath() != path || cc.VirtualTextureProduct == "" || seen[cc.VirtualTextureProduct] {
			t.Fatal(cc, err)
		}
		seen[cc.VirtualTextureProduct] = true
		b, err := root.ReadFile(cc.VirtualTextureProduct)
		if err != nil {
			t.Fatal(err)
		}
		p, err := vt.Decode(b)
		if err != nil || p.Width != 161 || p.Height != 21 || p.Encoding != virtualEncoding(mode) {
			t.Fatal(p, err)
		}
		maps, err := fresh.VirtualTexturesFor(root, map[string]bool{"Rocks/Layer.png": true})
		if err != nil || len(maps) != 3 || maps[path] != maps[cc.Id()] || maps[path].TextureID != materials.VirtualTextureID(cc.Id()) || maps[path].Linear != (mode != "srgb") {
			t.Fatal(maps, err)
		}
		if err := fresh.WriteDebugIndex(root, "entry", "main"); err != nil {
			t.Fatal(err)
		}
		check, err := root.ReadFile(".kaiju/debug/paths.json")
		if err != nil {
			t.Fatal(err)
		}
		var paths map[string]string
		if json.Unmarshal(check, &paths) != nil || paths[cc.Id()] != path || paths[vt.AssetKey(cc.Id())] != cc.VirtualTextureProduct || paths[vt.AssetKey("Rocks/Layer.png")] != cc.VirtualTextureProduct {
			t.Fatal(paths)
		}
		fallback, _ := root.ReadFile(path)
		if !bytes.Equal(fallback, raw) {
			t.Fatal("fallback was replaced")
		}
	}
	write(218)
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	cc = c.List()[0]
	if cc.VirtualTextureProduct == "" || seen[cc.VirtualTextureProduct] {
		t.Fatal("stale SVT pages")
	}
	if _, err := c.SetVirtualTexture(t.Context(), root, cc.Id(), "off"); err != nil {
		t.Fatal(err)
	}
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	if cc = c.List()[0]; cc.VirtualTextureProduct != "" || cc.VirtualTextureMode() != "off" {
		t.Fatal(cc)
	}
	if err := c.WriteDebugIndex(root, "entry", "main"); err != nil {
		t.Fatal(err)
	}
	index, _ := root.ReadFile(".kaiju/debug/paths.json")
	if strings.Contains(string(index), vt.AssetKey("")) {
		t.Fatal("disabled SVT still present in debug index")
	}
}

func TestVirtualTextureInvalidSourceKeepsMetadata(t *testing.T) {
	root, dir := newConfigFS(t)
	writeFile(t, dir, "Content/Bad.png", []byte("bad"))
	c := New()
	if err := c.Build(root); err != nil {
		t.Fatal(err)
	}
	before, _ := root.ReadFile("Content/.kaiju.json")
	for _, mode := range []string{"", "unknown", "linear"} {
		if _, err := c.SetVirtualTexture(t.Context(), root, c.List()[0].Id(), mode); err == nil {
			t.Fatal("invalid texture accepted", mode)
		}
	}
	after, _ := root.ReadFile("Content/.kaiju.json")
	if !bytes.Equal(before, after) || c.List()[0].VirtualTextureMode() != "off" {
		t.Fatal("invalid toggle changed metadata")
	}
	raw, err := textures.EncodeLinearRGBA8(1, 1, []byte{222, 32, 45, 1})
	if err != nil {
		t.Fatal(err)
	}
	img, err := virtualImage(raw)
	if err != nil || img.NRGBAAt(0, 0) != (color.NRGBA{222, 32, 45, 1}) {
		t.Fatal(img, err)
	}
}
