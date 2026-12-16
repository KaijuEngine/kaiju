package vfx_workspace

import (
	"strings"
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/vfx"
)

func TestPanelRowTooltips(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	check := func(row *document.Element) {
		t.Helper()
		if strings.TrimSpace(row.Attribute("title")) == "" ||
			row.UI.Event(ui.EventTypeEnter).IsEmpty() || row.UI.Event(ui.EventTypeExit).IsEmpty() {
			t.Errorf("missing hover help on %s %s", row.Attribute("class"), row.Attribute("id"))
		}
	}
	for _, class := range []string{"toolRow", "propertyRow", "paramValue", "line"} {
		rows := w.Doc.GetElementsByClass(class)
		if len(rows) == 0 {
			t.Errorf("missing %s rows", class)
		}
		for _, row := range rows {
			check(row)
		}
	}
	for _, id := range []string{"effectName", "sourceState", "fxGraph", "fxRecipe", "galleryImages", "previewEnvironment", "playback", "galleryUse"} {
		check(w.element(id))
	}
	for _, id := range []string{"trackList", "markers", "galleryCards"} {
		list := w.element(id)
		check(w.rows(list, 1)[0])
		w.rows(list, 0)
		check(w.rows(list, 1)[0])
	}
}

func TestInspectorHelpFollowsSelection(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	has := func(id, want string) {
		t.Helper()
		if got := w.fx(id).Parent.Value().Attribute("title"); !strings.Contains(got, want) {
			t.Errorf("%s help = %q, want %q", id, got, want)
		}
	}
	for _, kind := range []string{"vortex", "oscillate", "curl", "field", "morph", "spline", "flock", "attract", "repel", "drag", "turbulence"} {
		w.refreshProcedural(&vfx.Layer{Motion: []vfx.Motion{defaultMotion(kind)}})
		if w.fx("Strength").Parent.Value().Attribute("title") == "" {
			t.Errorf("missing strength help for %s", kind)
		}
		switch kind {
		case "vortex":
			has("Strength", "radians")
		case "oscillate":
			has("Strength", "amplitude")
			has("Frequency", "per second")
		case "curl":
			has("Frequency", "per world unit")
		case "field":
			has("NodeLabel", "acceleration")
		case "morph":
			has("NodeLabel", "destination")
		}
	}
	for _, channel := range []string{"color", "opacity", "size"} {
		w.inspector.channel = channel
		w.refreshInspector()
		if channel == "size" {
			has("Value", "width")
		} else {
			has("Value", channel)
		}
	}
	w.refreshEvents(&vfx.Layer{Events: []vfx.Event{{On: "distance"}}})
	has("Threshold", "world units")
	w.refreshEvents(&vfx.Layer{Events: []vfx.Event{{On: "threshold"}}})
	has("Threshold", "lifetime")
	for _, binding := range []struct{ kind, target, want string }{
		{"float", "speed", "spread"},
		{"color", "color", "alpha"},
		{"vector", "velocity", "Replace"},
	} {
		w.fx("ParamType").UI.ToSelect().PickOptionByLabel(binding.kind)
		w.fx("ParamAdd").UI.ExecuteEvent(ui.EventTypeClick)
		w.refreshInspector()
		w.fx("BindTarget").UI.ToSelect().PickOptionByLabel(binding.target)
		has("BindSource", binding.want)
	}
}
