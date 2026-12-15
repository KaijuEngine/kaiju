package vfx_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type previewTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	settings editor_settings.Settings
}

func (ed *previewTestEditor) Settings() *editor_settings.Settings { return &ed.settings }

func TestPreviewViewportLifecycle(t *testing.T) {
	w := headlessWorkspace(t)
	ed := &previewTestEditor{WorkspaceEditorInterface: w.ed}
	ed.settings.EditorCamera.ZoomSpeed = 120
	w.ed = ed
	host := w.Host
	primary := host.PrimaryCamera()
	window, _ := host.RenderViews.Default()
	window.SetLayerMask(rendering.RenderLayerWorld | rendering.RenderLayerUI)
	previous := window.LayerMask()
	image := w.element("vfxView").UI
	image.Layout().Scale(500, 300)
	image.Entity().Transform.SetWorldPosition(matrix.Vec3{100, 0, 0})
	for range 2 {
		if err := w.openViewport(); err != nil {
			t.Fatal(err)
		}
		view, cam := w.PreviewRenderView(), w.PreviewCamera()
		if view == nil || cam == nil || view.Camera() != cam || host.PrimaryCamera() != primary ||
			primary == cam || window.LayerMask() != rendering.RenderLayerUI {
			t.Fatal("preview did not isolate its camera and render view")
		}
		target := view.Target()
		if view.LayerMask() != rendering.RenderLayerVFXPreview || target == nil || !target.Options().Depth {
			t.Fatal("preview needs isolated effects and a private depth attachment")
		}
		mouse := &host.Window.Mouse
		zoom := cam.Zoom()
		mouse.SetScroll(0, 1)
		mouse.SetPosition(420, 360, 1280, 720)
		w.syncViewport()
		if w.updateViewportInput(0) || cam.Zoom() != zoom {
			t.Fatal("scroll outside the preview reached the camera")
		}
		mouse.SetPosition(740, 360, 1280, 720)
		w.syncViewport()
		if w.updateViewportInput(0) || cam.Zoom() == zoom {
			t.Fatal("preview failed to consume a camera zoom")
		}
		mouse.EndUpdate()
		image.Layout().Scale(471.5, 255)
		if !w.syncViewport() || !w.updateViewportInput(0) || cam.Width() != 471.5 || cam.Height() != 255 ||
			target.Width() != 472 || target.Height() != 255 {
			t.Fatal("resized viewport did not update its input, projection and target")
		}
		w.closeViewport()
		if w.PreviewCamera() != nil || !view.Destroyed() || window.LayerMask() != previous || host.PrimaryCamera() != primary {
			t.Fatal("closing VFX left preview state behind")
		}
		if _, ok := host.RenderTargets.Target(target.Name()); ok {
			t.Fatal("preview still owns its render target after close")
		}
	}
}
