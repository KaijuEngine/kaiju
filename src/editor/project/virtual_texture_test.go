package project

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestVirtualTextureReleaseArchive(t *testing.T) {
	p := guidProject(t)
	root := p.FileSystem()
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	p.Settings.EntryPointStage = "main"
	guidAsset(t, p, "Stage", "main", `{"Id":"main"}`, "")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 187, 69))); err != nil {
		t.Fatal(err)
	}
	const id = "stone"
	path := guidAsset(t, p, "Texture", id, b.String(), "")
	guidAsset(t, p, "Texture", "unused", b.String(), "")
	const tiled = "Ridge.1001.png"
	addTile := func(name string, width int, c color.NRGBA) {
		img := image.NewNRGBA(image.Rect(0, 0, width, 64))
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		b.Reset()
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		guidAsset(t, p, "Texture", name, b.String(), "")
	}
	red, green := color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}
	addTile(tiled, 512, red)
	addTile("Ridge.1013.png", 64, green)
	if _, err := p.cacheDatabase.SetVirtualTexture(t.Context(), root, tiled, "udim-linear"); err != nil {
		t.Fatal(err)
	}
	if err := p.cacheDatabase.SetAlwaysPackage(root, []string{id, tiled}, true); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{id, "unused"} {
		if _, err := p.cacheDatabase.SetVirtualTexture(t.Context(), root, key, "srgb"); err != nil {
			t.Fatal(err)
		}
	}
	for _, web := range []bool{false, true} {
		out := filepath.Join(root.Name(), "build", "svt.dat")
		if err := p.packageTarget(nil, nil, out, archiveTarget{web: web}); err != nil {
			t.Fatal(err)
		}
		archive, err := assets.NewArchiveDatabase(out, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, alias := range []string{id, path, strings.TrimPrefix(path, "Content/")} {
			product, err := vt.OpenAsset(archive, vt.AssetKey(alias))
			if err != nil || product.Width != 187 || product.Height != 69 || product.Encoding != vt.SRGB {
				t.Fatal(alias, product, err)
			}
			if !archive.Exists(alias) {
				t.Fatal("missing fallback", alias)
			}
		}
		if archive.Exists(vt.AssetKey("unused")) {
			t.Fatal("unused virtual product was packed")
		}
		set, err := vt.OpenAsset(archive, vt.AssetKey(tiled))
		if err != nil || set.Width != 1536 || set.Height != 128 || set.Encoding != vt.Linear || !archive.Exists(tiled) {
			t.Fatal(set, err)
		}
		img, err := set.Fallback(1024)
		if err != nil || img.Bounds() != image.Rect(0, 0, 768, 64) {
			t.Fatal("merged fallback size", err)
		}
		if img.NRGBAAt(128, 48) != red || img.NRGBAAt(640, 16) != green || img.NRGBAAt(384, 48).A != 0 {
			t.Fatal("fallback lost tile orientation or sparse gap")
		}
		archive.Close()
	}
}
