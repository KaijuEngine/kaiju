package editor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_workspace"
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
