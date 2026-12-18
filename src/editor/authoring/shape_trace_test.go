package authoring

import (
	"testing"

	"kaijuengine.com/engine_entity_data/content_id"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

func TestShapeTraceTrimAndFlip(t *testing.T) {
	d, e := spriteFixture(t)
	opts := SliceOptions{Mode: "grid", Cell: matrix.Vec2i{4, 4}, Margin: matrix.Vec2i{1, 1}, Offset: matrix.Vec2i{1, 0}, Spacing: matrix.Vec2i{1, 0}, Trim: true, Threshold: 32}
	p, err := e.Preview(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Apply(p); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	doc := e.Document()
	// The 2 by 2 crop starts at (1,1) in a 4 by 4 region. Its missing
	// bottom-right pixel must become a transparent top-left after both flips.
	renderer := sprite.SpriteRendererEntityData{Sprite: content_id.Sprite(doc.ContentID), Region: doc.Regions[0].ID, Size: matrix.Vec2{8, 4}, OverridePivot: true, Pivot: matrix.Vec2{2, 2}, FlipX: true, FlipY: true, Tint: matrix.ColorWhite(), Opacity: 1}
	traced, err := TraceSpriteShape(d.Files, d.Cache, renderer, 128, 0)
	if err != nil {
		t.Fatal(err)
	}
	if traced.Islands != 1 || len(traced.Shape.Points) != 6 || traced.Shape.Contains(matrix.Vec2{-1, .5}, 0) || !traced.Shape.Contains(matrix.Vec2{1.5, -.5}, 0) {
		t.Fatal(traced)
	}
	renderer.Opacity = .2
	if _, err := TraceSpriteShape(d.Files, d.Cache, renderer, 128, 0); err == nil {
		t.Error("ignored sprite opacity")
	}
}
