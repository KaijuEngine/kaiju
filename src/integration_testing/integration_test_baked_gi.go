//go:build debug && editor

// Copyright (c) 2015-present Brent Farris. MIT License.
package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["baked-gi"] = integrationBakedGI }

// Exercise the live MCP adapter and actual Lighting controls against the
// same isolated project. No game, editor credentials or external assets.
func integrationBakedGI(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root := automationEditorFixture()
	ed, w, h, cleanup, err := editor.IntegrationLighting(host, root)
	must(err)
	must(ed.SelectWorkspace(stage_workspace.ID))
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	element := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing Lighting control " + id)
		}
		return e.UI
	}
	click := func(id string) { element(id).ExecuteEvent(ui.EventTypeClick) }
	edit := func(id, val string) {
		e := element(id)
		e.ToInput().SetTextWithoutEvent(val)
		e.ExecuteEvent(ui.EventTypeChange)
	}
	label := func(id string) string { e, _ := w.Doc.GetElementById(id); return e.InnerLabel().Text() }
	main := func(frames int, f func()) {
		done := make(chan struct{})
		host.RunOnMainThread(func() { host.RunAfterFrames(frames, func() { f(); close(done) }) })
		select {
		case <-done:
		case <-ctx.Done():
			panic(ctx.Err())
		}
	}
	call := func(s string) error {
		msg, _ := json.Marshal(session.Args{"script": s})
		_, err := h(ctx, "execute", msg)
		return err
	}
	run := func(s string) {
		if err := call(s); err != nil {
			panic(fmt.Sprintf("GI script %s: %v", s, err))
		}
	}
	wait := func(want string) {
		for {
			data, e := h(ctx, "inspect", json.RawMessage(`{"query":"render.gi_status"}`))
			must(e)
			raw, e := json.Marshal(data.Data)
			must(e)
			var status struct{ Result struct{ State string } }
			must(json.Unmarshal(raw, &status))
			if status.Result.State != "running" {
				if status.Result.State != want {
					panic(fmt.Sprintf("expected %s, got %s", want, raw))
				}
				fmt.Println("GI job", want)
				return
			}
			time.Sleep(time.Millisecond * 10)
		}
	}
	host.RunAfterFrames(6, func() {
		go func() {
			_, e := h(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			must(e)
			run(`local s=kaiju.stage.current()
 s:create("cube",{name="Floor",scale=vec3(5,.25,5)})
 s:create("cube",{name="Wall",position=vec3(1,1,0),scale=vec3(.25,2,3)})
 s:create("light",{name="Lamp",position=vec3(0,2,0),fields={Type=1,BakeMode="baked",Range=6,Intensity=5}})
 s:create("giVolume",{name="Hall",position=vec3(0,1,0),fields={Size=vec3(3,2,3),Enabled=true,Mode="density",Spacing=0.5}})
 kaiju.viewport.frame_all()
 s:save("Main")`)
			main(2, func() { must(ed.SelectWorkspace(w.ID())) })
			run(`local r=kaiju.render
 r.configure{stage=true,bakedGI={samples=65536,workers=1,backend="cpu",memoryMiB=1}}
 local j=r.gi_bake{async=true}
 r.gi_cancel{jobId=j.jobId}`)
			wait("cancelled")
			run(`assert(kaiju.render.gi_status().state=="cancelled")`)
			main(2, func() {
				click("probesTab")
				edit("bakeSamples", "4")
				edit("bakeSeed", "23")
				click("bakeInspect")
				fmt.Println("GI layout", label("bakeMessage"), label("bakeEntities"))
				if !strings.Contains(label("bakeMessage"), "planned probes") {
					panic("layout failed")
				}
			})
			run(`local r=kaiju.render
 assert(r.settings().effective.bakedGI.seed==23)
 r.gi_bake{async=true}`)
			wait("complete")
			main(1, func() { edit("bakeSeed", "24") })
			if err := call(`kaiju.render.gi_apply{jobId=kaiju.render.gi_status().jobId}`); err == nil || !strings.Contains(err.Error(), "outdated") {
				panic("accepted outdated job")
			}
			run(`kaiju.render.gi_bake{preview=true}`)
			main(2, func() { element("bakeSampling").ToSelect().PickOption(2) })
			run(`local x=kaiju.render.gi_inspect()
 assert(x.preview and x.current and x.settings.sampling=="vertex")`)
			if call(`kaiju.render.save{}`) == nil {
				panic("saved a preview")
			}
			main(2, func() { click("bakeFinal") })
			wait("complete")
			main(6, func() {
				fmt.Println("GI inspector", label("bakeSummary"), label("bakeMessage"), label("bakeLive"))
				if !strings.Contains(label("bakeMessage"), "Production ready") {
					panic("bake failed")
				}
				if !ed.StageView().ProbeStats().VertexSampling {
					panic("vertex sampling did not reach the viewport")
				}
				click("save")
				fmt.Println("GI save", label("status"))
				if len(w.UnsavedChanges()) != 0 {
					panic("failed to publish production")
				}
				click("reload")
				if element("bakeSeed").ToInput().Text() != "24" {
					panic("seed lost on reload")
				}
				if element("bakeSampling").ToSelect().Value() != "vertex" {
					panic("vertex sampling lost on reload")
				}
				element("bakeSampling").ToSelect().PickOption(1)
			})
			run(`local x=kaiju.render.gi_inspect()
 assert(x.current and x.settings.sampling=="pixel")`)
			must(os.MkdirAll(".cache/lighting", 0755))
			for i, name := range []string{"shaded", "gi", "coverage"} {
				main(1, func() { element("bakeDebug").ToSelect().PickOption(i) })
				main(8, func() {
					stats := ed.StageView().ProbeStats()
					fmt.Printf("GI %s %+v\n", name, stats)
					if stats.Regions == 0 || stats.BufferBytes == 0 || stats.BakedLights != 1 || stats.LiveLights != 0 || stats.VertexSampling {
						panic("probes not bound")
					}
					img, err := captureScreenshotImage(host)
					must(err)
					must(writeScreenshotImage(img, ".cache/lighting/baked-"+name+".png"))
				})
			}
			main(2, func() {
				element("bakeDebug").ToSelect().PickOption(0)
				element("bakeSampling").ToSelect().PickOption(0)
				click("save")
				click("reload")
				if element("bakeSampling").ToSelect().Value() != "auto" {
					panic("automatic sampling lost on reload")
				}
			})
			run(`local r=kaiju.render
 assert(r.gi_inspect().current and r.settings().effective.bakedGI.seed==24)`)
			// Enable automatic previews only after a valid bake exists. Two
			// rapid seed edits and an undo/redo should settle on the last one.
			main(1, func() {
				element("bakeAuto").ToCheckbox().SetCheckedWithoutEvent(true)
				element("bakeAuto").ExecuteEvent(ui.EventTypeChange)
				edit("bakeSeed", "25")
				edit("bakeSeed", "26")
				click("undo")
				if element("bakeSeed").ToInput().Text() != "25" {
					panic("GI undo lost seed")
				}
				click("redo")
				if element("bakeSeed").ToInput().Text() != "26" {
					panic("GI redo lost seed")
				}
			})
			until := time.Now().Add(15 * time.Second)
			for {
				ready := false
				main(3, func() {
					preview, _ := ed.StageView().GITransient()
					ready = preview != nil && preview.Preview
				})
				if ready {
					break
				}
				if time.Now().After(until) {
					panic("automatic GI preview did not settle")
				}
			}
			run(`local r=kaiju.render
 assert(r.gi_inspect().current and r.gi_inspect().preview and r.settings().effective.bakedGI.seed==26)`)
			doc, e := authoring.Open(root, "Main")
			must(e)
			cfg, e := lighting.ReadProject(doc.Files)
			must(e)
			must(doc.CheckGI(ctx, cfg, ""))
			if cfg.Resolve(doc.Stage.Id, "").BakedGI.Seed != 24 || cfg.GIFor(doc.Stage.Id, "").Preview {
				panic("automatic GI preview replaced production")
			}
			fmt.Println("GI undo/redo and automatic preview preserved production")
			report, e := doc.ValidateProject(ctx)
			must(e)
			fmt.Printf("GI project valid=%v materials=%d/%d\n", report.Valid, report.EditableMaterials, report.Materials)
			if !report.Valid {
				panic(fmt.Sprint(report))
			}
			doc.Close()
			cancel()
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("baked-gi passed"); os.Exit(0) })
		}()
	})
}
