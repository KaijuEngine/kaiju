//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
					if err := os.WriteFile(filepath.Join(root, "preview.png"), res.PNG, 0600); err != nil {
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
			call("inspect", session.Args{"query": "session"})
			run(`assert(kaiju.project.validate().valid)
    local s=kaiju.stage.current()
    assert(s:get("Beacon") and s:get("Frame").fields.IsMainCamera)`)
			target, field := "Frame", "Width"
			before, after := 16, 16
			if filepath.Base(root) == "Sprites" {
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
			case "widen":
				after = 20
			case "fade":
				after = 0
			case "restore":
				if field == "Opacity" {
					before = 0
				} else {
					before = 20
				}
			case "":
			default:
				panic("unknown inspector edit")
			}
			done := make(chan struct{})
			host.RunOnMainThread(func() {
				list, ok := details.GetElementById("boundEntityDataList")
				if !ok || len(list.Children) != 2 {
					panic("expected inspector for " + target)
				}
				for _, row := range list.Children[1].Children[1].Children {
					if row.Children[0].InnerLabel().Text() != field {
						continue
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
			run(fmt.Sprintf(`local s=kaiju.stage.current()
    assert(s:get(%q).fields.%s==%d)
    assert(kaiju.project.validate().valid)
    if %t then s:save() end`, target, field, after, before != after))
			run("kaiju.viewport.camera{width=640,height=360}")
			call("capture", session.Args{"target": "camera_preview", "settle": 5})
			call("inspect", session.Args{"query": "render.profile", "params": session.Args{"frames": 8}})
			if filepath.Base(root) == "Sprites" && os.Getenv("KAIJU_SCENE2D_EDIT") == "" {
				dropped := make(chan string, 1)
				host.RunOnMainThread(func() {
					button, ok := stage.GetElementById("dimensionToggle")
					if !ok {
						panic("missing Stage dimension toggle")
					}
					if button.UI.ToButton().Label().Text() == "3D" {
						button.UI.ExecuteEvent(ui.EventTypeClick)
					}
					host.RunAfterFrames(4, func() { dropped <- dropSceneSprites(host, shelf) })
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
