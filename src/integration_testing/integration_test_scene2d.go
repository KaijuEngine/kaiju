//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func init() { tests["scene2d"] = integrationScene2D }

// Drive the same expansion, drag and drop callbacks that the shelf uses.
// These two extra entities stay in memory, outside the saved camera fixture.
func dropSceneSprites(host *engine.Host, shelf *document.Document) string {
	var parent, image, region *document.Element
	for _, entry := range shelf.GetElementsByGroup("entry") {
		switch entry.Attribute("data-type") {
		case "sprite":
			parent = entry
		case "texture":
			name := entry.Children[1].InnerLabel().Text()
			if name == "Lights" || name == "Lights.png" {
				image = entry
			}
		}
	}
	if image == nil || parent == nil {
		panic("missing Lights texture or sprite on shelf")
	}
	parent.Children[3].UI.ExecuteEvent(ui.EventTypeClick)
	for _, entry := range shelf.GetElementsByGroup("entry") {
		if entry.Attribute("data-parent-id") == parent.Attribute("data-content-id") && entry.Children[1].InnerLabel().Text() == "Lamp1" {
			region = entry
		}
	}
	if region == nil {
		panic("missing first sheet region")
	}
	width, height := float32(host.Window.Width()), float32(host.Window.Height())
	for i, entry := range []*document.Element{image, region} {
		entry.UI.ExecuteEvent(ui.EventTypeDragStart)
		if !windowing.HasDragData() {
			panic("missing shelf drag data")
		}
		host.Window.Mouse.SetPosition(width/2+float32(i)*40, height/2, width, height)
		windowing.SetDragData(nil)
	}
	return image.Children[1].InnerLabel().Text()
}

