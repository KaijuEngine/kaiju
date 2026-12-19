/******************************************************************************/
/* stage_clipboard_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"testing"

	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func newClipboardTestManager(t *testing.T) (*StageManager, *project.Project) {
	t.Helper()
	host := engine.NewHost("clipboard-test", nil, nil)
	history := &memento.History{}
	history.Initialize(32)
	m := &StageManager{}
	m.Initialize(host, history, nil)
	return m, &project.Project{}
}

func TestStageClipboardCopyPasteTwice(t *testing.T) {
	m, p := newClipboardTestManager(t)
	parent := m.AddEntityWithId("parent", "Parent", matrix.NewVec3(1, 2, 3))
	child := m.AddEntityWithId("child", "Child", matrix.NewVec3(4, 5, 6))
	m.SetEntityParent(child, parent)
	child.SetLocked(true)

	m.SelectEntity(parent)
	text, err := m.SerializeSelection()
	if err != nil {
		t.Fatalf("SerializeSelection: %v", err)
	}
	if !m.HasStageClipboardPayload(text) {
		t.Fatal("serialized selection is not a valid stage clipboard payload")
	}
	for _, bad := range []string{"", "hello", "{}", `{"kind":"other","version":1,"entities":[]}`} {
		if m.HasStageClipboardPayload(bad) {
			t.Fatalf("foreign clipboard text %q accepted as a stage selection", bad)
		}
		if _, err := m.PasteFromClipboardText(bad, p); err == nil {
			t.Fatalf("PasteFromClipboardText(%q) succeeded, want error", bad)
		}
	}

	m.ClearSelection()
	first, err := m.PasteFromClipboardText(text, p)
	if err != nil {
		t.Fatalf("first paste: %v", err)
	}
	if len(first) != 1 || first[0] == parent {
		t.Fatalf("first paste roots = %v, want one new entity", first)
	}
	if first[0].Transform.Position() != parent.Transform.Position() {
		t.Fatalf("pasted position = %v, want %v", first[0].Transform.Position(), parent.Transform.Position())
	}
	if first[0].Parent != nil {
		t.Fatal("root paste should have no parent")
	}
	if len(first[0].Children) != 1 {
		t.Fatalf("pasted children = %d, want 1", len(first[0].Children))
	}
	pastedChild := EntityToStageEntity(first[0].Children[0])
	if pastedChild.Transform.Position() != child.Transform.Position() {
		t.Fatalf("pasted child position = %v, want %v", pastedChild.Transform.Position(), child.Transform.Position())
	}
	if !pastedChild.IsLocked() {
		t.Fatal("locked child was not preserved on paste")
	}

	second, err := m.PasteFromClipboardText(text, p)
	if err != nil {
		t.Fatalf("second paste: %v", err)
	}
	if len(second) != 1 || second[0].StageData.Description.Id == first[0].StageData.Description.Id ||
		second[0].StageData.Description.Id == parent.StageData.Description.Id {
		t.Fatalf("second paste did not regenerate unique ids: %v", second)
	}
	if len(m.List()) != 6 {
		t.Fatalf("entities after two pastes = %d, want 6", len(m.List()))
	}

	// Each paste is one history transaction: one undo removes the second
	// paste, the next removes the first.
	m.history.Undo()
	if len(m.List()) != 4 || !second[0].isDeleted {
		t.Fatalf("after first undo entities = %d, second deleted = %v, want 4 and true", len(m.List()), second[0].isDeleted)
	}
	m.history.Undo()
	if len(m.List()) != 2 {
		t.Fatalf("after second undo entities = %d, want 2", len(m.List()))
	}
}

func TestStageClipboardPastePreservesParentAndFallsBackToRoot(t *testing.T) {
	m, p := newClipboardTestManager(t)
	grandparent := m.AddEntityWithId("grandparent", "Grandparent", matrix.Vec3Zero())
	parent := m.AddEntityWithId("parent", "Parent", matrix.NewVec3(1, 0, 0))
	m.SetEntityParent(parent, grandparent)

	m.SelectEntity(parent)
	text, err := m.SerializeSelection()
	if err != nil {
		t.Fatalf("SerializeSelection: %v", err)
	}

	pasted, err := m.PasteFromClipboardText(text, p)
	if err != nil {
		t.Fatalf("paste with live parent: %v", err)
	}
	if len(pasted) != 1 || pasted[0].Parent != &grandparent.Entity {
		t.Fatal("pasted entity did not keep its parent")
	}

	// A fresh stage has no grandparent: the same clipboard text pastes
	// at the root instead of failing.
	other, otherProject := newClipboardTestManager(t)
	pasted, err = other.PasteFromClipboardText(text, otherProject)
	if err != nil {
		t.Fatalf("paste with missing parent: %v", err)
	}
	if len(pasted) != 1 || pasted[0].Parent != nil {
		t.Fatal("paste with a missing parent should fall back to the root")
	}
}

func TestStageClipboardSerializeEmptySelection(t *testing.T) {
	m, _ := newClipboardTestManager(t)
	if _, err := m.SerializeSelection(); err == nil {
		t.Fatal("SerializeSelection with no selection succeeded, want error")
	}
}

func TestStageClipboardCutRemovesSelectionAndPasteRestoresIt(t *testing.T) {
	m, p := newClipboardTestManager(t)
	parent := m.AddEntityWithId("parent", "Parent", matrix.NewVec3(1, 2, 3))
	child := m.AddEntityWithId("child", "Child", matrix.NewVec3(4, 5, 6))
	m.SetEntityParent(child, parent)
	m.SelectEntity(parent)
	text, err := m.SerializeSelection()
	if err != nil {
		t.Fatalf("SerializeSelection: %v", err)
	}
	// Cut = serialize, then destroy. The clipboard payload must survive
	// the destruction and paste back as fresh entities.
	m.DestroySelected()
	if len(m.List()) != 0 {
		t.Fatalf("entities after cut = %d, want 0", len(m.List()))
	}
	pasted, err := m.PasteFromClipboardText(text, p)
	if err != nil {
		t.Fatalf("paste after cut: %v", err)
	}
	if len(pasted) != 1 || pasted[0].StageData.Description.Id == parent.StageData.Description.Id {
		t.Fatalf("pasted roots = %v, want one fresh entity", pasted)
	}
	if pasted[0].Transform.Position() != parent.Transform.Position() || len(pasted[0].Children) != 1 {
		t.Fatal("pasted entity did not restore position and child")
	}
	if len(m.List()) != 2 {
		t.Fatalf("entities after paste = %d, want 2", len(m.List()))
	}
}
