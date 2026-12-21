//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/encoding/pod"
	navdata "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["stage-navigation"] = testStageNavigation }

// Send real mouse events through the Stage toolbar, floating panel and
// viewport. The same two clicks must turn from blocked to ready on a re-bake.
func testStageNavigation(host *engine.Host) {
	base, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &geometryTestEditor{workspaceTestEditor: base}
	w := &ed.stage
	v := ed.StageView()
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	shot := func(name string) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_navigation_"+name+".png"))
	}
	check := func(ok bool, msg string) {
		if !ok {
			shot("failure")
			must(fmt.Errorf("stage-navigation: %s (%+v)", msg, v.Navigation.State()))
		}
	}
	must(w.Initialize(ed))
	w.Open()
	v.SetLightingProfiles(lighting.Default(), false)
	v.SetGridVisible(false)
	host.Updater.AddUpdate(w.Update)
	cam := v.Camera().Camera().(*cameras.TurntableCamera)
	cam.SetYawPitchZoom(0, -44, 14)
	cam.SetLookAt(matrix.Vec3Zero())
	win := host.Window
	host.RunAfterFrames(5, func() { win.SetSize(1440, 900) })
	deck, ok := w.CreatePrimitive(rendering.PrimitiveMeshTexturableCube)
	check(ok, "deck missing")
	deck.Transform.SetPosition(matrix.Vec3{0, -.25, 0})
	deck.Transform.SetScale(matrix.Vec3{16, .5, 5})
	binding := func(value any) *entity_data_binding.EntityDataEntry {
		gen := codegen.GeneratedTypeFromValue(pod.QualifiedNameForLayout(value), value)
		b := new(entity_data_binding.EntityDataEntry)
		must(b.LoadSaved(gen, 1, nil, false))
		return b
	}
	deck.AddDataBinding(binding(navdata.NavigationSurface{}))
	deck.AddDataBinding(binding(navdata.NavigationSettings{}))
	deck.AddDataBinding(binding(navdata.NavigationProfile{}))
	wide := binding(navdata.NavigationProfile{})
	must(wide.TrySetFieldByName("Name", "wide"))
	must(wide.TrySetFieldByName("Radius", float32(.7)))
	v.Manager().AddEntity("Wide agent profile", matrix.Vec3Zero()).AddDataBinding(wide)
	gate := v.Manager().AddEntity("Gate", matrix.Vec3{0, .5, 0})
	gate.Transform.SetScale(matrix.Vec3{.4, 2, 7})
	block := binding(navdata.NavigationSilhouette{})
	gate.AddDataBinding(block)
	v.Manager().ClearSelection()
	click := func(at int, move func()) {
		host.RunAfterFrames(at, move)
		host.RunAfterFrames(at+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(at+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	control := func(at int, id string) {
		click(at, func() {
			doc := w.NavigationPanel.Document
			if id == "stageNavigation" {
				doc = w.Doc
			}
			el, ok := doc.GetElementById(id)
			check(ok && el.UI.IsActive(), "missing "+id)
			moveToPaintedCenter(host, el.UI)
		})
	}
	point := func(at int, offset float32) {
		click(at, func() {
			el, _ := w.Doc.GetElementById("stageToolbar")
			pos := el.UI.Entity().Transform.WorldPosition()
			width, height := float32(win.Width()), float32(win.Height())
			win.Mouse.SetPosition(width/2+float32(pos.X())+offset, height/2-40, width, height)
		})
	}
	control(20, "stageNavigation")
	control(42, "navRebuild")
	control(54, "navXRay")
	control(65, "navEdges")
	control(76, "navTab1")
	control(88, "navNodes")
	host.RunAfterFrames(98, func() {
		s := v.Navigation.State()
		check(s.Status == "ready" && s.Tiles > 0 && s.Options.XRay && !s.Options.Edges && s.Options.Nodes, "preview and toggle state")
		shot("planner")
	})
	control(100, "navTab0")
	control(110, "navProbe")
	point(122, -95)
	point(132, 95)
	host.RunAfterFrames(148, func() {
		check(v.Navigation.State().PathStatus == "blocked", "expected blocked path")
		shot("blocked")
		must(block.TrySetFieldByName("Disabled", true))
	})
	// Trigger the explicit incremental bake as well as exercising the
	// inspector invalidation, without assuming a particular display rate.
	control(152, "navBake")
	host.RunAfterFrames(189, func() {
		s := v.Navigation.State()
		check(s.PathStatus == "ready" && s.Distance > 0, "expected reachable destination after opening the gate")
		shot("ready")
	})
	control(192, "navClearProbe")
	control(202, "navProfile")
	click(212, func() {
		el, _ := w.NavigationPanel.Document.GetElementById("navProfile")
		sel := el.UI.ToSelect()
		check(sel.IsOpen(), "profile selector did not open")
		x, y, width, height := sel.OptionsPanel().Base().ScreenBounds()
		win.Mouse.SetPosition(x+width/2, y+height*.75, float32(win.Width()), float32(win.Height()))
	})
	control(222, "navTab2")
	control(232, "navContours")
	control(242, "navCompact")
	host.RunAfterFrames(252, func() {
		s := v.Navigation.State()
		check(s.Start == nil && s.Goal == nil && s.Options.Profile == "wide" && s.Options.Contours && s.Options.Compact, "profile and bake diagnostics")
		shot("baker")
	})
	control(254, "navMinimize")
	control(264, "navMinimize")
	control(274, "navClear")
	host.RunAfterFrames(284, func() {
		s := v.Navigation.State()
		check(s.Tiles == 0 && s.Start == nil && s.Goal == nil && !s.Options.Visible, "clear preview")
	})
	control(286, "navBake")
	control(318, "navClose")
	host.RunAfterFrames(330, func() {
		view := v.ViewportRenderView(editor_stage_view.StageViewportPerspective)
		check(!v.Navigation.State().Options.Visible && view.LayerMask()&rendering.RenderLayerEditorNavigation == 0, "overlay still present")
		w.Close()
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
