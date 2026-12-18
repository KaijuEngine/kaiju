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
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["scene2d"] = integrationScene2D }

// TestScene2D supplies a fresh fixture and launches a new editor for each
// inspector edit. A separate game process checks the resulting projection.
func integrationScene2D(host *engine.Host) {
	root := os.Getenv("KAIJU_SCENE2D_PROJECT")
	if !filepath.IsAbs(root) {
		panic("use TestScene2D to create a disposable fixture")
	}
	var details *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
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
			info := call("inspect", session.Args{"query": "stage.get", "params": session.Args{"id": "Frame"}})
			var camera struct{ Result struct{ ID string } }
			raw, err := json.Marshal(info)
			if err != nil || json.Unmarshal(raw, &camera) != nil || camera.Result.ID == "" {
				panic("camera ID missing")
			}
			run(fmt.Sprintf(`actions.run("stage.selectById",{id=%q})`, camera.Result.ID))
			before, after := 16, 16
			switch os.Getenv("KAIJU_SCENE2D_EDIT") {
			case "widen":
				after = 20
			case "restore":
				before = 20
			case "":
			default:
				panic("unknown inspector edit")
			}
			done := make(chan struct{})
			host.RunOnMainThread(func() {
				list, ok := details.GetElementById("boundEntityDataList")
				if !ok || len(list.Children) != 2 {
					panic("expected camera inspector")
				}
				for _, row := range list.Children[1].Children[1].Children {
					if row.Children[0].InnerLabel().Text() != "Width" {
						continue
					}
					input := row.Children[1].Children[0].UI.ToInput()
					if width, err := strconv.ParseFloat(input.Text(), 32); err != nil || width != float64(before) {
						panic("unexpected inspector width: " + input.Text())
					}
					if before != after {
						input.SetText(strconv.Itoa(after))
					}
					host.RunAfterFrames(4, func() { close(done) })
					return
				}
				panic("missing camera width")
			})
			select {
			case <-ctx.Done():
				panic(ctx.Err())
			case <-done:
			}
			run(fmt.Sprintf(`local s=kaiju.stage.current()
    assert(s:get("Frame").fields.Width==%d)
    assert(kaiju.project.validate().valid)
    if %t then s:save() end`, after, before != after))
			run("kaiju.viewport.camera{width=640,height=360}")
			call("capture", session.Args{"target": "camera_preview", "settle": 5})
			call("inspect", session.Args{"query": "render.profile", "params": session.Args{"frames": 8}})
			host.RunOnMainThread(func() { cleanup(); fmt.Println("scene2d passed"); os.Exit(0) })
		}()
	})
}
