package vfx

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Check the schema shipped to authoring tools against the actual compiler.
// JSON Schema validation itself is deliberately not a runtime dependency.
func TestSchema(t *testing.T) {
	data := Schema()
	data[0] = '!'
	var doc struct {
		Defs map[string]struct {
			MaxItems   int
			Properties map[string]struct {
				MaxItems int
				Maximum  float64
				Enum     []string
				AnyOf    []struct{ Enum []string }
			}
		} `json:"$defs"`
		Properties map[string]struct {
			Const         int
			MaxItems      int
			MaxProperties int
		}
		Examples []json.RawMessage
	}
	if err := json.Unmarshal(Schema(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Examples) == 0 {
		t.Fatal("missing example effects")
	}
	for i, example := range doc.Examples {
		if _, err := Parse(example); err != nil {
			t.Errorf("example %d: %v", i, err)
		}
	}
	check := func(value any, properties []string, extra ...string) {
		t.Helper()
		typ := reflect.TypeOf(value)
		want := extra
		for f := range typ.Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			want = append(want, name)
		}
		slices.Sort(want)
		if !slices.Equal(properties, want) {
			t.Errorf("%s properties %v, want %v", typ, properties, want)
		}
	}
	check(Effect{}, slices.Sorted(maps.Keys(doc.Properties)), "$schema", "recipes")
	check(Layer{}, slices.Sorted(maps.Keys(doc.Defs["layer"].Properties)), "recipe")
	for name, value := range map[string]any{
		"emission": Emission{}, "burst": Burst{}, "motion": Motion{},
		"appearance": Appearance{}, "flipbook": Flipbook{}, "cinematic": Cinematic{},
		"curveKey":  CurveKey{},
		"collision": Collision{}, "event": Event{},
		"parameter": Parameter{}, "binding": Binding{},
	} {
		check(value, slices.Sorted(maps.Keys(doc.Defs[name].Properties)))
	}
	layer := doc.Defs["layer"].Properties
	priorities := layer["qualityPriority"].Enum
	if !slices.Equal(priorities, []string{"background", "normal", "high", "critical", ""}) {
		t.Fatalf("unexpected quality priorities %q", priorities)
	}
	for _, priority := range priorities {
		data := []byte(`{"version":1,"name":"Wind","layers":[{"name":"Dust","recipe":"builtin/smoke","qualityPriority":"` + priority + `"}]}`)
		report, err := Validate(data)
		if err != nil {
			t.Fatal(err)
		}
		if priority == "" {
			priority = "normal"
		}
		if got := report.Layers[0].QualityPriority; got != priority {
			t.Errorf("recipe priority %q, want %q", got, priority)
		}
	}
	bad := fixture()
	bad.Layers[0].QualityPriority = "unknown"
	if _, err := Compile(bad); err == nil || !strings.Contains(err.Error(), "qualityPriority") {
		t.Fatalf("unknown priority should yield a field error, got %v", err)
	}
	if doc.Properties["version"].Const != Version || doc.Properties["layers"].MaxItems != maxLayers ||
		doc.Properties["parameters"].MaxItems != MaxParameters || layer["bindings"].MaxItems != MaxBindings ||
		doc.Properties["recipes"].MaxProperties != maxLayers || doc.Properties["markers"].MaxProperties != maxMarkers ||
		layer["capacity"].Maximum != MaxParticles || layer["rate"].Maximum != MaxParticles ||
		layer["ratePerUnit"].Maximum != MaxParticles || layer["inheritVelocity"].Maximum != 1 ||
		layer["events"].MaxItems != maxEventRules || layer["eventBudget"].Maximum != MaxParticles ||
		doc.Defs["event"].Properties["count"].Maximum != MaxParticles ||
		doc.Defs["emission"].Properties["path"].MaxItems != MaxPathPoints ||
		doc.Defs["emission"].Properties["triangles"].MaxItems != 3*MaxSurfaceTriangles ||
		doc.Defs["motion"].Properties["points"].MaxItems != MaxMotionPoints ||
		doc.Defs["curveKeys"].MaxItems != samples ||
		doc.Defs["burst"].Properties["count"].Maximum != MaxParticles ||
		layer["motion"].MaxItems != maxMotionOps || doc.Defs["emission"].Properties["bursts"].MaxItems != maxBursts {
		t.Error("schema limits differ from compiler")
	}
	for _, field := range []string{"size", "color", "opacity"} {
		if doc.Defs["appearance"].Properties[field].MaxItems != samples {
			t.Errorf("wrong curve limit for %s", field)
		}
	}
	var recipes int
	for _, option := range layer["recipe"].AnyOf {
		for _, id := range option.Enum {
			recipes++
			if _, ok := builtinRecipe(id); !ok {
				t.Errorf("unknown recipe %q", id)
			}
		}
	}
	if recipes != len(Recipes()) {
		t.Error("schema recipe count differs from compiler")
	}
	var textures []string
	for _, option := range doc.Defs["appearance"].Properties["texture"].AnyOf {
		textures = append(textures, option.Enum...)
	}
	for _, info := range BuiltinTextures() {
		if !slices.Contains(textures, info.ID) {
			t.Errorf("schema missing built-in texture %q", info.ID)
		}
	}
	if len(textures) != len(BuiltinTextures()) {
		t.Error("schema texture count differs from compiler")
	}
	shapes := doc.Defs["appearance"].Properties["shape"].Enum
	if len(shapes) != lightShape+1 {
		t.Error("schema shape count differs from renderer")
	}
	for _, shape := range shapes {
		e := fixture()
		e.Layers[0].Appearance.Shape = shape
		e.Layers[0].Appearance.Texture = "atlas"
		if shape == "beam" {
			e.Layers[0].Appearance.Target[0] = 3
		}
		if shape == "light" {
			e.Layers[0].Appearance.Texture = ""
			e.Layers[0].Capacity = 1
		}
		mustCompile(t, e)
	}
}
