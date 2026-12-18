package engine_entity_data_sprite

import (
	"testing"

	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

func TestSpriteRendererQuad(t *testing.T) {
	s := SpriteRendererEntityData{Texture: "texture", Opacity: .5, Tint: matrix.ColorWhite()}
	doc, err := s.Source(nil)
	if err != nil {
		t.Fatal(err)
	}
	texture := matrix.Vec2i{200, 100}
	q, err := s.Quad(doc, texture)
	if err != nil || q.Size != (matrix.Vec2{2, 1}) || q.Center != (matrix.Vec2{}) {
		t.Fatal(q, err)
	}
	s.Size = matrix.Vec2{4, 4}
	s.OverridePivot = true
	s.FlipX, s.FlipY = true, true
	q, err = s.Quad(doc, texture)
	if err != nil || q.Size != (matrix.Vec2{4, 4}) || q.Center != (matrix.Vec2{-2, 2}) {
		t.Fatal(q, err)
	}
	s.DrawMode = DrawModeFit
	q, err = s.Quad(doc, texture)
	if err != nil || q.Size != (matrix.Vec2{4, 2}) || q.Center != (matrix.Vec2{-2, 1}) {
		t.Fatal(q, err)
	}
	verts, ids := sprite.QuadData(q, s.Tint)
	if len(verts) != 4 || len(ids) != 6 {
		t.Fatal("missing quad")
	}
	for _, v := range verts {
		if v.UV0 != (matrix.Vec2{-v.Position[0] / 4, v.Position[1] / 2}) || v.Color != s.Tint {
			t.Fatalf("unexpected flipped vertex %+v", v)
		}
	}
	s.Size[0] = -1
	if _, err = s.Quad(doc, texture); err == nil {
		t.Fatal("accepted negative size")
	}
	s.Sprite = "other"
	if _, err = s.Source(nil); err == nil {
		t.Fatal("accepted ambiguous sprite")
	}
}
