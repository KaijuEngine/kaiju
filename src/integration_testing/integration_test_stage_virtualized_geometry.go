//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"runtime"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/global_interface/menu_bar"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func init() { tests["stage-virtualized-geometry"] = testStageVirtualizedGeometry }

type geometryTestEditor struct {
	*renderGraphWorkspaceTestEditor
	stage stage_workspace.StageWorkspace
}

func (e *geometryTestEditor) BlurInterface()  { e.stage.Blur() }
func (e *geometryTestEditor) FocusInterface() { e.stage.Focus() }

// Exercise the actual Stage workspace, including the per-pane menu and the
// offscreen target sampled by the editor, rather than a standalone viewer.
func testStageVirtualizedGeometry(host *engine.Host) {
	base, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &geometryTestEditor{renderGraphWorkspaceTestEditor: base}
	fail := func(message string) {
		ed.cleanup()
		panic("stage-virtualized-geometry: " + message)
	}
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	uiMan := new(ui.Manager)
	uiMan.Init(host)
	menu := new(menuTestHandler)
	must(menu.bar.Initialize(host, menu))
	menu.bar.RebuildWorkspaceTabs([]menu_bar.WorkspaceTab{
		{ID: "stage", DisplayName: "Stage"}, {ID: "content", DisplayName: "Content"},
		{ID: "terrain", DisplayName: "Terrain"}, {ID: "settings", DisplayName: "Settings"},
	}, "content")
	menu.bar.SetActiveTab("stage")
	status, err := markup.DocumentFromHTMLAsset(uiMan, "editor/ui/global/status_bar.go.html", nil, stageHierarchyNoopFuncs())
	must(err)
	hideStageHierarchyElement(status, "logPopup")
	must(ed.stage.Initialize(ed))
	ed.stage.Open()
	host.Updater.AddUpdate(ed.stage.Update)
	cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
	cam.SetYawPitchZoom(22, -16, 21)
	cam.SetLookAt(matrix.NewVec3(1.6, 4.6, 0))
	ed.StageView().SetGridVisible(true)
	host.RunAfterFrames(5, func() { host.Window.SetSize(1440, 900) })
	verts, indices := fixture.Arch(128, 0)
	h, err := vg.Build(verts, indices, nil)
	must(err)
	mesh := host.MeshCache().MeshWithGeometry("stage-arch", verts, indices, h)
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	must(err)
	tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	must(err)
	sd := shader_data_registry.Create("basic")
	sd.(*shader_data_registry.ShaderDataStandard).Color = matrix.ColorWhite()
	man := ed.StageView().Manager()
	entity := man.AddEntity("Stone arch", matrix.Vec3Zero())
	ground, ok := ed.stage.CreatePrimitive(rendering.PrimitiveMeshTexturableCube)
	if !ok {
		fail("missing floor")
	}
	ground.Transform.SetPosition(matrix.NewVec3(0, -.35, 0))
	ground.Transform.SetScale(matrix.NewVec3(15, .5, 5))
	body := entity_data_binding.ToDataBinding("Box3D body", &physics.Box3DBodyEntityData{Shape: physics.ShapeBox, Extent: matrix.NewVec3(.52, .61, .52), Radius: 1, Height: 1, Density: 1000, Friction: .6})
	// Supply the enum metadata that a real project's code generator adds.
	for i, field := range body.Fields {
		switch field.Name {
		case "Shape":
			body.Gen.FieldGens[i].Name = field.Name
			body.Gen.FieldGens[i].EnumValues = map[string]any{"ShapeBox": physics.ShapeBox}
		case "BodyType":
			body.Gen.FieldGens[i].Name = field.Name
			body.Gen.FieldGens[i].EnumValues = map[string]any{"BodyStatic": physics.BodyStatic}
		}
	}
	body.Gen.RegisterKey = physics.BindingKey()
	ground.AddDataBinding(&body)
	data_binding_renderer.Attached(&body, weak.Make(host), man, ground)
	man.ClearSelection()
	man.SelectEntity(ground)
	entity.OnDestroy.Add(func() { sd.Destroy() })
	host.Drawings.AddDrawing(rendering.Drawing{
		Material: mat.CreateInstance([]*rendering.Texture{tex}), Mesh: mesh,
		ShaderData: sd, Transform: &entity.Transform, ViewCuller: &host.Cameras.Primary,
	})
	win := host.Window
	shot := func(name string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_stage_"+name+".png"))
		return img
	}
	move := func(id string) {
		el, ok := ed.stage.Doc.GetElementById(id)
		if !ok || !el.UI.IsActive() {
			shot("failure")
			fail("missing " + id)
		}
		moveToPaintedCenter(host, el.UI)
	}
	click := func(frame int, id string) {
		host.RunAfterFrames(frame, func() { move(id) })
		host.RunAfterFrames(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	primary := func() *rendering.RenderView {
		return ed.StageView().ViewportRenderView(editor_stage_view.StageViewportPerspective)
	}
	click(22, "stageViewMode")
	click(32, "viewMain-Geometry")
	click(42, "viewGeometry-Stats")
	click(52, "viewGeometry-Freeze")
	host.RunAfterFrames(62, func() { move("viewGeometry-Clusters") })
	host.RunAfterFrames(69, func() {
		if primary().GeometryView() != rendering.GeometryClusters {
			fail("hover did not preview Clusters")
		}
		shot("modes")
	})
	click(70, "viewGeometry-Clusters")
	host.RunAfterFrames(83, func() {
		view := ed.StageView().ViewportRenderView(editor_stage_view.StageViewportPerspective)
		if view == nil || view.GeometryView() != rendering.GeometryClusters || !view.GeometryFrozen() {
			fail("menu did not apply to perspective view")
		}
		stats := view.GeometryStats()
		if stats.SourceTriangles < len(indices)/3 || stats.Clusters == 0 || stats.Triangles == 0 {
			fail(fmt.Sprintf("missing geometry statistics: %+v", stats))
		}
		img := shot("virtualized_geometry")
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if countSaturatedPixels(img, image.Rect(w/4, h/5, 3*w/4, 3*h/5)) < 500 {
			fail("no colored patches in stage view")
		}
	})
	click(87, "stageCompare")
	host.RunAfterFrames(96, func() {
		ref, ok := host.RenderViews.View(primary().Name() + "-shaded")
		if !ok || ref.Camera() != primary().Camera() || ref.GeometryView() != rendering.GeometryShaded {
			fail("missing synchronized shaded reference")
		}
		shot("comparison")
	})
	mouse := func(fraction float32) {
		toolbar, _ := ed.stage.Doc.GetElementById("stageToolbar")
		bar := elementBoundsRectangle(host, image.Rect(0, 0, win.Width(), win.Height()), toolbar.UI)
		win.Mouse.SetPosition(float32(bar.Min.X)+fraction*float32(bar.Dx()), float32(bar.Max.Y)+120, float32(win.Width()), float32(win.Height()))
	}
	host.RunAfterFrames(97, func() { mouse(.5); win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(99, func() { mouse(.33) })
	host.RunAfterFrames(101, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(103, func() {
		img := shot("dragged")
		toolbar, _ := ed.stage.Doc.GetElementById("stageToolbar")
		bar := elementBoundsRectangle(host, img.Bounds(), toolbar.UI)
		x := bar.Min.X + bar.Dx()*33/100
		for y := bar.Max.Y + 15; y < bar.Max.Y+85; y++ {
			found := false
			for i := x - 2; i <= x+2; i++ {
				c := img.RGBAAt(i, y)
				if min(c.R, c.G, c.B) > 190 {
					found = true
					break
				}
			}
			if !found {
				fail("comparison divider did not follow the drag")
			}
		}
	})
	click(104, "stageCompare")
	click(114, "stageViewMode")
	host.RunAfterFrames(123, func() {
		if _, ok := host.RenderViews.View(primary().Name() + "-shaded"); ok {
			fail("comparison render view leaked")
		}
		shot("menu")
	})
	click(124, "viewMain-Collision")
	click(134, "viewMain-Navigation")
	const overlays = rendering.RenderLayerEditorCollision | rendering.RenderLayerEditorNavigation
	host.RunAfterFrames(145, func() {
		if primary().LayerMask()&overlays != overlays {
			fail("missing diagnostic layers")
		}
		shot("overlays")
		move("viewMain-Wireframe")
	})
	host.RunAfterFrames(153, func() {
		if primary().ViewMode() != rendering.RenderViewModeWireframe {
			fail("missing wireframe preview")
		}
		shot("wireframe")
	})
	key := func(frame int, k hid.KeyboardKey) {
		host.RunAfterFrames(frame, func() { win.Keyboard.SetKeyDown(k) })
		host.RunAfterFrames(frame+1, func() { win.Keyboard.SetKeyUp(k) })
	}
	key(155, hid.KeyboardKeyEscape)
	host.RunAfterFrames(165, func() {
		if primary().ViewMode() != rendering.RenderViewModeNormal || primary().GeometryView() != rendering.GeometryClusters {
			fail("cancel did not restore Clusters")
		}
		ed.stage.ToggleViewportSplitFocus()
	})
	host.RunAfterFrames(175, func() {
		top := ed.StageView().ViewportRenderView(editor_stage_view.StageViewportTop)
		if top == nil || top.GeometryView() != rendering.GeometryShaded || top.GeometryFrozen() || top.LayerMask()&overlays != 0 {
			fail("visualization leaked across split views")
		}
		shot("diagnostic_split")
	})
	click(178, "stageViewMode")
	click(188, "viewMain-Reset")
	host.RunAfterFrames(198, func() {
		if primary().LayerMask()&overlays != 0 || primary().GeometryFrozen() || primary().GeometryView() != rendering.GeometryShaded {
			fail("reset did not clear pane diagnostics")
		}
		mouse(.23)
		ed.stage.ToggleViewportSplitFocus()
	})
	shiftKey := func(frame int, k hid.KeyboardKey) {
		host.RunAfterFrames(frame-1, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift) })
		key(frame, k)
		host.RunAfterFrames(frame+2, func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift) })
	}
	shiftKey(202, hid.KeyboardKeyV)
	key(206, hid.KeyboardKeyRight)
	key(210, hid.KeyboardKeyHome)
	key(213, hid.KeyboardKeyDown)
	key(216, hid.KeyboardKeyDown)
	key(220, hid.KeyboardKeyEnter)
	key(223, hid.KeyboardKeyS)
	shiftKey(226, hid.KeyboardKeyC)
	host.RunAfterFrames(235, func() {
		if primary().GeometryView() != rendering.GeometryGroups {
			fail("keyboard selection did not choose Groups")
		}
		if _, ok := host.RenderViews.View(primary().Name() + "-shaded"); !ok {
			fail("compare shortcut failed")
		}
		ed.stage.Close()
		if _, ok := host.RenderViews.View("stage-main-shaded"); ok {
			fail("closing Stage retained shaded view")
		}
		ed.stage.Open()
	})
	host.RunAfterFrames(246, func() {
		if primary() == nil || primary().GeometryView() != rendering.GeometryGroups {
			fail("reopened pane lost its mode")
		}
		runtime.KeepAlive(menu)
		runtime.KeepAlive(uiMan)
		runtime.KeepAlive(status)
		ed.cleanup()
		fmt.Println("stage-virtualized-geometry passed")
		os.Exit(0)
	})
}
