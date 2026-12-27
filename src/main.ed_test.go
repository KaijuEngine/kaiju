//go:build editor && !rawsrc

package main

import (
	"bytes"
	"io/fs"
	"os"
	"testing"

	"kaijuengine.com/editor/project/project_file_system"
)

// Run with both ordinary go test and the compressed build overlay. Check the
// actual filesystem installed by init, including the template from issue #978.
func TestEditorSources(t *testing.T) {
	src := project_file_system.EngineFS
	for _, name := range []string{"src.zip", "kaiju-build.zip"} {
		if _, err := fs.Stat(src, name); err == nil {
			t.Errorf("unexpected nested archive %s", name)
		}
	}
	for _, name := range []string{
		"editor/editor_embedded_content/editor_content/editor/ui/workspace/stage_workspace_hierarchy.go.html",
		"editor/editor_workspace/stage_workspace/panel_resize.go",
		"engine/host.go", "go.mod", "main.ed.sources.go", "main.ed.packed.go",
	} {
		want, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := src.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("stale editor source %s", name)
		}
	}
}
