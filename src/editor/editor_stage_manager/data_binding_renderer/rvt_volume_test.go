package data_binding_renderer

import (
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	material "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
)

func TestRVTVolumeBoundsPreview(t *testing.T) {
	h, m, e, _ := newConstraintRendererTestStage()
	g := codegen.GeneratedTypeFromValue(material.RVTVolumeKey(), material.RVTVolume{})
	entry := &entity_data_binding.EntityDataEntry{}
	if err := entry.LoadSaved(g, 1, map[string]any{"Minimum": matrix.Vec3{-10, -2, -8}, "Maximum": matrix.Vec3{14, 6, 8}}, true); err != nil {
		t.Fatal(err)
	}
	r := make(rvtVolumes)
	r.Attached(h, m, e, entry)
	defer r.Detatched(h, m, e, entry)
	r.Show(h, e, entry)
	p := r[entry]
	if p.bounds.WorldPosition() != (matrix.Vec3{2, 2, 0}) || p.bounds.Scale() != (matrix.Vec3{24, 8, 16}) {
		t.Fatal("incorrect projection box")
	}
	e.Transform.SetPosition(matrix.Vec3{40, 0, 0})
	entry.SetFieldByName("Maximum", matrix.Vec3{20, 6, 8})
	r.Update(h, e, entry)
	if p.bounds.WorldPosition() != (matrix.Vec3{5, 2, 0}) || p.bounds.Scale()[0] != 30 {
		t.Fatal("projection box followed marker transform")
	}
	r.Hide(h, e, entry)
	if p.selected || p.wire != nil {
		t.Fatal("wire remained after deselection")
	}
}
