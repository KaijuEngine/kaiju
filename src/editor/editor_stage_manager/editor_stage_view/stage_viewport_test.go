/******************************************************************************/
/* stage_viewport_test.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestStageViewportBoundsConvertsScreenToLocalCoordinates(t *testing.T) {
	t.Parallel()

	bounds := stageViewportBounds{Left: 100, Top: 50, Width: 400, Height: 300}
	screen := matrix.NewVec2(150, 80)

	if got := bounds.LocalTopFromScreen(screen); got != matrix.NewVec2(50, 30) {
		t.Fatalf("local top position = %v, want %v", got, matrix.NewVec2(50, 30))
	}
	if got := bounds.LocalBottomFromScreen(screen); got != matrix.NewVec2(50, 270) {
		t.Fatalf("local bottom position = %v, want %v", got, matrix.NewVec2(50, 270))
	}
	if !bounds.ContainsScreenPosition(screen) {
		t.Fatal("expected screen position inside viewport")
	}
	if bounds.ContainsScreenPosition(matrix.NewVec2(99, 80)) {
		t.Fatal("expected screen position outside viewport")
	}
}

func TestStageViewportBoundsConvertsScreenBoxToLocalBottomArea(t *testing.T) {
	t.Parallel()

	bounds := stageViewportBounds{Left: 100, Top: 50, Width: 400, Height: 300}
	box := matrix.NewVec4(150, 80, 250, 180)

	got := bounds.LocalBottomAreaFromScreenArea(box)
	want := matrix.NewVec4(50, 170, 150, 270)
	if got != want {
		t.Fatalf("local bottom area = %v, want %v", got, want)
	}
}

func TestViewportIgnoresMeshPickerRelease(t *testing.T) {
	view := stageViewWithTestWindow()
	view.host = engine.NewHost("viewport selection", nil, nil)
	view.host.Window = windowing.NewHeadless(800, 600)
	view.selectTool.Init(view.host, view)
	view.stagePicking.Initialize(view)
	entity := &editor_stage_manager.StageEntity{}
	view.manager.SelectEntity(entity)
	mouse := &view.host.Window.Mouse
	mouse.MoveTo(400, 300, 800, 600)

	// The picker handles the press while the workspace is blurred, then
	// restores focus before the stage processes the release.
	mouse.SetDown(hid.MouseButtonLeft)
	mouse.EndUpdate()
	mouse.SetUp(hid.MouseButtonLeft)
	view.processViewportInteractions(nil)
	if !view.manager.IsSelected(entity) {
		t.Fatal("closing the mesh picker cleared the stage selection")
	}

	// An ordinary click on the empty viewport should still deselect.
	mouse.EndUpdate()
	mouse.SetDown(hid.MouseButtonLeft)
	view.processViewportInteractions(nil)
	mouse.EndUpdate()
	mouse.SetUp(hid.MouseButtonLeft)
	view.processViewportInteractions(nil)
	if view.manager.HasSelection() {
		t.Fatal("clicking empty space did not clear the stage selection")
	}
}

func TestStageViewDetectsCameraPanStartInsideViewport(t *testing.T) {
	t.Parallel()

	window := &windowing.Window{Mouse: hid.NewMouse()}
	window.Mouse.MoveTo(50, 50, 200, 100)
	window.Mouse.SetDown(hid.MouseButtonMiddle)
	view := StageView{
		host:     &engine.Host{Window: window},
		open:     true,
		viewport: stageViewportBounds{Left: 25, Top: 25, Width: 100, Height: 50},
	}

	if !view.IsCameraDragStarting() {
		t.Fatal("middle press inside the stage viewport did not start camera pan input")
	}
	view.viewport = stageViewportBounds{Left: 125, Top: 25, Width: 50, Height: 50}
	if view.IsCameraDragStarting() {
		t.Fatal("middle press outside the stage viewport started camera pan input")
	}
}

func TestStageTargetResizeFollowsViewportPanelSize(t *testing.T) {
	t.Parallel()

	manager := rendering.NewRenderTargetManager()
	target, err := manager.Create(rendering.RenderTargetOptions{
		Name:   "stage-main-test",
		Width:  10,
		Height: 10,
		Depth:  true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if !resizeStageTargetToViewport(target, matrix.NewVec2(320.2, 180.1)) {
		t.Fatal("expected target resize")
	}
	if gotW, gotH := target.Size(); gotW != 321 || gotH != 181 {
		t.Fatalf("target size = %dx%d, want 321x181", gotW, gotH)
	}
	if resizeStageTargetToViewport(target, matrix.NewVec2(321, 181)) {
		t.Fatal("did not expect resize when panel size already matches target")
	}
}

func TestStageViewportReferenceSizeUsesVisibleViewportUnion(t *testing.T) {
	t.Parallel()

	view := StageView{
		stageViewports: []stageRenderViewport{
			{Kind: StageViewportPerspective, bounds: stageViewportBounds{Left: 0, Top: 20, Width: 400, Height: 300}},
			{Kind: StageViewportTop, bounds: stageViewportBounds{Left: 400, Top: 20, Width: 400, Height: 300}},
			{Kind: StageViewportSide, bounds: stageViewportBounds{Left: 0, Top: 320, Width: 400, Height: 300}},
			{Kind: StageViewportFront, bounds: stageViewportBounds{Left: 400, Top: 320, Width: 400, Height: 300}},
		},
	}

	if got, want := view.ViewportReferenceSize(), matrix.NewVec2(800, 600); got != want {
		t.Fatalf("reference size = %v, want %v", got, want)
	}
}

func TestStageViewportRoutingUsesHoveredAndFocusedViewport(t *testing.T) {
	t.Parallel()

	viewports := []stageRenderViewport{
		{Kind: StageViewportPerspective, bounds: stageViewportBounds{Left: 0, Top: 0, Width: 100, Height: 100}},
		{Kind: StageViewportTop, bounds: stageViewportBounds{Left: 100, Top: 0, Width: 100, Height: 100}},
	}

	active, focused, hovered := resolveStageViewportRouting(
		viewports, 0, -1, matrix.NewVec2(125, 50), true, false, true)
	if active != 1 || focused != -1 || hovered != 1 {
		t.Fatal("tap should activate the hovered pane without capturing it")
	}
	active, focused, hovered = resolveStageViewportRouting(
		viewports, 0, -1, matrix.NewVec2(125, 50), true, false, false)
	if active != 1 || focused != 1 || hovered != 1 {
		t.Fatalf("pressed routing = active:%d focused:%d hovered:%d, want 1/1/1",
			active, focused, hovered)
	}

	active, focused, hovered = resolveStageViewportRouting(
		viewports, active, focused, matrix.NewVec2(20, 50), false, true, false)
	if active != 1 || focused != 1 || hovered != 0 {
		t.Fatalf("held routing = active:%d focused:%d hovered:%d, want 1/1/0",
			active, focused, hovered)
	}

	active, focused, hovered = resolveStageViewportRouting(
		viewports, active, focused, matrix.NewVec2(20, 50), false, false, true)
	if active != 1 || focused != -1 || hovered != 0 {
		t.Fatalf("released routing = active:%d focused:%d hovered:%d, want 1/-1/0",
			active, focused, hovered)
	}

	active, focused, hovered = resolveStageViewportRouting(
		viewports, active, focused, matrix.NewVec2(20, 50), false, false, false)
	if active != 0 || focused != -1 || hovered != 0 {
		t.Fatalf("post-release routing = active:%d focused:%d hovered:%d, want 0/-1/0",
			active, focused, hovered)
	}
}

func TestStageViewportRoutingIgnoresInvalidStaleBounds(t *testing.T) {
	t.Parallel()

	viewports := []stageRenderViewport{
		{Kind: StageViewportPerspective, bounds: stageViewportBounds{}},
		{Kind: StageViewportTop, bounds: stageViewportBounds{Left: 0, Top: 0, Width: 100, Height: 100}},
	}

	active, focused, hovered := resolveStageViewportRouting(
		viewports, 0, -1, matrix.NewVec2(50, 50), false, false, false)
	if active != 1 || focused != -1 || hovered != 1 {
		t.Fatalf("routing = active:%d focused:%d hovered:%d, want 1/-1/1",
			active, focused, hovered)
	}
}

func TestStageViewportRoutingIgnoresInactiveViewportWithStaleBounds(t *testing.T) {
	t.Parallel()

	hiddenPerspectiveUI := &ui.UI{}
	activeTopUI := &ui.UI{}
	activeTopUI.Show()
	viewports := []stageRenderViewport{
		{
			Kind:   StageViewportPerspective,
			ui:     hiddenPerspectiveUI,
			bounds: stageViewportBounds{Left: 0, Top: 0, Width: 100, Height: 100},
		},
		{
			Kind:   StageViewportTop,
			ui:     activeTopUI,
			bounds: stageViewportBounds{Left: 0, Top: 0, Width: 200, Height: 200},
		},
	}

	active, focused, hovered := resolveStageViewportRouting(
		viewports, 0, -1, matrix.NewVec2(25, 25), true, false, false)
	if active != 1 || focused != 1 || hovered != 1 {
		t.Fatalf("routing = active:%d focused:%d hovered:%d, want 1/1/1",
			active, focused, hovered)
	}
}

func TestStageViewportsOwnDistinctCamerasAndTargets(t *testing.T) {
	t.Parallel()

	host := &engine.Host{
		RenderTargets: rendering.NewRenderTargetManager(),
		RenderViews:   rendering.NewRenderViewManager(),
	}
	view := StageView{host: host}
	for _, kind := range StageViewportKinds() {
		camera := &editor_controls.EditorCamera{}
		camera.SetViewportBounds(0, 0, 320, 180)
		camera.SetModeForRenderView(kind.cameraMode(), host)
		view.stageViewports = append(view.stageViewports, stageRenderViewport{
			Kind:   kind,
			Label:  kind.Label(),
			camera: camera,
			bounds: stageViewportBounds{Width: 320, Height: 180},
		})
	}

	seenCameras := make(map[any]StageViewportKind, len(view.stageViewports))
	seenTargets := make(map[*rendering.RenderTarget]StageViewportKind, len(view.stageViewports))
	for i := range view.stageViewports {
		viewport := &view.stageViewports[i]
		view.ensureStageRenderTarget(viewport)
		if viewport.camera == nil || viewport.camera.Camera() == nil {
			t.Fatalf("%s viewport has no camera", viewport.Label)
		}
		if previous, ok := seenCameras[viewport.camera.Camera()]; ok {
			t.Fatalf("%s and %s share a camera", previous.Label(), viewport.Kind.Label())
		}
		seenCameras[viewport.camera.Camera()] = viewport.Kind
		if viewport.target == nil {
			t.Fatalf("%s viewport has no render target", viewport.Label)
		}
		if previous, ok := seenTargets[viewport.target]; ok {
			t.Fatalf("%s and %s share a render target", previous.Label(), viewport.Kind.Label())
		}
		seenTargets[viewport.target] = viewport.Kind
		if viewport.renderView == nil {
			t.Fatalf("%s viewport has no render view", viewport.Label)
		}
		if viewport.renderView.LayerMask() != (rendering.RenderLayerWorld | rendering.RenderLayerEditor) {
			t.Fatalf("%s layer mask = %d, want world|editor", viewport.Label, viewport.renderView.LayerMask())
		}
	}
}

func TestStageViewportSyncDestroysHiddenViewportRenderViews(t *testing.T) {
	t.Parallel()

	host := &engine.Host{
		RenderTargets: rendering.NewRenderTargetManager(),
		RenderViews:   rendering.NewRenderViewManager(),
	}
	view := StageView{
		host:           host,
		activeViewport: 0,
		stageViewports: []stageRenderViewport{
			{
				Kind:   StageViewportPerspective,
				camera: newTestStageViewportCamera(host),
				ui:     newTestStageViewportUI(true, true),
				bounds: stageViewportBounds{Width: 320, Height: 180},
			},
			{
				Kind:   StageViewportTop,
				camera: newTestStageViewportCamera(host),
				ui:     newTestStageViewportUI(true, false),
				bounds: stageViewportBounds{Width: 320, Height: 180},
			},
		},
	}
	for i := range view.stageViewports {
		view.ensureStageRenderTarget(&view.stageViewports[i])
	}
	if _, ok := host.RenderViews.View(StageViewportTop.renderName()); !ok {
		t.Fatal("test setup did not create the hidden viewport render view")
	}
	top := view.ViewportRenderView(StageViewportTop)
	top.SetGeometryView(rendering.GeometryClusters)
	top.SetGeometryFrozen(true)

	view.syncStageViewport()

	if _, ok := host.RenderViews.View(StageViewportPerspective.renderName()); !ok {
		t.Fatal("visible viewport render view was destroyed")
	}
	if _, ok := host.RenderViews.View(StageViewportTop.renderName()); ok {
		t.Fatal("hidden viewport render view was left active")
	}
	if view.stageViewports[1].renderView != nil {
		t.Fatal("hidden viewport kept a render view reference")
	}
	if view.stageViewports[1].target == nil {
		t.Fatal("hidden viewport target should remain available for reuse")
	}
	// Splitting the view again must restore this pane's controls without
	// affecting any other view, even when it references the same mesh.
	view.ensureStageRenderTarget(&view.stageViewports[1])
	top = view.ViewportRenderView(StageViewportTop)
	if top == nil || top.GeometryView() != rendering.GeometryClusters || !top.GeometryFrozen() {
		t.Fatal("the recreated viewport lost its geometry visualization")
	}
	perspective := view.ViewportRenderView(StageViewportPerspective)
	if !perspective.Options().TemporalAA {
		t.Fatal("perspective pane did not request temporal AA")
	}
	if perspective.GeometryView() != rendering.GeometryShaded || perspective.GeometryFrozen() {
		t.Fatal("geometry visualization leaked to another viewport")
	}
}

func TestStageViewCloseDestroysStageRenderViews(t *testing.T) {
	t.Parallel()

	host := &engine.Host{
		RenderTargets: rendering.NewRenderTargetManager(),
		RenderViews:   rendering.NewRenderViewManager(),
	}
	view := StageView{
		host:           host,
		activeViewport: 0,
		stageViewports: []stageRenderViewport{{
			Kind:   StageViewportPerspective,
			camera: newTestStageViewportCamera(host),
			ui:     newTestStageViewportUI(true, true),
			bounds: stageViewportBounds{Width: 320, Height: 180},
		}},
	}
	view.ensureStageRenderTarget(&view.stageViewports[0])
	if _, ok := host.RenderViews.View(StageViewportPerspective.renderName()); !ok {
		t.Fatal("test setup did not create the stage render view")
	}

	view.Close()

	if _, ok := host.RenderViews.View(StageViewportPerspective.renderName()); ok {
		t.Fatal("stage render view remained active after close")
	}
	if view.stageViewports[0].renderView != nil {
		t.Fatal("closed stage viewport kept a render view reference")
	}
}

func TestStageViewOpenUsesUIOnlyDefaultViewAndCloseRestores(t *testing.T) {
	t.Parallel()

	host := &engine.Host{
		RenderTargets: rendering.NewRenderTargetManager(),
		RenderViews: rendering.NewRenderViewManager(rendering.RenderViewOptions{
			Name:      rendering.DefaultRenderViewName,
			LayerMask: rendering.RenderLayerAll,
			Clear:     true,
			Sort:      7,
			ViewMode:  rendering.RenderViewModeWireframe,
		}),
	}
	camera := newTestStageViewportCamera(host)
	view := StageView{
		host: host,
		stageViewports: []stageRenderViewport{{
			Kind:   StageViewportPerspective,
			camera: camera,
			ui:     newTestStageViewportUI(true, true),
			bounds: stageViewportBounds{Width: 320, Height: 180},
		}},
	}

	view.Open()

	defaultView, ok := host.RenderViews.Default()
	if !ok {
		t.Fatal("default render view missing after stage open")
	}
	if defaultView.LayerMask() != rendering.RenderLayerUI {
		t.Fatalf("stage default layer mask = %v, want UI only", defaultView.LayerMask())
	}
	if defaultView.Sort() != 7 || defaultView.ViewMode() != rendering.RenderViewModeWireframe {
		t.Fatalf("stage default view did not preserve sort/mode")
	}

	view.Close()

	defaultView, ok = host.RenderViews.Default()
	if !ok {
		t.Fatal("default render view missing after stage close")
	}
	if defaultView.LayerMask() != rendering.RenderLayerAll {
		t.Fatalf("restored default layer mask = %v, want all", defaultView.LayerMask())
	}
	if defaultView.Sort() != 7 || defaultView.ViewMode() != rendering.RenderViewModeWireframe {
		t.Fatalf("restored default view did not preserve sort/mode")
	}
}

func TestStageViewOpenWithoutActiveViewportUIKeepsDefaultViewVisible(t *testing.T) {
	t.Parallel()

	host := &engine.Host{
		RenderViews: rendering.NewRenderViewManager(rendering.RenderViewOptions{
			Name:      rendering.DefaultRenderViewName,
			LayerMask: rendering.RenderLayerAll,
			Clear:     true,
		}),
	}
	view := StageView{host: host}

	view.Open()

	defaultView, ok := host.RenderViews.Default()
	if !ok {
		t.Fatal("default render view missing after stage open")
	}
	if defaultView.LayerMask() != rendering.RenderLayerAll {
		t.Fatalf("default layer mask = %v, want all without viewport UI", defaultView.LayerMask())
	}
}

func TestStageViewOpenWithClosedViewportDocumentKeepsDefaultViewVisible(t *testing.T) {
	t.Parallel()

	host := &engine.Host{
		RenderViews: rendering.NewRenderViewManager(rendering.RenderViewOptions{
			Name:      rendering.DefaultRenderViewName,
			LayerMask: rendering.RenderLayerAll,
			Clear:     true,
		}),
	}
	camera := newTestStageViewportCamera(host)
	view := StageView{
		host: host,
		stageViewports: []stageRenderViewport{{
			Kind:   StageViewportPerspective,
			camera: camera,
			ui:     newTestStageViewportUI(false, false),
			bounds: stageViewportBounds{Width: 320, Height: 180},
		}},
	}

	view.Open()

	defaultView, ok := host.RenderViews.Default()
	if !ok {
		t.Fatal("default render view missing after stage open")
	}
	if defaultView.LayerMask() != rendering.RenderLayerAll {
		t.Fatalf("default layer mask = %v, want all with closed viewport document", defaultView.LayerMask())
	}
	if got, want := view.ViewportSize(), matrix.NewVec2(320, 180); got != want {
		t.Fatalf("fallback viewport size = %v, want %v", got, want)
	}
}

func newTestStageViewportCamera(host *engine.Host) *editor_controls.EditorCamera {
	camera := &editor_controls.EditorCamera{}
	camera.SetViewportBounds(0, 0, 320, 180)
	camera.SetModeForRenderView(editor_controls.EditorCameraMode3d, host)
	return camera
}

func newTestStageViewportUI(activeRoot, activeViewport bool) *ui.UI {
	root := engine.NewEntity(nil)
	viewport := &ui.UI{}
	viewport.Entity().Init(nil)
	viewport.Entity().SetParent(root)
	if !activeViewport {
		viewport.Entity().Deactivate()
	}
	if !activeRoot {
		root.Deactivate()
	}
	return viewport
}

func TestViewportTapSelection(t *testing.T) {
	v := stageViewWithTestWindow()
	v.host = engine.NewHost("viewport tap", nil, nil)
	v.host.Window = windowing.NewHeadless(800, 600)
	v.selectTool.Init(v.host, v)
	v.stagePicking.Initialize(v)
	v.manager.SelectEntity(&editor_stage_manager.StageEntity{})
	m := &v.host.Window.Mouse
	m.MoveTo(400, 300, 800, 600)
	m.SetDown(hid.MouseButtonLeft)
	m.SetUp(hid.MouseButtonLeft)
	v.processViewportInteractions(nil)
	m.EndUpdate()
	v.processViewportInteractions(nil)
	if v.selectTool.IsActive() || v.manager.HasSelection() {
		t.Fatal("empty-space tap must deselect and end the gesture")
	}
}
