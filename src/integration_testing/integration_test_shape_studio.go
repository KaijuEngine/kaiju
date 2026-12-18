//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"weak"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen/entity_data_binding"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["shape-studio"] = integrationShapeStudio }

func integrationShapeStudio(host *engine.Host) {
	root := automationEditorFixture()
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	var details, stage *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = d
		} else if filepath.Base(path) == "stage_workspace.go.html" {
			stage = d
		}
	}
	ed, _, cleanup, err := editor.IntegrationSpriteEditor(host, root)
	markup.InspectDocument = nil
	must(err)
	fs, cache := ed.ProjectFileSystem(), ed.Cache()

	check := func(ok bool, msg string) {
		if !ok {
			panic("shape-studio: " + msg)
		}
	}

	const path = "Content/Badge.png"
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	// An illustrated badge with transparent corners and a narrow inset.
	for i, c := range []color.NRGBA{{31, 56, 88, 255}, {250, 182, 91, 255}, {38, 133, 158, 255}} {
		inset := i * 3
		for y := 6 + inset; y < 58-inset; y++ {
			x := 6 + inset + max(0, y-36)/2
			draw.Draw(img, image.Rect(x, y, 64-x, y+1), image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
	for y := 19; y < 43; y++ {
		dx := 12 - matrix.Abs(31-y)
		draw.Draw(img, image.Rect(32-dx, y, 32+dx, y+1), image.NewUniform(color.NRGBA{255, 232, 150, 255}), image.Point{}, draw.Src)
	}
	var bytes bytes.Buffer
	must(png.Encode(&bytes, img))
	must(fs.WriteFile(path, bytes.Bytes(), 0644))
	must(cache.Build(fs))
	cc, err := cache.Resolve(path)
	must(err)
	host.AssetDatabase().(*editor_embedded_content.EditorContent).SetProjectContentIndex(cache.List())
	v := ed.StageView()
	m := v.Manager()
	el := func(id string) *document.Element {
		item, ok := details.GetElementById(id)
		check(ok, "missing "+id)
		return item
	}
	click := func(id string) {
		check(el(id).UI.IsActive(), "inactive "+id)
		el(id).UI.ExecuteEvent(ui.EventTypeClick)
	}
	binding := func() *entity_data_binding.EntityDataEntry {
		return m.List()[0].DataBindingsByKey(shape.BindingKey())[0]
	}
	move := func(x, y float32) {
		cam := v.Camera().Camera()
		size := v.ViewportSize()
		p, ok := matrix.Mat4ToScreenSpace(matrix.Vec3{x, y, 0}, cam.View(), cam.Projection(), matrix.Vec4{0, 0, size[0], size[1]})
		check(ok, "point behind camera")
		if cam.Projection()[matrix.Mat4x1y1] > 0 {
			p[1] = size[1] - p[1]
		}
		left, top, _, _ := v.ViewportRect()
		host.Window.Mouse.SetPosition(left+p[0], top+p[1], float32(host.Window.Width()), float32(host.Window.Height()))
	}
	reopen := func() {
		v.StopInteractiveTool()
		m.ClearSelection()
		must(m.SaveStage(cache, fs))
		must(m.LoadStage(m.StageId(), host, cache, ed.Project()))
		ed.History().Clear()
		for _, e := range m.List() {
			for _, b := range e.DataBindings() {
				data_binding_renderer.Attached(b, weak.Make(host), m, e)
			}
			m.SelectEntity(e)
		}
	}
	host.RunAfterFrames(6, func() {
		toggle, _ := stage.GetElementById("dimensionToggle")
		if toggle.UI.ToButton().Label().Text() == "3D" {
			toggle.UI.ExecuteEvent(ui.EventTypeClick)
		}
		e := m.AddEntity("Badge", matrix.Vec3{})
		sprite := renderer.SpriteRendererEntityData{Texture: content_id.Texture(cc.Id()), Size: matrix.Vec2{4, 4}, Parallax: matrix.Vec2{1, 1}, Tint: matrix.ColorWhite(), Opacity: 1}
		b := entity_data_binding.ToDataBinding("Sprite Renderer", &sprite)
		b.Gen.RegisterKey = renderer.BindingKey()
		e.AddDataBinding(&b)
		data_binding_renderer.Attached(&b, weak.Make(host), m, e)
		settings := shape.ShapeEntityData{Kind: "rectangle", Size: matrix.Vec2{2, 2}, Priority: 4}
		area := entity_data_binding.ToDataBinding("Shape 2D", &settings)
		area.Gen.RegisterKey = shape.BindingKey()
		e.AddDataBinding(&area)
		m.SelectEntity(e)
	})
	var original, moved string
	host.RunAfterFrames(11, func() { click("editShape") })
	host.RunAfterFrames(15, func() {
		check(v.InteractiveToolLabel() == "Shape", "launch")
		click("shapeTrace")
		original, _ = binding().FieldValueByName("Points").(string)
		check(binding().FieldValueByName("Kind") == "polygon" && len(original) > 8, "trace "+el("shapeHint").InnerLabel().Text())
		move(0, 0)
	})
	center := func() matrix.Vec2 { return binding().FieldValueByName("Center").(matrix.Vec2) }
	host.RunAfterFrames(21, func() {
		cap, err := captureScreenshotImage(host)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(cap, ".cache/shape-studio.png"))
		move(0, 0)
		host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(24, func() { check(v.ToolStrokeActive(), "drag did not start"); move(.6, .3) })
	host.RunAfterFrames(28, func() { move(.6, .3); host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(32, func() {
		check(!v.ToolStrokeActive() && center().Distance(matrix.Vec2{.6, .3}) < .08, fmt.Sprintf("center drag %v", center()))
		ed.History().Undo()
		check(center() == (matrix.Vec2{}), "undo center")
		ed.History().Redo()
		check(center()[0] > .5, "redo center")
		moved = fmt.Sprint(center())
		must(m.SetStageId("Hotspots", cache))
		reopen()
	})
	host.RunAfterFrames(38, func() {
		check(fmt.Sprint(center()) == moved && binding().FieldValueByName("Points") == original, "lost edited contour")
		click("editShape")
		click("shapeTrace")
		check(center() == (matrix.Vec2{}), "restore shape")
		reopen()
	})
	host.RunAfterFrames(44, func() {
		check(center() == (matrix.Vec2{}) && binding().FieldValueByName("Points") == original && binding().FieldValueByName("Priority") == int32(4), "lost restored fields")
		d, err := authoring.Open(root, m.StageId())
		must(err)
		report, err := d.ValidateProject(context.Background())
		must(err)
		check(report.Valid && report.Materials == 0 && report.Components == 2, fmt.Sprintf("validation %+v", report))
		d.Close()
		cleanup()
		_ = os.RemoveAll(root)
		fmt.Println("shape-studio passed, traced an illustrated sprite, live handle drag, undo, redo, Stage save, reopen and restore. 0/0 project materials")
		os.Exit(0)
	})
}
