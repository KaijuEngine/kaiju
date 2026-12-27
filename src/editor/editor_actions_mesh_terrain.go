package editor

import (
	"fmt"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/mesh_terrain_workspace"
	"kaijuengine.com/platform/hid"
)

const (
	ActionMeshTerrainSave    editor_action.ActionID = "meshTerrain.save"
	ActionMeshTerrainSaveAs  editor_action.ActionID = "meshTerrain.saveAs"
	ActionMeshTerrainCompile editor_action.ActionID = "meshTerrain.compile"
	ActionMeshTerrainPublish editor_action.ActionID = "meshTerrain.publish"
)

func init() {
	registerEditorActionProvider(registerMeshTerrainActions)
}

func registerMeshTerrainActions(ed *Editor, mustRegister editorActionRegistrar) {
	register := func(def editor_action.Definition) {
		def.Category = "Mesh Terrain"
		def.RequiredWorkspace = mesh_terrain_workspace.ID
		def.Visible = true
		def.Tags = []string{"terrain", "meshTerrain"}
		def.Parameters = []editor_action.Parameter{
			{Name: "id", Type: "string", Description: "Optional source ID from terrain.current()."},
			{Name: "revision", Type: "string", Description: "Optional revision from terrain.current(). Reject intervening artist edits."},
		}
		def.NewParams = func() any { return new(map[string]string) }
		mustRegister(def, ed.runMeshTerrainAction, ed.canRunMeshTerrainAction)
	}
	register(editor_action.Definition{
		ID: ActionMeshTerrainSave, Label: "Save Mesh Terrain",
		Description: "Save the applied terrain layers and foliage, preserving the current source ID. Read action.data.path and action.data.revision after commit.",
		DefaultBindings: []editor_action.ActionBinding{{
			Action: ActionMeshTerrainSave, Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true},
		}},
	})
	register(editor_action.Definition{
		ID: ActionMeshTerrainSaveAs, Label: "Save Mesh Terrain As",
		Description: "Save under the applied terrain name without overwriting another source. Rename first with terrain.patch settings.name and terrain.apply. Copies get an independent source ID in action.data.id.",
	})
	register(editor_action.Definition{
		ID: ActionMeshTerrainCompile, Label: "Compile Mesh Terrain Sections",
		Description: "Build virtualized section meshes from the saved terrain without changing Stage. Read action.data.assets and action.data.sections.",
	})
	register(editor_action.Definition{
		ID: ActionMeshTerrainPublish, Label: "Publish Mesh Terrain to Stage",
		Description: "Import the saved terrain meshes and place editable sections and foliage. Read action.data.root and action.data.assets. Undo in Stage. Save the Stage separately.",
		UndoPolicy:  editor_action.UndoPolicyManaged,
	})
}

func (ed *Editor) canRunMeshTerrainAction(ctx editor_action.Context, req editor_action.Request) editor_action.Result {
	if r := ed.canRunWorkspaceAction(ctx, req); !r.OK {
		return r
	}
	w, ok := ed.currentWorkspace.(*mesh_terrain_workspace.Workspace)
	if !ok {
		return editor_action.Failure("Open the Terrain tab first")
	}
	var err error
	switch req.ID {
	case ActionMeshTerrainCompile:
		err = w.CheckCompile()
	case ActionMeshTerrainPublish:
		err = w.CheckPublish()
	default:
		err = w.CheckSave(req.ID == ActionMeshTerrainSaveAs)
	}
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	if req.Params != nil {
		params, ok := editor_action.Param[map[string]string](req)
		if !ok {
			return editor_action.Failure("Expected Mesh Terrain source ID and revision strings")
		}
		if result := checkTerrainActionParams(params, w.TerrainSourceState()); !result.OK {
			return result
		}
	}
	return editor_action.Success("")
}

func checkTerrainActionParams(params map[string]string, state map[string]any) editor_action.Result {
	for key, value := range params {
		if key != "id" && key != "revision" {
			return editor_action.Failure(fmt.Sprintf("Unexpected Mesh Terrain action option %q", key))
		}
		if value == "" || state[key] != value {
			return editor_action.Failure("Missing or stale Mesh Terrain " + key + ", inspect terrain.current() again")
		}
	}
	return editor_action.Success("")
}

func (ed *Editor) runMeshTerrainAction(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	// The action service checks the active workspace and revision on this
	// editor thread immediately before entering the handler.
	w := ed.currentWorkspace.(*mesh_terrain_workspace.Workspace)
	if req.ID == ActionMeshTerrainCompile {
		out, err := w.Compile()
		if err != nil {
			return editor_action.Failure(err.Error())
		}
		r := editor_action.Success("Mesh Terrain sections compiled. Stage unchanged.")
		r.Data = w.TerrainSourceState()
		r.Data["asset"], r.Data["assets"], r.Data["sections"] = out.Asset, out.Assets, out.Sections
		r.Data["weightMaps"], r.Data["waterAssets"], r.Data["collisionAssets"] = out.WeightMaps, out.WaterAssets, out.CollisionAssets
		return r
	}
	if req.ID == ActionMeshTerrainPublish {
		out, err := w.Publish()
		if err != nil {
			return editor_action.Failure(err.Error())
		}
		r := editor_action.Success("Mesh Terrain published. Save the Stage to keep the changes.")
		r.Data = w.TerrainSourceState()
		r.Data["root"], r.Data["asset"], r.Data["assets"] = out.Root, out.Asset, out.Assets
		r.Data["sections"], r.Data["foliage"] = out.Sections, out.Foliage
		r.Data["weightMaps"], r.Data["waterAssets"], r.Data["collisionAssets"] = out.WeightMaps, out.WaterAssets, out.CollisionAssets
		r.SelectedEntityIDs = []string{out.Root}
		return r
	}
	save := w.Save
	if req.ID == ActionMeshTerrainSaveAs {
		save = w.SaveAs
	}
	if err := save(); err != nil {
		return editor_action.Failure(err.Error())
	}
	r := editor_action.Success("Mesh Terrain saved")
	r.Data = w.TerrainSourceState()
	return r
}
