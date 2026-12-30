/******************************************************************************/
/* stage_camera_preview.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"log/slog"
	"math"
	"runtime"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

const (
	stageCameraPreviewRenderName = "stage-camera-preview"
	cameraPreviewMaxWidth        = float32(260)
	cameraPreviewMaxHeight       = float32(160)
	cameraPreviewFallbackWidth   = float32(16)
	cameraPreviewFallbackHeight  = float32(9)
)

type stageCameraPreview struct {
	pinnedWidth, pinnedHeight int
	followProject             bool
	stageID                   string
	ui                        *ui.UI
	target                    *rendering.RenderTarget
	renderView                *rendering.RenderView
	texture                   *rendering.Texture
	camera                    cameras.Camera
	status                    CameraPreviewStatus
}

// CameraPreviewStatus describes a resolved editor view, never a runtime override
// from game code. Width and height are render target pixels.
type CameraPreviewStatus struct {
	Pinned    bool   `json:"pinned"`
	Source    string `json:"source"`
	Entity    string `json:"entity,omitempty"`
	Name      string `json:"name,omitempty"`
	MainCount int    `json:"mainCount"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

// CameraPreviewRenderView is available only while Stage renders the inset.
func (v *StageView) CameraPreviewRenderView() *rendering.RenderView {
	return v.cameraPreview.renderView
}

func (v *StageView) CameraPreviewStatus() CameraPreviewStatus { return v.cameraPreview.status }

func (v *StageView) SetCameraPreviewUI(preview *ui.UI) {
	defer tracing.NewRegion("StageView.SetCameraPreviewUI").End()
	v.cameraPreview.ui = preview
	if preview != nil && preview.IsType(ui.ElementTypeImage) {
		preview.ToImage().Base().ToPanel().AllowClickThrough()
		preview.Hide()
	}
}

func (v *StageView) syncCameraPreview() {
	defer tracing.NewRegion("StageView.syncCameraPreview").End()
	if !v.open {
		v.hideCameraPreview()
		return
	}
	size := v.projectPreview
	if w, h := v.CameraPreviewSize(); w > 0 {
		size = [2]int{w, h}
	}
	if v.manager.CameraViewport != size {
		v.manager.CameraViewport = size
		for _, e := range v.manager.Selection() {
			for _, d := range e.DataBindings() {
				if d.Gen.RegisterKey == engine_entity_data_camera.BindingKey() {
					data_binding_renderer.Updated(d, weak.Make(v.host), e)
				}
			}
		}
	}
	entity, data, count := v.cameraPreviewBinding()
	if entity == nil && v.cameraPreview.pinnedWidth == 0 {
		v.hideCameraPreview()
		return
	}
	v.updateCameraPreview(entity, data, count)
}

func (v *StageView) cameraPreviewBinding() (*editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry, int) {
	if v.cameraPreview.pinnedWidth > 0 {
		var main *editor_stage_manager.StageEntity
		var data *entity_data_binding.EntityDataEntry
		count := 0
		key := engine_entity_data_camera.BindingKey()
		for _, e := range v.manager.List() {
			for _, d := range e.DataBindings() {
				if d.Gen.RegisterKey == key && d.FieldValueByName("IsMainCamera") == true {
					main, data = e, d
					count++
				}
			}
		}
		return main, data, count
	}
	entity, data, _ := v.selectedCameraPreviewBinding()
	return entity, data, 0
}

func (v *StageView) selectedCameraPreviewBinding() (*editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry, bool) {
	selection := v.manager.Selection()
	if len(selection) == 0 {
		return nil, nil, false
	}
	entity := selection[len(selection)-1]
	if entity == nil || entity.IsDeleted() {
		return nil, nil, false
	}
	bindings := entity.DataBindingsByKey(engine_entity_data_camera.BindingKey())
	if len(bindings) == 0 {
		return nil, nil, false
	}
	return entity, bindings[0], true
}

func (v *StageView) updateCameraPreview(entity *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry, count int) {
	if v.host == nil || v.cameraPreview.ui == nil || !v.cameraPreview.ui.IsType(ui.ElementTypeImage) {
		return
	}
	projectionWidth, projectionHeight := v.cameraPreviewProjectionSize(data)
	targetWidth, targetHeight := v.cameraPreviewTargetSize(projectionWidth, projectionHeight)
	v.ensureCameraPreviewTarget(targetWidth, targetHeight)
	if v.cameraPreview.target == nil {
		return
	}
	resized := v.cameraPreview.target.Resize(targetWidth, targetHeight)
	if resized {
		v.setCameraPreviewPlaceholderTexture()
	}
	p := &v.cameraPreview
	status := CameraPreviewStatus{Pinned: p.pinnedWidth > 0, Source: "default", MainCount: count, Width: targetWidth, Height: targetHeight}
	if entity != nil {
		status.Entity, status.Name = entity.StageData.Description.Id, entity.Name()
		status.Source = "selection"
		if status.Pinned {
			status.Source = "main"
		}
	}
	// The default pose is immutable. Bound poses can change between frames.
	if entity != nil || p.camera == nil || p.status != status {
		if data != nil && previewSettings(data).PixelPerfect {
			projectionWidth, projectionHeight = float32(targetWidth), float32(targetHeight)
		}
		p.camera = v.cameraPreviewCameraFromBinding(entity, data, projectionWidth, projectionHeight)
	}
	newView := p.renderView == nil
	v.ensureCameraPreviewRenderView()
	if v.cameraPreview.renderView == nil {
		return
	}
	if newView || v.cameraPreview.stageID != v.manager.StageId() {
		v.cameraPreview.stageID = v.manager.StageId()
		cfg := v.host.LightingProfiles
		if cfg.Default.MemoryMiB > 0 {
			v.cameraPreview.renderView.SetLighting(cfg.Resolve(v.manager.StageId(), runtime.GOOS))
			v.cameraPreview.renderView.SetSkyBake(cfg.BakeFor(v.manager.StageId(), runtime.GOOS))
			v.cameraPreview.renderView.SetProbeField(v.probeField(cfg.GIFor(v.manager.StageId(), runtime.GOOS)))
		}
	}
	if p.status.Entity != status.Entity || p.status.Source != status.Source {
		p.renderView.ResetTemporalHistory()
	}
	v.cameraPreview.renderView.SetCamera(v.cameraPreview.camera)
	p.status = status
	v.bindCameraPreviewTexture()
	v.cameraPreview.ui.Show()
}

func (v *StageView) cameraPreviewProjectionSize(data *entity_data_binding.EntityDataEntry) (float32, float32) {
	if w, h := v.CameraPreviewSize(); w > 0 {
		return float32(w), float32(h)
	}
	if s := v.projectPreview; s[0] > 0 {
		return float32(s[0]), float32(s[1])
	}
	w, h := cameraPreviewFallbackWidth, cameraPreviewFallbackHeight
	if v.host != nil && v.host.Window != nil {
		w, h = float32(v.host.Window.Width()), float32(v.host.Window.Height())
	}
	return previewSettings(data).ProjectionSize(w, h)
}

// Selection and pinning differ in UI placement only. Keep the project render
// target intact across that transition to avoid a second, low-resolution blit.
func (v *StageView) cameraPreviewTargetSize(width, height float32) (int, int) {
	if v.cameraPreview.pinnedWidth > 0 || v.projectPreview[0] > 0 {
		return int(width), int(height)
	}
	// A legacy camera's projection may be in world units. Give it a pixel
	// target with twice the logical inset resolution.
	w, h := cameraPreviewDisplaySize(width, height)
	return stageViewportTargetSize(matrix.NewVec2(2*w, 2*h))
}

func cameraPreviewDisplaySize(width, height float32) (float32, float32) {
	if width <= 0 || height <= 0 {
		width, height = cameraPreviewFallbackWidth, cameraPreviewFallbackHeight
	}
	maxW, maxH := cameraPreviewMaxWidth, cameraPreviewMaxHeight
	if height > width {
		maxW, maxH = maxH, maxW
	}
	scale := min(maxW/width, maxH/height)
	return max(1, width*scale), max(1, height*scale)
}

func (v *StageView) ensureCameraPreviewTarget(width, height int) {
	if v.cameraPreview.target != nil {
		return
	}
	if target, ok := v.host.RenderTargets.Target(stageCameraPreviewRenderName); ok {
		v.cameraPreview.target = target
		return
	}
	target, err := v.host.RenderTargets.Create(rendering.RenderTargetOptions{
		Name:   stageCameraPreviewRenderName,
		Width:  width,
		Height: height,
		Depth:  true,
	})
	if err != nil {
		slog.Error("failed to create stage camera preview render target", "error", err)
		return
	}
	v.cameraPreview.target = target
}

func (v *StageView) ensureCameraPreviewRenderView() {
	if v.cameraPreview.renderView != nil {
		return
	}
	if view, ok := v.host.RenderViews.View(stageCameraPreviewRenderName); ok {
		v.cameraPreview.renderView = view
		view.SetTemporalAAPaused(v.previewingTransform())
		return
	}
	view, err := v.host.RenderViews.Create(rendering.RenderViewOptions{
		Name:             stageCameraPreviewRenderName,
		Target:           v.cameraPreview.target,
		Camera:           v.cameraPreview.camera,
		LayerMask:        rendering.RenderLayerWorld,
		TemporalAA:       true,
		TemporalAAPaused: v.previewingTransform(),
		Clear:            true,
		Sort:             -90,
	})
	if err != nil {
		slog.Error("failed to create stage camera preview render view", "error", err)
		return
	}
	v.cameraPreview.renderView = view
}

func (v *StageView) cameraPreviewCameraFromBinding(entity *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry, width, height float32) cameras.Camera {
	if entity == nil {
		return cameras.NewDefaultCamera(width, height)
	}
	c := previewSettings(data)
	if v.cameraPreview.pinnedWidth == 0 && v.projectPreview[0] == 0 {
		// With no output preset, width and height are already authored
		// projection extents and may be smaller than one world unit.
		return c.NewCameraForPPU(&entity.Transform, width, height, v.host.PixelsPerUnit())
	}
	return c.NewPreviewCameraForPPU(&entity.Transform, width, height, v.host.PixelsPerUnit())
}

func previewSettings(data *entity_data_binding.EntityDataEntry) engine_entity_data_camera.CameraEntityData {
	c := engine_entity_data_camera.NewCameraDataBinding()
	if data == nil {
		return c
	}
	c.Width = float32(cameraPreviewFieldFloat(data, "Width", 0))
	c.Height = float32(cameraPreviewFieldFloat(data, "Height", 0))
	c.FOV = float32(cameraPreviewFieldFloat(data, "FOV", 60))
	c.NearPlane = float32(cameraPreviewFieldFloat(data, "NearPlane", .01))
	c.FarPlane = float32(cameraPreviewFieldFloat(data, "FarPlane", 500))
	c.Type = engine_entity_data_camera.CameraType(cameraPreviewFieldInt(data, "Type", 0))
	c.FitViewport, _ = data.FieldValueByName("FitViewport").(bool)
	c.PixelPerfect, _ = data.FieldValueByName("PixelPerfect").(bool)
	c.ReferenceWidth = cameraPreviewFieldInt(data, "ReferenceWidth", 320)
	c.ReferenceHeight = cameraPreviewFieldInt(data, "ReferenceHeight", 180)
	c.PixelFraming, _ = data.FieldValueByName("PixelFraming").(string)
	c.PixelSnapping, _ = data.FieldValueByName("PixelSnapping").(string)
	return c
}

// PinCameraPreview follows the main camera, falling back to the engine camera.
// Passing zeroes restores the small selection preview.
func (v *StageView) PinCameraPreview(w, h int) bool {
	if (w != 0 || h != 0) && (w < 64 || h < 64 || w > 4096 || h > 4096) {
		return false
	}
	v.cameraPreview.followProject = false
	v.cameraPreview.pinnedWidth, v.cameraPreview.pinnedHeight = w, h
	v.syncCameraPreview()
	return true
}

// PinProjectPreview tracks changes to the shared or Stage preview until explicitly unpinned.
func (v *StageView) PinProjectPreview(w, h int) bool {
	if !v.PinCameraPreview(w, h) {
		return false
	}
	v.cameraPreview.followProject = w > 0
	return true
}

func (v *StageView) ProjectPreviewPinned() bool { return v.cameraPreview.followProject }

func (v *StageView) CameraPreviewSize() (int, int) {
	return v.cameraPreview.pinnedWidth, v.cameraPreview.pinnedHeight
}

func (v *StageView) CameraPreviewAspect() float32 {
	if s := v.cameraPreview.status; s.Width > 0 && s.Height > 0 {
		return float32(s.Width) / float32(s.Height)
	}
	if w, h := v.CameraPreviewSize(); w > 0 {
		return float32(w) / float32(h)
	}
	if size := v.projectPreview; size[0] > 0 {
		return float32(size[0]) / float32(size[1])
	}
	return cameraPreviewFallbackWidth / cameraPreviewFallbackHeight
}

// CameraPreviewInsetSize returns the compact image size in logical UI pixels.
func (v *StageView) CameraPreviewInsetSize() (float32, float32) {
	return cameraPreviewDisplaySize(v.CameraPreviewAspect(), 1)
}

func (v *StageView) bindCameraPreviewTexture() {
	if v.cameraPreview.ui == nil || v.cameraPreview.target == nil {
		return
	}
	tex, err := v.cameraPreview.target.Texture(rendering.RenderTargetOutputColor)
	if err != nil || tex == nil || tex == v.cameraPreview.texture {
		return
	}
	v.cameraPreview.ui.ToImage().SetTexture(tex)
	v.cameraPreview.texture = tex
}

func (v *StageView) setCameraPreviewPlaceholderTexture() {
	v.cameraPreview.texture = nil
	if v.host == nil || v.cameraPreview.ui == nil || !v.cameraPreview.ui.IsType(ui.ElementTypeImage) {
		return
	}
	tex, err := v.host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err == nil && tex != nil {
		v.cameraPreview.ui.ToImage().SetTexture(tex)
	}
}

func (v *StageView) hideCameraPreview() {
	if v.cameraPreview.ui != nil {
		v.cameraPreview.ui.Hide()
	}
	if v.host != nil && v.cameraPreview.renderView != nil {
		if err := v.host.RenderViews.Destroy(stageCameraPreviewRenderName); err != nil {
			slog.Error("failed to destroy stage camera preview render view", "error", err)
		}
	}
	v.cameraPreview.renderView = nil
	v.cameraPreview.texture = nil
	v.cameraPreview.camera = nil
	v.cameraPreview.status = CameraPreviewStatus{Source: "none"}
}

func cameraPreviewFieldFloat(data *entity_data_binding.EntityDataEntry, name string, fallback matrix.Float) matrix.Float {
	if data == nil {
		return fallback
	}
	switch v := data.FieldValueByName(name).(type) {
	case float32:
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return fallback
		}
		return matrix.Float(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fallback
		}
		return matrix.Float(v)
	default:
		return fallback
	}
}

func cameraPreviewFieldInt(data *entity_data_binding.EntityDataEntry, name string, fallback int) int {
	if data == nil {
		return fallback
	}
	switch v := data.FieldValueByName(name).(type) {
	case engine_entity_data_camera.CameraType:
		return int(v)
	case int:
		return v
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		return int(v)
	default:
		return fallback
	}
}
