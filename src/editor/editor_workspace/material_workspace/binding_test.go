package material_workspace

import (
	"slices"
	"strings"
	"testing"

	entry "kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/rendering"
)

func TestResponseBindingHistory(t *testing.T) {
	target := &editor_stage_manager.StageEntity{}
	a, old, z, next := &entry.EntityDataEntry{}, &entry.EntityDataEntry{}, &entry.EntityDataEntry{}, &entry.EntityDataEntry{}
	for _, v := range []*entry.EntityDataEntry{a, old, z} {
		target.AddDataBinding(v)
	}
	change := bindingChange{target: target, before: old, after: next, index: 1}
	for _, step := range []struct {
		call func()
		want []*entry.EntityDataEntry
	}{
		{change.Redo, []*entry.EntityDataEntry{a, next, z}},
		{change.Undo, []*entry.EntityDataEntry{a, old, z}},
		{change.Redo, []*entry.EntityDataEntry{a, next, z}},
	} {
		step.call()
		if !slices.Equal(target.DataBindings(), step.want) {
			t.Fatal("binding order changed")
		}
	}
	detach := bindingChange{target: target, before: next, index: 1}
	detach.Redo()
	if !slices.Equal(target.DataBindings(), []*entry.EntityDataEntry{a, z}) {
		t.Fatal("binding removal")
	}
	detach.Undo()
	if !slices.Equal(target.DataBindings(), []*entry.EntityDataEntry{a, next, z}) {
		t.Fatal("detach undo")
	}
}

func TestPaintPreviewUVChecks(t *testing.T) {
	cache := rendering.NewMeshCache(nil, nil)
	preview := studioPreview{shape: rendering.NewMeshTexturableCube(&cache), meshID: "cube"}
	info := preview.checkUV()
	if !info.available || !strings.Contains(strings.Join(info.warnings, " "), "Overlapping") {
		t.Fatal(info)
	}
	preview = studioPreview{shape: rendering.NewMeshQuad(&cache), meshID: "plane"}
	if info := preview.checkUV(); !info.available || len(info.warnings) != 0 {
		t.Fatal(info)
	}
	preview = studioPreview{shape: &rendering.Mesh{}}
	if info := preview.checkUV(); info.available || len(info.warnings) == 0 {
		t.Fatal(info)
	}
}
