// Copyright (c) 2015-present Brent Farris. MIT License.

package editor_stage_manager

import (
	"runtime"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	shaders "kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestProbeReceiverEditorPolicy(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("WebGPU uses live lighting")
	}
	db := assets.NewMockDB(nil)
	host := engine.NewHost("editor", nil, db)
	*host.MeshCache() = rendering.NewMeshCache(&rendering.GPUDevice{}, db)
	view, _ := host.RenderViews.Default()
	p, _ := lighting.Preset("performance")
	p.BakedGI = lighting.BakedGI{Enabled: true, Sampling: "vertex"}
	if err := view.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	m := StageManager{host: host}
	original := rendering.NewMeshPlane(host.MeshCache())
	e := &StageEntity{}
	e.Transform.SetupRawTransform()
	e.Transform.SetScale(matrix.Vec3{8, 1, 8})
	e.StageData.Mesh = original
	e.StageData.ShaderData = shaders.Create("pbr")
	e.StageMaterial(&rendering.Material{IsLit: true})
	m.entities = []*StageEntity{e}
	m.SetProbeView(view)
	if m.probeMesh(e) != original {
		t.Fatal("modified before bake")
	}
	field, err := lighting.NewProbeField([]lighting.ProbeGrid{{Spacing: 1, Size: [3]int{3, 3, 3}}})
	if err != nil {
		t.Fatal(err)
	}
	view.SetProbeField(field)
	m.SetProbeView(view)
	if m.probeMesh(e) == original || e.StageData.Mesh != original {
		t.Fatal("preview must change only the rendered mesh")
	}
	p.BakedGI.Sampling = "pixel"
	if err := view.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	m.SetProbeView(view)
	if m.probeMesh(e) != original {
		t.Fatal("pixel mode retained preview subdivision")
	}
}
