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
		if def.ID == ActionMeshTerrainSave || def.ID == ActionMeshTerrainSaveAs {
			def.Parameters = append(def.Parameters, editor_action.Parameter{Name: "folder", Type: "string", Description: "Optional Content folder for a first save or independent copy, e.g. Content/Levels."})
		}
		def.NewParams = func() any { return new(map[string]string) }
		mustRegister(def, ed.runMeshTerrainAction, ed.canRunMeshTerrainAction)
	}
	register(editor_action.Definition{
		ID: ActionMeshTerrainSave, Label: "Save Mesh Terrain",
		Description: "Save the applied terrain layers and foliage in place. New assets use the save folder and document name. Read action.data.assetId, path and revision after commit.",
		DefaultBindings: []editor_action.ActionBinding{{
			Action: ActionMeshTerrainSave, Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true},
		}},
	})
	register(editor_action.Definition{
		ID: ActionMeshTerrainSaveAs, Label: "Save Mesh Terrain As",
		Description: "Create an independent asset using the terrain name and save folder. Choose another folder or change settings.name first. Returns the new document id and Content assetId.",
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
	var params map[string]string
	if req.Params != nil {
		params, ok = editor_action.Param[map[string]string](req)
		if !ok {
			return editor_action.Failure("Expected Terrain action options to be strings")
		}
	}
	var err error
	switch req.ID {
	case ActionMeshTerrainCompile:
		err = w.CheckCompile()
	case ActionMeshTerrainPublish:
		err = w.CheckPublish()
	default:
		err = w.CheckSaveTo(req.ID == ActionMeshTerrainSaveAs, params["folder"])
	}
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	if len(params) > 0 {
		return checkTerrainActionParams(req.ID, params, w.TerrainSourceState())
	}
	return editor_action.Success("")
}

func checkTerrainActionParams(action editor_action.ActionID, params map[string]string, state map[string]any) editor_action.Result {
	for key, value := range params {
		if key == "folder" && (action == ActionMeshTerrainSave || action == ActionMeshTerrainSaveAs) {
			if value == "" {
				return editor_action.Failure("Provide a Content folder or omit the folder option")
			}
			continue
		}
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
	params, _ := editor_action.Param[map[string]string](req)
	if err := w.SaveTo(req.ID == ActionMeshTerrainSaveAs, params["folder"]); err != nil {
		return editor_action.Failure(err.Error())
	}
	r := editor_action.Success("Mesh Terrain saved")
	r.Data = w.TerrainSourceState()
	return r
}
