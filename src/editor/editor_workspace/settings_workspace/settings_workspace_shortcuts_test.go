/******************************************************************************/
/* settings_workspace_shortcuts_test.go                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package settings_workspace

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type shortcutTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	service *editor_action.Service
	blurred int
}

func (e *shortcutTestEditor) Actions() *editor_action.Service { return e.service }
func (e *shortcutTestEditor) BlurInterface()                  { e.blurred++ }
func (e *shortcutTestEditor) FocusInterface()                 { e.blurred-- }

func TestShortcutProfilePrompts(t *testing.T) {
	if !build.Debug {
		t.Skip("overlay inspection requires debug")
	}
	dir := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(dir, "Roaming"))
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	settingsDir, err := filesystem.GameDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(dir, settingsDir); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("settings path is outside test directory")
	}
	db, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	host := engine.NewHost("Shortcuts", nil, db)
	host.Window = windowing.NewHeadless(1280, 720)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	ed := &shortcutTestEditor{service: editor_action.NewService()}
	w := &SettingsWorkspace{editor: ed, editorSettings: &editor_settings.Settings{}}
	w.Host = host
	previous := markup.InspectDocument
	defer func() { markup.InspectDocument = previous }()
	var prompt *document.Document
	markup.InspectDocument = func(_ string, doc *document.Document) { prompt = doc }
	click := func(choice string) {
		t.Helper()
		if prompt == nil || ed.blurred != 1 {
			t.Fatal("missing modal confirmation")
		}
		el, ok := prompt.GetElementById(choice)
		if !ok {
			t.Fatal(choice)
		}
		el.UI.ExecuteEvent(ui.EventTypeClick)
		if ed.blurred != 0 {
			t.Fatal("editor still blurred")
		}
		prompt = nil
	}
	w.writeShortcutProfile(dir, "empty")
	path := filepath.Join(dir, "empty.json")
	w.editorSettings.ActionBindings = []editor_action.ActionBinding{{Action: "unloaded"}}
	for _, choice := range []string{"cancel", "confirm"} {
		if err := w.readShortcutProfile(path); err != nil {
			t.Fatal(err)
		}
		if len(w.editorSettings.ActionBindings) != 1 {
			t.Fatal("import applied before confirmation")
		}
		click(choice)
	}
	if len(w.editorSettings.ActionBindings) != 0 {
		t.Fatal("confirmed import did not replace the profile")
	}
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, choice := range []string{"cancel", "confirm"} {
		w.writeShortcutProfile(dir, "empty")
		if data, err := os.ReadFile(path); err != nil || string(data) != "old" {
			t.Fatal("export applied before confirmation")
		}
		click(choice)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) == "old" {
		t.Fatal("confirmed export did not replace the file")
	}
}

func TestRestoreShortcutKeepsOtherAssignments(t *testing.T) {
	binding := func(action editor_action.ActionID, key hid.KeyboardKey) editor_action.ActionBinding {
		return editor_action.ActionBinding{Action: action, Workspace: "stage", Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(key)}}}
	}
	defaults := []editor_action.ActionBinding{binding("move", hid.KeyboardKeyW), binding("other", hid.KeyboardKeyR)}
	user := []editor_action.ActionBinding{
		{Action: "move", Workspace: "stage", Enabled: false},
		binding("other", hid.KeyboardKeyW), binding("other", hid.KeyboardKeyE),
		binding("extra", hid.KeyboardKeyT),
	}
	next, conflicts := restoreShortcut(defaults, user, editor_action.EffectiveBindings(defaults, user), "move", "stage", nil)
	if len(conflicts) != 1 || len(next) != 2 || len(user) != 4 || user[1].Action != "other" {
		t.Fatalf("conflicts %v, proposed overrides %v", conflicts, next)
	}
	for action, key := range map[editor_action.ActionID]hid.KeyboardKey{"move": hid.KeyboardKeyW, "other": hid.KeyboardKeyE, "extra": hid.KeyboardKeyT} {
		got := editor_action.BindingsForAction(defaults, next, action, "stage")
		if len(got) != 1 || !editor_action.ChordsEqual(got[0].Chord, binding(action, key).Chord) {
			t.Fatalf("unexpected bindings for %s: %v", action, got)
		}
	}
}

func TestShortcutTextMatchesFilter(t *testing.T) {
	haystack := "Stage Save Stage editor.saveStage Ctrl/Cmd+S Saves the current stage"
	for _, query := range []string{
		"",
		"save",
		"stage save",
		"ctrl/cmd+s",
		"stage current",
	} {
		if !shortcutTextMatchesFilter(haystack, query) {
			t.Fatalf("expected query %q to match", query)
		}
	}
}

func TestShortcutTextMatchesFilterRequiresAllTokens(t *testing.T) {
	haystack := "Stage Save Stage editor.saveStage Ctrl/Cmd+S"
	for _, query := range []string{
		"save missing",
		"content ctrl/cmd+s",
	} {
		if shortcutTextMatchesFilter(haystack, query) {
			t.Fatalf("expected query %q to not match", query)
		}
	}
}
