package material_workspace

import (
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
)

func TestLibraryParameterHelp(t *testing.T) {
	check := func(d m.Document) {
		t.Helper()
		for _, p := range d.Parameters {
			got := parameterHelp(&d, p)
			if got == "" || strings.HasPrefix(got, "Sets the default ") || strings.Contains(got, " input of function ") {
				t.Errorf("%s / %s needs specific help, got %q", d.Name, p.ID, got)
			}
		}
	}
	for _, preset := range ms.Presets() {
		d, err := ms.NewPreset(preset.ID)
		if err != nil {
			t.Fatal(err)
		}
		check(d)
	}
	for _, effect := range ms.Effects() {
		d, err := ms.NewPreset("pbr")
		if err != nil {
			t.Fatal(err)
		}
		if err := ms.AddLayer(&d, effect.ID); err != nil {
			t.Fatal(err)
		}
		check(d)
	}
	for _, color := range []bool{false, true} {
		d := m.New("Ramp", m.DomainSurface)
		if _, err := ms.AddRamp(&d, color); err != nil {
			t.Fatal(err)
		}
		check(d)
	}
}

func TestParameterHelpFollowsCustomGraph(t *testing.T) {
	d := m.New("Custom blend", m.DomainSurface)
	p := m.Parameter{ID: "fade", Type: m.Float, Label: "Amount"}
	d.Nodes = []m.Node{
		{ID: "control", Op: "param", Ref: p.ID},
		m.Apply("transition", "mix", "base", "detail", "control"),
	}
	if got := parameterHelp(&d, p); !strings.Contains(got, "weight") || !strings.Contains(got, "transition") {
		t.Fatalf("missing connected input in %q", got)
	}
	d.Outputs["opacity"] = "control"
	if got := parameterHelp(&d, p); !strings.Contains(got, "opacity") {
		t.Fatalf("missing direct output in %q", got)
	}
}

func TestParameterHelpUsesEffectInputAndAuthorDescription(t *testing.T) {
	d := m.StockUnlit()
	if err := ms.AddLayer(&d, "rain"); err != nil {
		t.Fatal(err)
	}
	scale, tint := ms.Parameter(&d, "layer.rain.scale"), ms.Parameter(&d, "layer.rain.tint")
	if scale == nil || tint == nil || !strings.Contains(parameterHelp(&d, *scale), "smaller") ||
		!strings.Contains(parameterHelp(&d, *tint), "brightness") {
		t.Fatal("rain streak density and tint must have different explanations")
	}
	scale.Label = "My slider"
	if !strings.Contains(parameterHelp(&d, *scale), "smaller") {
		t.Fatal("renaming a layer control lost its meaning")
	}
	scale.Description = "Controls streak density on the glass."
	if got := parameterHelp(&d, *scale); got != scale.Description {
		t.Fatalf("artist description was overridden by %q", got)
	}
}
