package content_workspace

import (
	"encoding/json"
	"os"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/material_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
)

type assetMenuEditor struct {
	editor_workspace.WorkspaceEditorInterface
	studio  *material_workspace.Workspace
	active  string
	blurred bool
}

func (e *assetMenuEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	return e.studio, id == "material" && e.studio != nil
}

func (e *assetMenuEditor) SelectWorkspace(id string) error { e.active = id; return nil }
func (e *assetMenuEditor) BlurInterface()                  { e.blurred = true }
func (e *assetMenuEditor) FocusInterface()                 { e.blurred = false }

func TestContentMaterialWorkspaceMenu(t *testing.T) {
	cache := db.New()
	w := newFocusWorkspace(t, &cache)
	ed := &assetMenuEditor{WorkspaceEditorInterface: w.editor}
	w.editor = ed
	cc := db.CachedContent{Path: "Content/Glass.material", Config: db.ContentConfig{
		ID: "glass-id", Name: "Glass", Type: "Material",
	}}
	cache.IndexCachedContent(cc)
	const label = "Open in Materials Workspace"
	for _, option := range AssetActions(ed, cc.Id(), "") {
		if option.Label == label {
			t.Fatal("offered a disabled workspace")
		}
	}

	source, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	source.Doc.Name = "Clicked glass"
	raw, err := json.Marshal(struct{ Studio ms.State }{source})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.pfs.FullPath(cc.Path), raw, 0644); err != nil {
		t.Fatal(err)
	}
	ed.studio = &material_workspace.Workspace{}
	if err := ed.studio.Initialize(ed); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ed.studio.Shutdown)
	w.addContentBatch([]string{cc.Id()})
	tile := w.el(cc.Id())
	if got := w.referenceActions(tile)[0].Label; got != label {
		t.Fatalf("first action = %q, want %q", got, label)
	}
	w.Host.SetSimulationPaused(true)
	tile.UI.ExecuteEvent(ui.EventTypeRightClick)
	if !context_menu.IsOpen() || !ed.blurred {
		t.Fatal("right-click did not open the asset menu")
	}
	w.Host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyDown)
	w.Host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
	w.Host.Update(1.0 / 60)
	if context_menu.IsOpen() || ed.blurred || ed.active != "material" {
		t.Fatalf("menu did not transfer focus to Materials, active = %q", ed.active)
	}
	got, err := ed.studio.AutomationState()
	if err != nil {
		t.Fatal(err)
	}
	if got["id"] != cc.Id() || got["state"].(ms.State).Doc.Name != source.Doc.Name || got["dirty"] != false {
		t.Fatalf("unexpected Studio asset %v, dirty = %v", got["id"], got["dirty"])
	}
}
