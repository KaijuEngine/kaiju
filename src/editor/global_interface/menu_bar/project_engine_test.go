package menu_bar

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/localization"
)

func TestEngineDiagnosticPreservesCLIAndCheckout(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.SetLocale("de-AT"); err != nil {
		t.Fatal(err)
	}
	project, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	checkout := filepath.Join(t.TempDir(), "SDK 100% {path}")
	if err := os.Mkdir(checkout, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "go.mod"), []byte("module kaijuengine.com\n"), 0644); err != nil {
		t.Fatal(err)
	}
	config := pfs.EngineConfig{Mode: "custom", Path: checkout}
	_, _, err = project.ResolveEngine(config, false)
	if err == nil {
		t.Fatal("empty checkout unexpectedly usable")
	}
	got := engineDiagnostic(messages, err)
	if !strings.Contains(got, checkout) || !strings.Contains(got, "engine/host.go") || !strings.Contains(got, messages.Text("editor.enginePrompt.mode.custom")) || strings.Contains(got, "[editor.") {
		t.Fatalf("lost location or localized mode in %q", got)
	}
	if err.Error() != "incomplete custom engine at "+checkout+": missing engine/host.go" {
		t.Fatalf("CLI diagnostic changed: %v", err)
	}
}

func TestEngineDiagnosticPreservesExternalDetails(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.SetLocale("es"); err != nil {
		t.Fatal(err)
	}
	const path = "C:\\SDK\\{reason} (editor provides custom)"
	cause := errors.New("external error: timeout 50% {path}")
	if got := engineDiagnostic(messages, cause); got != cause.Error() {
		t.Fatalf("external error changed: %q", got)
	}
	for _, tc := range []struct {
		err    error
		values []string
	}{
		{fmt.Errorf("read managed SDK %s: %w", path, cause), []string{path, cause.Error()}},
		{fmt.Errorf("managed SDK old is missing from %s (editor provides current), restore it or explicitly upgrade the project", path), []string{path, "old", "current"}},
		{fmt.Errorf("update %s: %w", path, errors.Join(cause, os.ErrPermission)), []string{path, cause.Error(), os.ErrPermission.Error()}},
	} {
		got := engineDiagnostic(messages, tc.err)
		if got == tc.err.Error() || strings.Contains(got, "[editor.") {
			t.Errorf("untranslated engine error: %s", got)
		}
		for _, part := range tc.values {
			if !strings.Contains(got, part) {
				t.Errorf("lost %q in %s", part, got)
			}
		}
	}
}
