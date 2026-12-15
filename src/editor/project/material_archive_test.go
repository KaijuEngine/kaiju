package project

import (
	"encoding/json"
	"os/exec"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/materialbuild"
)

// A cooked material has no standalone shader asset. Pack exactly the
// overridden fields into the stage, typed for the release POD reader.
func TestMaterialProgramArchive(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	doc := materials.New("Coat", materials.DomainUnlit)
	doc.Parameters = []materials.Parameter{
		{ID: "coat.tint", Type: materials.Color, Default: []matrix.Float{0, 0, 0}},
		{ID: "strength", Type: materials.Float, Default: []matrix.Float{0.5}},
	}
	doc.Nodes = []materials.Node{
		{ID: "tint", Op: "param", Ref: "coat.tint"},
		{ID: "power", Op: "param", Ref: "strength"},
		materials.Apply("result", "mul", "tint", "power"),
	}
	doc.Outputs["color"] = "result"
	data, err := materialbuild.Build(t.Context(), doc, materialbuild.Options{ID: "coat", IncludeDir: "../editor_embedded_content/editor_content/renderer/src"})
	if err != nil {
		t.Fatal(err)
	}
	material, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	reader := assets.NewMockDB(map[string][]byte{"coat": material})
	stage := stages.Stage{Entities: []stages.EntityDescription{{Id: "cube", Material: "coat", ShaderData: []stages.EntityDescriptionShaderDataField{
		{Name: "coat.tint", Index: -1, Value: matrix.ColorBlue()},
	}}}}
	raw, err := json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	packed, err := stageBindings{}.stageArchiveSerializer(reader, raw)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := stages.ArchiveDeserializer(packed)
	if err != nil {
		t.Fatal(err)
	}
	fields := decoded.Entities[0].ShaderData
	if len(fields) != 1 || fields[0].Name != "coat.tint" || fields[0].Value != matrix.ColorBlue() {
		t.Fatalf("invalid override after export %v", fields)
	}
}
