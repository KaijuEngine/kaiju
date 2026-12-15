package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestIsolatedShadowKeySnapshots(t *testing.T) {
	device := &GPUDevice{}
	v := newRenderView(RenderViewOptions{}, 0)
	scene := LightsForRender{Lights: []Light{NewLight(device, nil, nil, LightTypePoint)}}
	sky := SkyEnvironment{SunDirection: matrix.Vec3Up(), SunRadiance: matrix.Vec3One()}
	v.SetIsolatedSky(device, sky)
	first := newRenderViewFrame(v)
	sky.SunDirection = matrix.Vec3Right()
	v.SetIsolatedSky(device, sky)
	second := newRenderViewFrame(v)
	a, b := first.Options.localLights(scene), second.Options.localLights(scene)
	if a.directionalShadowLightIndex() != 0 || b.directionalShadowLightIndex() != 0 || a.Lights[0].direction != matrix.Vec3Down() || b.Lights[0].direction != sky.SunDirection.Negative() {
		t.Fatal("isolated key lost its captured orientation or shadow ownership")
	}
	v.SetSkyLightOnly(false)
	restored := v.Options()
	if restored.localLights(scene).Lights[0].Type() != LightTypePoint || scene.directionalShadowLightIndex() != -1 {
		t.Fatal("preview changed Stage lighting")
	}
}
