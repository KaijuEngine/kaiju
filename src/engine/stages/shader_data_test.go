package stages

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func TestResolveTexturesInheritsTrailingMaps(t *testing.T) {
	mat := &rendering.Material{Textures: []*rendering.Texture{{}, {}, {}, {}}}
	diffuse := &rendering.Texture{}
	got := ResolveTextures(mat, []*rendering.Texture{diffuse})
	if len(got) != 4 || got[0] != diffuse || !slices.Equal(got[1:], mat.Textures[1:]) || mat.Textures[0] == diffuse {
		t.Fatal("diffuse override must retain the remaining maps and leave the material unchanged")
	}
}

func stagePropertyDraw(t *testing.T, optimized bool) *rendering.PropertyDrawInstance {
	t.Helper()
	s := rendering.ShaderData{
		Name: "custom", LayoutVersion: rendering.ShaderLayoutVersion, PropertyVersion: rendering.ShaderPropertyVersion,
		LayoutGroups: []rendering.ShaderLayoutGroup{{Type: "Vertex", Layouts: []rendering.ShaderLayout{
			{Location: 12, Source: "in", Type: "vec4", Binding: -1},
			{Location: 13, Source: "in", Type: "float", Binding: -1},
			{Location: 14, Source: "in", Type: "uint", Binding: -1},
		}}},
		Properties: []rendering.ShaderProperty{
			{ID: "loc12", Location: 12, Type: "vec4", Color: true, Label: "Tint", Active: true, Visible: true, Default: []float64{1, 1, 1, 1}},
			{ID: "loc13", Location: 13, Type: "float", Label: "Intensity", Active: true, Visible: true, Default: []float64{1}},
			{ID: "loc14", Location: 14, Type: "uint", Label: "Hidden", Active: true, Default: []float64{3}},
		},
	}
	if err := s.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	if optimized {
		s.LayoutGroups[0].Layouts = s.LayoutGroups[0].Layouts[1:]
		s.Properties[0].Active = false
		s.Properties[1].Label = "Brightness"
		slices.Reverse(s.Properties)
	}
	draw, err := rendering.NewPropertyDrawInstance(s.Compile())
	if err != nil {
		t.Fatal(err)
	}
	return draw
}

