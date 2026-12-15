package editor_theme_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/ui/markup/css/rules"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

const uiDir = "../editor_embedded_content/editor_content/editor/ui"

func TestPalette(t *testing.T) {
	css, err := os.ReadFile(filepath.Join(uiDir, "base.css"))
	if err != nil {
		t.Fatal(err)
	}
	sheet := rules.NewStyleSheet()
	sheet.Parse(string(css), windowing.NewHeadless(1280, 720))
	check := func(name, want string) {
		t.Helper()
		if value := sheet.CustomVars["--"+name]; len(value) != 1 || !strings.EqualFold(value[0], want) {
			t.Errorf("--%s = %v, native controls use %s", name, value, want)
		}
	}
	for name, color := range map[string]matrix.Color{
		"base": editor_theme.Base, "panel": editor_theme.Panel, "header": editor_theme.Header,
		"line": editor_theme.Line, "input": editor_theme.Input, "edge": editor_theme.Edge,
		"text": editor_theme.Text, "subtle": editor_theme.Subtle, "hot": editor_theme.Hot,
		"red": editor_theme.Red, "selected": editor_theme.Selected, "hover": editor_theme.Hover,
	} {
		check(name, strings.TrimSuffix(color.Hex(), "ff"))
	}
	check("ed-menu-bar-height", fmt.Sprintf("%dpx", common_workspace.MenuBarHeight))
	check("ed-status-bar-height", fmt.Sprintf("%dpx", common_workspace.StatusBarHeight))
}

func TestEditorDocumentsLoadBase(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(uiDir, "*", "*.go.html"))
	if err != nil || len(files) == 0 {
		t.Fatalf("discover editor templates: %v", err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		head, _, document := strings.Cut(string(data), "</head>")
		if !document {
			continue // UI Studio fragments share their parent's style sheet.
		}
		theme := strings.Index(head, `href="kaiju:theme"`)
		base := strings.Index(head, `href="editor/ui/base.css"`)
		if theme < 0 || base < theme {
			t.Errorf("%s should load editor/ui/base.css after kaiju:theme", file)
		}
	}
}
