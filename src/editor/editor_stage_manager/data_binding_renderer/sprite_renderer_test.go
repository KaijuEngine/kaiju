package data_binding_renderer

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
)

func TestSpriteInspectorRenderMode(t *testing.T) {
	g := codegen.GeneratedTypeFromValue(sprite.BindingKey(), sprite.SpriteEntityData{})
	var entry entity_data_binding.EntityDataEntry
	if err := entry.LoadSaved(g, 1, map[string]any{"Width": 2.0}, false); err != nil {
		t.Fatal(err)
	}
	if cfg := readSpriteConfig(&entry); cfg.RenderMode != "transparent" || cfg.Width != 2 {
		t.Fatalf("legacy preview: %+v", cfg)
	}
	for _, f := range entry.Fields {
		if f.Name != "RenderMode" {
			continue
		}
		if f.Schema.Hidden || !slices.Equal(f.Schema.Options, []string{"opaque", "alpha-cutout", "transparent"}) {
			t.Fatalf("unexpected inspector field: %+v", f.Schema)
		}
		for _, mode := range f.Schema.Options {
			if err := entry.TrySetFieldByName(f.Name, mode); err != nil {
				t.Fatal(err)
			}
			if got := readSpriteConfig(&entry).RenderMode; got != mode {
				t.Fatalf("preview mode = %q, want %q", got, mode)
			}
		}
		return
	}
	t.Fatal("missing RenderMode")
}
