package vfx_workspace

import (
	"testing"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/engine/ui"
)

func TestSpatialInspector(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	submit := func(id, text string) {
		t.Helper()
		u := w.fx(id).UI
		u.ToInput().SetTextWithoutEvent(text)
		u.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	pick := func(id, value string) {
		t.Helper()
		w.fx(id).UI.ToSelect().PickOptionByLabel(value)
		w.refreshInspector()
	}
	if w.fx("Attach").UI.ToSelect().Value() != "source" || w.fx("Space").UI.ToSelect().Value() != "world" {
		t.Fatal("missing default attachment and space")
	}
	submit("RatePerUnit", "18")
	submit("Rate", "0")
	submit("InheritVelocity", "0.25")
	submit("InheritVelocity", "1.1")
	w.fx("InheritTransform").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	w.fx("InheritTransform").UI.ExecuteEvent(ui.EventTypeChange)
	w.refreshInspector()
	if l := w.inspectedLayer(); l.Rate != 0 || l.RatePerUnit != 18 || l.InheritVelocity != .25 || !l.InheritTransform {
		t.Fatalf("incorrect spatial overrides: %+v", l)
	}
	if w.player.duration != 5 {
		t.Fatalf("distance emission did not retain preview range: %g", w.player.duration)
	}
	if start, end := clipSpan(w.inspectedLayer(), nil, 5); start != 0 || end != 5 {
		t.Fatalf("incorrect distance emission span: %v..%v", start, end)
	}
	pick("Space", "local")
	pick("Attach", "target")
	if l := w.inspectedLayer(); l.Attach != "target" || l.Space != "local" {
		t.Fatal(l)
	}
	w.fx("Attach").UI.ToSelect().PickOptionByLabel("anchor:")
	if !w.fx("AnchorRow").UI.IsActive() || w.inspectedLayer().Attach != "target" {
		t.Fatal("named anchor should request a name before committing")
	}
	submit("Anchor", "palm")
	if w.inspectedLayer().Attach != "anchor:palm" || w.model.Plan().AnchorIndex("palm") < 0 {
		t.Fatal("anchor name did not reach the plan")
	}
	w.Undo()
	w.refreshInspector()
	if w.fx("Attach").UI.ToSelect().Value() != "target" {
		t.Fatal("anchor edit was not one undo step")
	}
	pick("Attach", "source")
	pick("Shape", "beam")
	submit("Aim", "goal")
	if l := w.inspectedLayer(); l.Aim != "goal" || l.Attach != "" {
		t.Fatal(l)
	}
	pick("Shape", "spark")
	if l := w.inspectedLayer(); l.Aim != "" || l.Appearance.Shape != "spark" {
		t.Fatal("beam anchor survived the shape change")
	}
}

func TestInspectorAttachmentRename(t *testing.T) {
	w := headlessWorkspace(t)
	model, err := vfxdoc.New([]byte(`{"name":"Link","version":1,"layers":[
		{"name":"Beam","recipe":"builtin/beam"},
		{"name":"Origin","recipe":"builtin/light"},
		{"name":"Head","recipe":"builtin/sparks"},
		{"name":"Impact","recipe":"builtin/smoke"},
		{"name":"Other","recipe":"builtin/light","attach":"anchor:Beam"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	w.model = model
	for i, kind := range []string{"layer:", "particle:", "end:"} {
		w.selected = i + 1
		w.refreshInspector()
		w.fx("Attach").UI.ToSelect().PickOptionByLabel(kind + "Beam")
		if w.inspectedLayer().Attach != kind+"Beam" {
			t.Fatalf("failed to author %q attachment", kind)
		}
	}
	w.selected = 0
	w.refreshInspector()
	w.fx("Name").UI.ToInput().SetTextWithoutEvent("Core")
	w.fx("Name").UI.ExecuteEvent(ui.EventTypeSubmit)
	check := func(name string) {
		t.Helper()
		for i, want := range []string{"", "layer:" + name, "particle:" + name, "end:" + name, "anchor:Beam"} {
			if got := w.model.Effect().Layers[i].Attach; got != want {
				t.Fatalf("layer %d attachment %q, expected %q", i, got, want)
			}
		}
	}
	check("Core")
	w.Undo()
	check("Beam")
	w.Redo()
	check("Core")
}
