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
		preview := view.cameraPreviewCameraFromBinding(e, d, w, h)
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
	if w > cameraPreviewMaxHeight || h != cameraPreviewMaxWidth {
		t.Fatalf("portrait preview size = %fx%f exceeds bounds", w, h)
	}
}

func TestCameraPreviewCameraUsesRuntimeCameraUp(t *testing.T) {
	t.Parallel()

	entity := &editor_stage_manager.StageEntity{}
	entity.Transform.SetupRawTransform()
	entity.Transform.SetRotation(matrix.NewVec3(0, 0, 180))

	var view StageView
	camera := view.cameraPreviewCameraFromBinding(entity, cameraPreviewTestBinding(), 16, 9)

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
		view := StageView{projectPreview: [2]int{int(w), int(h)}}
		preview := view.cameraPreviewCameraFromBinding(entity, &b, w, h)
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

func TestSelectedAndPinnedCameraSharePortraitFraming(t *testing.T) {
	entity := new(editor_stage_manager.StageEntity)
	entity.Transform.SetupRawTransform()
	view := StageView{projectPreview: [2]int{720, 1280}}
	for _, typ := range []engine_entity_data_camera.CameraType{engine_entity_data_camera.CameraTypeOrthographic, engine_entity_data_camera.CameraTypePerspective, engine_entity_data_camera.CameraTypeTurntable} {
		data := engine_entity_data_camera.NewCameraDataBinding()
		data.Type = typ
		data.Width, data.Height = 12.8, 7.2
		entry := entity_data_binding.ToDataBinding("", &data)
		for _, pinned := range []bool{false, true} {
			view.cameraPreview.pinnedWidth, view.cameraPreview.pinnedHeight = 0, 0
			if pinned {
				view.cameraPreview.pinnedWidth, view.cameraPreview.pinnedHeight = 720, 1280
			}
			w, h := view.cameraPreviewProjectionSize(&entry)
			tw, th := view.cameraPreviewTargetSize(w, h)
			cam := view.cameraPreviewCameraFromBinding(entity, &entry, w, h)
			view.cameraPreview.camera = cam
			view.cameraPreview.status = CameraPreviewStatus{Width: tw, Height: th, Pinned: pinned}
			if tw != 720 || th != 1280 || view.CameraPreviewAspect() != 9.0/16 || !matrix.ApproxTo(cam.Width()/cam.Height(), 9.0/16, .0001) {
				t.Fatalf("type %v pinned %v target %dx%d projection %vx%v", typ, pinned, tw, th, cam.Width(), cam.Height())
			}
			if cam.IsOrthographic() && (!matrix.ApproxTo(cam.Width(), 7.2, .0001) || !matrix.ApproxTo(cam.Height(), 12.8, .0001)) {
				t.Fatal("changed orthographic scale")
			}
		}
		if entry.FieldValueByName("Width") != float32(12.8) || entry.FieldValueByName("Height") != float32(7.2) {
			t.Fatal("preview edited the authored camera")
		}
	}
}

func TestPreviewOrthographicSingleAxis(t *testing.T) {
	var tr matrix.Transform
	tr.SetupRawTransform()
	data := engine_entity_data_camera.NewCameraDataBinding()
	data.Type = engine_entity_data_camera.CameraTypeOrthographic
	for _, s := range [][4]float32{{4, 0, 4, 8}, {0, 10, 5, 10}, {0, 0, 400, 800}} {
		data.Width, data.Height = s[0], s[1]
		c := data.NewPreviewCamera(&tr, 400, 800)
		if c.Width() != s[2] || c.Height() != s[3] {
			t.Errorf("authored %v preview %v x %v", s, c.Width(), c.Height())
		}
	}
}

func TestCameraPreviewWithoutPresetKeepsWorldExtents(t *testing.T) {
	var view StageView
	entity := new(editor_stage_manager.StageEntity)
	entity.Transform.SetupRawTransform()
	data := engine_entity_data_camera.NewCameraDataBinding()
	data.Type = engine_entity_data_camera.CameraTypeOrthographic
	data.Width, data.Height = .5, .25
	entry := entity_data_binding.ToDataBinding("", &data)
	w, h := view.cameraPreviewProjectionSize(&entry)
	cam := view.cameraPreviewCameraFromBinding(entity, &entry, w, h)
	if cam.Width() != data.Width || cam.Height() != data.Height {
		t.Fatalf("unexpected camera extents %v x %v", cam.Width(), cam.Height())
	}
}

func TestPixelCameraPreviewUsesProjectGrid(t *testing.T) {
	host := engine.NewHost("preview", nil, nil)
	host.SetPixelsPerUnit(32)
	view := StageView{host: host}
	e := new(editor_stage_manager.StageEntity)
	e.Transform.SetupRawTransform()
	c := engine_entity_data_camera.NewCameraDataBinding()
	c.Type = engine_entity_data_camera.CameraTypeOrthographic
	c.PixelPerfect, c.PixelFraming, c.PixelSnapping = true, "expand", "screen"
	c.Width, c.Height = 12, 7
	entry := entity_data_binding.ToDataBinding("", &c)
	preview := view.cameraPreviewCameraFromBinding(e, &entry, 1280, 800)
	want := cameras.FitPixels(1280, 800, 320, 180, 32, true, true)
	if got := cameras.LayoutOf(preview); got != want {
		t.Fatalf("preview %+v want %+v", got, want)
	}
	entry.SetFieldByName("PixelPerfect", false)
	if cameras.LayoutOf(view.cameraPreviewCameraFromBinding(e, &entry, 1280, 800)).Active() || entry.FieldValueByName("Width") != float32(12) {
		t.Fatal("failed to restore authored camera")
	}
}