// TestScene2D supplies a fresh fixture and launches a new editor for each
// inspector edit. A separate game process checks the resulting projection.
func integrationScene2D(host *engine.Host) {
	root := os.Getenv("KAIJU_SCENE2D_PROJECT")
	if !filepath.IsAbs(root) {
		panic("use TestScene2D to create a disposable fixture")
	}
	var details, stage, shelf *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		switch filepath.Base(path) {
		case "stage_workspace.go.html":
			stage = doc
		case "stage_workspace_content.go.html":
			shelf = doc
		case "stage_workspace_details.go.html":
			details = doc
		}
	}
	handler, cleanup, err := editor.IntegrationPlaytest(host, root)
	markup.InspectDocument = nil
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(8, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			capturePath := "preview.png"
			call := func(tool string, args session.Args) any {
				raw, err := json.Marshal(args)
				if err != nil {
					panic(err)
				}
				res, err := handler(ctx, tool, raw)
				if err != nil {
					panic(fmt.Errorf("%s: %w", raw, err))
				}
				if tool == "capture" {
					if err := os.WriteFile(filepath.Join(root, capturePath), res.PNG, 0600); err != nil {
						panic(err)
					}
				} else if tool == "inspect" && args["query"] == "render.profile" {
					data, err := json.MarshalIndent(res.Data, "", "  ")
					if err != nil {
						panic(err)
					}
					if err = os.WriteFile(filepath.Join(root, "profile.json"), data, 0600); err != nil {
						panic(err)
					}
				}
				return res.Data
			}
			run := func(s string) { call("execute", session.Args{"script": s}) }
			enter2D := func() {
				ready := make(chan struct{})
				host.RunOnMainThread(func() {
					button, ok := stage.GetElementById("dimensionToggle")
					if !ok {
						panic("missing Stage dimension toggle")
					}
					if button.UI.ToButton().Label().Text() == "3D" {
						button.UI.ExecuteEvent(ui.EventTypeClick)
					}
					host.RunAfterFrames(4, func() {
						for _, id := range []string{"compose", "spriteOrderPanel"} {
							if el, ok := stage.GetElementById(id); !ok || !el.UI.IsActive() {
								panic("missing 2D control: " + id)
							}
						}
						close(ready)
					})
				})
				select {
				case <-ctx.Done():
					panic(ctx.Err())
				case <-ready:
				}
			}
			call("inspect", session.Args{"query": "session"})
			run(`assert(kaiju.project.validate().valid)
    local s=kaiju.stage.current()
    assert(s:get("Frame").fields.IsMainCamera)`)
			target, field := "Frame", "Width"
			before, after := 16, 16
			scene := filepath.Base(root)
			switch scene {
			case "Artwork":
				target, field = "Traveler", "Variation"
				before, after = 1, 1
			case "Illustration":
				field, before, after = "Height", 9, 9
			case "Pan":
				field, before, after = "PixelsPerUnit", 20, 20
			case "Sprites":
				target, field = "Traveler", "Opacity"
				before, after = 1, 1
			}
			info := call("inspect", session.Args{"query": "stage.get", "params": session.Args{"id": target}})
			var selected struct{ Result struct{ ID string } }
			raw, err := json.Marshal(info)
			if err != nil || json.Unmarshal(raw, &selected) != nil || selected.Result.ID == "" {
				panic("missing ID for " + target)
			}
			run(fmt.Sprintf(`actions.run("stage.selectById",{id=%q})`, selected.Result.ID))
			switch os.Getenv("KAIJU_SCENE2D_EDIT") {
			case "plain":
				after = 0
			case "widen":
				after = 20
			case "fade":
				after = 0
			case "reframe":
				if scene == "Pan" {
					after = 16
				} else {
					after = 12
				}
			case "restore":
				before = map[string]int{"Opacity": 0, "Width": 20, "Height": 12, "PixelsPerUnit": 16}[field]
			case "":
			default:
				panic("unknown inspector edit")
			}
			variation := []string{"plain", "dressed"}
			done := make(chan struct{})
			host.RunOnMainThread(func() {
				list, ok := details.GetElementById("boundEntityDataList")
				if !ok || len(list.Children) < 2 {
					panic("expected inspector for " + target)
				}
				for _, row := range list.Children[1].Children[1].Children {
					if strings.ReplaceAll(row.Children[0].InnerLabel().Text(), " ", "") != field {
						continue
					}
					if field == "Variation" {
						menu := row.Children[7].Children[0].UI.ToSelect()
						if menu.Value() != variation[before] {
							panic("unexpected variation: " + menu.Value())
						}
						if before != after {
							menu.PickOptionByLabel(variation[after])
						}
						host.RunAfterFrames(4, func() { close(done) })
						return
					}
					input := row.Children[1].Children[0].UI.ToInput()
					if width, err := strconv.ParseFloat(input.Text(), 32); err != nil || width != float64(before) {
						panic("unexpected " + field + ": " + input.Text())
					}
					if before != after {
						input.SetText(strconv.Itoa(after))
					}
					host.RunAfterFrames(4, func() { close(done) })
					return
				}
				panic("missing " + field)
			})
			select {
			case <-ctx.Done():
				panic(ctx.Err())
			case <-done:
			}
			expected := strconv.Itoa(after)
			if field == "Variation" {
				expected = strconv.Quote(variation[after])
			}
			run(fmt.Sprintf(`local s=kaiju.stage.current()
    assert(s:get(%q).fields.%s==%s)
    assert(kaiju.project.validate().valid)
    if %t then s:save() end`, target, field, expected, before != after))
			run("kaiju.viewport.camera{width=640,height=360}")
			call("capture", session.Args{"target": "camera_preview", "settle": 5})
			call("inspect", session.Args{"query": "render.profile", "params": session.Args{"frames": 8}})
			if scene == "Pan" || scene == "Illustration" {
				// Measure the camera using the current in-memory Stage, then render
				// the same saved pose at a different aspect ratio without changing it.
				w, h := 480, 360
				if scene == "Pan" {
					w, h = 800, 480
				}
				run(fmt.Sprintf(`local options={camera="Frame",width=%d,height=%d}
 local f=kaiju.stage.framing(options)
 assert(f.max[1]>f.min[1] and f.viewport[3]>0)
 local order=kaiju.stage.draw_order(options)
 assert(order[1].name=="Sky" and order[4].name=="Guide")
 assert(math.abs(order[2].worldPosition[1]+3.337)<.0001)`, w, h))
				run(fmt.Sprintf("kaiju.viewport.camera{width=%d,height=%d}", w, h))
				capturePath = "aspect.png"
				call("capture", session.Args{"target": "camera_preview", "settle": 5})
				if os.Getenv("KAIJU_SCENE2D_EDIT") == "" {
					enter2D()
					capturePath = "editor.png"
					call("capture", session.Args{"target": "editor", "settle": 5})
					run(`local moved=kaiju.stage.snap{id="Traveler",guidesX={-3.33},tolerance=.01}
 assert(moved.active[1] and math.abs(moved.position[1]+3.33)<.0001)`)
					run("kaiju.history.undo()")
					run(`local order=kaiju.stage.draw_order{}
 assert(math.abs(order[2].worldPosition[1]+3.337)<.0001)
 assert(kaiju.project.validate().valid)`)
				}
			}
			if scene == "Sprites" && os.Getenv("KAIJU_SCENE2D_EDIT") == "" {
				enter2D()
				dropped := make(chan string, 1)
				host.RunOnMainThread(func() {
					dropped <- dropSceneSprites(host, shelf)
				})
				select {
				case <-ctx.Done():
					panic(ctx.Err())
				case name := <-dropped:
					run(fmt.Sprintf(`local s=kaiju.stage.current()
    assert(s:summary().count==6,"two Stage drops expected")
    local sheet=kaiju.sprite.open{id="Content/Lights.sprite"}
    assert(s:get("Lamp1").fields.Region==sheet.document.regions[1].id)
    assert(s:get(%q).fields.Texture==sheet.document.texture)
    assert(kaiju.project.validate().valid)`, name))
				}
			}
			host.RunOnMainThread(func() { cleanup(); fmt.Println("scene2d passed"); os.Exit(0) })
		}()
	})
}
