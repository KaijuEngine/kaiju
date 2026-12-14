package component_schema

import (
	"encoding/json"
	"testing"
)

func TestPortableSchemaRoundTrip(t *testing.T) {
	// No Go binding or editor is needed to describe a script.
	const input = `{"id":"movement","name":"Movement","version":1,"language":"lua","fields":[{"name":"enabled","type":"bool","default":false},{"name":"axis","type":"vec3","default":[0,1,0]},{"name":"mask","type":"uint","default":18446744073709551615},{"name":"mode","type":"int","default":0,"enum":{"Idle":0,"Run":1}},{"name":"target","type":"entity"},{"name":"icon","type":"content","contentType":"Texture","hidden":true}]}`
	var c Component
	if err := json.Unmarshal([]byte(input), &c); err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if target, ok := c.Field("target"); !ok || target.Kind != Entity || target.Default != nil {
		t.Fatalf("target = %+v, found %t", target, ok)
	}
	if _, ok := c.Field("removed"); ok {
		t.Fatal("found a field that was never declared")
	}
	got, err := json.Marshal(c)
	if err != nil || string(got) != input {
		t.Fatalf("round trip = %s, %v", got, err)
	}
}

func TestInvalidMetadata(t *testing.T) {
	c := Component{ID: "test", Name: "Test", Version: 1, Language: "go"}
	f := Field{Name: "speed", Kind: Float}
	c.Fields = []Field{f, f}
	if c.Validate() == nil || (Component{}).Validate() == nil {
		t.Fatal("accepted duplicate fields or missing identity")
	}
	for _, field := range []Field{
		{Kind: Bool},
		{Name: "Speed", Kind: "unknown"},
		{Name: "Texture", Kind: Content},
		{Name: "Name", Kind: String, ContentType: "Mesh"},
		{Name: "Enabled", Kind: Bool, Default: []byte("null")},
		{Name: "Speed", Kind: Float, Default: []byte(`"fast"`)},
		{Name: "Count", Kind: Uint, Default: []byte("-1")},
		{Name: "Mode", Kind: Int, Enum: map[string]json.RawMessage{"On": []byte("1.5")}},
		{Name: "Mode", Kind: String, Options: []string{"a"}, OptionsSource: "source"},
		{Name: "Axis", Kind: Vec3, Default: []byte("[1,2]")},
		{Name: "Tint", Kind: Color, Default: []byte("[0,0,null,1]")},
		{Name: "Label", Kind: String, Min: []byte("1")},
		{Name: "Mask", Kind: Uint, Min: []byte("18446744073709551615"), Max: []byte("18446744073709551614")},
	} {
		c.Fields = []Field{field}
		if err := c.Validate(); err == nil {
			t.Errorf("accepted invalid metadata: %+v", field)
		}
	}
}
