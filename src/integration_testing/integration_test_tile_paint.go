//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["tile-paint"] = integrationTilePaint }

func integrationTilePaint(host *engine.Host) {
	root, op := os.Getenv("KAIJU_SCENE2D_PROJECT"), os.Getenv("KAIJU_SCENE2D_EDIT")
	platformer := (op == "collision" || op == "diagnostics") && filepath.Base(root) == "Platformer"
	if !filepath.IsAbs(root) || !platformer && filepath.Base(root) != "Tiles" {
		panic("use TestScene2D/Tiles")
	}
	var stage, shelf *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		switch filepath.Base(path) {
		case "stage_workspace.go.html":
			stage = d
		case "stage_workspace_content.go.html":
			shelf = d
		}
	}
	ed, studio, handler, cleanup, err := editor.IntegrationTileEditor(host, root)
	markup.InspectDocument = nil
	if err != nil {
		panic(err)
	}
	w, v := ed.StageWorkspace(), ed.StageView()
	check := func(ok bool, reason string) {
		if !ok {
			panic("tile paint: " + reason)
		}
	}
	el := w.TilePaintElement
	click := func(id string) {
		check(el(id).UI.IsActive(), "inactive "+id)
		el(id).UI.ExecuteEvent(ui.EventTypeClick)
	}
	move := func(x, y float32) {
		cam := v.Camera().Camera()
		size := v.ViewportSize()
		p, ok := matrix.Mat4ToScreenSpace(matrix.Vec3{x, y, 0}, cam.View(), cam.Projection(), matrix.Vec4{0, 0, size[0], size[1]})
		if cam.Projection()[matrix.Mat4x1y1] > 0 {
			p[1] = size[1] - p[1]
		}
		check(ok, "target behind camera")
		left, top, _, _ := v.ViewportRect()
		host.Window.Mouse.SetPosition(left+p.X(), top+p.Y(), float32(host.Window.Width()), float32(host.Window.Height()))
	}
	esp := func() { host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape) }
	host.RunAfterFrames(12, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
			defer cancel()
			run := func(code string) {
				raw, _ := json.Marshal(session.Args{"script": code})
				if _, err := handler(ctx, "execute", raw); err != nil {
					panic(fmt.Sprintf("%s: %v", code, err))
				}
			}
			step := func(f func()) {
				done := make(chan struct{})
				host.RunOnMainThread(func() { f(); host.RunAfterFrames(5, func() { close(done) }) })
				select {
				case <-ctx.Done():
					panic(ctx.Err())
				case <-done:
				}
			}
			verify := func(offset, count int) {
				run(fmt.Sprintf(`assert(kaiju.project.validate().valid)
 local s=kaiju.stage
 assert(s.tiles{id="Ground"}.count==231)
 local n=s.tiles{id="Flowers"}.count
 assert(n==%d,"flower count "..n)
 for x=-1,1 do
   local c=s.tile{id="Flowers",x=x,y=0}
   assert(c.center[1]==x+%d and c.center[2]==0,"center at "..c.center[1])
   if n>=11 then assert(c.occupied and c.cell.tile=="flower" and c.cell.rotation==90,"missing painted cell "..x)
   else assert(not c.occupied) end
 end`, count, offset))
			}
			selectEntity := func(name string) {
				m := v.Manager()
				m.ClearSelection()
				for _, e := range m.List() {
					if e.Name() == name {
						m.SelectEntity(e)
						return
					}
				}
				panic("missing entity " + name)
			}
			placeGrid := func(x string) {
				step(func() { selectEntity("Map") })
				step(func() {
					input := el("detailsPosX")
					check(input.UI.IsActive(), "grid position not editable")
					input.UI.ToInput().SetText(x)
				})
				run("kaiju.stage.current():save()")
			}
			mode2D := func() {
				button, _ := stage.GetElementById("dimensionToggle")
				if button.UI.ToButton().Label().Text() == "3D" {
					button.UI.ExecuteEvent(ui.EventTypeClick)
				}
			}
			switch op {
			case "diagnostics":
				check(platformer, "expected platformer fixture")
				step(mode2D)
				press := func(id string) {
					e, ok := stage.GetElementById(id)
					check(ok && e.UI.IsActive(), "missing "+id)
					e.UI.ExecuteEvent(ui.EventTypeClick)
				}
				step(func() { press("dimensionToggle") })
				step(func() { press("stageViewMode") })
				step(func() {
					row, ok := stage.GetElementById("viewMain-Diagnostic2D")
					check(ok && !row.UI.IsActive(), "2D diagnostics in the 3D menu")
					press("stageViewMode")
				})
				step(mode2D)
				step(func() { press("stageViewMode") })
				step(func() { press("viewMain-Diagnostic2D") })
				step(func() { press("view2D-collision") })
				run(`local r=kaiju.viewport.diagnostics_status()
				assert(r.mode=="collision" and r.outlines>=2 and r.edges>=8,"missing collision outlines")`)
				var detach func()
				step(func() {
					detach = host.Lights2D().Attach("test", false, func() (rendering.Light2D, bool) {
						return rendering.Light2D{Kind: "point", Position: matrix.Vec2{}, Height: 2, Radius: 5, Color: matrix.Vec3{.2, .8, 1}}, true
					})
					move(0, 0)
				})
				for _, mode := range []string{"order", "overdraw", "geometry", "atlas", "batches", "lights", "off"} {
					run(fmt.Sprintf(`kaiju.viewport.diagnostics{mode=%q}`, mode))
					step(func() {})
					run(fmt.Sprintf(`local r=kaiju.viewport.diagnostics_status()
					assert(r.mode==%q and r.batches>=3 and #r.rows==r.batches, "batches "..r.batches)
					assert(r.triangles>=86 and r.textures>=3 and r.coveredSamples>0 and r.peakCoverage>=2, "coverage "..r.peakCoverage.." triangles "..r.triangles.." textures "..r.textures)
					assert(r.lights[1].id=="test" and r.lights[1].color[3]>0,"missing light")
					assert(r.transparent>=3 and r.cursorBatches[1]>0,"missing alpha groups")
					`, mode))
					step(func() { takeScreenshotToFile(host, filepath.Join(root, "diagnostic-"+mode+".png")) })
				}
				step(detach)
				run(`assert(kaiju.project.validate().valid)`)
			case "collision":
				check(platformer, "expected platformer fixture")
				step(mode2D)
				step(func() { selectEntity("Ground") })
				setCollision := func(on bool) {
					for _, group := range el("boundEntityDataList").Children[1:] {
						for _, row := range group.Children[1].Children {
							if strings.EqualFold(strings.ReplaceAll(row.Children[0].InnerLabel().Text(), " ", ""), "CollisionOnly") {
								row.Children[2].Children[0].UI.ToCheckbox().SetChecked(on)
								return
							}
						}
					}
					panic("missing Collision Only")
				}
				verifyMap := func(hidden bool, cells, edges int) {
					step(func() {
						layer := v.Manager().Selection()[0]
						c := data_binding_renderer.TileCollider(layer)
						check(c != nil, "missing collision preview")
						s := c.Stats()
						check(s.Cells == cells && s.Edges == edges && s.CollisionOnly == hidden, fmt.Sprintf("unexpected collision preview %+v", s))
						check((data_binding_renderer.TileStats(layer).Batches == 0) == hidden, "collision layer drawings")
					})
					run(`assert(kaiju.project.validate().valid)`)
				}
				verifyMap(false, 42, 4)
				step(func() { setCollision(true) })
				verifyMap(true, 42, 4)
				step(func() { click("paintTiles") })
				step(func() {
					for _, e := range el("tileChoices").Children[1:] {
						if e.Attribute("data-tile") == "stone" {
							e.UI.ExecuteEvent(ui.EventTypeClick)
						}
					}
					move(-1, 0)
				})
				step(func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
				step(func() { check(v.ToolStrokeActive(), "collision stroke did not begin"); move(1, 0) })
				step(func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
				verifyMap(true, 45, 8)
				step(func() { takeScreenshotToFile(host, filepath.Join(root, "collision.png")); ed.History().Undo() })
				verifyMap(true, 42, 4)
				step(func() { ed.History().Redo() })
				verifyMap(true, 45, 8)
				step(func() { ed.History().Undo() })
				step(esp)
				verifyMap(true, 42, 4)
				run("kaiju.viewport.camera{width=640,height=360}")
				image, err := handler(ctx, "capture", []byte(`{"target":"camera_preview","settle":5}`))
				if err != nil {
					panic(err)
				}
				if err := os.WriteFile(filepath.Join(root, "collision-only.png"), image.PNG, 0600); err != nil {
					panic(err)
				}
				step(func() { setCollision(false) })
				verifyMap(false, 42, 4)
			case "edit":
				verify(0, 8)
				var search *ui.Input
				step(mode2D)
				step(func() {
					for _, e := range shelf.GetElementsByTagName("input") {
						if e.Attribute("onchange") == "inputFilter" {
							search = e.UI.ToInput()
						}
					}
					search.SetText("Terrain")
					selectEntity("Flowers")
				})
				step(func() { check(!el("tilePalette").UI.IsActive(), "palette before paint"); click("paintTiles") })
				var view matrix.Mat4
				step(func() {
					check(el("tilePalette").UI.IsActive(), el("tileHint").InnerLabel().Text())
					for _, e := range el("tileChoices").Children[1:] {
						if e.Attribute("data-tile") == "flower" {
							e.UI.ExecuteEvent(ui.EventTypeClick)
						}
					}
					click("tileRotate")
					view = v.Camera().Camera().View()
					click("tileEdit")
				})
				step(func() {
					field, ok := studio.Doc.GetElementById("tileName")
					check(ok && field.UI.ToInput().Text() == "Flower", "wrong tile in Sprite Studio")
					r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
					check(r.OK, r.Message)
				})
				step(func() {
					check(view == v.Camera().Camera().View() && el("tilePalette").UI.IsActive(), "painting context lost")
					check(len(v.Manager().Selection()) == 1 && v.Manager().Selection()[0].Name() == "Flowers", "lost layer")
					move(-1, 0)
				})
				step(func() {
					takeScreenshotToFile(host, filepath.Join(root, "painting.png"))
					host.Window.Mouse.SetDown(hid.MouseButtonLeft)
				})
				step(func() { check(v.ToolStrokeActive(), "stroke did not begin"); move(1, 0) })
				step(func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
				verify(0, 11)
				step(func() { ed.History().Undo() })
				verify(0, 8)
				step(func() { ed.History().Redo() })
				verify(0, 11)
				gesture := func(tool string, x0, y0, x1, y1 float32) {
					step(func() {
						click("tile" + tool)
						check(el("tile"+tool).HasClass("active"), "failed to select "+tool+": "+el("tileStatus").InnerLabel().Text())
						move(x0, y0)
					})
					step(func() { move(x0, y0); host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
					step(func() {
						check(tool == "Pick" || tool == "Connected" || v.ToolStrokeActive(), "no active "+tool+" gesture")
						move(x1, y1)
					})
					step(func() { move(x1, y1); host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
					step(func() { check(!v.ToolStrokeActive(), "uncommitted "+tool+" gesture") })
				}
				checkAdvancedTileBrushes(ctx, handler, ed, host, root, run, step, gesture, click)
				verify(0, 11)
				// After six writes and one cancelled drag, six undos must
				// restore the intended three flowers.
				gesture("Pick", -1, 0, -1, 0)
				step(func() {
					check(el("tileBrush").HasClass("active"), "picker did not return to brush")
					click("tileFlipX")
					click("tileFlipY")
				})
				gesture("Rectangle", 2, 2, 1, 1)
				verify(0, 15)
				run(`local c=kaiju.stage.tile{id="Flowers",x=2,y=1}.cell
 assert(c.tile=="flower" and c.rotation==90 and c.flipX and c.flipY,"picked stamp orientation")`)
				gesture("Select", 1, 1, 2, 2)
				step(func() { click("tileCopy") })
				gesture("Paste", -2, 1, -2, 1)
				verify(0, 19)
				gesture("Duplicate", -2, -2, -2, -2)
				verify(0, 23)
				gesture("Move", 1, -2, 1, -2)
				verify(0, 23)
				run(`assert(not kaiju.stage.tile{id="Flowers",x=1,y=1}.occupied)
 assert(kaiju.stage.tile{id="Flowers",x=2,y=-2}.cell.tile=="flower")`)
				gesture("Erase", 1, -1, 2, -1)
				verify(0, 21)
				step(func() { el("tileChoices").Children[1].UI.ExecuteEvent(ui.EventTypeClick) })
				gesture("Fill", 1, -1, 1, -1)
				verify(0, 23)
				run(`for x=1,2 do
   assert(kaiju.stage.tile{id="Flowers",x=x,y=-1}.cell.tile=="grass")
   assert(kaiju.stage.tile{id="Flowers",x=x,y=-2}.cell.tile=="flower")
 end`)
				step(func() { click("tileErase"); move(-1, 0) })
				step(func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
				step(func() { check(v.ToolStrokeActive(), "cancel test needs a stroke"); move(1, 0) })
				step(esp)
				step(func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
				verify(0, 23)
				for range 6 {
					step(func() { ed.History().Undo() })
				}
				verify(0, 11)
				step(func() {
					check(!el("tilePalette").UI.IsActive(), "Escape left palette active")
					check(search.Text() == "Terrain", "lost shelf filter")
				})
				placeGrid("1")
				verify(1, 11)
			case "restore":
				verify(1, 11)
				placeGrid("0")
				verify(0, 11)
			case "check":
				verify(0, 11)
			default:
				panic(op)
			}
			run("kaiju.viewport.camera{width=640,height=360}")
			result, err := handler(ctx, "capture", []byte(`{"target":"camera_preview","settle":5}`))
			if err != nil {
				panic(err)
			}
			if err = os.WriteFile(filepath.Join(root, "preview.png"), result.PNG, 0600); err != nil {
				panic(err)
			}
			host.RunOnMainThread(func() { cleanup(); os.Exit(0) })
		}()
	})
}
