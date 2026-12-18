package graph_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Check the graph implementations directly. Editor-wide registries can
// discover many workspaces, but their backing graph types remain independent.
func TestGraphEditorsIndependentOfDialogue(t *testing.T) {
	root := filepath.FromSlash("../../..")
	for _, dir := range []string{
		"engine/systems/graph", "materials", "vfx",
		"editor/authoring/materialstudio", "editor/authoring/vfxdoc",
		"editor/editor_workspace/material_workspace", "editor/editor_workspace/vfx_workspace",
		"editor/editor_workspace/animation_workspace",
	} {
		t.Run(dir, func(t *testing.T) {
			folder := filepath.Join(root, filepath.FromSlash(dir))
			entries, err := os.ReadDir(folder)
			if err != nil {
				t.Fatal(err)
			}
			files := 0
			for _, entry := range entries {
				name := entry.Name()
				if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
					continue
				}
				files++
				file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(folder, name), nil, parser.ImportsOnly)
				if err != nil {
					t.Fatal(err)
				}
				for _, spec := range file.Imports {
					path, err := strconv.Unquote(spec.Path.Value)
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(path, "/dialogue") {
						t.Errorf("%s imports %s", name, path)
					}
				}
			}
			if files == 0 {
				t.Fatal("no graph source checked")
			}
		})
	}
}
