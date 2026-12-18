package editor

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/dialogue_workspace"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestDialogueProjectWorkspaceIsolation(t *testing.T) {
	open := func() *Editor {
		t.Helper()
		root := t.TempDir()
		for _, dir := range []string{pfs.DatabaseFolder, pfs.ContentFolder, pfs.StockFolder} {
			if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "database/project.json"), []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}
		ed := &Editor{activeWorkspaces: map[string]editor_workspace.Workspace{}}
		if err := ed.project.Open(root); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ed.ProjectFileSystem().Close() })
		ed.loadDialoguePlugin()
		ed.initializeActions()
		ed.reconcileWorkspaces()
		return ed
	}
	ed := open()
	id := dialogue_workspace.ID
	baseline := ed.visibleWorkspaceTabs()
	if len(baseline) == 0 {
		t.Fatal("no baseline workspaces")
	}
	verify := func(ed *Editor, enabled bool) {
		t.Helper()
		_, registered := ed.RegisteredWorkspace(id)
		_, palette := ed.actions.Registry().Definition(openWorkspaceActionID(id))
		tabs := ed.visibleWorkspaceTabs()
		if registered != enabled || palette != enabled || ed.DialogueEnabled() != enabled {
			t.Fatalf("plugin=%t registered=%t palette=%t", ed.DialogueEnabled(), registered, palette)
		}
		if enabled {
			if len(tabs) != len(baseline)+1 || tabs[len(tabs)-1].ID != id {
				t.Fatalf("unexpected Dialogue layout %v", tabs)
			}
			tabs = tabs[:len(tabs)-1]
		}
		if !slices.Equal(tabs, baseline) {
			t.Fatalf("unrelated tabs changed from %v to %v", baseline, tabs)
		}
	}
	verify(ed, false)
	if err := ed.SetDialogueEnabled(true); err != nil {
		t.Fatal(err)
	}
	ed.reconcileWorkspaces()
	verify(ed, true)
	other := open()
	other.settings.Workspaces = slices.Clone(ed.settings.Workspaces)
	other.reconcileWorkspaces()
	verify(other, false)
	verify(ed, true)
	if err := ed.SetDialogueEnabled(false); err != nil {
		t.Fatal(err)
	}
	ed.reconcileWorkspaces()
	ed.loadDialoguePlugin()
	verify(ed, false)
}
