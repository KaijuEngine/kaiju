package engine_entity_data_sprite

import (
	"testing"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/registry/shader_data_registry"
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
