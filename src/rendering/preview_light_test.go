package rendering

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestPreviewLayerAndSkyKeyAreViewLocal(t *testing.T) {
	scene := newRenderView(RenderViewOptions{LayerMask: RenderLayerAll}, 0)
	studio := newRenderView(RenderViewOptions{LayerMask: RenderLayerMaterialPreview}, 1)
	sample := Drawing{Layer: RenderLayerMaterialPreview}
	if scene.MatchesDrawing(&sample) || !studio.MatchesDrawing(&sample) || studio.MatchesDrawing(&Drawing{}) {
		t.Fatal("preview layer leaked")
	}
	env := SkyEnvironment{Exposure: 1, SunRadiance: matrix.Vec3{2, 1, .5}, SunDirection: matrix.Vec3{0, 3, 4}}
	studio.SetSkyEnvironment(env)
	studio.SetSkyLightOnly(true)
	snapshot := newRenderViewFrame(studio)
	studio.SetSkyLightOnly(false)
	if !snapshot.Options.SkyLightOnly || scene.Options().SkyLightOnly || studio.Options().SkyLightOnly {
		t.Fatal("mutable sky snapshot")
	}
	var ubo GlobalShaderData
	ubo.CascadeCount = 3
	ubo.setSkyKey(snapshot.Options.Sky)
	l := ubo.LightInfos[0]
	if l.Intensity != 1 || l.Diffuse != env.SunRadiance || !matrix.Vec3ApproxTo(l.Direction, matrix.Vec3{0, -.6, -.8}, 1e-5) || l.ShadowIndex != -1 || ubo.CascadeCount != 0 {
		t.Fatalf("bad isolated key %+v", l)
	}
}
