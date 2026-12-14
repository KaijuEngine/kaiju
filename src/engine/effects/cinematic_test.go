package effects

import (
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func TestCinematicMaterialSelection(t *testing.T) {
	for _, test := range []struct {
		additive, distortion bool
		standard, cinematic  string
	}{
		{false, false, assets.MaterialDefinitionVFX, assets.MaterialDefinitionVFXCinematic},
		{true, false, assets.MaterialDefinitionVFXAdditive, assets.MaterialDefinitionVFXCinematicAdditive},
		{false, true, assets.MaterialDefinitionVFXDistortion, assets.MaterialDefinitionVFXCinematicDistortion},
	} {
		standard := effectMaterial(vfx.Cinematic{}, test.additive, test.distortion, false)
		c := vfx.Cinematic{Flow: matrix.Vec2{0, 1}}
		active := effectMaterial(c, test.additive, test.distortion, false)
		debug := effectMaterial(c, test.additive, test.distortion, true)
		if standard != test.standard || active != test.cinematic || debug != assets.MaterialDefinitionVFXCinematicAdditive {
			t.Fatalf("unexpected standard / cinematic / overdraw selection %q / %q / %q", standard, active, debug)
		}
	}
}

func TestCinematicPushConstants(t *testing.T) {
	c := vfx.Cinematic{Lighting: "lit", Volume: true, Voxels: 8, Density: 2, Scattering: -.5, Shadow: .4,
		Erosion: .75, Edge: 2, Fresnel: 1, Flow: matrix.Vec2{-.5, .2}}
	want := rendering.VFXSurface{Optics: matrix.Vec4{1, 1, 2, -.5}, Surface: matrix.Vec4{.4, .75, 2, 1},
		Controls: matrix.Vec4{-.5, .2, -8, 1}}
	if got := effectSurface(c, true); *got != want {
		t.Fatalf("volume push constants %+v", got)
	}
	for i, pattern := range []string{"rings", "veins", "cells", "rays"} {
		got := effectSurface(vfx.Cinematic{Pattern: pattern, Frequency: 5, Lighting: "lit", Normal: "map"}, false)
		if got.Optics != (matrix.Vec4{1, matrix.Float(i + 2), 5, 0}) || got.Controls != (matrix.Vec4{0, 0, 1, 0}) {
			t.Fatalf("%s push constants %+v", pattern, got)
		}
	}
}
