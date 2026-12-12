//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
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
	must(ed.stage.Initialize(ed))
	ed.stage.Open()
	host.Updater.AddUpdate(ed.stage.Update)
	cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
	cam.SetLookAt(matrix.NewVec3(0, 5, 0))
	cam.SetYawPitchZoom(0, 0, 14)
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
	entity := engine.NewEntity(host.WorkGroup())
	entity.OnDestroy.Add(func() { sd.Destroy() })
	host.Drawings.AddDrawing(rendering.Drawing{
		Material: mat.CreateInstance([]*rendering.Texture{tex}), Mesh: mesh,
		ShaderData: sd, Transform: &entity.Transform, ViewCuller: &host.Cameras.Primary,
	})
	var menu *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "context_menu.go.html" {
			menu = doc
		}
	}
	win := host.Window
	click := func(frame int, position func()) {
		host.RunAfterFrames(frame, position)
		host.RunAfterFrames(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	choose := func(frame int, name string) {
		click(frame, func() {
			menu = nil
			w, h, scale := float32(win.Width()), float32(win.Height()), host.UIScale()
			// Top right of the stage pane between the two side panels.
			y := 43 * scale
			if w*.64 < 380*scale {
				y += 24 * scale
			}
			win.Mouse.SetPosition(w*.82-89*scale, y, w, h)
		})
		click(frame+9, func() {
			if menu != nil {
				for _, option := range menu.GetElementsByClass("contextOption") {
					if option.InnerLabel().Text() == name {
						moveToPaintedCenter(host, option.UI)
						return
					}
				}
			}
			fail("missing menu option " + name)
		})
	}
	choose(14, rendering.GeometryClusters.String())
	choose(33, "Show statistics")
	choose(52, "Freeze selection")
	host.RunAfterFrames(75, func() {
		view := ed.StageView().ViewportRenderView(editor_stage_view.StageViewportPerspective)
		if view == nil || view.GeometryView() != rendering.GeometryClusters || !view.GeometryFrozen() {
			fail("menu did not apply to perspective view")
		}
		stats := view.GeometryStats()
		if stats.SourceTriangles < len(indices)/3 || stats.Clusters == 0 || stats.Triangles == 0 {
			fail(fmt.Sprintf("missing geometry statistics: %+v", stats))
		}
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_stage_virtualized_geometry.png"))
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if countSaturatedPixels(img, image.Rect(w/4, h/5, 3*w/4, 3*h/5)) < 500 {
			fail("no colored patches in stage view")
		}
		ed.stage.ToggleViewportSplitFocus()
	})
	host.RunAfterFrames(85, func() {
		top := ed.StageView().ViewportRenderView(editor_stage_view.StageViewportTop)
		if top == nil || top.GeometryView() != rendering.GeometryShaded || top.GeometryFrozen() {
			fail("visualization leaked across split views")
		}
		ed.cleanup()
		fmt.Println("stage-virtualized-geometry passed")
		os.Exit(0)
	})
}
