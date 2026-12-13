/******************************************************************************/
/* global_shader_data_test.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestViewLightsMatchTheirOwnGlobals(t *testing.T) {
	g := &GPUDevice{}
	left := cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3{-10, 2, 6})
	right := cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3{10, 2, 6})
	left.SetLookAt(matrix.Vec3Zero())
	right.SetLookAt(matrix.Vec3Zero())
	// The cameras can already be clean when a view changes or first appears.
	left.NewFrame()
	right.NewFrame()
	views := []RenderViewFrame{
		newRenderViewFrame(newRenderView(RenderViewOptions{Name: DefaultRenderViewName, Camera: cameras.NewSnapshotCamera(left)}, 0)),
		newRenderViewFrame(newRenderView(RenderViewOptions{Name: "right", Camera: cameras.NewSnapshotCamera(right)}, 1)),
	}
	var uniforms [2]GlobalShaderData
	g.globalUniforms = map[*RenderView]*globalUniformBufferSet{nil: {}, views[1].Key(): {}}
	for i, view := range views {
		g.globalUniformsForView(view.Key()).mapped[0] = unsafe.Pointer(&uniforms[i])
	}
	sun := NewLight(g, nil, nil, LightTypeDirectional)
	sun.SetCastsShadows(true)
	sun.ResetFrameDirty()
	lights := LightsForRender{Lights: []Light{sun}}
	update := func() {
		if err := g.updateGlobalUniformBuffers(views, nil, nil, lights, 1); err != nil {
			t.Fatal(err)
		}
	}
	update()
	if n := testing.AllocsPerRun(100, update); n != 0 {
		t.Fatalf("warmed per-view light update allocated %v times", n)
	}
	if lights.Lights[0] != sun {
		t.Fatal("preparing view uniforms changed the captured frame")
	}
	if uniforms[0].VertLights[0].Matrix == uniforms[1].VertLights[0].Matrix {
		t.Fatal("different views produced identical cascades")
	}
	for i, view := range views {
		state := &g.globalUniformsForView(view.Key()).lights
		if state.count != 1 || state.values[0].lightSpaceMatrix != uniforms[i].VertLights[0].Matrix {
			t.Fatalf("view %d culling matrices disagree with the shader", i)
		}
	}
	previous := uniforms
	lights.Lights[0].SetIntensity(3)
	left.SetShadowDistance(20)
	views[0].Camera().(*cameras.SnapshotCamera).Capture(left)
	update()
	if uniforms[0].VertLights[0].Matrix == previous[0].VertLights[0].Matrix ||
		uniforms[1].VertLights[0].Matrix != previous[1].VertLights[0].Matrix ||
		uniforms[1].LightInfos[0].Intensity != 3 {
		t.Fatal("per-view cascade invalidation or lighting update was lost")
	}
	lights.Lights[0].SetDirection(matrix.Vec3{-1, -1, 0})
	update()
	if uniforms[1].VertLights[0].Matrix == previous[1].VertLights[0].Matrix {
		t.Fatal("changed sun direction retained a stale shadow projection")
	}
	lights.Lights = nil
	update()
	if g.globalUniforms[nil].lights.values[0].IsValid() || uniforms[0].LightInfos[0] != (GPULightInfo{}) {
		t.Fatal("removed light retained in view state")
	}
}

func TestGlobalShaderDataForCameraStoresPerViewData(t *testing.T) {
	uiCamera := cameras.NewStandardCameraOrthographic(800, 600, 800, 600, matrix.Vec3{0, 0, 250})
	leftCamera := cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3{-4, 2, -6})
	leftCamera.SetLookAt(matrix.Vec3Zero())
	rightCamera := cameras.NewStandardCamera(640, 240, 640, 240, matrix.Vec3{4, 2, -6})
	rightCamera.SetLookAt(matrix.Vec3Zero())

	left := globalShaderDataForCamera(leftCamera, uiCamera, LightsForRender{}, 1.5, matrix.Vec2{320, 240})
	right := globalShaderDataForCamera(rightCamera, uiCamera, LightsForRender{}, 1.5, matrix.Vec2{640, 240})
	if left.View == right.View {
		t.Fatalf("view matrices should differ between cameras")
	}
	if left.Projection == right.Projection {
		t.Fatalf("projection matrices should differ between view sizes")
	}
	if left.ScreenSize != (matrix.Vec2{320, 240}) || right.ScreenSize != (matrix.Vec2{640, 240}) {
		t.Fatalf("screen sizes were not stored per view: left=%v right=%v", left.ScreenSize, right.ScreenSize)
	}
	if left.CameraPosition == right.CameraPosition {
		t.Fatalf("camera positions should differ between views")
	}
}

func TestGlobalShaderDataAssignsOnlyOneDirectionalShadowSlot(t *testing.T) {
	camera := cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3{0, 2, -6})
	device := &GPUDevice{}
	first := NewLight(device, nil, nil, LightTypeDirectional)
	first.SetCastsShadows(true)
	second := NewLight(device, nil, nil, LightTypeDirectional)
	second.SetCastsShadows(true)
	point := NewLight(device, nil, nil, LightTypePoint)
	point.SetCastsShadows(true)

	data := globalShaderDataForCamera(camera, nil, LightsForRender{
		Lights: []Light{first, second, point},
	}, 0, matrix.Vec2{320, 240})
	if data.LightInfos[0].ShadowIndex != 0 {
		t.Fatalf("first directional shadow index = %d, want 0", data.LightInfos[0].ShadowIndex)
	}
	if data.LightInfos[1].ShadowIndex != -1 || data.LightInfos[2].ShadowIndex != -1 {
		t.Fatalf("non-selected shadow indexes = %d, %d; want -1, -1",
			data.LightInfos[1].ShadowIndex, data.LightInfos[2].ShadowIndex)
	}

	first.SetCastsShadows(false)
	second.SetCastsShadows(false)
	data = globalShaderDataForCamera(camera, nil, LightsForRender{
		Lights: []Light{first, second, point},
	}, 0, matrix.Vec2{320, 240})
	for i := range 3 {
		if data.LightInfos[i].ShadowIndex != -1 {
			t.Fatalf("disabled light %d shadow index = %d, want -1", i, data.LightInfos[i].ShadowIndex)
		}
	}
}
