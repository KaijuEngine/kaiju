/******************************************************************************/
/* editor_stage_view.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"log/slog"
	"weak"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/select_tool"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/editor/navpreview"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

type StageView struct {
	probeOverlay      probeOverlay
	GIJobs            authoring.GIJobs
	giProject         EditorStageViewWorkspaceInterface
	giSource          *lighting.GIBake
	giPlatform        string
	giStage           string
	OnGIPreview       func(string, *lighting.GIBake)
	giField           *lighting.ProbeField
	previewConfig     [5]string
	projectPreview    [2]int
	lightingStage     string
	SavedLighting     lighting.Config
	OnLightingChange  func(lighting.Config, bool)
	OnOpenDisplay     func()
	Navigation        navpreview.Controller
	OnNavigationPanel navpreview.PanelControl
	OnPickEntities    func([]*editor_stage_manager.StageEntity, matrix.Vec2, func(*editor_stage_manager.StageEntity))
	AudioMarkerLabel  func(*editor_stage_manager.StageEntity, bool) string
	AudioRadius       audioRadiusTool
	host              *engine.Host
	camera            editor_controls.EditorCamera
	settings          *editor_settings.Settings
	display           rendering.ViewportDisplay
	displayContext    displayContext
	previewSpeed      previewSpeed
	manager           editor_stage_manager.StageManager
	transformTool     transform_tools.TransformTool
	vertexSnap        VertexSnapTool
	selectTool        select_tool.SelectTool
	stagePicking      StagePicking
	markerTip         markerTooltip
	transformMan      TransformationManager
	orientation       transform_tools.OrientationWidget
	toolOwner         ViewportToolOwner
	stageViewports    []stageRenderViewport
	cameraPreview     stageCameraPreview
	activeViewport    int
	hoveredViewport   int
	focusedViewport   int
	viewport          stageViewportBounds
	open              bool
	defaultView       struct {
		options rendering.RenderViewOptions
		active  bool
	}
}

type ViewportToolOwner interface {
	UpdateViewportTool(view *StageView) bool
}

// InteractiveViewportTool temporarily captures selection input inside Stage.
// Other workspaces can own the viewport without entering this mode.
type InteractiveViewportTool interface {
	ViewportToolOwner
	ViewportToolLabel() string
	StopViewportTool()
}

func (v *StageView) BeginInteractiveTool(tool InteractiveViewportTool) bool {
	if !v.open || tool == nil || v.toolOwner != nil || v.transformMan.IsBusy() ||
		v.vertexSnap.IsBusy() || v.transformTool.IsActive() || v.selectTool.IsActive() {
		return false
	}
	v.transformMan.EnableToolState(ToolStateNone)
	v.toolOwner = tool
	return true
}

func (v *StageView) InteractiveToolLabel() string {
	if tool, ok := v.toolOwner.(InteractiveViewportTool); ok {
		return tool.ViewportToolLabel()
	}
	return ""
}

func (v *StageView) StopInteractiveTool() {
	if tool, ok := v.toolOwner.(InteractiveViewportTool); ok {
		v.toolOwner = nil
		tool.StopViewportTool()
	}
}

func (v *StageView) Manager() *editor_stage_manager.StageManager { return &v.manager }

func (v *StageView) Camera() *editor_controls.EditorCamera { return v.activeCamera() }

func (v *StageView) WorkspaceHost() *engine.Host { return v.host }

func (v *StageView) LookAtPoint() matrix.Vec3 { return v.activeCamera().LookAtPoint() }

func (v *StageView) IsView3D() bool { return v.isCamera3D() }

func (v *StageView) IsFlyCameraInputActive() bool {
	if !v.open || v.activeCamera().Mode() != editor_controls.EditorCameraMode3d {
		return false
	}
	if v.activeCamera().IsFlyCameraActive() {
		return true
	}
	m := &v.host.Window.Mouse
	kb := &v.host.Window.Keyboard
	return v.viewportContainsScreenPosition(m.ScreenPosition()) &&
		!kb.HasAlt() &&
		m.Down(hid.MouseButtonRight)
}

// IsCameraDragStarting reports a pan or fly press that must reach the camera
// this frame, even if a text field still has focus.
func (v *StageView) IsCameraDragStarting() bool {
	if !v.open || v.host == nil || v.host.Window == nil {
		return false
	}
	m := &v.host.Window.Mouse
	if m.ButtonState(hid.MouseButtonMiddle) == hid.MousePress {
		return v.viewportContainsScreenPosition(m.ScreenPosition())
	}
	return m.Pressed(hid.MouseButtonRight) && v.IsFlyCameraInputActive()
}

func (v *StageView) SetViewportToolOwner(owner ViewportToolOwner) {
	v.StopInteractiveTool()
	v.toolOwner = owner
}

func (v *StageView) ClearViewportToolOwner(owner ViewportToolOwner) {
	if v.toolOwner == owner {
		v.toolOwner = nil
	}
}

func (v *StageView) RefreshTransformGizmoVisibility() {
	v.transformMan.RefreshToolVisibility()
}

func (v *StageView) Initialize(host *engine.Host, ed EditorStageViewWorkspaceInterface) {
	defer tracing.NewRegion("StageView.Initialize").End()
	v.manager.Initialize(host, ed.History(), ed)
	v.giProject = ed
	host.OnClose.Add(v.GIJobs.Shutdown)
	v.host = host
	host.OnClose.Add(v.StopInteractiveTool)
	v.settings = ed.Settings()
	v.display = v.SavedViewportDisplay()
	v.manager.SetMarkerDisplay(v.display)
	v.manager.NewStage()
	v.transformTool.Initialize(host, v, ed.History(), &ed.Settings().Snapping)
	v.transformMan.Initialize(v, ed.History(), ed.Settings())
	v.vertexSnap.Initialize(host, v, &v.transformMan)
	v.selectTool.Init(host, v)
	v.stagePicking.Initialize(v)
	// The grid is composited after shading. Keep the world attachments live
	// even before the first entity is placed in an empty viewport.
	if base, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic); err == nil {
		host.Drawings.RequireWorldPass(base)
	} else {
		slog.Error("failed to initialize viewport world pass", "error", err)
	}
	v.setupCamera(ed)
	v.setupStageViewports(&ed.Settings().EditorCamera)
	// Data binding visualizers
	weakHost := weak.Make(host)
	v.manager.OnTransformsChanged.Add(v.resetSceneHistory)
	v.manager.OnBindingsReplaced.Add(func(change editor_stage_manager.BindingReplacement) {
		for _, old := range change.Previous {
			data_binding_renderer.Detatched(old, weakHost, &v.manager, change.Entity)
		}
		v.attachBindings(change.Entity)
		v.resetSceneHistory()
	})
	v.manager.OnEntitySelected.Add(func(e *editor_stage_manager.StageEntity) {
		v.resetSceneHistory()
		data_binding_renderer.Show(weakHost, e)
	})
	v.manager.OnEntityDeselected.Add(func(e *editor_stage_manager.StageEntity) {
		v.resetSceneHistory()
		data_binding_renderer.Hide(weakHost, e)
	})
}

// Selections and one-off transform edits change the image without camera motion.
func (v *StageView) resetSceneHistory() {
	for i := range v.stageViewports {
		if view := v.stageViewports[i].renderView; view != nil {
			view.ResetTemporalHistory()
		}
	}
	if view := v.cameraPreview.renderView; view != nil {
		view.ResetTemporalHistory()
	}
}

// Gizmo and vertex drags share a memento. Selecting a tool or moving its
// temporary pivot alone leaves scene geometry stationary.
func (v *StageView) previewingTransform() bool {
	return v.transformMan.memento != nil || v.transformTool.IsActive()
}

// A static camera cannot reproject moving objects. Keep all views of the
// edited scene current, including the inset and panes other than the active one.
func (v *StageView) syncTransformAA() {
	paused := v.previewingTransform()
	for i := range v.stageViewports {
		if view := v.stageViewports[i].renderView; view != nil {
			view.SetTemporalAAPaused(paused)
		}
	}
	if view := v.cameraPreview.renderView; view != nil {
		view.SetTemporalAAPaused(paused)
	}
}

func (v *StageView) Open() {
	defer tracing.NewRegion("StageView.Open").End()
	v.open = true
	v.syncStageViewport()
}

// Hide the floating axes while the Display panel occupies their corner.
func (v *StageView) HideOrientation() { v.orientation.Hide() }

func (v *StageView) Close() {
	v.HideProbeLayout()
	defer tracing.NewRegion("StageView.Close").End()
	v.previewSpeed.stop()
	v.previewSpeed.device = nil
	v.activeCamera().StopFlyCamera()
	v.transformMan.suspend()
	v.orientation.Hide()
	if v.vertexSnap.IsBusy() {
		v.vertexSnap.cancelDrag()
	}
	v.transformTool.Cancel()
	v.syncTransformAA()
	v.StopInteractiveTool()
	v.open = false
	v.hideMarkerHover()
	v.hideCameraPreview()
	v.disableStageRenderViews()
	v.stagePicking.Close()
	v.restoreDefaultRenderView()
	v.displayContext = otherDisplay
	v.OnOpenDisplay = nil
	v.OnPickEntities = nil
	v.AudioMarkerLabel = nil
	v.AudioRadius.cancel()
	v.AudioRadius.OnEdit = nil
}

// Update will update the stage view and return `true` if the view is taking
// control of the keyboard interactions. It'll return false otherwise. If this
// returns true, then the caller shouldn't process any hotkeys or other types
// of keyboard actions.
func (v *StageView) Update(deltaTime float64, proj *project.Project) bool {
	v.updateProbeLayout()
	defer tracing.NewRegion("StageView.Update").End()
	v.updatePreviewSpeed()
	if v.transformTool.IsActive() {
		// A wireframe transform can finish via click, Escape or camera input.
		defer v.syncTransformAA()
	}
	v.syncStageViewport()
	if v.manager.StageId() != v.lightingStage && v.host.LightingProfiles.Default.MemoryMiB != 0 {
		v.SetLightingProfiles(v.host.LightingProfiles, false)
	}
	if proj != nil {
		s := proj.Settings
		key := [5]string{s.Display.Aspect, s.Display.Startup, s.PreviewPresets, proj.Preview.Shared, proj.Preview.Stage}
		if key != v.previewConfig {
			v.previewConfig = key
			v.projectPreview[0], v.projectPreview[1] = proj.PreviewSize(&proj.Preview.Stage)
			if p := &v.cameraPreview; p.followProject {
				p.pinnedWidth, p.pinnedHeight = v.projectPreview[0], v.projectPreview[1]
				if p.pinnedWidth == 0 {
					p.pinnedWidth, p.pinnedHeight = 1280, 720
				}
			}
		}
	}
	v.syncCameraPreview()
	v.stagePicking.Update()
	if cam, ok := v.Camera().Camera().(*cameras.TurntableCamera); ok && v.displayContext == stageDisplay {
		side, consumed := v.orientation.Update(v, cam, v.canOrient())
		if consumed {
			if side != "" {
				v.OrientView(side)
			} else {
				v.transformMan.drawIdle()
			}
			return true
		}
	} else {
		v.orientation.Hide()
	}
	if v.updateAudioRadius() {
		return true
	}
	if !v.AudioRadius.hover {
		v.updateMarkerHover()
	}
	if v.toolOwner != nil && v.host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
		v.StopInteractiveTool()
	}
	// If we are currently using any of the transformation tools, we shouldn't
	// do any of the other updates like camera
	if v.transformMan.IsBusy() {
		v.transformMan.Update(v.host, proj)
		return true
	}
	if v.vertexSnap.IsBusy() {
		v.vertexSnap.Update(v.host)
		return true
	}
	menu := v.stagePicking.trackRightClick()
	moving := v.activeCamera().Update(v.host, deltaTime)
	if menu != nil {
		v.stagePicking.requestMenu(*menu)
		return true
	}
	if moving {
		v.transformMan.drawIdle()
		v.transformTool.Cancel()
		v.selectTool.Cancel()
		return true
	} else {
		v.processViewportInteractions(proj)
	}
	return false
}

func (v *StageView) canOrient() bool {
	return !v.Camera().IsFlyCameraActive() && !v.transformMan.IsBusy() && !v.vertexSnap.IsBusy() &&
		!v.transformTool.IsActive() && !v.selectTool.IsActive() && v.toolOwner == nil
}

func (v *StageView) OrientView(side string) bool {
	cam, ok := v.Camera().Camera().(*cameras.TurntableCamera)
	if !ok || !v.canOrient() || !transform_tools.OrientView(cam, side) {
		return false
	}
	v.resetSceneHistory()
	v.transformMan.drawIdle()
	return true
}

func (v *StageView) SetCameraMode(mode editor_controls.EditorCameraMode) {
	defer tracing.NewRegion("StageView.SetCameraMode").End()
	v.activeCamera().SetMode(mode, v.host)
	v.bindActiveViewportCamera()
	v.refreshViewportDisplay()
}

func (v *StageView) FocusSelection() bool {
	defer tracing.NewRegion("StageView.FocusSelection").End()
	if !v.manager.HasSelection() {
		return false
	}
	v.activeCamera().Focus(v.manager.SelectionBounds())
	return true
}

func (v *StageView) IsManipulatingGizmo() bool { return v.transformMan.IsBusy() }

func (v *StageView) TransformToolState() ToolState {
	return v.transformMan.currentTool
}

func (v *StageView) EnableTransformTool(state ToolState) bool {
	defer tracing.NewRegion("StageView.EnableTransformTool").End()
	v.StopInteractiveTool()
	return v.transformMan.EnableToolState(state)
}

func (v *StageView) EnableWireframeTransformTool(state transform_tools.ToolState) bool {
	defer tracing.NewRegion("StageView.EnableWireframeTransformTool").End()
	v.StopInteractiveTool()
	if !v.manager.HasSelection() {
		return false
	}
	v.transformTool.Enable(state)
	v.syncTransformAA()
	return true
}

func (v *StageView) CanUseTransformToolKeybinding() bool {
	if v.host == nil || v.host.Window == nil {
		return false
	}
	m := &v.host.Window.Mouse
	kb := &v.host.Window.Keyboard
	insideViewport := v.viewportContainsScreenPosition(m.ScreenPosition())
	if !insideViewport && !v.selectTool.IsActive() && !v.transformTool.IsActive() &&
		!v.transformMan.IsBusy() && !v.vertexSnap.IsBusy() {
		return false
	}
	if insideViewport && !kb.HasAlt() && m.Down(hid.MouseButtonRight) {
		return false
	}
	if insideViewport && m.Down(hid.MouseButtonMiddle) {
		return false
	}
	if insideViewport && kb.KeyHeld(hid.KeyboardKeySpace) {
		return false
	}
	return true
}

func (v *StageView) setupCamera(ed EditorStageViewWorkspaceInterface) {
	defer tracing.NewRegion("StageView.setupCamera").End()
	pjs := &ed.Project().Settings
	v.camera.OnModeChange.Add(func(mode editor_controls.EditorCameraMode) {
		if mode == editor_controls.EditorCameraMode3d || mode == editor_controls.EditorCameraMode2d {
			pjs.EditorSettings.CameraMode = mode
		}
		if err := pjs.Save(ed.ProjectFileSystem()); err != nil {
			slog.Error("there was an error saving the project settings during setupCamera", "error", err)
		}
	})
	v.camera.Settings = &ed.Settings().EditorCamera
	v.camera.SetMode(pjs.EditorSettings.CameraMode, v.host)
}

func (v *StageView) DuplicateSelected(proj *project.Project) {
	if !v.manager.HasSelection() {
		return
	}
	v.manager.DuplicateSelected(proj)
	// The new selection is the duplicated entities
	v.attachSelectionBindings()
}

// PasteSelection imports clipboard text as new stage entities and
// re-attaches their data bindings, like DuplicateSelected.
func (v *StageView) PasteSelection(text string, proj *project.Project) ([]*editor_stage_manager.StageEntity, error) {
	pasted, err := v.manager.PasteFromClipboardText(text, proj)
	if err != nil {
		return nil, err
	}
	v.attachSelectionBindings()
	return pasted, nil
}

func (v *StageView) attachBindings(e *editor_stage_manager.StageEntity) {
	weakHost := weak.Make(v.host)
	for _, de := range e.DataBindings() {
		data_binding_renderer.Attached(de, weakHost, &v.manager, e)
		if v.manager.IsSelected(e) {
			data_binding_renderer.ShowSpecific(de, weakHost, e)
		}
	}
}

func (v *StageView) attachSelectionBindings() {
	var callAttachments func(e *editor_stage_manager.StageEntity)
	callAttachments = func(e *editor_stage_manager.StageEntity) {
		v.attachBindings(e)
		for _, c := range e.Children {
			callAttachments(editor_stage_manager.EntityToStageEntity(c))
		}
	}
	for _, e := range v.manager.HierarchyRespectiveSelection() {
		callAttachments(e)
	}
}
