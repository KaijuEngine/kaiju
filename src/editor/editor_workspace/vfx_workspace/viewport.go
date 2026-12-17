package vfx_workspace

import (
	"log/slog"
	"runtime"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

const previewViewName = "vfx-preview"

type previewViewport struct {
	camera            editor_controls.EditorCamera
	view              *rendering.RenderView
	image             *ui.UI
	placeholder       *rendering.Texture
	defaultView       *rendering.RenderView
	defaultMask       rendering.RenderLayerMask
	grid, appliedGrid bool
	hovered           bool
}

// PreviewRenderView is the source for editor captures while VFX is open.
func (w *Workspace) PreviewRenderView() *rendering.RenderView { return w.viewport.view }

func (w *Workspace) PreviewCamera() *cameras.TurntableCamera {
	c, _ := w.viewport.camera.Camera().(*cameras.TurntableCamera)
	return c
}

func previewTargetSize(size matrix.Vec2) (int, int) {
	return max(1, int(matrix.Ceil(size.X()))), max(1, int(matrix.Ceil(size.Y())))
}

func (w *Workspace) openViewport() error {
	p := &w.viewport
	if p.view != nil {
		return nil
	}
	img := w.element("vfxView").UI
	width, height := previewTargetSize(img.Layout().PixelSize())
	target, err := w.Host.RenderTargets.Create(rendering.RenderTargetOptions{
		Name: previewViewName, Depth: true, Width: width, Height: height,
	})
	if err != nil {
		return err
	}
	p.camera.SetModeForRenderView(editor_controls.EditorCameraMode3d, w.Host)
	p.view, err = w.Host.RenderViews.Create(rendering.RenderViewOptions{
		Name: previewViewName, Target: target, Camera: p.camera.Camera(),
		LayerMask: rendering.RenderLayerVFXPreview, Clear: true, Sort: -100,
		// Ensure coverage behind additive particles, even with no sky.
		WorldBackground: matrix.Color{.18, .18, .18, 1},
		Lighting:        authoring.StudioLighting(),
	})
	if err != nil {
		w.Host.RenderTargets.Destroy(previewViewName)
		*p = previewViewport{}
		return err
	}
	p.image, p.placeholder = img, img.ToPanel().Background()
	img.ToPanel().AllowClickThrough()
	// The window composites the UI only. Leave the primary camera and every
	// Stage pane untouched, even when the user entered from a 2D view.
	if v, ok := w.Host.RenderViews.Default(); ok {
		p.defaultView, p.defaultMask = v, v.LayerMask()
		v.SetLayerMask(rendering.RenderLayerUI)
	}
	p.appliedGrid = !p.grid
	w.syncViewport()
	return nil
}

func (w *Workspace) closeViewport() {
	p := &w.viewport
	p.camera.StopFlyCamera()
	if p.view == nil {
		return
	}
	p.bind(p.placeholder)
	if p.defaultView != nil {
		p.defaultView.SetLayerMask(p.defaultMask)
	}
	if err := w.Host.RenderViews.Destroy(previewViewName); err != nil {
		slog.Error("closing VFX render view", "error", err)
	}
	if err := w.Host.RenderTargets.Destroy(previewViewName); err != nil {
		slog.Error("closing VFX render target", "error", err)
	}
	*p = previewViewport{}
}

func (p *previewViewport) bind(tex *rendering.Texture) {
	if tex != nil && tex != p.image.ToPanel().Background() {
		p.image.ToImage().SetTexture(tex)
	}
}

// syncViewport reports when layout has established the projection for framing.
func (w *Workspace) syncViewport() bool {
	p := &w.viewport
	p.hovered = false
	if p.view == nil {
		return false
	}
	w.syncPreviewEnvironment()
	size := p.image.Layout().PixelSize()
	if !p.image.IsActive() || size.X() <= 0 || size.Y() <= 0 {
		p.camera.StopFlyCamera()
		p.view.SetEnabled(false)
		return false
	}
	p.view.SetEnabled(true)
	win := w.Host.Window
	pos := p.image.Entity().Transform.WorldPosition()
	left := (matrix.Float(win.Width())-size.X())*.5 + pos.X()
	top := (matrix.Float(win.Height())-size.Y())*.5 - pos.Y()
	p.camera.SetViewportBounds(left, top, size.X(), size.Y())
	mouse := win.Mouse.ScreenPosition()
	p.hovered = matrix.Vec4{left, top, size.X(), size.Y()}.BoxContains(mouse.X(), mouse.Y())
	if cam := p.camera.Camera(); cam.Width() != size.X() || cam.Height() != size.Y() {
		cam.ViewportChanged(size.X(), size.Y())
	}
	target := p.view.Target()
	target.Resize(previewTargetSize(size))
	// The render thread retires the old color attachment during resize.
	// Keep it out of the UI until the replacement has been realized.
	if target.ResizeDirty() {
		p.bind(p.placeholder)
	} else if tex, err := target.Texture(rendering.RenderTargetOutputColor); err == nil {
		p.bind(tex)
	}
	return true
}

func (w *Workspace) syncPreviewEnvironment() {
	p := &w.viewport
	if p.grid != p.appliedGrid {
		display := rendering.AuthoredViewportDisplay()
		display.Grid.Visible = p.grid
		if err := p.view.SetViewportDisplay(display, rendering.GridXZ, 0); err != nil {
			slog.Error("setting VFX grid", "error", err)
		}
		p.appliedGrid = p.grid
	}
	mask := rendering.RenderLayerVFXPreview
	profile := authoring.StudioLighting()
	var bake *lighting.Bake
	if w.showStage() {
		mask |= rendering.RenderLayerWorld
		if cfg := &w.Host.LightingProfiles; cfg.Default.MemoryMiB != 0 {
			stage := w.ed.StageView().Manager().StageId()
			profile = cfg.Resolve(stage, runtime.GOOS)
			bake = cfg.BakeFor(stage, runtime.GOOS)
		}
	}
	p.view.SetLayerMask(mask)
	if p.view.Lighting() != profile {
		if err := p.view.SetLighting(profile); err != nil {
			slog.Error("setting VFX lighting", "error", err)
		}
	}
	p.view.SetSkyBake(bake)
	// Keep local emitters' point lights active in the preview.
	env := studios[w.studio]
	env.Exposure = w.exposure
	p.view.SetSkyEnvironment(env)
}

// Let a volume drag finish outside the image, but only start it inside.
func (w *Workspace) updateViewportInput(dt float64) bool {
	p := &w.viewport
	if p.view == nil || !p.view.Enabled() {
		return false
	}
	p.camera.Settings = &w.ed.Settings().EditorCamera
	return !p.camera.Update(w.Host, dt) && (p.hovered || w.scene.wire.drag != nil)
}
