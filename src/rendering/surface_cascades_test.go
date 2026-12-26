// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"runtime"
	"testing"

	"kaijuengine.com/matrix"
)

func TestMaskedSurfaceInstanceCoverage(t *testing.T) {
	// Use a separate texture instance. Only its root owns the program.
	d := parameterShader(t)
	d.Properties[0].ID = "opacity"
	d.Properties[1].ID = "metallic"
	d.Properties[2].ID = "tint"
	info := d.Compile()
	inst := NewShader(info).NewPropertyDrawInstance()
	if err := inst.SetColor("tint", matrix.ColorWhite()); err != nil {
		t.Fatal(err)
	}
	base := &Texture{rayImage: newRayImage(1, 1, []byte{255, 255, 255, 128})}
	orm := &Texture{rayImage: newRayImage(1, 1, []byte{255, 255, 0, 255})}
	root := &Material{shaderInfo: info, programConfig: &materialProgramConfig{
		pipeline: "pbr_masked.shaderpipeline", alphaCutoff: .83,
		textures: []MaterialTextureData{{Label: "ormMap"}, {Label: "baseMap"}},
	}}
	mat := root.CreateInstance([]*Texture{orm, base})
	var prior surfaceMaterial
	for _, alpha := range []float32{.25, 1} {
		if err := inst.SetFloat("opacity", alpha); err != nil {
			t.Fatal(err)
		}
		m, ok := surfaceFactors(mat, inst)
		if !ok || m.base != base.rayImage || m.orm != orm.rayImage || m.cutoff != .83 ||
			m.opacity != matrix.Float(alpha) || m == prior {
			t.Fatal("lost masked coverage or instance update", m)
		}
		prior = m
	}
	runtime.KeepAlive(root)
}
