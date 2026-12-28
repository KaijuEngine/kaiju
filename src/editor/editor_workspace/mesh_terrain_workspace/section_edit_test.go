package mesh_terrain_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/automation"
)

func TestSectionEditWorkspace(t *testing.T) {
	w := terrainCameraFixture(t)
	s := w.session
	w.selectTool("inspect")
	if _, err := w.SetTerrainView(map[string]any{"selection": map[string]any{"mode": "group", "ids": []int{1, 2}}}); err != nil {
		t.Fatal(err)
	}
	w.view.chooseSectionEdit("merge")
	if w.preview == nil || !slices.Equal(w.preview.Mesh.Sections, []int{0, 0}) || !slices.Equal(s.Mesh.Sections, []int{0, 1}) {
		t.Fatal("merge must preview only")
	}
	if got := w.el("editGroups").UI.ToInput().Text(); got != "1 2" {
		t.Fatal("missing inspector group IDs", got)
	}
	if err := w.acceptToolPreview(); err != nil || !s.Undo() || !slices.Equal(s.Mesh.Sections, []int{0, 1}) {
		t.Fatal("undo selection", err)
	}
	input := func(tool, key string, ids []int) error {
		return w.SetTerrainTool(automation.TerrainToolInput{Revision: w.inspectorState()["revision"].(string), Tool: tool,
			Settings: automation.Args{"selection": automation.Args{key: ids}}})
	}
	if err := input("resection", "groups", []int{1, 3}); err == nil {
		t.Fatal("missing section was accepted")
	}
	if err := input("resection", "groups", []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if err := input("split", "faces", []int{2}); err != nil {
		t.Fatal(err)
	}
	if err := w.apply(); err != nil || !slices.Equal(s.Mesh.Sections, []int{0, 2}) {
		t.Fatal("selection split", err, s.Mesh.Sections)
	}
}
