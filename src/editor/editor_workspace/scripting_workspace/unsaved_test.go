package scripting_workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPendingScripts(t *testing.T) {
	var w Workspace
	if len(w.UnsavedChanges()) != 0 || len(w.pendingScripts(starter, "")) != 0 {
		t.Fatal("untouched script")
	}
	w.history = []string{"return 1"}
	w.draft = "return 2"
	if items := w.pendingScripts("return 1", ""); len(items) != 1 {
		t.Fatal("expected only parked draft")
	}
	if items := w.pendingScripts("return 3", "return 4"); len(items) != 3 {
		t.Fatal("missing edited history entry or recording")
	}
	w.markScriptSaved("return 2")
	if len(w.pendingScripts("return 1", "")) != 0 {
		t.Fatal("saved draft listed again")
	}
	if len(w.pendingScripts("return 3", "return 3")) != 1 {
		t.Fatal("duplicate script")
	}
}

func TestWriteScript(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Stage.lua")
	for _, text := range []string{"return 42", "return '龍'\n"} {
		if err := writeScript(path, text); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != text {
			t.Fatalf("reopened %q: %v", data, err)
		}
	}
	if writeScript(filepath.Join(dir, "Stage"), "oops") == nil {
		t.Fatal("silently changed the selected path")
	}
}
