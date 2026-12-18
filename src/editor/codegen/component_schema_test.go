package codegen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

func TestComponentSchemaFromGo(t *testing.T) {
	type Mode int8
	type Example struct {
		private   int
		Mode      Mode         `clamp:"1,0,3" default:"2" tip:"Movement mode"`
		Speed     matrix.Float `clamp:"-5,5"`
		Mask      uint64       `default:"0xffffffffffffffff"`
		Enabled   bool         `default:"false"`
		Name      string       `default:"" options:"a,b"`
		Animation string       `options:"animations"`
		Anchor    matrix.Vec2  `default:"0,0.5"`
		Axis      matrix.Vec3  `default:"0, 1,0"`
		UV        matrix.Vec4
		Tint      matrix.Color `default:"1,0,0,1"`
		Target    engine.EntityId
		Texture   content_id.Texture `visible:"false"`
		Data      map[string]int
	}
	g := GeneratedTypeFromValue("test.Example", Example{})
	g.FieldGens[1].EnumValues = map[string]any{"Run": int64(2)}
	got, err := g.ComponentSchema()
	if err != nil {
		t.Fatal(err)
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	want := component_schema.Component{
		ID: "test.Example", Name: "Example", Version: 1, Language: "go",
		Fields: []component_schema.Field{
			{Name: "Mode", Kind: component_schema.Int, Default: []byte("2"), Min: []byte("0"), Max: []byte("3"), Tip: "Movement mode", Enum: map[string]json.RawMessage{"Run": []byte("2")}},
			{Name: "Speed", Kind: component_schema.Float, Min: []byte("-5"), Max: []byte("5")},
			{Name: "Mask", Kind: component_schema.Uint, Default: []byte("18446744073709551615")},
			{Name: "Enabled", Kind: component_schema.Bool, Default: []byte("false")},
			{Name: "Name", Kind: component_schema.String, Default: []byte(`""`), Options: []string{"a", "b"}},
			{Name: "Animation", Kind: component_schema.String, OptionsSource: "animations"},
			{Name: "Anchor", Kind: component_schema.Vec2, Default: []byte("[0,0.5]")},
			{Name: "Axis", Kind: component_schema.Vec3, Default: []byte("[0,1,0]")},
			{Name: "UV", Kind: component_schema.Vec4},
			{Name: "Tint", Kind: component_schema.Color, Default: []byte("[1,0,0,1]")},
			{Name: "Target", Kind: component_schema.Entity},
			{Name: "Texture", Kind: component_schema.Content, ContentType: "Texture", Hidden: true},
			{Name: "Data", Kind: component_schema.Opaque},
		},
	}
	if !reflect.DeepEqual(got, want) {
		raw, _ := json.Marshal(got)
		expected, _ := json.Marshal(want)
		t.Fatalf("got %s\nwant %s", raw, expected)
	}
}

func TestComponentSchemaFromDiscoveredBindings(t *testing.T) {
	base, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	root, err := src.OpenRoot("engine_entity_data")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	gens, err := Walk(src, root, "kaijuengine.com")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, g := range gens {
		c, err := g.ComponentSchema()
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
		if c.Name == "CameraEntityData" {
			found = true
			fov, _ := c.Field("FOV")
			if string(fov.Default) != "60" || string(fov.Min) != "45" || string(fov.Max) != "120" {
				t.Errorf("camera clamp = %+v", fov)
			}
			mode, _ := c.Field("Type")
			if mode.Kind != component_schema.Int || string(mode.Enum["CameraTypeOrthographic"]) != "1" {
				t.Errorf("camera enum = %+v", mode)
			}
			fit, _ := c.Field("FitMode")
			if fit.Kind != component_schema.Int || string(fit.Enum["FitLetterbox"]) != "5" {
				t.Errorf("camera fit enum = %+v", fit)
			}
		}
	}
	if !found {
		t.Fatal("camera component missing")
	}
}

func TestComponentSchemaReportsInvalidTagsWithoutDroppingFields(t *testing.T) {
	type Example struct {
		Count  int8         `default:"128"`
		Axis   matrix.Vec3  `default:"0,1"`
		Speed  matrix.Float `clamp:"3,2" default:"1"`
		Active bool         `clamp:"0,1"`
	}
	g := GeneratedType{RegisterKey: "test.Example", Fields: reflect.VisibleFields(reflect.TypeFor[Example]())}
	got, err := g.ComponentSchema()
	if err == nil || len(got.Fields) != len(g.Fields) {
		t.Fatalf("wanted partial schema with diagnostics, got %+v, %v", got, err)
	}
	for _, field := range g.Fields {
		if !strings.Contains(err.Error(), "test.Example."+field.Name) {
			t.Errorf("missing diagnostic for %s in %v", field.Name, err)
		}
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("partial schema: %v", err)
	}
	if speed, _ := got.Field("Speed"); speed.Min != nil || speed.Max != nil || string(speed.Default) != "1" {
		t.Errorf("valid default should survive invalid clamp: %+v", speed)
	}
}
