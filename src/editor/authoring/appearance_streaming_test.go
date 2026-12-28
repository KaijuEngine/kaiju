// Copyright (c) 2015-present Brent Farris. MIT License.

package authoring

import (
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
)

func TestPublicTextureOverrideCount(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/Cliff.material", `{
		"ContentID":"cliff",
		"Textures":[{"Label":"stone"},{"Label":"stone:vtTable"},{"Label":"stone:vtAtlas"}],
		"Program":{"VirtualTextures":[{"Slot":0,"Table":1,"Atlas":2}]}
	}`)
	d := open(t, root, "")
	e := entity{Mesh: "cube", Material: "cliff"}
	ok := args{"textures": []any{assets.TextureSquare}}
	if err := d.editAppearance(&e, ok); err != nil {
		t.Fatal(err)
	}
	bad := args{"textures": []any{assets.TextureSquare, assets.TextureSquare}}
	if err := d.editAppearance(&e, bad); err == nil || !strings.Contains(err.Error(), "exposes 1 texture") {
		t.Fatalf("private page table slot exposed to Stage authoring: %v", err)
	}
	if !slices.Equal(e.Textures, []string{assets.TextureSquare}) {
		t.Fatalf("failed edit changed overrides: %v", e.Textures)
	}
	if d.checkMotionSlot(&e, 0) != nil || d.checkMotionSlot(&e, 1) == nil {
		t.Fatal("motion outputs should only see the public texture slot")
	}
}
