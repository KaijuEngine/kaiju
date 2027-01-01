package sprite_editor

import (
	"os"
	"strings"
	"testing"

	"kaijuengine.com/localization"
	"kaijuengine.com/rendering/textures"
)

func TestSpriteDiagnosticsKeepAssetNames(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("es-MX"); err != nil {
		t.Fatal(err)
	}
	const key = "Animación {name} 50%"
	for _, meta := range []textures.TextureMeta{
		{Sprites: []textures.SpriteRect{{Key: key, Width: -1, Height: 15}}},
		{Sprites: []textures.SpriteRect{{Key: key, Width: 1, Height: 1, NineSlice: &textures.NineSlice{Left: -1}}}},
		{Animations: []textures.SpriteAnimation{{Name: key, FPS: -1}}},
		{Animations: []textures.SpriteAnimation{{Name: key, Loop: "unknown"}}},
	} {
		err := meta.Validate()
		if err == nil {
			t.Fatalf("expected validation error for %+v", meta)
		}
		got := spriteDiagnostic(m, err)
		if !strings.Contains(got, key) || strings.Contains(got, "[editor.") || got == spriteDiagnostic(nil, err) {
			t.Fatalf("unexpected translation for %v: %q", err, got)
		}
	}
}
