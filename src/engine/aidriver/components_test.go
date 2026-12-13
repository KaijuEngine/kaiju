package aidriver

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/automation/components"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/platform/windowing"
)

func TestGameComponentInspection(t *testing.T) {
	// No main loop is running. Metadata queries must work without a frame.
	s := NewSession(&engine.Host{Window: &windowing.Window{}})
	if slices.Contains(s.Capabilities, components.Capability) != build.Debug {
		t.Fatalf("unexpected capabilities %v", s.Capabilities)
	}
	handler := s.Handler()
	ctx := t.Context()
	if !build.Debug {
		if len(s.Help("components.")) != 0 {
			t.Fatal("release session advertised component inspection")
		}
		if _, err := handler(ctx, "inspect", json.RawMessage(`{"query":"components.list"}`)); err == nil {
			t.Fatal("release session allowed component inspection")
		}
		return
	}

	id := tween.BindingKey()
	req, _ := json.Marshal(session.Args{"query": "components.describe", "params": session.Args{"id": id}})
	res, err := handler(ctx, "inspect", req)
	if err != nil {
		t.Fatal(err)
	}
	schema, ok := res.Data.(session.Args)["result"].(component_schema.Component)
	if !ok || schema.ID != id || schema.Language != "go" {
		t.Fatalf("unexpected schema %v", res.Data)
	}
	script := `
		assert(kaiju.supports("components"))
		local matches = kaiju.components.list{query="TweenTransformEntityData"}
		assert(#matches == 1 and matches[1].id == kaiju.params().id)
		local schema = kaiju.components.describe{id=matches[1].id}
		for _,field in ipairs(schema.fields) do
			if field.name == "Easing" then
				assert(field.type == "int" and field.enum == nil)
				return schema.id
			end
		end
		error("missing Easing field")
	`
	args, _ := json.Marshal(session.Args{"script": script, "params": session.Args{"id": id}})
	lua, err := handler(ctx, "execute", args)
	if err != nil {
		t.Fatal(err)
	}
	if lua.Data.(session.Args)["value"] != id {
		t.Fatalf("unexpected component %v", lua.Data)
	}
	if _, err := handler(ctx, "inspect", json.RawMessage(`{"query":"components.describe","id":"missing"}`)); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected unknown component error, got %v", err)
	}
}

func TestGameInvalidComponentRegistry(t *testing.T) {
	if !build.Debug {
		t.Skip("requires the debug game registry")
	}
	prev := engine.DebugEntityDataRegistry
	engine.DebugEntityDataRegistry = map[string]engine.EntityData{"broken.Component": nil}
	t.Cleanup(func() { engine.DebugEntityDataRegistry = prev })

	handler := NewSession(&engine.Host{Window: &windowing.Window{}}).Handler()
	_, err := handler(t.Context(), "inspect", json.RawMessage(`{"query":"components.list"}`))
	if err == nil || !strings.Contains(err.Error(), "broken.Component") {
		t.Fatalf("expected a registration diagnostic, got %v", err)
	}
}
