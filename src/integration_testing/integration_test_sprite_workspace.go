//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_action"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

func init() { tests["sprite-workspace"] = testSpriteWorkspace }

// Exercise the real template, its native controls, and the persisted source.
// Every reopen goes through the same Content ID + stable region as Details.
func testSpriteWorkspace(host *engine.Host) {
	root := automationEditorFixture()
	var details *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = d
		}
	}
	ed, w, closeEditor, err := editor.IntegrationSpriteEditor(host, root)
	markup.InspectDocument = nil
	if err != nil {
		panic(err)
	}
	cleanup := func() { closeEditor(); _ = os.RemoveAll(root) }
	must := func(err error) {
		if err != nil {
			cleanup()
			panic(err)
		}
	}
	check := func(ok bool, msg string) {
		if !ok {
			must(fmt.Errorf("Sprite Studio: %s", msg))
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content", 0755))
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	// Two opaque test regions separated by transparent margins.
	for i, c := range []color.NRGBA{{208, 75, 57, 255}, {41, 159, 198, 255}} {
		x := 32 * i
		draw.Draw(img, image.Rect(x+4, 6, x+28, 26), image.NewUniform(c), image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(x+7, 9, x+25, 12), image.NewUniform(color.White), image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	must(png.Encode(&b, img))
	must(fs.WriteFile("Content/Pair.png", b.Bytes(), 0644))
	must(ed.Cache().Build(fs))
	texture, err := ed.Cache().Resolve("Content/Pair.png")
	must(err)
	open := editor_action.Request{ID: editor.ActionEditorOpenRelatedAsset, Params: map[string]string{"asset": texture.Id(), "workspace": "sprite"}}
	back := func() {
		result := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
		check(result.OK, result.Message)
	}
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		check(ok, "missing "+id)
		return e
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	pivot := func() string { return el("pivotX").UI.ToInput().Text() }
	submit := func(value string) {
		el("pivotX").UI.ToInput().SetTextWithoutEvent(value)
		el("pivotX").UI.ExecuteEvent(ui.EventTypeSubmit)
	}
	var sprite db.CachedContent
	var key string
	man := ed.StageView().Manager()
	reopen := func(want string) {
		check(man.HasSelection(), "asset visit lost Stage selection")
		var field *document.Element
		for _, candidate := range details.GetElementsByClass("dataContentId") {
			if candidate.Attribute("data-asset") == sprite.Id() {
				field = candidate
				break
			}
		}
		check(field != nil && field.Attribute("data-region") == key, "Sprite field lost the region")
		field.UI.ExecuteEvent(ui.EventTypeRightClick)
		check(w.Doc.IsActive() && el("x").UI.ToInput().Text() == "32", "Details did not open the second region")
		check(pivot() == want, fmt.Sprintf("reopened pivot %s, want %s", pivot(), want))
	}
	host.RunAfterFrames(3, func() {
		result := ed.Actions().Run(open)
		check(result.OK, result.Message)
		click("sheet")
		check(el("review").UI.IsActive(), "missing grid preview")
		click("apply")
		check(pivot() == "16", "expected two 32px regions")
		click("save")
		sprite, err = ed.Cache().Resolve("Content/Pair.sprite")
		must(err)
		raw, err := fs.ReadFile(sprite.Path)
		must(err)
		d, err := visual2d.DecodeSprite(raw, sprite.Id())
		must(err)
		check(len(d.Regions) == 2, "grid count")
		key = d.Regions[1].ID
	})
	// Let the UI manager suspend and resume between workspace visits.
	host.RunAfterFrames(5, func() {
		back()
		e := man.AddEntity("Sheet", matrix.Vec3Zero())
		binding := entity_data_binding.ToDataBinding("Sprite Renderer", &renderer.SpriteRendererEntityData{Sprite: content_id.Sprite(sprite.Id()), Region: key, Opacity: 1, Tint: matrix.ColorWhite()})
		e.AddDataBinding(&binding)
		man.SelectEntity(e)
	})
	host.RunAfterFrames(8, func() {
		reopen("16")
		submit("7")
		check(w.EditingSprite(sprite.Id()), "edited pivot did not mark dirty")
		click("undo")
		check(pivot() == "16", "undo")
		click("redo")
		check(pivot() == "7", "redo")
		back()
		check(!ed.Actions().Run(open).OK, "replaced unsaved edits")
	})
	host.RunAfterFrames(11, func() {
		reopen("7")
		click("save")
		back()
	})
	host.RunAfterFrames(14, func() {
		reopen("7")
		submit("16")
		click("save")
		back()
	})
	host.RunAfterFrames(18, func() { reopen("16") })
	host.RunAfterFrames(25, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(capture, "integration_test_sprite_workspace.png"))
		area := elementBoundsRectangle(host, capture.Bounds(), el("canvas").UI)
		red, blue := 0, 0
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				c := capture.RGBAAt(x, y)
				if c.R > 150 && c.B < 90 {
					red++
				}
				if c.B > 150 && c.R < 90 {
					blue++
				}
			}
		}
		check(red > 100 && blue > 100, fmt.Sprintf("missing source pixels in %v (red %d blue %d)", area, red, blue))
		back()
		cleanup()
		fmt.Println("sprite-workspace passed: two regions, second pivot 16 -> 7 -> 16, undo/redo, save and reopen")
		os.Exit(0)
	})
}
