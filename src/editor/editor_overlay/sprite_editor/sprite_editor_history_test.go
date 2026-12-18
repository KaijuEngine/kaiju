package sprite_editor

import (
	"testing"

	"kaijuengine.com/rendering/textures"
)

func TestSpriteEditorHistoryUndoRedo(t *testing.T) {
	var h spriteEditorHistory
	s0 := spriteEditorSnapshot{
		label:          "Add sprite",
		meta:           &textures.TextureMeta{IsSprite: true},
		selectedSprite: -1,
		multiSelected:  map[int]bool{},
	}
	h.Push(s0)

	s1 := spriteEditorSnapshot{
		label: "Delete sprite",
		meta: &textures.TextureMeta{
			IsSprite: true,
			Sprites:  []textures.SpriteRect{{Key: "a", Name: "a", X: 1, Y: 2, Width: 10, Height: 10}},
		},
		selectedSprite: 0,
		multiSelected:  map[int]bool{0: true},
	}
	h.Push(s1)

	cur := spriteEditorSnapshot{
		meta:           &textures.TextureMeta{IsSprite: true},
		selectedSprite: -1,
		multiSelected:  map[int]bool{},
	}

	prev, ok := h.Undo(cur)
	if !ok || len(prev.meta.Sprites) != 1 || prev.selectedSprite != 0 || prev.label != "Delete sprite" {
		t.Fatalf("unexpected first undo: ok=%v snap=%+v", ok, prev)
	}
	prev2, ok := h.Undo(prev)
	if !ok || len(prev2.meta.Sprites) != 0 || prev2.selectedSprite != -1 || prev2.label != "Add sprite" {
		t.Fatalf("unexpected second undo: ok=%v snap=%+v", ok, prev2)
	}
	if _, ok := h.Undo(prev2); ok {
		t.Fatalf("expected empty undo stack")
	}

	next, ok := h.Redo(prev2)
	if !ok || len(next.meta.Sprites) != 1 || next.selectedSprite != 0 {
		t.Fatalf("unexpected first redo: ok=%v snap=%+v", ok, next)
	}
	next2, ok := h.Redo(next)
	if !ok || len(next2.meta.Sprites) != 0 {
		t.Fatalf("unexpected second redo: ok=%v snap=%+v", ok, next2)
	}
}
