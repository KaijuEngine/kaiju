package stage_workspace

import (
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/encoding/pod"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	material "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	skin "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/vfx"
)

func TestStagePropertyHelp(t *testing.T) {
	check := func(value any) {
		t.Helper()
		key := pod.QualifiedNameForLayout(value)
		g := codegen.GeneratedTypeFromValue(key, value)
		schema, err := g.ComponentSchema()
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range schema.Fields {
			if field.Hidden {
				continue
			}
			if field.Tip == "" && (!jointComponents[key] || jointFieldHelp[field.Name] == "") {
				t.Errorf("missing help for %s.%s", key, field.Name)
			}
		}
	}
	for _, joint := range physics.JointBindings() {
		check(joint)
	}
	check(physics.Box3DBodyEntityData{})
	check(light.LightEntityData{})
	check(camera.CameraEntityData{})
	check(audio.PlayMusicEntityData{})
	check(audio.PlaySoundEntityData{})
	check(tween.TweenTransformEntityData{})
	check(tween.TimelineEntityData{})
	check(skin.SkinAnimationEntityData{})
	check(material.MaterialResponse{})
	check(material.TerrainVT{})
	check(material.RVTVolume{})
	check(gameplay.StageReference{})
	for _, page := range stageViewPages(nil) {
		for _, row := range page.Rows {
			if row.Help == "" {
				t.Errorf("missing help for view action %s", row.Action)
			}
		}
	}
}

func TestStageComponentHelpUsesSchema(t *testing.T) {
	g := &entity_data_binding.EntityDataEntry{Name: "Custom"}
	field := component_schema.Field{Name: "Radius", Kind: component_schema.Float}
	if got := componentHelp(g, field); !strings.Contains(got, "Custom.Radius") {
		t.Fatalf("unrelated field inherited physics help: %q", got)
	}
	field.Tip = "Distance from the center."
	field.Min, field.Max = []byte("0"), []byte("10")
	if got := componentHelp(g, field); !strings.Contains(got, field.Tip) || !strings.Contains(got, "0 to 10") {
		t.Fatalf("missing field metadata: %q", got)
	}
	matField := component_schema.Field{Name: "Surface", Kind: component_schema.Content, ContentType: "Material"}
	if got := componentHelp(g, matField); !strings.Contains(got, "Right-click the field to open it in Material Studio.") {
		t.Fatalf("missing Material right-click help: %q", got)
	}
	meshField := component_schema.Field{Name: "Mesh", Kind: component_schema.Content, ContentType: "Mesh"}
	if got := componentHelp(g, meshField); strings.Contains(got, "Material Studio") || !strings.Contains(got, "Right-click the field to open it in the Content browser.") {
		t.Fatalf("unexpected Mesh right-click help: %q", got)
	}
	texField := component_schema.Field{Name: "Texture", Kind: component_schema.Content, ContentType: "Texture"}
	if got := componentHelp(g, texField); strings.Contains(got, "Content browser") || strings.Contains(got, "Material Studio") {
		t.Fatalf("unexpected right-click help on Texture field: %q", got)
	}
}

func TestStageEffectParameterHelp(t *testing.T) {
	p := vfx.Parameter{Name: "power", Type: "float", Max: 3}
	help := effectParameterHelp(p, []string{"Sparks rate", "Smoke size"})
	for _, want := range []string{"Sparks rate", "Smoke size", "0 to 3"} {
		if !strings.Contains(help, want) {
			t.Errorf("missing %s in %q", want, help)
		}
	}
}
