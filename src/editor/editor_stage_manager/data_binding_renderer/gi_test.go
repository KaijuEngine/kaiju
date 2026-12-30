package data_binding_renderer

import (
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	shaders "kaijuengine.com/registry/shader_data_registry"
	"testing"
)

func TestGIVolumeBoundsPreview(t *testing.T) {
	h, m, e, _ := newConstraintRendererTestStage()
	d := constraintTestEntry(&light.GIVolume{Enabled: true, Mode: "include", Size: matrix.Vec3{3, 4, 5}})
	r := make(giPreviews)
	r.Attached(h, m, e, d)
	r.Show(h, e, d)
	p := r[d]
	e.Transform.SetPosition(matrix.Vec3{3, 2, 1})
	e.Transform.SetScale(matrix.Vec3{2, 1, 3})
	h.LateUpdater.Update(0)
	if p.bounds.WorldPosition() != (matrix.Vec3{3, 2, 1}) || p.bounds.Scale() != (matrix.Vec3{6, 4, 15}) {
		t.Fatal(p.bounds.WorldPosition(), p.bounds.Scale())
	}
	r.Detatched(h, m, e, d)
	if p.update.IsValid() || p.wire != nil || len(r) != 0 {
		t.Fatal("volume survived detachment")
	}
}

func TestGIContributionPreview(t *testing.T) {
	h, m, e, _ := newConstraintRendererTestStage()
	d := constraintTestEntry(&light.GIContribution{Mode: "disabled"})
	r := make(giPreviews)
	r.Attached(h, m, e, d)
	e.StageData.ShaderData = shaders.Create("basic")
	e.OnSurfaceChanged.Execute()
	if !shaders.StandardShaderDataFlagsTest(e.StageData.ShaderData, shaders.ShaderDataStandardFlagNoBakedGI) {
		t.Fatal("late surface did not inherit disabled GI")
	}
	r.Detatched(h, m, e, d)
	if shaders.StandardShaderDataFlagsTest(e.StageData.ShaderData, shaders.ShaderDataStandardFlagNoBakedGI) {
		t.Fatal("disabled flag survived detachment")
	}
}
