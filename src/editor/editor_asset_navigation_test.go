package editor

import (
	"errors"
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
)

type visitWorkspace struct {
	workspaceActionTestWorkspace
	target              editor_workspace.AssetTarget
	draft               string
	restored, available bool
}

func (w *visitWorkspace) SelectedAsset() editor_workspace.AssetTarget { return w.target }
func (w *visitWorkspace) CaptureAssetReturn() func(bool) {
	return func(valid bool) { w.restored = true; w.available = valid }
}
func (w *visitWorkspace) PrepareRelatedAsset(cc db.CachedContent, region string) (func() error, error) {
	if w.draft != "" || region != "stable-key" {
		return nil, errors.New("unsaved or region missing")
	}
	return func() error { w.target = editor_workspace.AssetTarget{Asset: cc.Id(), Region: region}; return nil }, nil
}

func TestVisibleWorkspaceTabsIncludeNewExtensions(t *testing.T) {
	ed := &Editor{activeWorkspaces: map[string]editor_workspace.Workspace{}, workspaceOrder: []string{"hidden", "lua.test", "stage"}}
	for _, id := range ed.workspaceOrder {
		ed.activeWorkspaces[id] = &workspaceActionTestWorkspace{id: id, name: id}
	}
	ed.settings.Workspaces = []editor_settings.WorkspaceConfig{{ID: "stage", Enabled: true}, {ID: "hidden", Enabled: true, Hidden: true}}
	tabs := ed.visibleWorkspaceTabs()
	if len(tabs) != 2 || tabs[0].ID != "lua.test" || tabs[1].ID != "stage" || ed.firstSelectableWorkspaceID() != "lua.test" {
		t.Fatalf("unexpected tab order %v", tabs)
	}
	ed.settings.Workspaces[0].Hidden = true
	ed.settings.Workspaces = append(ed.settings.Workspaces, editor_settings.WorkspaceConfig{ID: "lua.test", Enabled: true, Hidden: true})
	if len(ed.visibleWorkspaceTabs()) != 0 || ed.firstSelectableWorkspaceID() != "hidden" {
		t.Fatal("all-hidden layout has no startup workspace")
	}
}

func TestRelatedAssetActions(t *testing.T) {
	src, dest := &visitWorkspace{}, &visitWorkspace{}
	src.id = "stage"
	dest.id = "sprite"
	src.draft = "source edits"
	src.target = editor_workspace.AssetTarget{Asset: "art", Region: "stable-key", Workspace: "sprite"}
	ed := &Editor{workspaceState: src.id, currentWorkspace: src,
		activeWorkspaces: map[string]editor_workspace.Workspace{src.id: src, dest.id: dest},
		workspaceOrder:   []string{dest.id, src.id}}
	ed.settings.Workspaces = []editor_settings.WorkspaceConfig{{ID: dest.id, Enabled: true, Hidden: true}, {ID: src.id, Enabled: true}}
	if ed.firstSelectableWorkspaceID() != src.id {
		t.Fatal("startup chose a hidden tab")
	}
	ed.history.Initialize(8)
	ed.initializeActions()
	open := editor_action.Request{ID: ActionEditorOpenRelatedAsset}
	back := editor_action.Request{ID: ActionEditorReturnFromAsset}
	run := ed.Actions().Run
	if run(open).OK || run(back).OK {
		t.Fatal("opened a missing asset or returned without a visit")
	}
	cc := db.CachedContent{}
	cc.Config.ID = "art"
	ed.Cache().IndexCachedContent(cc)
	if !slices.ContainsFunc(ed.Actions().Search("Open Related Asset"), func(e editor_action.Entry) bool { return e.ID == open.ID }) {
		t.Fatal("palette did not offer the selected asset")
	}
	bad := open
	bad.Params = map[string]string{"asset": "art", "region": "deleted", "workspace": dest.id}
	if run(bad).OK || ed.currentWorkspace != src {
		t.Fatal("accepted stale subregion")
	}
	dest.draft = "unsaved"
	if run(open).OK || dest.draft != "unsaved" || ed.currentWorkspace != src {
		t.Fatal("destination edits discarded")
	}
	dest.draft = ""
	if result := run(open); !result.OK || dest.target.Asset != "art" || dest.target.Region != "stable-key" || ed.currentWorkspace != dest {
		t.Fatal("hidden destination", result)
	}
	dest.draft = "new edits"
	if !run(back).OK || ed.currentWorkspace != src || !src.restored || !src.available || src.draft != "source edits" || dest.draft != "new edits" {
		t.Fatal("failed to restore or retain edits")
	}
	if run(back).OK {
		t.Fatal("return replayed twice")
	}
	dest.draft = ""
	src.restored = false
	good := open
	good.Params = map[string]string{"asset": "art", "region": "stable-key", "workspace": dest.id}
	if !run(good).OK {
		t.Fatal("explicit navigation failed")
	}
	ed.Cache().Remove("art")
	ed.setWorkspaceState(src.id)
	if !src.restored || src.available {
		t.Fatal("tab return overlooked deleted target")
	}
	ed.Cache().IndexCachedContent(cc)
	delete(ed.activeWorkspaces, dest.id)
	if run(open).OK || ed.currentWorkspace != src {
		t.Fatal("opened a disabled workspace")
	}
}
