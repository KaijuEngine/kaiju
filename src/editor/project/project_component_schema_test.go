package project

import (
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	"kaijuengine.com/engine_entity_data/engine_entity_data_motion"
)

func TestComponentSchemasSnapshot(t *testing.T) {
	type Movement struct {
		Speed int `default:"12"`
	}
	game := codegen.GeneratedTypeFromValue("game.Movement", Movement{})
	light := walkedLightEntityData(t)
	p := Project{entityData: []codegen.GeneratedType{game, light}}
	p.ensureBuiltInEntityDataBindings()
	all, err := p.ComponentSchemas()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(p.entityData) || p.entityData[0].RegisterKey != game.RegisterKey {
		t.Fatal("schema query lost bindings or reordered the discovery snapshot")
	}
	for i, schema := range all {
		if i > 0 && all[i-1].ID >= schema.ID {
			t.Fatalf("schemas out of order: %s, %s", all[i-1].ID, schema.ID)
		}
		one, err := p.ComponentSchema(schema.ID)
		if err != nil || !reflect.DeepEqual(one, schema) {
			t.Fatalf("inconsistent lookup for %s: %v", schema.ID, err)
		}
	}
	effect, err := p.ComponentSchema(engine_entity_data_effect.BindingKey())
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := effect.Field("Id"); !ok || id.Kind != component_schema.Content || !id.Hidden || id.ContentType != "Effect" {
		t.Fatalf("hidden effect reference = %+v", id)
	}
	motion, err := p.ComponentSchema(engine_entity_data_motion.BindingKey())
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := motion.Field("Id"); !ok || id.Kind != component_schema.Content || id.Hidden || id.ContentType != "Motion" {
		t.Fatalf("Motion asset selector = %+v", id)
	}
	one, err := p.ComponentSchema(game.RegisterKey)
	if err != nil {
		t.Fatal(err)
	}
	one.Fields[0].Default[0] = '9'
	one.Fields[0].Name = "Changed"
	again, err := p.ComponentSchema(game.RegisterKey)
	if err != nil || again.Fields[0].Name != "Speed" || string(again.Fields[0].Default) != "12" {
		t.Fatalf("caller mutated project metadata: %+v, %v", again, err)
	}
}

func TestComponentSchemaErrors(t *testing.T) {
	game := codegen.GeneratedTypeFromValue("game.Movement", struct{ Speed int }{})
	invalid := codegen.GeneratedTypeFromValue("game.Bad", struct {
		Speed int `default:"fast"`
	}{})
	for _, tc := range []struct {
		other codegen.GeneratedType
		want  string
	}{
		{game, "duplicate"},
		{invalid, "Speed"},
	} {
		p := Project{entityData: []codegen.GeneratedType{game, tc.other}}
		if schemas, err := p.ComponentSchemas(); schemas != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("catalog with %s: %+v, %v", tc.other.RegisterKey, schemas, err)
		}
		if _, err := p.ComponentSchema(tc.other.RegisterKey); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("lookup for %s: %v", tc.other.RegisterKey, err)
		}
		if _, err := p.ComponentSchema("game.Missing"); err == nil || !strings.Contains(err.Error(), "game.Missing") {
			t.Fatalf("missing component error = %v", err)
		}
		if tc.other.RegisterKey != game.RegisterKey {
			if _, err := p.ComponentSchema(game.RegisterKey); err != nil {
				t.Fatalf("unrelated error blocked valid component: %v", err)
			}
		}
	}
}

func TestCompareCompiledBindings(t *testing.T) {
	g := codegen.GeneratedTypeFromValue("motion.Spinner", struct {
		Speed int `default:"90"`
	}{})
	bindings := []codegen.GeneratedType{g}
	got, err := g.ComponentSchema()
	if err != nil {
		t.Fatal(err)
	}
	g.FieldGens[0].EnumValues = map[string]any{"Fast": 90}
	if err := compareCompiledBindings(bindings, []component_schema.Component{got}); err != nil {
		t.Fatal(err)
	}
	extra := got
	extra.ID = "motion.Extra"
	for _, tc := range []struct {
		registry []component_schema.Component
		want     string
	}{
		{nil, "array"},
		{[]component_schema.Component{got, got}, "duplicate"},
		{[]component_schema.Component{got, extra}, extra.ID},
		{[]component_schema.Component{}, g.RegisterKey},
	} {
		if err := compareCompiledBindings(bindings, tc.registry); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("registry = %+v, want error containing %q, got %v", tc.registry, tc.want, err)
		}
	}
	got.Fields[0].Default = []byte("45")
	if err := compareCompiledBindings(bindings, []component_schema.Component{got}); err == nil || !strings.Contains(err.Error(), "Speed") {
		t.Fatalf("changed field metadata was missed: %v", err)
	}
}
