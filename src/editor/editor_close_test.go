package editor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type closeTestWorkspace struct {
	workspaceActionTestWorkspace
	changes []editor_workspace.PendingChange
}

func (w *closeTestWorkspace) UnsavedChanges() []editor_workspace.PendingChange {
	return w.changes
}

func TestPendingChangesIncludeInactiveWorkspaces(t *testing.T) {
	background := &closeTestWorkspace{workspaceActionTestWorkspace{"art", "Materials", false},
		[]editor_workspace.PendingChange{{Name: "Water"}, {Name: "Sky"}}}
	current := &closeTestWorkspace{workspaceActionTestWorkspace{"light", "Lighting", true},
		[]editor_workspace.PendingChange{{}}}
	ed := Editor{
		currentWorkspace:      current,
		workspaceOrder:        []string{"art", "uninitialized", "plugin", "light"},
		initializedWorkspaces: map[string]struct{}{"art": {}, "plugin": {}, "light": {}},
		activeWorkspaces: map[string]editor_workspace.Workspace{
			"art": background, "light": current, "uninitialized": background,
			"plugin": &workspaceActionTestWorkspace{},
		},
	}
	for range 2 {
		var names []string
		for _, change := range ed.pendingChanges() {
			names = append(names, change.Name)
		}
		if !slices.Equal(names, []string{"Materials — Water", "Materials — Sky", "Lighting"}) {
			t.Fatalf("unexpected pending work: %v", names)
		}
	}
	current.changes, background.changes = nil, nil
	if len(ed.pendingChanges()) != 0 {
		t.Fatal("saved documents still listed")
	}
}

func TestSavePendingWaitsAndStopsOnError(t *testing.T) {
	for _, result := range []error{nil, context.Canceled, errSaveCancelled, errors.New("disk full")} {
		var finish func(error)
		var events []string
		items := []editor_workspace.PendingChange{
			{Name: "Stage", Save: func(done func(error)) { events = append(events, "stage"); done(nil) }},
			{Name: "Water", Save: func(done func(error)) { events = append(events, "start"); finish = done }},
			{Name: "Clip", Save: func(done func(error)) { events = append(events, "clip"); done(nil) }},
		}
		savePending(items, func(err error) {
			if !errors.Is(err, result) || err != nil && !strings.Contains(err.Error(), "Water") {
				t.Fatalf("wanted save result %v with item name, got %v", result, err)
			}
			events = append(events, "done")
		})
		if !slices.Equal(events, []string{"stage", "start"}) {
			t.Fatal(events)
		}
		finish(result)
		want := []string{"stage", "start"}
		if result == nil {
			want = append(want, "clip")
		}
		if !slices.Equal(events, append(want, "done")) {
			t.Fatalf("save result %v: %v", result, events)
		}
	}
}

func TestSaveAllActionKeepsEditorOpen(t *testing.T) {
	db, err := assets.NewFileDatabase("editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	host := engine.NewHost("SaveAll", nil, db)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	host.Window = windowing.NewHeadless(1280, 720)
	host.UIUpdater, host.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	host.SetSimulationPaused(true)
	host.UIThreads().Start()
	defer host.UIThreads().Stop()
	host.Threads().Start()
	defer host.Threads().Stop()
	first := &closeTestWorkspace{workspaceActionTestWorkspace: workspaceActionTestWorkspace{"art", "Materials", false}}
	last := &closeTestWorkspace{workspaceActionTestWorkspace: workspaceActionTestWorkspace{"light", "Lighting", true}}
	ed := Editor{host: host, currentWorkspace: last, workspaceOrder: []string{"art", "light"}, initializedWorkspaces: map[string]struct{}{"art": {}, "light": {}}, activeWorkspaces: map[string]editor_workspace.Workspace{"art": first, "light": last}}
	ed.initializeActions()
	ed.earlyLoadUI()
	var finish func(error)
	first.changes = []editor_workspace.PendingChange{{Save: func(done func(error)) { finish = done }}}
	last.changes = []editor_workspace.PendingChange{{Save: func(done func(error)) { last.changes = nil; done(nil) }}}
	run := func() bool {
		return ed.Actions().Run(editor_action.Request{ID: ActionEditorSaveAll, Source: editor_action.SourceMenu}).OK
	}
	if !run() || run() {
		t.Fatal("concurrent saves allowed or first save refused")
	}
	host.Update(0.016)
	if finish == nil || len(last.changes) != 1 || !ed.savingAll {
		t.Fatal("expected to wait for inactive workspace")
	}
	finish(context.Canceled)
	if ed.savingAll || ed.blurred != 0 || host.Closing || len(last.changes) != 1 {
		t.Fatal("cancel did not leave remaining work untouched")
	}
	if !run() {
		t.Fatal("retry refused")
	}
	host.Update(0.016)
	first.changes = nil
	finish(nil)
	if ed.savingAll || ed.blurred != 0 || host.Closing || len(ed.pendingChanges()) != 0 {
		t.Fatal("save all failed to finish and resume editing")
	}
}

func TestStageTabTracksUndoAndIgnoresSelection(t *testing.T) {
	host := engine.NewHost("Stage", nil, assets.NewMockDB(nil))
	ed := Editor{host: host, workspaceOrder: []string{"stage"}, initializedWorkspaces: map[string]struct{}{"stage": {}}}
	ed.history.Initialize(3)
	m := ed.stageView.Manager()
	m.Initialize(host, &ed.history, nil)
	check := func(want bool) {
		t.Helper()
		ed.refreshUnsavedTabs()
		if ed.stageTabDirty != want {
			t.Fatalf("dirty=%t want %t", ed.stageTabDirty, want)
		}
	}
	check(false)
	a := m.AddEntity("A", matrix.Vec3Zero())
	check(true)
	m.MarkContentSaved()
	ed.history.SetSavePosition()
	check(false)
	m.SelectEntity(a)
	check(false)
	m.AddEntity("B", matrix.Vec3Zero())
	check(true)
	ed.history.Undo()
	check(false)
	ed.history.Redo()
	check(true)
	m.NewStage()
	check(false)
}
