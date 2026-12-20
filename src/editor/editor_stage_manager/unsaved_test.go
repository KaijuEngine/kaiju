package editor_stage_manager

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestUnsavedContentIgnoresSelectionAndDetectsReverts(t *testing.T) {
	m, _ := undiscoveredStage(t)
	if m.HasUnsavedContent() {
		t.Fatal("empty stage")
	}
	e := m.AddEntity("Grove", matrix.Vec3Zero())
	if !m.HasUnsavedContent() {
		t.Fatal("new entity not detected")
	}
	e.StageData.Description.Textures = []string{"oak", "pine"}
	m.MarkContentSaved()
	m.history.SetSavePosition()
	m.SelectEntity(e)
	if !m.history.HasPendingChanges() {
		t.Fatal("expected selection undo entry")
	}
	for range 10 {
		if m.HasUnsavedContent() {
			t.Fatal("selection or map ordering counted as an edit")
		}
	}
	e.Transform.SetPosition(matrix.Vec3One())
	if !m.HasUnsavedContent() {
		t.Fatal("transform edit not detected")
	}
	e.Transform.SetPosition(matrix.Vec3Zero())
	if m.HasUnsavedContent() {
		t.Fatal("reverted transform counted as an edit")
	}
	e.StageData.Description.Textures[0] = "maple"
	if !m.HasUnsavedContent() {
		t.Fatal("in-place edit changed the saved reference")
	}
	m.NewStage()
	if m.HasUnsavedContent() {
		t.Fatal("previous stage leaked into new stage")
	}
}
