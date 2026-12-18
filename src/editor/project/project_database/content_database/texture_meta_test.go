package content_database

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/textures"
)

func TestTextureMetaManifestRoundTripAndDebugIndex(t *testing.T) {
	fs, _ := newConfigFS(t)
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	img.SetNRGBA(4, 4, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	texPath := pfs.ContentFolder + "/hero.png"
	if err := fs.WriteFile(texPath, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	cache := New()
	if err := cache.Build(fs); err != nil {
		t.Fatal(err)
	}
	list := cache.List()
	if len(list) != 1 {
		t.Fatalf("expected 1 content entry, got %d", len(list))
	}
	id := list[0].Id()
	meta := &textures.TextureMeta{
		IsSprite:      true,
		PixelsPerUnit: 64,
		NineSlice:     &textures.NineSlice{Left: 4, Top: 5, Right: 6, Bottom: 7},
		Sprites: []textures.SpriteRect{
			{Key: "idle_0", Name: "Idle 0", X: 0, Y: 0, Width: 16, Height: 16},
			{Key: "idle_1", Name: "Idle 1", X: 16, Y: 0, Width: 16, Height: 16},
		},
		Animations: []textures.SpriteAnimation{
			{Name: "idle", FPS: 8, Loop: "loop", Frames: []textures.SpriteAnimationFrame{{SpriteKey: "idle_0"}, {SpriteKey: "idle_1"}}},
		},
	}
	if err := cache.SetTextureMeta(fs, id, meta); err != nil {
		t.Fatalf("SetTextureMeta failed: %v", err)
	}

	// Reload from disk manifest and verify round-trip.
	reloaded, err := ReadSources(fs)
	if err != nil {
		t.Fatalf("ReadSources failed: %v", err)
	}
	cc, err := reloaded.Read(id)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if cc.Config.Texture == nil || !cc.Config.Texture.IsSprite || len(cc.Config.Texture.Sprites) != 2 || len(cc.Config.Texture.Animations) != 1 {
		t.Fatalf("reloaded texture meta mismatch: %+v", cc.Config.Texture)
	}
	if cc.Config.Texture.NineSlice == nil || cc.Config.Texture.NineSlice.Left != 4 || cc.Config.Texture.NineSlice.Bottom != 7 {
		t.Fatalf("reloaded nine-slice mismatch: %+v", cc.Config.Texture.NineSlice)
	}

	// Verify WriteDebugIndex emits #texturemeta/<id>.
	if err := reloaded.WriteDebugIndex(fs, "entryPointStage", ""); err != nil {
		t.Fatalf("WriteDebugIndex failed: %v", err)
	}
	pathsRaw, err := fs.ReadFile(pfs.DebugFolder + "/paths.json")
	if err != nil {
		t.Fatalf("read paths.json: %v", err)
	}
	if !bytes.Contains(pathsRaw, []byte("#texturemeta/"+id)) {
		t.Fatalf("expected #texturemeta/%s in paths.json", id)
	}
}

func TestTextureDataSniffsMismatchedExtension(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	img.SetNRGBA(2, 2, color.NRGBA{R: 120, G: 200, B: 80, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	out, err := textureData(".jpg", buf.Bytes())
	if err != nil {
		t.Fatalf("expected PNG bytes with .jpg extension to succeed, got: %v", err)
	}
	if _, err := png.DecodeConfig(bytes.NewReader(out)); err != nil {
		t.Fatalf("expected valid PNG output, got: %v", err)
	}
	if err := validateImport("Content/sprite.jpg", buf.Bytes()); err != nil {
		t.Fatalf("validateImport rejected PNG bytes with .jpg extension: %v", err)
	}
}