func TestPropertyStageRoundTrip(t *testing.T) {
	original := stagePropertyDraw(t, false)
	color := matrix.Color{0.1, 0.5, 1, 0.25}
	for id, value := range map[string]any{"loc12": color, "loc13": 1.5, "loc14": uint32(4294967295)} {
		if err := original.SetProperty(id, value); err != nil {
			t.Fatal(err)
		}
	}
	fields := DescribeShaderData(original)
	for _, f := range fields {
		if f.Index != -1 {
			t.Fatalf("unexpected Go field index: %v", f)
		}
	}
	stage := Stage{Entities: []EntityDescription{{Id: "entity", ShaderData: fields}}}
	raw, err := json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	var minimized StageJson
	if err := json.Unmarshal(raw, &minimized); err != nil {
		t.Fatal(err)
	}
	stage.FromMinimized(minimized)
	optimized := stagePropertyDraw(t, true)
	if err := ApplyShaderData(optimized, stage.Entities[0].ShaderData); err != nil {
		t.Fatal(err)
	}
	stage.Entities[0].ShaderData = DescribeShaderData(optimized)
	var archive bytes.Buffer
	if err := pod.NewEncoder(&archive).Encode(stage); err != nil {
		t.Fatal(err)
	}
	packed, err := ArchiveDeserializer(archive.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	restored := stagePropertyDraw(t, false)
	if err := ApplyShaderData(restored, packed.Entities[0].ShaderData); err != nil {
		t.Fatal(err)
	}
	if got := DescribeShaderData(restored); !reflect.DeepEqual(got, fields) {
		t.Fatalf("shader values changed after JSON, optimization and archive round trip: %+v", got)
	}
	if err := ApplyShaderData(restored, nil); err != nil {
		t.Fatal(err)
	}
	if c, _ := restored.Property("loc12"); c != matrix.ColorWhite() {
		t.Errorf("undo did not restore defaults: %v", c)
	}
	if c, _ := original.Property("loc12"); c != color {
		t.Errorf("restoring a second entity changed the original: %v", c)
	}
}

func TestBadPropertySnapshotDoesNotMutateDraw(t *testing.T) {
	draw := stagePropertyDraw(t, false)
	old := DescribeShaderData(draw)
	for _, invalid := range []EntityDescriptionShaderDataField{
		{Name: "loc13", Index: -1, Value: []any{1, 2}},
		{Name: "loc14", Index: -1, Value: -1},
		{Name: "unknown", Index: -1, Value: 1},
	} {
		err := ApplyShaderData(draw, []EntityDescriptionShaderDataField{
			{Name: "loc12", Index: -1, Value: matrix.ColorRed()}, invalid,
		})
		if err == nil || !reflect.DeepEqual(old, DescribeShaderData(draw)) {
			t.Fatalf("invalid update accepted or partially applied: %+v", invalid)
		}
	}
}

func TestDocumentParameterStageOverrides(t *testing.T) {
	data := rendering.ShaderData{
		Name: "material/test", LayoutVersion: rendering.ShaderLayoutVersion, PropertyVersion: rendering.ShaderPropertyVersion,
		LayoutGroups: []rendering.ShaderLayoutGroup{{Type: "Vertex", Layouts: []rendering.ShaderLayout{
			{Source: "in", Location: 12, Type: "float", Binding: -1},
			{Source: "in", Location: 13, Type: "vec3", Binding: -1},
		}}},
		Properties: []rendering.ShaderProperty{
			{ID: "power", Type: "float", Location: 12, Label: "Power", Parameter: true, Active: true, Default: []float64{0.5}},
			{ID: "coat.tint", Type: "vec3", Location: 13, Label: "Tint", Parameter: true, Active: true, Color: true, Default: []float64{1, 1, 1}},
		},
	}
	if err := data.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	root, err := rendering.NewPropertyDrawInstance(data.Compile())
	if err != nil {
		t.Fatal(err)
	}
	child := root.NewChild()
	if fields := DescribeShaderData(child); len(fields) != 0 {
		t.Fatalf("saved inherited defaults %v", fields)
	}
	if err := child.SetColor("coat.tint", matrix.ColorRed()); err != nil {
		t.Fatal(err)
	}
	fields := DescribeShaderData(child)
	if len(fields) != 1 || fields[0].Name != "coat.tint" {
		t.Fatalf("unexpected fields %v", fields)
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var restored []EntityDescriptionShaderDataField
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if err = root.SetFloat("power", 1); err != nil {
		t.Fatal(err)
	}
	if err = root.SetColor("coat.tint", matrix.ColorBlue()); err != nil {
		t.Fatal(err)
	}
	if err = ApplyShaderData(child, restored); err != nil {
		t.Fatal(err)
	}
	if v, _ := child.Property("power"); v != float32(1) || child.PropertyOverridden("power") {
		t.Fatal("inherited power became pinned")
	}
	if v, _ := child.Property("coat.tint"); v != matrix.ColorRed() {
		t.Fatalf("RGB color didn't round trip %v", v)
	}
	if err = ApplyShaderData(child, nil); err != nil {
		t.Fatal(err)
	}
	if v, _ := child.Property("coat.tint"); v != matrix.ColorBlue() || len(DescribeShaderData(child)) != 0 {
		t.Fatal("undo did not resume live inheritance")
	}
}

func TestLegacyShaderData(t *testing.T) {
	draw := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
	fields := DescribeShaderData(draw)
	if len(fields) != 1 || fields[0].Name != "Color" || fields[0].Index < 0 {
		t.Fatalf("unexpected fields: %+v", fields)
	}
	fields[0].Name = ""
	fields[0].Value = []any{1.0, 0.0, 0.0, 1.0}
	if err := ApplyShaderData(draw, fields); err != nil || draw.Color != matrix.ColorRed() {
		t.Fatalf("indexed color failed: %v %v", draw.Color, err)
	}
	fields[0].Index = -1
	if err := ApplyShaderData(draw, fields); err == nil {
		t.Fatal("invalid Go index accepted")
	}
	if err := ApplyShaderData(draw, []EntityDescriptionShaderDataField{
		{Name: "Color", Value: matrix.ColorWhite()}, fields[0],
	}); err == nil || draw.Color != matrix.ColorRed() {
		t.Fatal("invalid legacy snapshot partially changed a live draw")
	}
}
