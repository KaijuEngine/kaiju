package mesh_terrain_workspace

import "testing"

func TestTerrainAutomationActionGuards(t *testing.T) {
	w, click, _ := inspectorControls(t)
	ready := func() {
		t.Helper()
		if err := w.CheckAutomationAction(); err != nil {
			t.Fatal(err)
		}
	}
	blocked := func(reason string) {
		t.Helper()
		if err := w.CheckAutomationAction(); err == nil {
			t.Fatalf("automation allowed during %s", reason)
		}
	}
	ready()
	w.session.BeginStroke()
	blocked("sculpt stroke")
	w.session.CancelStroke()
	input := w.el("opSegments").UI.ToInput()
	input.Focus()
	blocked("inspector input")
	input.RemoveFocus()
	ready()
	click("preview")
	blocked("local trial")
	click("undo")
	ready()
	draft := w.session.Clone()
	if err := w.PreviewTerrain(draft); err != nil {
		t.Fatal(err)
	}
	blocked("pending proposal")
	if w.preview != draft || w.proposal != draft {
		t.Fatal("automation check dismissed the proposal")
	}
	click("undo")
	ready()
}
