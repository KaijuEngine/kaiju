//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["mesh-terrain-rvt-preview"] = integrationMeshTerrainRVTPreview }

// Exercise an unsaved vertex color edit in the actual terrain preview. A
// capture only counts if the requested color covers a substantial area and
// the preview has a populated RVT pool for the chosen asset.
func integrationMeshTerrainRVTPreview(host *engine.Host) {
	root := automationEditorFixture()
	_, w, h, cleanup, err := editor.IntegrationMeshTerrain(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(7, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
			defer cancel()
			check := func(err error) {
				if err != nil {
					panic(err)
				}
			}
			_, err := h(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			check(err)
			run := func(script string) session.Args {
				raw, err := json.Marshal(session.Args{"script": "local t=kaiju.terrain\n" + script})
				check(err)
				r, err := h(ctx, "execute", raw)
				if err != nil {
					panic(fmt.Errorf("%s: %w", script, err))
				}
				return r.Data.(session.Args)
			}
			artist := func(id, value string) {
				done := make(chan struct{})
				host.RunOnMainThread(func() {
					c, ok := w.Doc.GetElementById(id)
					if !ok {
						panic("missing terrain control " + id)
					}
					if value == "" {
						c.UI.ExecuteEvent(ui.EventTypeClick)
					} else if id == "cameraRVTTarget" {
						c.UI.ToSelect().PickOptionByLabel(value)
					} else {
						c.UI.ToInput().SetTextWithoutEvent(value)
						c.UI.ExecuteEvent(ui.EventTypeSubmit)
					}
					close(done)
				})
				select {
				case <-done:
				case <-ctx.Done():
					panic(ctx.Err())
				}
			}
			path := "Content/Preview.rvt"
			saved := run(fmt.Sprintf(`local r=kaiju.rvt.open()
				r.path=%q r.settings.layout="surface" kaiju.rvt.save(r)`, path))
			id := saved["action"].(session.Args)["id"].(string)
			saved = run(`local r=kaiju.rvt.open()
				r.path="Content/Fine.rvt" r.settings.tileSize=32 kaiju.rvt.save(r)`)
			fine := saved["action"].(session.Args)["id"].(string)
			run(fmt.Sprintf(`local r=kaiju.rvt.open{path=%q} assert(r.id==%q)
			local d=t.current()
			d=t.patch{revision=d.revision,edits={
				{op="tool",tool="rectangle",size={12,1,12},segments=16},
				{op="settings",runtimeVirtualTexture=r.id,additionalVirtualTextures={"",%q}},
				{op="tool",tool="vertexPaint",mode="fill",label="Soil",strength=1,color={1,0,0,1},brush={channels="rgba"}}
			}}
			t.apply{revision=d.revision}`, path, id, fine))
			run(`t.set_view{mode="RVT",frame=true}`)
			capture := func(name string, wantRed bool, slot, tileSize int, asset string) {
				ready := false
				for range 180 {
					state := run(fmt.Sprintf(`local v=t.view()
						assert(v.mode=="RVT" and v.rvtTarget==%d and v.runtimeVirtualTexture==%q)
						return v.ready and v.rvt and v.rvt.tileSize==%d and v.rvt.resident>0 and v.rvt.bytes>0`, slot, asset, tileSize))
					if state["value"] == true {
						ready = true
						break
					}
					time.Sleep(50 * time.Millisecond)
				}
				if !ready {
					panic(fmt.Sprintf("RVT preview not ready: %+v", run("return t.view()")["value"]))
				}
				r, err := h(ctx, "capture", json.RawMessage(`{"target":"terrain","settle":8}`))
				check(err)
				check(os.MkdirAll(".cache", 0755))
				check(os.WriteFile(".cache/terrain-rvt-"+name+".png", r.PNG, 0600))
				img, err := png.Decode(bytes.NewReader(r.PNG))
				check(err)
				red, green := 0, 0
				size := img.Bounds()
				for y := range size.Dy() {
					for x := range size.Dx() {
						r, g, b, _ := img.At(x, y).RGBA()
						if r > 30000 && r > g*2 && r > b*2 {
							red++
						}
						if g > 30000 && g > r*2 && g > b*2 {
							green++
						}
					}
				}
				fmt.Printf("RVT preview %s %v red=%d green=%d stats=%v\n", name, size, red, green, run("return t.view().rvt")["value"])
				target, other := red, green
				if !wantRed {
					target, other = other, target
				}
				if target < size.Dx()*size.Dy()/100 || target <= other*5 {
					panic("RVT color missing after " + name)
				}
			}
			capture("red", true, 1, 64, id)
			artist("camera", "")
			artist("cameraRVTTarget", "3")
			artist("camera", "")
			capture("alternate", true, 3, 32, fine)
			artist("loadOperation", "")
			artist("opColor0", "0")
			artist("opColor1", "1")
			artist("updateOperation", "")
			run(`local d=t.current() local c=t.sample{vertex=145}.color assert(d.dirty and c[1]==0 and c[2]==1)`)
			capture("green", false, 3, 32, fine)
			artist("undo", "")
			capture("undo", true, 3, 32, fine)
			run(`t.set_view{rvtTarget=1}`)
			capture("primary", true, 1, 64, id)
			run(`t.set_view{mode="Shaded"}`)
			run(`assert(t.view().rvt==nil)`)
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("mesh-terrain-rvt-preview passed"); os.Exit(0) })
		}()
	})
}
