package editor

import (
	"errors"
	"slices"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/mesh_terrain_workspace"
)

type guardedWorkspaceHistory struct {
	editor_workspace.Workspace
	busy       bool
	undo, redo int
}

func (w *guardedWorkspaceHistory) CheckAutomationAction() error {
	if w.busy {
		return errors.New("artist is editing")
	}
	return nil
}
func (w *guardedWorkspaceHistory) Undo() { w.undo++ }
func (w *guardedWorkspaceHistory) Redo() { w.redo++ }

func TestMeshTerrainActionInteractionGuard(t *testing.T) {
	w := &guardedWorkspaceHistory{busy: true}
	ed := &Editor{currentWorkspace: w, actions: editor_action.NewService()}
	ed.activeWorkspaces = map[string]editor_workspace.Workspace{"stage": &workspaceActionTestWorkspace{id: "stage"}}
	registerEditorActions(ed, ed.mustRegisterAction)
	registerMeshTerrainActions(ed, ed.mustRegisterAction)
	registerWorkspaceActions(ed, ed.mustRegisterAction)
	for _, id := range []editor_action.ActionID{
		ActionEditorUndo, ActionEditorRedo,
		ActionMeshTerrainSave, ActionMeshTerrainSaveAs, ActionMeshTerrainCompile, ActionMeshTerrainPublish,
		ActionEditorOpenWorkspace, openWorkspaceActionID("stage"),
	} {
		req := editor_action.Request{ID: id, Source: editor_action.SourceMCP}
		if id == ActionEditorOpenWorkspace {
			req.Params = workspaceActionArgs{Workspace: "stage"}
		}
		for _, result := range []editor_action.Result{ed.actions.CanRun(req), ed.actions.Run(req)} {
			if result.OK || result.Error != "artist is editing" {
				t.Fatalf("%s bypassed artist interaction guard: %+v", id, result)
			}
		}
	}
	if w.undo != 0 || w.redo != 0 {
		t.Fatal("MCP mutated active history")
	}
	for i, source := range []editor_action.Source{editor_action.SourceKeybind, editor_action.SourceMCP} {
		w.busy = source == editor_action.SourceKeybind
		for _, id := range []editor_action.ActionID{ActionEditorUndo, ActionEditorRedo} {
			if r := ed.actions.Run(editor_action.Request{ID: id, Source: source}); !r.OK {
				t.Fatalf("%s via %s: %v", id, source, r.Error)
			}
		}
		if w.undo != i+1 || w.redo != i+1 {
			t.Fatalf("missing history dispatch via %s", source)
		}
	}
}

func TestMeshTerrainActionGrants(t *testing.T) {
	ed := &Editor{actions: editor_action.NewService()}
	registerMeshTerrainActions(ed, ed.mustRegisterAction)
	for _, id := range []editor_action.ActionID{ActionMeshTerrainSave, ActionMeshTerrainSaveAs, ActionMeshTerrainCompile, ActionMeshTerrainPublish} {
		live := liveAdapter{ed: ed, permissions: automation.Permissions{Save: true}}
		ed.settings.MCP.AllowSave = false
		if live.authorize(id) == nil {
			t.Fatalf("%s ignored editor save setting", id)
		}
		ed.settings.MCP.AllowSave = true
		if err := live.authorize(id); err != nil {
			t.Fatalf("%s with save grant: %v", id, err)
		}
		live.permissions.Save = false
		if live.authorize(id) == nil {
			t.Fatalf("%s ignored connection grant", id)
		}
		topics := live.ActionHelp("actions.run." + string(id))
		if len(topics) != 1 || topics[0]["requiredWorkspace"] != mesh_terrain_workspace.ID ||
			!slices.Equal(topics[0]["requires"].([]string), []string{"actions", "save"}) ||
			topics[0]["undoable"] != (id == ActionMeshTerrainPublish) {
			t.Fatalf("bad help for %s: %#v", id, topics)
		}
		req := editor_action.Request{ID: id, Source: editor_action.SourceMCP}
		if ed.actions.CanRun(req).OK || ed.actions.Run(req).OK {
			t.Fatalf("%s available outside Mesh Terrain", id)
		}
		req.Params = map[string]any{"revision": 123}
		if _, err := ed.actions.NormalizeRequest(req); err == nil {
			t.Fatalf("%s accepted numeric revision", id)
		}
	}
}

func TestMeshTerrainActionRevision(t *testing.T) {
	state := map[string]any{"id": "ridge", "revision": "applied"}
	for _, args := range []map[string]string{nil, {"id": "ridge"}, {"revision": "applied"}, {"id": "ridge", "revision": "applied"}} {
		if r := checkTerrainActionParams(ActionMeshTerrainSave, args, state); !r.OK {
			t.Fatal(r.Error)
		}
	}
	for _, args := range []map[string]string{{"id": "other"}, {"revision": ""}, {"revision": "prior"}, {"id": "ridge", "path": "other"}} {
		if r := checkTerrainActionParams(ActionMeshTerrainSave, args, state); r.OK {
			t.Fatalf("accepted stale or unknown params %v", args)
		}
	}
	for _, action := range []editor_action.ActionID{ActionMeshTerrainSave, ActionMeshTerrainSaveAs, ActionMeshTerrainCompile, ActionMeshTerrainPublish} {
		r := checkTerrainActionParams(action, map[string]string{"folder": "Content/Maps", "revision": "applied"}, state)
		if r.OK != (action == ActionMeshTerrainSave || action == ActionMeshTerrainSaveAs) {
			t.Fatalf("folder parameter for %s: %+v", action, r)
		}
	}
}
