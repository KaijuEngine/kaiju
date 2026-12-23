package engine_entity_data_sprite

import (
	"testing"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestSpriteSurfaceFollowsEntityActivity(t *testing.T) {
	parent, e := engine.NewEntity(nil), engine.NewEntity(nil)
	e.SetParent(parent)
	ctrl := SpriteController{entity: weak.Make(e)}
	other := &shader_data_registry.ShaderDataUnlit{}
	e.StoreShaderData(other)
	first, next := &shader_data_registry.ShaderDataUnlit{}, &shader_data_registry.ShaderDataUnlit{}
	e.Deactivate()
	ctrl.setSurface(e, first)
	if first.IsInView() {
		t.Fatal("sprite was visible on an initially hidden entity")
	}
	e.Activate()
	if !first.IsInView() {
		t.Fatal("sprite stayed hidden after activation")
	}
	parent.Deactivate()
	ctrl.setSurface(e, next)
	if next.IsInView() || len(e.NamedData("ShaderData")) != 2 {
		t.Fatal("replacement ignored parent or retained the previous draw")
	}
	parent.Activate()
	if !next.IsInView() {
		t.Fatal("replacement stayed hidden after parent activation")
	}
	ctrl.Destroy(nil)
	if len(e.NamedData("ShaderData")) != 1 || e.ShaderData() != other {
		t.Fatal("destroy should remove only the sprite")
	}
}

func TestFrameGeometryAndOverrides(t *testing.T) {
	h := &engine.Host{}
	h.SetPixelsPerUnit(32)
	s := SpriteController{host: weak.Make(h), texture: &rendering.Texture{}}
	a := textures.SpriteRect{Width: 32, Height: 32}
	b := textures.SpriteRect{Width: 48, Height: 32}
	ga, gb := s.frameGeometry(&a, "idle"), s.frameGeometry(&b, "attack")
	if ga.width != 1 || gb.width != 1.5 || ga.height != 1 || ga == gb {
		t.Fatal(ga, gb)
	}
	s.config.Width = 2
	if s.frameGeometry(&a, "idle") != s.frameGeometry(&b, "attack") {
		t.Fatal("identical geometry should reuse the drawing")
	}
	b.Pivot = &[2]float32{.25, 1}
	if s.frameGeometry(&a, "idle") == s.frameGeometry(&b, "attack") {
		t.Fatal("pivot was ignored")
	}
	s.meta = &textures.TextureMeta{PixelsPerUnit: 64}
	if g := s.frameGeometry(&b, "attack"); g.height != .5 || g.width != 2 || g.pivot != *b.Pivot {
		t.Fatal(g)
	}
}
