/******************************************************************************/
/* stage_camera_preview_test.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"testing"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestSelectedCameraPreviewBindingUsesLastSelectedCamera(t *testing.T) {
	t.Parallel()

	plain := &editor_stage_manager.StageEntity{}
	camera := &editor_stage_manager.StageEntity{}
	data := cameraPreviewTestBinding()
	camera.AddDataBinding(data)
	view := StageView{}
	view.manager.SelectEntity(plain)
	view.manager.SelectEntity(camera)

	gotEntity, gotData, ok := view.selectedCameraPreviewBinding()
	if !ok {
		t.Fatal("expected selected camera binding")
	}
	if gotEntity != camera {
		t.Fatalf("selected entity = %#v, want camera", gotEntity)
	}
	if gotData != data {
		t.Fatalf("selected data = %#v, want camera binding", gotData)
	}
}

func TestSelectedCameraPreviewBindingIgnoresNonCameraSelection(t *testing.T) {
	t.Parallel()

	view := StageView{}
	view.manager.SelectEntity(&editor_stage_manager.StageEntity{})

	if _, _, ok := view.selectedCameraPreviewBinding(); ok {
		t.Fatal("did not expect camera preview binding")
	}
}

func TestPinnedPreviewResolvesRuntimeDefaultAndTracksUndo(t *testing.T) {
	host := engine.NewHost("preview", nil, nil)
	var history memento.History
	history.Initialize(32)
	view := StageView{host: host}
	view.manager.Initialize(host, &history, nil)
	game := host.Cameras.Primary.Camera
	for _, size := range [][2]int{{1280, 720}, {1024, 768}, {720, 1280}} {
		if !view.PinCameraPreview(size[0], size[1]) {
			t.Fatal("pinning a blank stage failed")
		}
		e, d, n := view.cameraPreviewBinding()
		if e != nil || d != nil || n != 0 || len(view.manager.List()) != 0 {
			t.Fatal("a preview must not create a camera entity")
		}
		w, h := view.cameraPreviewProjectionSize(d)
		game.ViewportChanged(w, h)
		preview := cameraPreviewCameraFromBinding(e, d, w, h)
		if preview == game || preview.View() != game.View() || preview.Projection() != game.Projection() || game != host.Cameras.Primary.Camera {
			t.Fatalf("default camera did not match runtime at %v", size)
		}
	}
	if view.PinCameraPreview(0, 720) || view.PinCameraPreview(8192, 720) {
		t.Fatal("accepted invalid target size")
	}
	if w, h := view.CameraPreviewSize(); w != 720 || h != 1280 {
		t.Fatal("invalid pin changed previous size")
	}
	cam := view.manager.AddEntity("Main", matrix.Vec3Zero())
	d := cameraPreviewTestBinding()
	cam.AddDataBinding(d)
	view.manager.SelectEntity(cam)
	if e, _, _ := view.cameraPreviewBinding(); e != nil {
		t.Fatal("a non-main selection replaced the default")
	}
	d.SetFieldByName("IsMainCamera", true)
	if e, _, n := view.cameraPreviewBinding(); e != cam || n != 1 {
		t.Fatal("main camera was not picked up")
	}
	view.manager.DestroySelected()
	if e, _, n := view.cameraPreviewBinding(); e != nil || n != 0 {
		t.Fatal("deleted camera still pinned")
	}
	history.Undo()
	if e, _, n := view.cameraPreviewBinding(); e != cam || n != 1 {
		t.Fatal("undo did not restore the main camera")
	}
	second := view.manager.AddEntity("Second", matrix.Vec3Zero())
	other := cameraPreviewTestBinding()
	other.SetFieldByName("IsMainCamera", true)
	second.AddDataBinding(other)
	if e, _, n := view.cameraPreviewBinding(); e != second || n != 2 {
		t.Fatal("conflicting main cameras not detected")
	}
	view.manager.ClearSelection()
	view.manager.SelectEntity(cam)
	view.PinCameraPreview(0, 0)
	if e, _, _ := view.cameraPreviewBinding(); e != cam {
		t.Fatal("unpin did not restore selection")
	}
}

func TestCameraPreviewDoesNotKeepRenderViewWhenStageViewClosed(t *testing.T) {
	t.Parallel()

	host := &engine.Host{
		RenderTargets: rendering.NewRenderTargetManager(),
		RenderViews:   rendering.NewRenderViewManager(),
	}
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{
		Name:   stageCameraPreviewRenderName,
		Width:  64,
		Height: 36,
		Depth:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	renderView, err := host.RenderViews.Create(rendering.RenderViewOptions{
		Name:   stageCameraPreviewRenderName,
		Target: target,
	})
	if err != nil {
		t.Fatal(err)
	}
	view := StageView{
		host: host,
		cameraPreview: stageCameraPreview{
			target:     target,
			renderView: renderView,
		},
	}

	view.syncCameraPreview()

	if _, ok := host.RenderViews.View(stageCameraPreviewRenderName); ok {
		t.Fatal("camera preview render view remained active while stage view was closed")
	}
	if view.cameraPreview.renderView != nil {
		t.Fatal("camera preview kept a render view reference while hidden")
	}
}

func TestCameraPreviewDisplaySizePreservesAspectWithinBounds(t *testing.T) {
	t.Parallel()

	w, h := cameraPreviewDisplaySize(1920, 1080)
	if !matrix.ApproxTo(w/h, 1920.0/1080.0, 0.001) {
		t.Fatalf("preview aspect = %f, want 16:9", w/h)
	}
	if w > cameraPreviewMaxWidth || h > cameraPreviewMaxHeight {
		t.Fatalf("preview size = %fx%f exceeds bounds", w, h)
	}

	w, h = cameraPreviewDisplaySize(9, 16)
	if !matrix.ApproxTo(w/h, 9.0/16.0, 0.001) {
		t.Fatalf("portrait preview aspect = %f, want 9:16", w/h)
	}
	if w > cameraPreviewMaxWidth || h > cameraPreviewMaxHeight {
		t.Fatalf("portrait preview size = %fx%f exceeds bounds", w, h)
	}
}

func TestCameraPreviewCameraUsesRuntimeCameraUp(t *testing.T) {
	t.Parallel()

	entity := &editor_stage_manager.StageEntity{}
	entity.Transform.SetupRawTransform()
	entity.Transform.SetRotation(matrix.NewVec3(0, 0, 180))

	camera := cameraPreviewCameraFromBinding(entity, cameraPreviewTestBinding(), 16, 9)

	if !matrix.Vec3ApproxTo(camera.Up(), matrix.Vec3Up(), 0.0001) {
		t.Fatalf("preview camera up = %v, want %v", camera.Up(), matrix.Vec3Up())
	}
}

func cameraPreviewTestBinding() *entity_data_binding.EntityDataEntry {
	data := engine_entity_data_camera.NewCameraDataBinding()
	entry := entity_data_binding.ToDataBinding("", &data)
	entry.Gen.RegisterKey = engine_entity_data_camera.BindingKey()
	return &entry
}

func TestMainCameraPreviewMatchesRuntimeAfterResize(t *testing.T) {
	entity := &editor_stage_manager.StageEntity{}
	entity.Transform.SetupRawTransform()
	entity.Transform.SetPosition(matrix.Vec3{0, 21, 21})
	entity.Transform.SetRotation(matrix.Vec3{-43.83086, 0, 0})
	data := engine_entity_data_camera.NewCameraDataBinding()
	data.Type = engine_entity_data_camera.CameraTypeOrthographic
	data.IsMainCamera = true
	data.FitViewport = true
	data.Width, data.Height = 22.4, 14.55
	b := entity_data_binding.ToDataBinding("", &data)
	b.Gen.RegisterKey = engine_entity_data_camera.BindingKey()
	for _, size := range [][2]float32{{1280, 720}, {1024, 768}} {
		w, h := size[0], size[1]
		preview := cameraPreviewCameraFromBinding(entity, &b, w, h)
		game := data.NewCamera(&entity.Transform, w, h)
		if preview.Projection() != game.Projection() || preview.View() != game.View() ||
			preview.Width() < 22.399 || preview.Height() < 14.549 || !matrix.ApproxTo(preview.Width()/preview.Height(), w/h, .0001) {
			t.Fatalf("preview mismatch at %v: %v by %v", size, preview.Width(), preview.Height())
		}
		want := matrix.Vec3{0, .84 - 21, -21}.Normal()
		if !matrix.Vec3ApproxTo(game.LookAt().Subtract(game.Position()).Normal(), want, .001) {
			t.Fatalf("target direction %v want %v", game.LookAt().Subtract(game.Position()), want)
		}
	}
}

func TestPixelCameraPreviewMatchesRuntimeAfterResize(t *testing.T) {
	entity := &editor_stage_manager.StageEntity{}
	entity.Transform.SetupRawTransform()
	entity.Transform.SetPosition(matrix.Vec3{.027, -.01, 5})
	c := engine_entity_data_camera.NewCameraDataBinding()
	c.Type = engine_entity_data_camera.CameraTypeOrthographic
	c.PixelPerfect, c.IntegerScale, c.SnapCamera, c.SnapSprites = true, true, true, true
	c.FitMode = engine_entity_data_camera.FitLetterbox
	c.ReferenceWidth, c.ReferenceHeight, c.PixelsPerUnit = 320, 180, 20
	c.FrameGuides, c.SafeArea = true, .05
	b := entity_data_binding.ToDataBinding("", &c)
	b.Gen.RegisterKey = engine_entity_data_camera.BindingKey()
	view := StageView{}
	if w, h := view.cameraPreviewProjectionSize(&b); w != 320 || h != 180 {
		t.Fatalf("reference preview %v x %v", w, h)
	}
	if got := editor_stage_manager.CameraSettings(&b); got != c {
		t.Fatalf("lost settings, got %+v", got)
	}
	for _, size := range [][2]int{{1280, 720}, {1024, 768}, {720, 1280}} {
		view.PinCameraPreview(size[0], size[1])
		w, h := view.cameraPreviewProjectionSize(&b)
		preview := cameraPreviewCameraFromBinding(entity, &b, w, h)
		game := c.NewCamera(&entity.Transform, w, h)
		if preview.Projection() != game.Projection() || preview.View() != game.View() || preview.Viewport() != game.Viewport() || cameras.SpritePixelsPerUnit(preview) != 20 {
			t.Fatalf("camera mismatch at %v", size)
		}
	}
}
