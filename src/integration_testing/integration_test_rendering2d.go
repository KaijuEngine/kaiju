//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["rendering2d"] = integrationRendering2D }

func integrationRendering2D(host *engine.Host) {
	root, op := os.Getenv("KAIJU_SCENE2D_PROJECT"), os.Getenv("KAIJU_SCENE2D_EDIT")
	scene := filepath.Base(root)
	if !filepath.IsAbs(root) || (scene != "LitHarbor" && scene != "PixelHarbor") || (op != "edit" && op != "restore" && op != "initial") {
		panic("use TestScene2D for rendering fixtures")
	}
	ed, w, handler, cleanup, err := editor.IntegrationLightingEditor(host, root)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing Lighting control " + id)
		}
		return e
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	host.RunAfterFrames(14, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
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
			capture := func(label string) {
				result, err := handler(ctx, "capture", []byte(`{"target":"camera_preview","settle":5}`))
				must(err)
				must(os.WriteFile(filepath.Join(root, op+"-"+label+".png"), result.PNG, 0600))
			}
			const check = `local v=kaiju.project.validate()
 assert(v.valid and v.materials==1 and v.editableMaterials==1)
 local stack=kaiju.render.settings().effective.post.passes
 assert(#stack==6 and stack[1].id=="art" and stack[6].id=="fade")`
			run(check)
			run("kaiju.viewport.camera{width=640,height=360}")
			capture("stage")
			step(func() { must(ed.SelectWorkspace(w.ID())) })
			step(func() { click("postTab") })
			step(func() { click("gameCamera") })
			run(`assert(kaiju.viewport.camera_status().source=="main")`)
			capture("lighting")
			if op == "initial" {
				run("kaiju.viewport.camera{}")
				run("kaiju.viewport.camera{width=640,height=360}")
				run(`local r=kaiju.render
 local p=r.settings().effective.post.passes
 p[6].params.wipe=1
 p[6].params.progress=.5
 r.configure{post={passes=p}}`)
				capture("wipe")
				run(`local r=kaiju.render
 local p=r.settings().effective.post.passes
 assert(p[1].id=="art" and p[3].params.seed==23 and p[6].params.wipe==1)
 p[6].params.wipe=0
 p[6].params.progress=0
 r.configure{post={passes=p}}`)
			}
			step(func() { click("cameraPick5") })
			step(func() { el("cameraValue0").UI.ToInput().SetText("0.65") })
			capture("transition")
			step(func() { click("save") })
			verify := func(value float32) {
				cfg, err := lighting.ReadProject(ed.ProjectFileSystem())
				must(err)
				p := cfg.Default.Post.Passes
				if p.Len() != 6 || p[5].Values[0] != value || p[2].Values[3] != 23 {
					panic(fmt.Sprintf("unexpected saved stack: %+v", p))
				}
			}
			step(func() { verify(.65); must(ed.SelectWorkspace("stage")) })
			step(func() { must(ed.SelectWorkspace(w.ID())) })
			step(func() { click("postTab"); click("cameraPick5") })
			step(func() {
				field := el("cameraValue0").UI.ToInput()
				if field.Text() != "0.65" {
					panic("transition did not reopen: " + field.Text())
				}
				field.SetText("0")
			})
			step(func() { click("save") })
			step(func() { verify(0); must(ed.SelectWorkspace("stage")) })
			run(`local p=kaiju.viewport.camera_status()
 assert(p.pinned and p.width==640 and p.height==360)`)
			run(check)
			host.RunOnMainThread(func() { cleanup(); os.Exit(0) })
		}()
	})
}
