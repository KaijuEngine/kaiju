package editor

import (
	"fmt"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
)

const (
	ActionEditorOpenRelatedAsset                        = editor_workspace.OpenRelatedAsset
	ActionEditorReturnFromAsset  editor_action.ActionID = "editor.returnFromAsset"
)

type assetVisit struct {
	from, to editor_workspace.Workspace
	asset    string
	restore  func(bool)
}

func init() { registerEditorActionProvider(registerAssetNavigation) }

func registerAssetNavigation(ed *Editor, register editorActionRegistrar) {
	register(editor_action.Definition{
		ID: ActionEditorOpenRelatedAsset, Label: "Open Related Asset", Category: "Workspace",
		Description: "Open the selected asset or subregion in its workspace.", Visible: true, UndoPolicy: editor_action.UndoPolicyNone,
		Parameters: []editor_action.Parameter{
			{Name: "asset", Label: "Content ID", Type: "string"},
			{Name: "region", Label: "Local region ID", Type: "string"},
			{Name: "workspace", Label: "Destination workspace", Type: "string"},
		},
		NewParams: func() any { return &editor_workspace.AssetTarget{} },
	}, ed.openRelatedAsset, func(_ editor_action.Context, req editor_action.Request) editor_action.Result {
		_, _, err := ed.assetTarget(req)
		if err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("")
	})
	register(editor_action.Definition{
		ID: ActionEditorReturnFromAsset, Label: "Return from Asset", Category: "Workspace",
		Description: "Return to the workspace and tools used before opening a related asset.", Visible: true, UndoPolicy: editor_action.UndoPolicyNone,
	}, func(_ editor_action.Context, _ editor_action.Request) editor_action.Result {
		ed.setWorkspaceState(ed.assetVisit.from.ID())
		return editor_action.Success("Returned to workspace")
	}, func(_ editor_action.Context, _ editor_action.Request) editor_action.Result {
		visit := ed.assetVisit
		if visit == nil || visit.to != ed.currentWorkspace || ed.activeWorkspaces[visit.from.ID()] != visit.from {
			return editor_action.Failure("No related asset to return from")
		}
		return editor_action.Success("")
	})
}

func (ed *Editor) assetTarget(req editor_action.Request) (editor_workspace.AssetTarget, db.CachedContent, error) {
	target, _ := editor_action.Param[editor_workspace.AssetTarget](req)
	if target.Asset == "" && target.Region == "" {
		if source, ok := ed.currentWorkspace.(editor_workspace.AssetSelection); ok {
			selected := source.SelectedAsset()
			if target.Workspace != "" {
				selected.Workspace = target.Workspace
			}
			target = selected
		}
	}
	if target.Asset == "" {
		return target, db.CachedContent{}, fmt.Errorf("select one asset to open")
	}
	cc, err := ed.Cache().Read(target.Asset)
	if err != nil || cc.Missing {
		return target, cc, fmt.Errorf("asset %q is missing", target.Asset)
	}
	if target.Workspace == "" {
		switch cc.Config.Type {
		case db.Sprite{}.TypeName():
			target.Workspace = "sprite"
		case db.Kui{}.TypeName():
			target.Workspace = "ui"
		case db.Material{}.TypeName():
			target.Workspace = "material"
		case db.Effect{}.TypeName():
			target.Workspace = "vfx"
		default:
			target.Workspace = "content"
		}
	}
	dest, ok := ed.Workspace(target.Workspace)
	if !ok {
		return target, cc, fmt.Errorf("workspace %q is disabled or unavailable", target.Workspace)
	}
	if _, ok := dest.(editor_workspace.AssetDestination); !ok {
		return target, cc, fmt.Errorf("workspace %q cannot open assets", target.Workspace)
	}
	return target, cc, nil
}

func (ed *Editor) openRelatedAsset(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	target, cc, err := ed.assetTarget(req)
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	dest := ed.activeWorkspaces[target.Workspace]
	install, err := dest.(editor_workspace.AssetDestination).PrepareRelatedAsset(cc, target.Region)
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	var visit *assetVisit
	if ed.currentWorkspace != nil && ed.currentWorkspace != dest {
		visit = &assetVisit{from: ed.currentWorkspace, to: dest, asset: target.Asset}
		if source, ok := ed.currentWorkspace.(editor_workspace.AssetOrigin); ok {
			visit.restore = source.CaptureAssetReturn()
		}
	}
	ed.setWorkspaceState(target.Workspace)
	if visit != nil {
		ed.assetVisit = visit
	}
	if err := install(); err != nil {
		if visit != nil {
			ed.setWorkspaceState(visit.from.ID())
		}
		return editor_action.Failure(err.Error())
	}
	return editor_action.Success("Opened related asset")
}

// Returning by tab or Undo also restores the origin. A different workspace
// switch abandons the one-hop visit so a later switch cannot replay stale UI.
func (ed *Editor) finishAssetVisit(state string) {
	visit := ed.assetVisit
	ed.assetVisit = nil
	if visit == nil || visit.from.ID() != state || visit.from != ed.currentWorkspace || visit.restore == nil {
		return
	}
	cc, err := ed.Cache().Read(visit.asset)
	visit.restore(err == nil && !cc.Missing)
}
