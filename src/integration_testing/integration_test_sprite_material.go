//go:build editor

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"time"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-material"] = testSpriteMaterial }

// Edit the live Studio controls, reopen twice, then use the restored graph on
// two different draw types. The tile samples the second half of an atlas.
func testSpriteMaterial(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) { ed.cleanup(); panic("sprite-material: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = ed.ProjectFileSystem()
	ed.Events().OnContentAdded.Add(func([]string) { db.SetProjectContentIndex(ed.Cache().List()) })
	w := new(studio.Workspace)
	must(w.Initialize(ed))
	w.Open()
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			fail("missing " + id)
		}
		return e
	}
	state, err := ms.FromPreset("sprite-wipe")
	must(err)
	must(w.Publish(state, "", "", "", studio.PreviewOptions{Origin: state, Mesh: "plane"}))
	verify := func(expected matrix.Float) {
		a, err := w.AutomationState()
		must(err)
		s := a["state"].(ms.State)
		p := ms.Parameter(&s.Doc, "progress")
		if p == nil || p.Default[0] != expected || len(s.Responses) != 1 || s.Responses[0].ID != "fade" {
			fail(fmt.Sprintf("lost progress=%v or fade response: %+v", expected, p))
		}
	}
	edit := func(from, to matrix.Float) {
		for _, row := range get("properties").Children {
			if len(row.Children) == 2 && row.Children[0].UI.IsType(ui.ElementTypeSlider) {
				slider := row.Children[0].UI.ToSlider()
				if slider.Value() == from {
					slider.SetValue(to)
					verify(to)
					return
				}
			}
		}
		fail("missing Progress slider")
	}
	must(os.MkdirAll(".cache", 0755))
	start := time.Now()
	var id string
	frame := 0
	var next func()
	next = func() {
		w.Update(1.0 / 60)
		frame++
		status := get("message").InnerLabel().Text()
		build := get("build").InnerLabel().Text()
		if time.Since(start) > 45*time.Second {
			fail(fmt.Sprintf("timeout %d %s %s", frame, status, build))
		}
		switch frame {
		case 8:
			if build != "Live" {
				frame--
				break
			}
			verify(.5)
			edit(.5, .75)
			get("save").UI.ExecuteEvent(ui.EventTypeClick)
		case 9, 17:
			if !strings.HasPrefix(status, "Saved ") {
				frame--
				break
			}
			saved := ed.Cache().ListByType("Material")
			if len(saved) != 1 || (id != "" && id != saved[0].Id()) {
				fail("expected a single stable asset")
			}
			id = saved[0].Id()
			if !w.OpenMaterial(id) {
				fail("source failed to open")
			}
			if frame == 9 {
				verify(.75)
			} else {
				verify(.5)
			}
		case 16:
			edit(.75, .5)
			get("save").UI.ExecuteEvent(ui.EventTypeClick)
		case 25:
			if build != "Live" {
				frame--
				break
			}
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, ".cache/sprite-material-studio.png"))
			w.Close()
			report, err := (&authoring.Document{Files: ed.ProjectFileSystem(), Cache: ed.Cache()}).ValidateProject(context.Background())
			must(err)
			if !report.Valid || report.Materials != 1 || report.EditableMaterials != 1 {
				fail(fmt.Sprintf("validation %+v", report))
			}
			db.SetProjectContentIndex(ed.Cache().List())
			cam := cameras.NewStandardCameraOrthographic(8, 4, 320, 160, matrix.Vec3{0, 0, 5})
			cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
			target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: "sprite-material", Width: 320, Height: 160, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm})
			must(err)
			_, err = host.RenderViews.Create(rendering.RenderViewOptions{Name: target.Name(), Target: target, Camera: cam, LayerMask: rendering.RenderLayerWorld, Clear: true})
			must(err)
			s := renderer.SpriteRendererEntityData{Texture: content_id.Texture(assets.TextureSquare), Material: content_id.Material(id), MaterialParameters: `{"tint":[1,0,0]}`, MaterialResponses: `{"fade":0.5}`, Opacity: 1, Tint: matrix.ColorWhite(), Size: matrix.Vec2{2, 2}, Parallax: matrix.Vec2{1, 1}}
			e := host.NewEntity()
			e.Transform.SetPosition(matrix.Vec3{-2, 0, 0})
			draw, err := s.Drawing(e, host, "left")
			must(err)
			host.Drawings.AddDrawing(draw)
			if v, _ := draw.ShaderData.(*rendering.PropertyDrawInstance).Property("opacity"); v != float32(.5) {
				fail(fmt.Sprintf("response opacity %v", v))
			}
			var b bytes.Buffer
			atlas := image.NewNRGBA(image.Rect(0, 0, 16, 8))
			for y := range 8 {
				for x := 8; x < 16; x++ {
					atlas.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
				}
			}
			must(png.Encode(&b, atlas))
			palette := visual2d.SpriteDocument{Texture: textures.EmbedBaked(b.Bytes()), PixelsPerUnit: 4,
				Regions: []visual2d.Region{{ID: "r", Frame: visual2d.Frame{Source: matrix.Vec4i{8, 0, 8, 8}, Size: matrix.Vec2i{8, 8}}}},
				Tiles:   []visual2d.Tile{{ID: "tile", Region: "r", Pivot: matrix.Vec2{4, 4}}}}
			g := grid.GridEntityData{CellSize: matrix.Vec2{2, 2}, Origin: matrix.Vec2{1, -1}}
			d := grid.LayerEntityData{Material: s.Material, MaterialParameters: `{"tint":[0,0,1],"$parts":{"tile":{"tint":[0,1,0]}}}`}
			tile, err := g.Preview(host, host.NewEntity(), d, palette, tilemap.Cells{{}: {Tile: "tile"}}, matrix.ColorWhite())
			must(err)
			host.Drawings.AddDrawing(tile)
			host.RunAfterFrames(8, func() {
				img := captureTemporalPane(host, target)
				must(writeScreenshotImage(img, ".cache/sprite-material.png"))
				a, b, c, d := img.RGBAAt(60, 80), img.RGBAAt(100, 80), img.RGBAAt(220, 80), img.RGBAAt(260, 80)
				if int(a.R)-int(a.G) < 50 || a.G != a.B || c.G < 180 || c.B > 55 || b.R >= a.R || d.G >= c.G {
					fail(fmt.Sprintf("expected half red and green wipes, got %v %v %v %v", a, b, c, d))
				}
				response, err := draw.ShaderData.(*rendering.PropertyDrawInstance).Response("fade")
				must(err)
				must(response.Set(0))
				host.RunAfterFrames(6, func() {
					next := captureTemporalPane(host, target)
					full := next.RGBAAt(60, 80)
					if full.R <= a.R || full.G > 30 || full.B > 30 || next.RGBAAt(220, 80) != c {
						fail(fmt.Sprintf("changing one fade affected the other material instance: %v", full))
					}
					must(draw.ShaderData.(*rendering.PropertyDrawInstance).SetFloat("progress", 0))
					must(tile.ShaderData.(*rendering.PropertyDrawInstance).SetFloat("progress", 1))
					host.RunAfterFrames(6, func() {
						ends := captureTemporalPane(host, target)
						for x := range 80 {
							if ends.RGBAAt(40+x, 80) != b || ends.RGBAAt(200+x, 80) != c {
								fail(fmt.Sprintf("wipe endpoint or atlas edge at pixel %d: %v %v", x, ends.RGBAAt(40+x, 80), ends.RGBAAt(200+x, 80)))
							}
						}
						fmt.Println("sprite-material passed: Progress 0.5 -> 0.75 -> 0.5, two Studio opens, 1/1 editable, sprite + atlas tile", a, b, c, d, full)
						ed.cleanup()
						os.Exit(0)
					})
				})
			})
			return
		}
		host.RunAfterFrames(1, next)
	}
	host.RunAfterFrames(1, next)
}
