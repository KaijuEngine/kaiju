package stage_workspace

import (
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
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
	"kaijuengine.com/localization"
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
			if field.Tip == "" && (!jointComponents[key] || jointFieldHelp(nil, field.Name) == "") {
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
	if got := componentHelp(nil, g, field); !strings.Contains(got, "Custom.Radius") {
		t.Fatalf("unrelated field inherited physics help: %q", got)
	}
	field.Tip = "Distance from the center."
	field.Min, field.Max = []byte("0"), []byte("10")
	if got := componentHelp(nil, g, field); !strings.Contains(got, field.Tip) || !strings.Contains(got, "0 to 10") {
		t.Fatalf("missing field metadata: %q", got)
	}
	matField := component_schema.Field{Name: "Surface", Kind: component_schema.Content, ContentType: "Material"}
	if got := componentHelp(nil, g, matField); !strings.Contains(got, "Right-click the field to open it in Material Studio.") {
		t.Fatalf("missing Material right-click help: %q", got)
	}
	meshField := component_schema.Field{Name: "Mesh", Kind: component_schema.Content, ContentType: "Mesh"}
	if got := componentHelp(nil, g, meshField); strings.Contains(got, "Material Studio") || !strings.Contains(got, "Right-click the field to open it in the Content browser.") {
		t.Fatalf("unexpected Mesh right-click help: %q", got)
	}
	texField := component_schema.Field{Name: "Texture", Kind: component_schema.Content, ContentType: "Texture"}
	if got := componentHelp(nil, g, texField); strings.Contains(got, "Content browser") || strings.Contains(got, "Material Studio") {
		t.Fatalf("unexpected right-click help on Texture field: %q", got)
	}
}

func TestStageEffectParameterHelp(t *testing.T) {
	p := vfx.Parameter{Name: "power", Type: "float", Max: 3}
	help := effectParameterHelp(nil, p, []string{"Sparks rate", "Smoke size"})
	for _, want := range []string{"Sparks rate", "Smoke size", "0 to 3"} {
		if !strings.Contains(help, want) {
			t.Errorf("missing %s in %q", want, help)
		}
	}
}

func TestStageLocalizedMetadata(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	builtin := codegen.GeneratedTypeFromValue(camera.BindingKey(), camera.CameraEntityData{})
	schema, err := builtin.ComponentSchema()
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"en", "pt-BR", "fr", "it", "de", "es"} {
		if err := m.SetLocale(tag); err != nil {
			t.Fatal(err)
		}
		entry := &entity_data_binding.EntityDataEntry{Gen: builtin, Name: builtin.Name}
		for _, f := range schema.Fields {
			if f.Hidden {
				continue
			}
			got := componentHelp(m, entry, f)
			if got == "" || strings.Contains(got, "editor.stage.") || (tag != "en" && f.Name == "Width" && got == f.Tip) {
				t.Errorf("%s: missing %s help %q", tag, f.Name, got)
			}
		}
		got := giSummary(m, authoring.GIInstanceSample{Cutoff: 0.125})
		if strings.Contains(got, "editor.stage.") || !strings.Contains(got, "0.125") {
			t.Errorf("%s: missing sample data %q", tag, got)
		}
		for _, joint := range physics.JointBindings() {
			key := pod.QualifiedNameForLayout(joint)
			g := codegen.GeneratedTypeFromValue(key, joint)
			desc, err := g.ComponentSchema()
			if err != nil {
				t.Fatal(err)
			}
			for _, field := range desc.Fields {
				if field.Hidden {
					continue
				}
				h := componentHelp(m, &entity_data_binding.EntityDataEntry{Gen: g}, field)
				if h == "" || strings.Contains(h, "editor.stage.") {
					t.Errorf("%s: missing %s.%s", tag, key, field.Name)
				}
			}
		}
	}
	if err := m.SetLocale("de"); err != nil {
		t.Fatal(err)
	}
	choices := componentChoices(m, []codegen.GeneratedType{builtin})
	if len(choices) != 1 || choices[0].id != builtin.RegisterKey || choices[0].label == "CameraEntityData" {
		t.Fatalf("localized component lost its key: %+v", choices)
	}
	project := builtin
	project.PkgPath = "example.com/game"
	project.RegisterKey = "custom"
	customTip := "Project tip {player} 50%"
	h := componentHelp(m, &entity_data_binding.EntityDataEntry{Gen: project}, component_schema.Field{Name: "Width", Tip: customTip})
	if h != customTip {
		t.Fatalf("project tooltip overwritten: %q", h)
	}
}

func TestLiveNavigationKeepsAutomationStatus(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("fr"); err != nil {
		t.Fatal(err)
	}
	w := new(StageWorkspace)
	if ui, raw := w.liveNavigationLabel(m), w.liveNavigationLabel(nil); ui == raw || raw != "Run with live preview first" {
		t.Fatalf("ui %q, raw %q", ui, raw)
	}
}
