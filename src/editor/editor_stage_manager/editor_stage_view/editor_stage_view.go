/******************************************************************************/
/* editor_stage_view.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"kaijuengine.com/rendering/lighting"
	"log/slog"
	"weak"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/select_tool"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

type StageView struct {
	lightingStage    string
	SavedLighting    lighting.Config
	OnLightingChange func(lighting.Config, bool)
	host             *engine.Host
	camera           editor_controls.EditorCamera
	gridTransform    matrix.Transform
	gridShader       *shader_data_registry.ShaderDataGrid
	gridVisible      bool
	manager          editor_stage_manager.StageManager
	transformTool    transform_tools.TransformTool
	vertexSnap       VertexSnapTool
	selectTool       select_tool.SelectTool
	stagePicking     StagePicking
	transformMan     TransformationManager
	toolOwner        ViewportToolOwner
	stageViewports   []stageRenderViewport
	cameraPreview    stageCameraPreview
	activeViewport   int
	hoveredViewport  int
	focusedViewport  int
	viewport         stageViewportBounds
	open             bool
	defaultView      struct {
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
		(m.Pressed(hid.MouseButtonRight) || m.Held(hid.MouseButtonRight))
}

// IsCameraPanInputStarting reports the middle-button press that must reach the
// camera on this frame so it can initialize its drag state.
func (v *StageView) IsCameraPanInputStarting() bool {
	if !v.open || v.host == nil || v.host.Window == nil {
		return false
	}
	m := &v.host.Window.Mouse
	return m.Pressed(hid.MouseButtonMiddle) &&
		v.viewportContainsScreenPosition(m.ScreenPosition())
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
	v.host = host
	host.OnClose.Add(v.StopInteractiveTool)
	v.gridVisible = ed.Settings().ShowGrid
	v.manager.NewStage()
	v.transformTool.Initialize(host, v, ed.History(), &ed.Settings().Snapping)
	v.transformMan.Initialize(v, ed.History(), ed.Settings())
	v.vertexSnap.Initialize(host, v, &v.transformMan)
	v.selectTool.Init(host, v)
	v.stagePicking.Initialize(v)
	v.createViewportGrid()
	v.applyGridVisibility()
	v.setupCamera(ed)
	v.setupStageViewports(&ed.Settings().EditorCamera)
	// Data binding visualizers
	weakHost := weak.Make(host)
	v.manager.OnEntitySelected.Add(func(e *editor_stage_manager.StageEntity) {
		data_binding_renderer.Show(weakHost, e)
	})
	v.manager.OnEntityDeselected.Add(func(e *editor_stage_manager.StageEntity) {
		data_binding_renderer.Hide(weakHost, e)
	})
}

func (v *StageView) Open() {
	defer tracing.NewRegion("StageView.Open").End()
	v.open = true
	v.syncStageViewport()
	v.applyGridVisibility()
}

func (v *StageView) Close() {
	defer tracing.NewRegion("StageView.Close").End()
	v.StopInteractiveTool()
	v.open = false
	v.hideCameraPreview()
	v.disableStageRenderViews()
	v.stagePicking.Close()
	v.restoreDefaultRenderView()
	if v.gridShader != nil {
		v.gridShader.Deactivate()
	}
}

// IsGridVisible returns whether the editor viewport grid is currently shown.
func (v *StageView) IsGridVisible() bool { return v.gridVisible }

// SetGridVisible toggles the editor viewport grid. The change is applied
// immediately to the live drawing; persistence is the caller's responsibility.
func (v *StageView) SetGridVisible(visible bool) {
	v.gridVisible = visible
	v.applyGridVisibility()
}

func (v *StageView) applyGridVisibility() {
	if v.gridShader == nil {
		return
	}
	if v.gridVisible {
		v.gridShader.Activate()
	} else {
		v.gridShader.Deactivate()
	}
}

// Update will update the stage view and return `true` if the view is taking
// control of the keyboard interactions. It'll return false otherwise. If this
// returns true, then the caller shouldn't process any hotkeys or other types
// of keyboard actions.
func (v *StageView) Update(deltaTime float64, proj *project.Project) bool {
	defer tracing.NewRegion("StageView.Update").End()
	v.syncStageViewport()
	if v.manager.StageId() != v.lightingStage && v.host.LightingProfiles.Default.MemoryMiB != 0 {
		v.lightingStage = v.manager.StageId()
		v.SetLightingProfiles(v.host.LightingProfiles, false)
	}
	v.syncCameraPreview()
	v.stagePicking.Update()
	v.gridTransform.ResetDirty()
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
	if v.activeCamera().Update(v.host, deltaTime) {
		v.updateGridPosition()
		v.transformTool.Cancel()
		v.selectTool.Cancel()
		return true
	} else {
		v.processViewportInteractions(proj)
	}
	return false
}

func (v *StageView) SetCameraMode(mode editor_controls.EditorCameraMode) {
	defer tracing.NewRegion("StageView.SetCameraMode").End()
	v.activeCamera().SetMode(mode, v.host)
	v.bindActiveViewportCamera()
}

func (v *StageView) FocusSelection() bool {
	defer tracing.NewRegion("StageView.FocusSelection").End()
	if !v.manager.HasSelection() {
		return false
	}
	v.activeCamera().Focus(v.manager.SelectionBounds())
	return true
}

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
	if insideViewport && !kb.HasAlt() && (m.Pressed(hid.MouseButtonRight) || m.Held(hid.MouseButtonRight)) {
		return false
	}
	if insideViewport && (m.Pressed(hid.MouseButtonMiddle) || m.Held(hid.MouseButtonMiddle)) {
		return false
	}
	if insideViewport && kb.KeyHeld(hid.KeyboardKeySpace) {
		return false
	}
	return true
}

func (v *StageView) updateGridPosition() {
	defer tracing.NewRegion("StageView.updateGridPosition").End()
	cam := v.host.PrimaryCamera()
	camPos := cam.Position()
	switch v.activeCamera().Mode() {
	case editor_controls.EditorCameraMode2d, editor_controls.EditorCameraModeFront:
		v.gridTransform.SetPosition(matrix.NewVec3(
			matrix.Floor(camPos.X()), matrix.Floor(camPos.Y()), -cam.FarPlane()*0.45))
	case editor_controls.EditorCameraModeSide, editor_controls.EditorCameraModeLeft,
		editor_controls.EditorCameraModeRight:
		v.gridTransform.SetPosition(matrix.NewVec3(
			cam.FarPlane()*0.45, matrix.Floor(camPos.Y()), matrix.Floor(camPos.Z())))
	case editor_controls.EditorCameraMode3d, editor_controls.EditorCameraModeTop:
		v.gridTransform.SetPosition(matrix.NewVec3(
			matrix.Floor(camPos.X()), 0, matrix.Floor(camPos.Z())))
	}
}

func (v *StageView) createViewportGrid() {
	defer tracing.NewRegion("StageView.createViewportGrid").End()
	const gridCount = 100
	const halfGridCount = gridCount / 2
	material, err := v.host.MaterialCache().Material(assets.MaterialDefinitionGrid)
	if err != nil {
		slog.Error("failed to load the grid material", "error", err)
		return
	}
	points := make([]matrix.Vec3, 0, gridCount*4)
	for i := -halfGridCount; i <= halfGridCount; i++ {
		fi := float32(i)
		points = append(points, matrix.NewVec3(fi, 0, -halfGridCount))
		points = append(points, matrix.NewVec3(fi, 0, halfGridCount))
		points = append(points, matrix.NewVec3(-halfGridCount, 0, fi))
		points = append(points, matrix.NewVec3(halfGridCount, 0, fi))
	}
	grid := rendering.NewMeshGrid(v.host.MeshCache(), "viewport_grid",
		points, matrix.Color{0.5, 0.5, 0.5, 1})
	v.gridTransform.Initialize(v.host.WorkGroup())
	sd := shader_data_registry.Create(material.Shader.DrawInstanceDataName())
	v.gridShader = sd.(*shader_data_registry.ShaderDataGrid)
	v.gridShader.Color = matrix.NewColor(0.5, 0.5, 0.5, 1)
	v.host.Drawings.AddDrawing(rendering.Drawing{
		Material:   material,
		Mesh:       grid,
		ShaderData: v.gridShader,
		Transform:  &v.gridTransform,
		Layer:      rendering.RenderLayerEditor,
		ViewCuller: &v.host.Cameras.Primary,
	})
	v.gridTransform.ResetDirty()
}

func (v *StageView) setupCamera(ed EditorStageViewWorkspaceInterface) {
	defer tracing.NewRegion("StageView.setupCamera").End()
	pjs := &ed.Project().Settings
	v.camera.OnModeChange.Add(func(mode editor_controls.EditorCameraMode) {
		switch mode {
		case editor_controls.EditorCameraMode3d:
			// Identity matrix is fine
			v.gridShader.Color.SetA(1)
			v.gridTransform.SetRotation(matrix.Vec3Zero())
			pjs.EditorSettings.CameraMode = editor_controls.EditorCameraMode3d
		case editor_controls.EditorCameraMode2d:
			v.gridShader.Color.SetA(0)
			v.gridTransform.SetRotation(matrix.NewVec3(90, 0, 0))
			pjs.EditorSettings.CameraMode = editor_controls.EditorCameraMode2d
		}
		v.updateGridPosition()
		if err := pjs.Save(ed.ProjectFileSystem()); err != nil {
			slog.Error("there was an error saving the project settings during setupCamera", "error", err)
		}
	})
	v.camera.SetMode(pjs.EditorSettings.CameraMode, v.host)
	v.camera.Settings = &ed.Settings().EditorCamera
}

func (v *StageView) DuplicateSelected(proj *project.Project) {
	if !v.manager.HasSelection() {
		return
	}
	v.manager.DuplicateSelected(proj)
	// The new selection is the duplicated entities
	weakHost := weak.Make(v.host)
	var callAttachments func(e *editor_stage_manager.StageEntity)
	callAttachments = func(e *editor_stage_manager.StageEntity) {
		for _, de := range e.DataBindings() {
			data_binding_renderer.Attached(de, weakHost, &v.manager, e)
			if v.manager.IsSelected(e) {
				data_binding_renderer.ShowSpecific(de, weakHost, e)
			}
		}
		for _, c := range e.Children {
			callAttachments(editor_stage_manager.EntityToStageEntity(c))
		}
	}
	for _, e := range v.manager.HierarchyRespectiveSelection() {
		callAttachments(e)
	}
}
