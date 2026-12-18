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
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["world-tiles"] = integrationWorldTiles }

func integrationWorldTiles(host *engine.Host) {
	root, op := os.Getenv("KAIJU_SCENE2D_PROJECT"), os.Getenv("KAIJU_SCENE2D_EDIT")
	layout := strings.ToLower(filepath.Base(root))
	if !filepath.IsAbs(root) || (layout != "orthogonal" && layout != "isometric" && layout != "hexagonal") {
		panic("use TestScene2D for the world fixtures")
	}
	var stage *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "stage_workspace.go.html" {
			stage = doc
		}
	}
	ed, _, handler, cleanup, err := editor.IntegrationTileEditor(host, root)
	markup.InspectDocument = nil
	if err != nil {
		panic(err)
	}
	el := ed.StageWorkspace().TilePaintElement
	click := func(id string) {
		e := el(id)
		if !e.UI.IsActive() {
			panic("inactive " + id)
		}
		e.UI.ExecuteEvent(ui.EventTypeClick)
	}
	v := ed.StageView()
	x, y := 1, 0
	if layout == "isometric" {
		x, y = 2, 1
	}
	move := func() {
		cam := v.Camera().Camera()
		size := v.ViewportSize()
		p, ok := matrix.Mat4ToScreenSpace(matrix.Vec3{matrix.Float(x), 0, 0}, cam.View(), cam.Projection(), matrix.Vec4{0, 0, size[0], size[1]})
		if !ok {
			panic("offscreen target")
		}
		if cam.Projection()[matrix.Mat4x1y1] > 0 {
			p[1] = size[1] - p[1]
		}
		left, top, _, _ := v.ViewportRect()
		host.Window.Mouse.SetPosition(left+p[0], top+p[1], float32(host.Window.Width()), float32(host.Window.Height()))
	}
	host.RunAfterFrames(12, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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
				case <-done:
				case <-ctx.Done():
					panic(ctx.Err())
				}
			}
			check := func(shore, edited bool) {
				run(fmt.Sprintf(`assert(kaiju.project.validate().valid)
 local m=kaiju.stage
 local l=m.tiles{id="Marsh"}
 assert(l.projection==%q and l.stream)
 assert((m.tile{id="Marsh",x=0,y=0}.cell.tile=="shore")==%t,"missing shore transition")
 assert(m.tile{id="Marsh",x=256,y=0}.navigation.blocked==%t,"offscreen mismatch")
 local seen={}
 for x=-4,0 do
   for y=-3,0 do
     local c=m.tile{id="Marsh",x=x,y=y}
     if c.occupied then seen[c.cell.tile]=true end
   end
 end
 assert(seen.grass and seen.herbs,"missing weighted variants")
 local b={id="Marsh",tool="terrain",path={{x=-4,y=0},{x=-1,y=0}},tile="grass",seed=71}
 assert(m.preview_tiles(b).changed==0,"seed drift")`, layout, shore, edited))
			}
			switch op {
			case "edit":
				check(false, false)
				step(func() {
					button, _ := stage.GetElementById("dimensionToggle")
					if button.UI.ToButton().Label().Text() == "3D" {
						button.UI.ExecuteEvent(ui.EventTypeClick)
					}
				})
				step(func() {
					m := v.Manager()
					for _, e := range m.List() {
						if e.Name() == "Marsh" {
							m.SelectEntity(e)
						}
					}
				})
				step(func() { click("paintTiles") })
				step(func() {
					click("tileSettings")
					el("tileSeed").UI.ToInput().SetTextWithoutEvent("71")
					click("tileCloseSettings")
					for _, e := range el("tileChoices").Children[1:] {
						if e.Attribute("data-tile") == "pond" {
							e.UI.ExecuteEvent(ui.EventTypeClick)
						}
					}
					click("tileMore")
				})
				step(func() {
					click("tileChunks")
					click("tileSolo")
					click("tileTerrain")
					if !el("tileChunks").HasClass("active") || !el("tileSolo").HasClass("active") {
						panic("missing active streaming controls")
					}
					move()
				})
				step(func() { move(); host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
				step(func() {
					if !v.ToolStrokeActive() {
						panic("no terrain gesture")
					}
					move()
					host.Window.Mouse.SetUp(hid.MouseButtonLeft)
				})
				check(true, false)
				step(func() { ed.History().Undo() })
				check(false, false)
				step(func() { ed.History().Redo() })
				check(true, false)
				step(func() {
					move()
					takeScreenshotToFile(host, filepath.Join(root, "terrain.png"))
					host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
				})
				step(func() {
					if el("tilePalette").UI.IsActive() {
						panic("palette left active")
					}
				})
				run(`kaiju.stage.paint_tiles{id="Marsh",tool="terrain",x=256,y=0,tile="pond",seed=71}
 kaiju.stage.current():save()`)
				check(true, true)
			case "restore":
				check(true, true)
				run(`kaiju.stage.paint_tiles{id="Marsh",tool="terrain",x=256,y=0,tile="grass",seed=71}
 kaiju.stage.current():save()`)
				check(true, false)
			case "check":
				check(true, false)
			default:
				panic(op)
			}
			run(fmt.Sprintf(`assert(kaiju.stage.tile{id="Marsh",x=1,y=%d}.navigation.blocked)`, y))
			run("kaiju.viewport.camera{width=640,height=360}")
			result, err := handler(ctx, "capture", []byte(`{"target":"camera_preview","settle":6}`))
			if err != nil {
				panic(err)
			}
			if err = os.WriteFile(filepath.Join(root, op+"-preview.png"), result.PNG, 0600); err != nil {
				panic(err)
			}
			host.RunOnMainThread(func() { cleanup(); os.Exit(0) })
		}()
	})
}
