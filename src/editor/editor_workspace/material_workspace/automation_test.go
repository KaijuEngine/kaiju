package material_workspace

import (
	"context"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
)

func TestAutomationDetachesLiveMaterial(t *testing.T) {
	w := new(Workspace)
	if _, err := w.AutomationState(); err == nil {
		t.Fatal("unopened workspace returned an empty graph")
	}
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	w.state = s
	w.dirty = true
	state, err := w.AutomationState()
	if err != nil || state["dirty"] != true || state["revision"] != ms.Revision(s) {
		t.Fatal(state, err)
	}
	d := state["state"].(ms.State)
	d.Doc.Parameters[0].Default[0] = .912
	d.Doc.Functions[0].Nodes[0].Label = "AI"
	d.Doc.Nodes[0].Position[0] += 100
	if state["revision"] != ms.Revision(w.state) || ms.Revision(d) == state["revision"] {
		t.Fatal("inspected state aliases editable graph")
	}
	for _, rev := range []string{"", ms.Revision(d)} {
		if err := w.Publish(d, "", rev, "", PreviewOptions{}); err == nil {
			t.Fatalf("overwrote dirty live source with revision %q", rev)
		}
	}
	orig := ms.Revision(s)
	if rig, err := w.validatePreview(d, "", orig, PreviewOptions{Rig: "night", Node: "edge"}); err != nil || rig != 2 {
		t.Fatal(rig, err)
	}
	if _, err := w.validatePreview(d, "other", orig, PreviewOptions{}); err == nil {
		t.Fatal("switched documents over unsaved edits")
	}
	for _, o := range []PreviewOptions{
		{Rig: "missing"}, {Node: "missing"}, {Scope: "missing"}, {Compare: new(true)},
		{Exposure: new(matrix.Float(0))}, {Exposure: new(matrix.Float(17))},
	} {
		if err := w.Publish(d, "", orig, "", o); err == nil || w.history.CanUndo() || orig != ms.Revision(w.state) {
			t.Fatalf("invalid options altered Studio: %+v, %v", o, err)
		}
	}
}

func TestAutomationSaveConflicts(t *testing.T) {
	w := canvasFixture(t).w
	w.assetID, w.dirty = "existing", true
	rev := ms.Revision(w.state)
	if w.CheckSave("existing", "") == nil || w.CheckSave("existing", "stale") == nil {
		t.Fatal("dirty document accepted a blind write")
	}
	if w.CheckSave("other", "") != nil || w.CheckSave("existing", rev) != nil {
		t.Fatal("blocked unrelated save or current live edit")
	}
	w.graph.drag = "wire"
	if w.CheckSave("existing", rev) == nil {
		t.Fatal("save raced graph edit")
	}
	w.graph.drag = ""
	_, cancel := context.WithCancel(t.Context())
	defer cancel()
	w.cancelSave = cancel
	if w.CheckSave("", rev) == nil {
		t.Fatal("concurrent save allowed")
	}
}

func TestAutomationCaptureNeverUsesStalePreview(t *testing.T) {
	w := canvasFixture(t).w
	w.preview.live = &previewSample{}
	w.preview.status = "Live"
	if _, err := w.CaptureState(); err == nil {
		t.Fatal("inactive workspace admitted capture")
	}
	w.active = true
	w.preview.pending = make(chan previewResult)
	if m, err := w.CaptureState(); err != nil || m != nil {
		t.Fatal("did not wait for build", m, err)
	}
	w.preview.pending = nil
	w.preview.status = "Last valid preview"
	if _, err := w.CaptureState(); err == nil {
		t.Fatal("accepted stale fallback")
	}
	w.preview.status = "Live"
	m, err := w.CaptureState()
	if err != nil || m["revision"] != ms.Revision(w.state) || m["state"] != nil {
		t.Fatal("missing live metadata", m, err)
	}
}
