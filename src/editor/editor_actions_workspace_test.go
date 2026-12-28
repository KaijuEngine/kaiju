/******************************************************************************/
/* editor_actions_workspace_test.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
)

type workspaceActionTestWorkspace struct {
	id     string
	name   string
	opened bool
}

func (w *workspaceActionTestWorkspace) ID() string          { return w.id }
func (w *workspaceActionTestWorkspace) DisplayName() string { return w.name }
func (w *workspaceActionTestWorkspace) IsRequired() bool    { return false }
func (w *workspaceActionTestWorkspace) Initialize(editor_workspace.WorkspaceEditorInterface) error {
	return nil
}
func (w *workspaceActionTestWorkspace) Shutdown()                          {}
func (w *workspaceActionTestWorkspace) Open()                              { w.opened = true }
func (w *workspaceActionTestWorkspace) Close()                             {}
func (w *workspaceActionTestWorkspace) Focus()                             {}
func (w *workspaceActionTestWorkspace) Blur()                              {}
func (w *workspaceActionTestWorkspace) Hotkeys() []common_workspace.HotKey { return nil }
func (w *workspaceActionTestWorkspace) Update(float64)                     {}
func (w *workspaceActionTestWorkspace) IsFocusedOnInput() bool             { return false }

func TestDefaultWorkspaceOrder(t *testing.T) {
	ed := &Editor{activeWorkspaces: make(map[string]editor_workspace.Workspace)}
	ed.history.Initialize(8)
	ed.initializeActions()
	ed.reconcileWorkspaces()

	want := []string{"stage", "content", "ui", "animation", "vfx", "motion", "material", "lighting", "mesh-terrain", "scripting", "settings"}
	if got := ed.workspaceOrder; len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("workspace order %v, want built-in tabs first in order %v", got, want)
	}
}

func TestTerrainWorkspaceNavigation(t *testing.T) {
	ed := &Editor{activeWorkspaces: make(map[string]editor_workspace.Workspace)}
	ed.history.Initialize(8)
	ed.initializeActions()
	ed.reconcileWorkspaces()

	// Existing layouts, shortcuts and MCP calls use the original workspace ID.
	w, ok := ed.Workspace("mesh-terrain")
	if !ok || w.DisplayName() != "Terrain" {
		t.Fatal("expected the Terrain tab for mesh-terrain")
	}
	action, ok := ed.Actions().Registry().Definition("editor.openWorkspace.mesh-terrain")
	if !ok || action.Label != "Open Terrain Workspace" {
		t.Fatalf("unexpected terrain navigation action %q", action.Label)
	}
}

func TestNewWorkspacePlacement(t *testing.T) {
	for _, tc := range []struct{ stored, want []string }{
		{[]string{"content", "vfx", "stage"}, []string{"content", "animation", "vfx", "motion", "stage"}},
		{[]string{"vfx", "stage", "animation"}, []string{"vfx", "motion", "stage", "animation"}},
		{[]string{"lighting", "stage"}, []string{"lighting", "mesh-terrain", "stage"}},
		{[]string{"mesh-terrain", "stage", "lighting"}, []string{"mesh-terrain", "stage", "lighting"}},
	} {
		ed := &Editor{activeWorkspaces: make(map[string]editor_workspace.Workspace)}
		for _, id := range tc.stored {
			ed.settings.Workspaces = append(ed.settings.Workspaces, editor_settings.WorkspaceConfig{ID: id, Enabled: true})
		}
		ed.history.Initialize(8)
		ed.initializeActions()
		ed.reconcileWorkspaces()
		if got := ed.workspaceOrder; len(got) < len(tc.want) || !slices.Equal(got[:len(tc.want)], tc.want) {
			t.Fatalf("from %v got %v, want prefix %v", tc.stored, got, tc.want)
		}
	}
}

func TestMaterialWorkspaceReplacesLegacyVulkanTab(t *testing.T) {
	ed := &Editor{activeWorkspaces: make(map[string]editor_workspace.Workspace)}
	ed.settings.Workspaces = []editor_settings.WorkspaceConfig{{ID: "vulkan", Enabled: true}}
	ed.history.Initialize(8)
	ed.initializeActions()
	ed.reconcileWorkspaces()

	for _, cfg := range ed.settings.Workspaces {
		if cfg.ID == "vulkan" {
			t.Fatal("legacy Vulkan tab persisted in workspace settings")
		}
	}
	if slices.Contains(defaultWorkspaceOrder, "vulkan") || !slices.Contains(ed.workspaceOrder, "material") {
		t.Fatalf("unexpected workspace order %v", ed.workspaceOrder)
	}
	for id, want := range map[string]bool{"material": true, "vulkan": false} {
		if _, ok := ed.Actions().Registry().Definition(openWorkspaceActionID(id)); ok != want {
			t.Errorf("workspace action %q registered = %v, want %v", id, ok, want)
		}
	}
}

func TestWorkspaceActionRegisteredForRegisteredWorkspace(t *testing.T) {
	workspace := &workspaceActionTestWorkspace{
		id:   "test_atomic_workspace_action",
		name: "Atomic Workspace",
	}
	editor_workspace_registry.Register(workspace)
	ed := &Editor{
		activeWorkspaces: map[string]editor_workspace.Workspace{
			workspace.id: workspace,
		},
	}
	ed.history.Initialize(8)
	ed.initializeActions()

	actionID := openWorkspaceActionID(workspace.id)
	def, ok := ed.Actions().Registry().Definition(actionID)
	if !ok {
		t.Fatalf("workspace action %q was not registered", actionID)
	}
	if !def.Visible {
		t.Fatalf("workspace action %q should be visible", actionID)
	}
	entries := ed.Actions().Search("open atomic workspace")
	found := false
	for _, entry := range entries {
		if entry.ID == actionID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("workspace action %q was not returned by search", actionID)
	}
	result := ed.Actions().Run(editor_action.Request{ID: actionID})
	if !result.OK {
		t.Fatalf("workspace action failed: %#v", result)
	}
	if ed.workspaceState != workspace.id {
		t.Fatalf("workspace state = %q, want %q", ed.workspaceState, workspace.id)
	}
	if !workspace.opened {
		t.Fatalf("workspace Open was not called")
	}
}
