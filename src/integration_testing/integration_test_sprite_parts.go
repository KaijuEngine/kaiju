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
	"weak"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
)

func init() { tests["sprite-parts"] = integrationSpriteParts }

// Read a world-only target while the live Stage Details inspector changes a
// composition. The second object uses the same source as a hollow framed panel.
func integrationSpriteParts(host *engine.Host) {
	root := automationEditorFixture()
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	var details *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = d
		}
	}
	ed, _, cleanup, err := editor.IntegrationSpriteEditor(host, root)
	markup.InspectDocument = nil
	must(err)
	fs, cache := ed.ProjectFileSystem(), ed.Cache()
	texture := func(path string, n int, fill color.NRGBA) {
		img := image.NewNRGBA(image.Rect(0, 0, n, n))
		draw.Draw(img, img.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
		if n == 16 {
			// A contrasting center makes bilinear bleed into a patch easy to detect.
			draw.Draw(img, img.Bounds().Inset(4), image.NewUniform(color.NRGBA{0, 0, 255, 255}), image.Point{}, draw.Src)
		}
		var b bytes.Buffer
		must(png.Encode(&b, img))
		must(fs.WriteFile(path, b.Bytes(), 0644))
	}
	texture("Content/Base.png", 16, color.NRGBA{255, 0, 0, 255})
	texture("Content/Badge.png", 8, color.NRGBA{0, 255, 0, 255})
	must(cache.Build(fs))
	badge, err := cache.Resolve("Content/Badge.png")
	must(err)
	src, err := authoring.NewSprite(fs, cache, "Content/Base.png", "Content/Parts.sprite")
	must(err)
	doc := src.Document()
	doc.PixelsPerUnit = 8
	doc.Regions[0].Borders = &visual2d.Borders{Insets: [4]matrix.Float{4, 4, 4, 4}, X: "mirror"}
	doc.Layers = []visual2d.SpriteLayer{
		{ID: "badge", Name: "Badge", Texture: badge.Id(), Offset: matrix.Vec2{8, 8}, Pivot: matrix.Vec2{4, 4}, Tint: matrix.ColorWhite(), Opacity: 1, Order: 1},
		{ID: "coat", Name: "Coat", Region: doc.Regions[0].ID, Offset: matrix.Vec2{8, 8}, Pivot: matrix.Vec2{8, 8}, Tint: matrix.ColorWhite(), Opacity: 1, Visible: true},
	}
	doc.Variations = []visual2d.Variation{{ID: "formal", Name: "Formal", Layers: []string{"coat", "badge"}}}
	must(src.Edit(doc))
	must(src.Save())
	host.AssetDatabase().(*editor_embedded_content.EditorContent).SetProjectContentIndex(cache.List())
	cam := cameras.NewStandardCameraOrthographic(8, 4, 320, 160, matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: "sprite-parts", Width: 320, Height: 160, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm})
	must(err)
	_, err = host.RenderViews.Create(rendering.RenderViewOptions{Name: target.Name(), Target: target, Camera: cam, LayerMask: rendering.RenderLayerWorld, Clear: true})
	must(err)
	m := ed.StageView().Manager()
	add := func(name string, x matrix.Float, d *renderer.SpriteRendererEntityData) *editor_stage_manager.StageEntity {
		e := m.AddEntity(name, matrix.Vec3{x, 0, 0})
		b := entity_data_binding.ToDataBinding("Sprite Renderer", d)
		b.Gen.RegisterKey = renderer.BindingKey()
		e.AddDataBinding(&b)
		data_binding_renderer.Attached(&b, weak.Make(host), m, e)
		return e
	}
	settings := renderer.SpriteRendererEntityData{Sprite: content_id.Sprite(doc.ContentID), Opacity: 1, Tint: matrix.ColorWhite(), Parallax: matrix.Vec2{1, 1}}
	panel := settings
	panel.Size = matrix.Vec2{3, 2}
	panel.DrawMode = renderer.DrawModeNineSlice
	panel.Region = doc.Regions[0].ID
	frame := add("Frame", 2, &panel)
	character := add("Character", -2, &settings)
	m.SelectEntity(character)
	selectField := func(name string) *ui.Select {
		list, _ := details.GetElementById("boundEntityDataList")
		for _, row := range list.Children[1].Children[1].Children {
			if row.Children[0].InnerLabel().Text() == name {
				return row.Children[7].Children[0].UI.ToSelect()
			}
		}
		panic("missing " + name)
	}
	check := func(badge, coat bool) {
		img := captureTemporalPane(host, target)
		red := func(x int) bool { c := img.RGBAAt(x, 80); return c.R > 155 && c.G < 60 }
		center := img.RGBAAt(80, 80)
		if (center.G > 155 && center.R < 60) != badge || red(48) != coat || !red(190) || red(240) {
			panic(fmt.Sprintf("bad composition badge=%t coat=%t: center %v edge %v frame %v hole %v", badge, coat, center, img.RGBAAt(48, 80), img.RGBAAt(190, 80), img.RGBAAt(240, 80)))
		}
		if data_binding_renderer.SpriteHit(frame, matrix.Vec2{.5, .5}, nil) || !data_binding_renderer.SpriteHit(frame, matrix.Vec2{.05, .5}, nil) {
			panic("border picking disagrees with render")
		}
		if c := img.RGBAAt(199, 80); !red(199) || c.B > 10 {
			panic(fmt.Sprintf("neighboring center strip bled into border: %v", c))
		}
	}
	host.RunAfterFrames(10, func() {
		check(false, true)
		selectField("Variation").PickOptionByLabel("Formal")
		if settings.Variation != "formal" {
			panic("variation name stored instead of stable ID")
		}
	})
	host.RunAfterFrames(16, func() {
		check(true, true)
		selectField("Layer").PickOptionByLabel("Badge")
		if settings.Layer != "badge" {
			panic("layer selector did not store stable ID")
		}
	})
	host.RunAfterFrames(22, func() {
		check(true, false)
		// Reload a renamed layer and variation while both choices are live.
		doc.Layers[0].Name = "Pin"
		doc.Variations[0].Name = "Dress"
		must(src.Edit(doc))
		must(src.Save())
		ed.Events().OnContentChangesSaved.Execute(doc.ContentID)
		if selectField("Layer").Name() != "Pin" || selectField("Variation").Name() != "Dress" ||
			settings.Layer != "badge" || settings.Variation != "formal" {
			panic("lost stable layer choice after source refresh")
		}
	})
	host.RunAfterFrames(25, func() {
		check(true, false)
		ed.History().Undo()
	})
	host.RunAfterFrames(28, func() {
		check(true, true)
		selectField("Region").PickOptionByLabel(doc.Regions[0].Name)
		if settings.Region != doc.Regions[0].ID || settings.Variation != "" {
			panic("selecting a region should clear the variation")
		}
	})
	host.RunAfterFrames(34, func() {
		check(false, true)
		ed.History().Undo()
	})
	host.RunAfterFrames(40, func() {
		check(true, true)
		selectField("Variation").PickOptionByLabel("Default visibility")
	})
	host.RunAfterFrames(46, func() {
		check(false, true)
		cleanup()
		os.RemoveAll(root)
		fmt.Println("sprite-parts passed")
		os.Exit(0)
	})
}
