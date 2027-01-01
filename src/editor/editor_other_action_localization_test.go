package editor

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/engine"
)

func TestLocalizedActionPalette(t *testing.T) {
	m, err := loadEditorMessages(os.DirFS(".."), "", "fr-CA")
	if err != nil {
		t.Fatal(err)
	}
	ed := &Editor{host: &engine.Host{Messages: m}, currentWorkspace: &workspaceActionTestWorkspace{id: "settings"}}
	ed.history.Initialize(8)
	ed.initializeActions()
	if def, ok := ed.actions.Registry().Definition(openWorkspaceActionID("settings")); !ok || !strings.Contains(def.Label, m.Text("editor.settings")) {
		t.Fatalf("workspace action registered without current locale: %q", def.Label)
	}
	// Registry enumeration is sorted by translated label. Compare by action ID.
	bindings := func() map[editor_action.ActionID][]editor_action.ActionBinding {
		byID := make(map[editor_action.ActionID][]editor_action.ActionBinding)
		for _, b := range ed.actions.DefaultBindings() {
			byID[b.Action] = append(byID[b.Action], b)
		}
		return byID
	}
	before := bindings()
	for _, locale := range []string{"fr-CA", "pt-PT", "it", "de", "es", "en"} {
		if err := m.SetLocale(locale); err != nil {
			t.Fatal(err)
		}
		ed.translateActions()
		want := map[editor_action.ActionID]string{
			ActionEditorOpenBuild:             m.Text("editor.action.EditorOpenBuild.label"),
			ActionStageRunPreview:             m.Text("editor.action.StageRunPreview.label"),
			ActionMeshTerrainSave:             m.Text("editor.action.MeshTerrainSave.label"),
			ActionEditorSaveStage:             m.Text("editor.saveStage.label"),
			openWorkspaceActionID("settings"): m.Text("editor.settings"),
		}
		for _, entry := range ed.actions.PaletteEntries() {
			if label, ok := want[entry.ID]; ok {
				if strings.HasPrefix(entry.Label, "[") || !strings.Contains(entry.Label, label) || entry.Description == "" || strings.HasPrefix(entry.Description, "[") {
					t.Errorf("%s: %s returned %q (%q)", locale, entry.ID, entry.Label, entry.Description)
				}
				delete(want, entry.ID)
			}
		}
		if len(want) != 0 || !reflect.DeepEqual(before, bindings()) {
			t.Fatalf("%s: missing palette entries %v or modified bindings", locale, want)
		}
	}
}
