package material_workspace

import (
	"os"
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine"
	"kaijuengine.com/localization"
	m "kaijuengine.com/materials"
)

func TestStudioCaptionsKeepModelValues(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	w := &Workspace{active: true, catalog: "Materials"}
	w.preview.status = "Live"
	if got := w.optionLabel(w.catalog); got != "Materials" {
		t.Fatal(got)
	}
	w.Host = &engine.Host{Messages: m}
	for _, lang := range m.Languages() {
		if err := m.SetLocale(lang.Tag); err != nil {
			t.Fatal(err)
		}
		if w.optionLabel(w.catalog) != m.Text("editor.tab.material") || w.pairLabel("Edit control") != m.Text("editor.matControls.editControl") || w.previewLabel(w.previewStatus()) != m.Text("editor.matControls.live") {
			t.Errorf("%s: incorrect studio captions", lang.Tag)
		}
		if w.catalog != "Materials" || w.previewStatus() != "Live" || w.optionLabel("Café") != "Café" {
			t.Errorf("%s: changed model value", lang.Tag)
		}
	}
}

func TestLocalizedLibraryAndAuthoredText(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.SetLocale("fr-CA"); err != nil {
		t.Fatal(err)
	}
	w := &Workspace{catalog: "Materials"}
	w.Host = &engine.Host{Messages: messages}
	items := w.items()
	for i, preset := range ms.Presets() {
		if items[i].description == preset.Description || !strings.Contains(items[i].search, preset.ID) {
			t.Errorf("preset %s lost its translation or search ID: %+v", preset.ID, items[i])
		}
	}
	w.catalog = "Effects"
	for i, item := range w.items() {
		effect := ms.Effects()[i]
		if item.drag != effect.ID || item.description == effect.Description {
			t.Errorf("effect %+v", item)
		}
	}
	for _, op := range m.Operations() {
		if got := opDescription(messages, op.Name, op.Description); got == op.Description || strings.Contains(got, "editor.material.") {
			t.Errorf("%s has no localized operation help: %s", op.Name, got)
		}
	}
	d, err := ms.NewPreset("glass")
	if err != nil {
		t.Fatal(err)
	}
	p := ms.Parameter(&d, "falloff")
	if p == nil || libraryParameter(messages, p.ID, "label", p.Label) == p.Label || localizedParameterHelp(messages, &d, *p) == p.Description {
		t.Fatalf("stock parameter missing localized metadata: %+v", p)
	}
	p.Label, p.Description = "Rain", "My custom glass edge"
	if libraryParameter(messages, p.ID, "label", p.Label) != p.Label || localizedParameterHelp(messages, &d, *p) != p.Description {
		t.Fatal("replaced authored metadata")
	}
	if got := w.diagnostic("texture bytes 1024 > 512"); !strings.HasSuffix(got, " 1024 > 512") || strings.HasPrefix(got, "texture bytes") {
		t.Fatalf("budget diagnostic: %s", got)
	}
}

func TestStudioFixedCaptionsAndBakeDiagnostics(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	w := &Workspace{}
	w.Host = &engine.Host{Messages: messages}
	if err := messages.SetLocale("es-MX"); err != nil {
		t.Fatal(err)
	}
	if w.fixedCaption("opaque") != "Opaco" || w.fixedCaption("Clip · linear") != "Clip · linear" {
		t.Fatal("fixed mode should translate while the authored clip name stays verbatim")
	}
	for _, test := range []struct{ input, keep string }{
		{"flipbook FPS must be in [0.01,240]", "0.01"},
		{"unknown bake node layer.rain2.tint", "layer.rain2.tint"},
		{"vec4 needs 4 channels, choose a wider format than rg16f", "rg16f"},
		{"Enter 3 numbers separated by spaces", "3"},
		{"choose an invocation of filter, for example nodes/blur", "nodes/blur"},
	} {
		got := w.diagnostic(test.input)
		if got == test.input || !strings.Contains(got, test.keep) || strings.Contains(got, "editor.material.") {
			t.Errorf("%q became %q", test.input, got)
		}
	}
	const external = "glslc: foo.glsl:20: unexpected compiler output"
	if got := w.diagnostic(external); got != external {
		t.Fatalf("external compiler output changed to %q", got)
	}
}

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

func TestLocalizedParameterHelpKeepsArtistDescription(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.SetLocale("es-MX"); err != nil {
		t.Fatal(err)
	}
	d, err := ms.NewPreset("pbr")
	if err != nil {
		t.Fatal(err)
	}
	if err := ms.AddLayer(&d, "rain"); err != nil {
		t.Fatal(err)
	}
	scale := ms.Parameter(&d, "layer.rain.scale")
	if scale == nil {
		t.Fatal("missing rain scale")
	}
	scale.Label = "My slider"
	if got := localizedParameterHelp(messages, &d, *scale); got != messages.Text("editor.material.help.rainScale") || got == parameterHelp(&d, *scale) {
		t.Fatalf("unexpected rain help %q", got)
	}
	scale.Description = "Rain on the windshield."
	if got := localizedParameterHelp(messages, &d, *scale); got != scale.Description {
		t.Fatalf("unexpected artist help %q", got)
	}
}
