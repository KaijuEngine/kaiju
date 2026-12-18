package content_database

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// Exercise a sheet and its source independently. A document carries an
// identity. An unambiguous PNG move can be recovered, but a replacement
// with different pixels and a different path needs an explicit relink.
func TestSpriteSourceRecovery(t *testing.T) {
	root, dir := newConfigFS(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	paint := func(name string, width int, tint uint8) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, width, 8))
		img.SetNRGBA(4, 4, color.NRGBA{R: tint, A: 255})
		var raw bytes.Buffer
		must(png.Encode(&raw, img))
		writeFile(t, dir, name, raw.Bytes())
		return raw.Bytes()
	}
	pixels := paint("Content/Panel.png", 16, 128)
	cache := New()
	must(cache.Build(root))
	tex, err := cache.Resolve("Panel.png")
	must(err)
	doc := v.SpriteDocument{
		Header:  v.Header{Kind: "sprite", ContentID: "speech", Version: v.DocumentVersion},
		Texture: tex.Id(), PixelsPerUnit: 8,
		Regions: []v.Region{{ID: "reply", Name: "Reply", Frame: v.Frame{Source: matrix.Vec4i{8, 0, 8, 8}, Size: matrix.Vec2i{8, 8}}, Borders: &v.Borders{Insets: [4]matrix.Float{1, 2, 3, 2}, Fill: true}}},
	}
	data, err := doc.RuntimeBytes(matrix.Vec2i{16, 8})
	must(err)
	sheet, err := CreateDocumentAtWithID(root, &cache, "Content/Panel.sprite", doc.ContentID, data)
	must(err)
	verify := func() {
		t.Helper()
		fresh := New()
		must(fresh.Build(root))
		current, err := fresh.Read(sheet.Id())
		must(err)
		got, err := fresh.SpriteRuntimeBytes(root, current)
		must(err)
		if !bytes.Equal(got, data) {
			t.Fatal("sheet, region or border changed during recovery")
		}
		raw, _, err := fresh.SpriteTexture(root, tex.Id())
		must(err)
		if !bytes.Equal(raw, pixels) {
			t.Fatal("stale texture after rebuild")
		}
	}
	verify()
	renamed, err := cache.Rename(tex.Id(), "Frame", root)
	must(err)
	must(root.MkdirAll("Content/UI", 0755))
	must(root.Rename(sheet.Path, "Content/UI/Prompt.sprite"))
	verify()
	const moved = "Content/UI/Frame.png"
	must(root.Rename(renamed.Path, moved))
	verify()
	must(root.Remove(moved))
	const restored = "Content/Replacement.png"
	pixels = paint(restored, 16, 192)
	fresh := New()
	must(fresh.Build(root))
	current, err := fresh.Read(sheet.Id())
	must(err)
	if _, err = fresh.SpriteRuntimeBytes(root, current); err == nil || !strings.Contains(err.Error(), "missing sprite texture") {
		t.Fatalf("expected missing texture, got %v", err)
	}
	replacement, err := fresh.Resolve(restored)
	must(err)
	must(fresh.Relink(root, tex.Id(), replacement.Id()))
	verify()
	paint(restored, 8, 192)
	must(fresh.Build(root))
	if _, err = fresh.SpriteRuntimeBytes(root, current); err == nil {
		t.Fatal("accepted a reimport that clips the reply region")
	}
	pixels = paint(restored, 16, 255)
	verify()
}
