//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"strings"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["mesh-terrain-handoff"] = integrationMeshTerrainHandoff }

// Use a fresh project and an authenticated loopback client. Each execute
// starts a separate script so an agent cannot inherit a previous Lua draft.
func integrationMeshTerrainHandoff(host *engine.Host) {
	check := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root := automationEditorFixture()
	ed, w, handler, cleanup, err := editor.IntegrationMeshTerrain(host, root)
	check(err)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	token := rand.Text()
	server, err := session.Listen(ctx, 0, token, handler)
	check(err)
	client := mcp.Client("http://"+server.Addr+"/mcp", token)
	host.RunAfterFrames(6, func() {
		go func() {
			defer cancel()
			_, err := client(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			check(err)
			_, err = client(ctx, "help", json.RawMessage(`{"query":"terrain.apply"}`))
			check(err)
			execute := func(code string) (mcp.Result, error) {
				raw, err := json.Marshal(session.Args{"script": "local t=kaiju.terrain\n" + code})
				check(err)
				return client(ctx, "execute", raw)
			}
			run := func(code string) session.Args {
				r, err := execute(code)
				if err != nil {
					panic(fmt.Errorf("Mesh Terrain handoff %s: %w", code, err))
				}
				return r.Data.(session.Args)
			}
			reject := func(code, want string) {
				if _, err := execute(code); err == nil || !strings.Contains(strings.ToLower(err.Error()), want) {
					panic(fmt.Sprintf("expected %q rejecting %s, got %v", want, code, err))
				}
			}
			onFrame := func(fn func()) {
				done := make(chan struct{})
				host.RunOnMainThread(func() {
					host.RunAfterFrames(4, func() {
						fn()
						close(done)
					})
				})
				select {
				case <-done:
				case <-ctx.Done():
					panic(ctx.Err())
				}
			}
			control := func(id string) *ui.UI {
				el, ok := w.Doc.GetElementById(id)
				if !ok {
					panic("missing Mesh Terrain control " + id)
				}
				return el.UI
			}
			artist := func(id, value string) {
				onFrame(func() {
					c := control(id)
					if value == "" {
						c.ExecuteEvent(ui.EventTypeClick)
					} else {
						c.ToInput().SetTextWithoutEvent(value)
						c.ExecuteEvent(ui.EventTypeSubmit)
					}
				})
			}
			action := func(name string) {
				result := run(fmt.Sprintf(`local d=t.current()
					local p={id=d.id,revision=d.revision}
					assert(actions.can_run(%q,p).ok)
					return actions.run(%q,p)`, name, name))
				if a, ok := result["action"].(session.Args); !ok || a["ok"] != true {
					panic(fmt.Sprintf("%s failed: %v", name, result))
				}
			}
			runSample := func(name string, params session.Args) {
				example, err := os.ReadFile("docs/examples/automation/" + name + ".lua")
				check(err)
				raw, err := json.Marshal(session.Args{"script": string(example), "params": params})
				check(err)
				_, err = client(ctx, "execute", raw)
				check(err)
			}
			run(`return t.show{new=true,name="Foothills"}`)
			runSample("mesh_terrain", session.Args{"step": "preview"})
			run(`assert(t.view().proposal and t.current().vertices==0)
				assert(t.review().layers[1].operations[1].label=="Valley floor")
				assert(t.current{detail="topology"}.detail.edges==0)
				local preview=t.review{detail="topology"}
				assert(preview.detail.boundaryEdges==256 and preview.detail.nonManifoldEdges==0)
				assert(t.review{detail="surface",offset=2112,limit=1}.detail.vertices[1].position[1]==0)
				assert(t.inspect().vertices==0)`)
			artist("acceptProposal", "")
			// Vertex 2113 is the center of the Foothills 65 by 65 grid.
			// The peak's center records its original height above the river.
			run(`local d=t.current()
				assert(d.name=="Foothills" and d.triangles==8192 and d.layerCount==3)
				local point=t.sample{vertex=2113}.position
				d=t.patch{revision=d.revision,edits={
					{op="add",name="Summit"},
					{op="tool",tool="heightSculpt",label="Peak",center=point,radius=9,falloff=1,strength=4}
				}}
				return t.apply{revision=d.revision}`)

			// Check both the editable operation and its effect on geometry.
			const verify = `local function verify(d,opacity,strength,dirty)
				assert(d.name=="Foothills" and d.layerCount==4 and d.active==4 and d.dirty==dirty)
				local l=d.layers[4]
				assert(l.name=="Summit" and l.opacity==opacity and #l.operations==1)
				local op=l.operations[1]
				assert(op.tool=="heightSculpt" and op.label=="Peak" and op.radius==9 and op.falloff==1 and op.strength==strength)
				local p=t.sample{vertex=2113}.position
				local base=op.center and op.center[2] or 0
				assert(p[1]==0 and math.abs(p[2]-base-opacity*strength)<.0001 and p[3]==0)
			end
			local path="database/terrain/Foothills.terrain.json"
			local d=t.current()
			`
			run(verify + `verify(d,1,4,true)`)
			artist("layerOpacity", "0.5")
			artist("save", "")
			old := run(verify + `verify(d,.5,4,false)
				assert(d.path==path and t.inspect{path=path}.layers[4].opacity==.5)
				return d.revision`)["value"].(string)

			// A second artist edit is still unsaved. Reject the old revision
			// and preserve both the disk version and the active document.
			artist("layerOpacity", "0.75")
			reject(fmt.Sprintf(`t.current() return t.apply{revision=%q}`, old), "stale")
			reject(`return t.show{new=true}`, "unsaved")
			reject(`return t.show{path="database/terrain/Foothills.terrain.json"}`, "unsaved")
			const propose = verify + `verify(d,.75,4,true)
				assert(t.inspect{path=path}.layers[4].opacity==.5)
				d=t.patch{revision=d.revision,edits={
					{op="select",name="Summit"},
					{op="update",targetLabel="Peak",strength=%d}
				}}
				t.preview{revision=d.revision}
			`

			// A queued preview must disappear when Lua fails. Discarding a
			// committed proposal must leave the artist's undo history intact.
			first := fmt.Sprintf(propose, 5)
			reject(first+`error("abort preview")`, "abort preview")
			reject(`return t.review()`, "no pending")
			run(first)
			discarded := run(verify + `verify(d,.75,4,true)
				local p=t.review()
				assert(p.layers[4].operations[1].strength==5)
				assert(not actions.can_run("meshTerrain.save").ok and not actions.can_run("meshTerrain.publish").ok)
				t.discard{revision=p.revision}
				return p.revision`)["value"].(string)
			run(verify + `verify(d,.75,4,true) assert(not t.view().trial)`)
			artist("undo", "")
			run(verify + `verify(d,.5,4,false)`)
			artist("redo", "")

			// An older review token cannot accept or discard the replacement.
			// Even an up-to-date apply must wait for the review to finish.
			run(fmt.Sprintf(propose, 6))
			reject(fmt.Sprintf(`return t.discard{revision=%q}`, discarded), "proposal changed")
			reject(fmt.Sprintf(`return t.accept{revision=%q}`, discarded), "proposal changed")
			reject(`local d=t.current() return t.apply{revision=d.revision}`, "existing mesh terrain preview")
			run(verify + `verify(d,.75,4,true)
				local proposal=t.review()
				assert(proposal.layers[4].operations[1].strength==6)
				assert(t.view().trial and t.view().proposal)
				local hit=t.pick{origin={.001,50,.002},direction={0,-1,0}}
				assert(hit.hit and math.abs(hit.point[2]-t.sample{vertex=2113}.position[2]-1.5)<.05)
				return t.accept{revision=proposal.revision}`)
			run(verify + `verify(d,.75,6,true) assert(not actions.can_run("meshTerrain.publish").ok)`)
			artist("undo", "")
			run(verify + `verify(d,.75,4,true)`)
			artist("redo", "")
			run(verify + `verify(d,.75,6,true)`)
			action("meshTerrain.save")
			run(verify + `verify(d,.75,6,false)`)
			artist("new", "")
			run(`assert(t.current().vertices==0)`)
			run(`return t.show{path="database/terrain/Foothills.terrain.json"}`)
			run(verify + `verify(d,.75,6,false)
				assert(d.path==path and d.id==t.inspect{path=path}.id)`)
			onFrame(func() {
				if control("layerOpacity").ToInput().Text() != "0.75" {
					panic("reopened inspector lost artist opacity")
				}
			})

			run(`return t.set_view{frame=true,mode="Normals"}`)
			run(verify + `local v=t.view()
				assert(v.ready and not v.trial and not v.proposal and v.mode=="Normals" and v.triangles==8192)
				local hit=t.pick{origin={.001,50,.002},direction={0,-1,0}}
				local peak=t.sample{vertex=2113}.position[2]
				assert(hit.hit and hit.hitFace==hit.face+1 and math.abs(hit.point[2]-peak)<.05)`)
			r, err := client(ctx, "capture", json.RawMessage(`{"target":"terrain","settle":6}`))
			check(err)
			img, err := png.Decode(bytes.NewReader(r.PNG))
			check(err)
			if r.Data.(session.Args)["mode"] != "Normals" || img.Bounds().Dx() < 160 || img.Bounds().Dy() < 90 {
				panic(fmt.Sprintf("invalid terrain viewport capture: %v", r.Data))
			}
			check(os.WriteFile("integration_test_mesh_terrain_handoff.png", r.PNG, 0600))
			action("meshTerrain.publish")
			onFrame(func() {
				manager := ed.StageView().Manager()
				if len(manager.List()) != 2 {
					panic("terrain publication did not create root and section")
				}
				ed.History().Undo()
				if len(manager.List()) != 0 {
					panic("Stage undo did not remove terrain publication")
				}
				ed.History().Redo()
				if len(manager.List()) != 2 {
					panic("Stage redo did not restore terrain publication")
				}
			})
			// Renaming a published source and saving a copy must leave the
			// original file and its Stage identity intact.
			run(verify + `verify(d,.75,6,false)
				d=t.patch{revision=d.revision,edits={{op="settings",name="Foothills Copy"}}}
				return t.preview{revision=d.revision}`)
			artist("acceptProposal", "")
			run(`assert(t.current().name=="Foothills Copy" and not t.view().trial)`)
			action("meshTerrain.saveAs")
			run(`local d=t.current()
				local original=t.inspect{path="database/terrain/Foothills.terrain.json"}
				assert(not d.dirty and d.path=="database/terrain/Foothills Copy.terrain.json")
				assert(d.id==t.inspect{path=d.path}.id and d.id~=original.id and original.name=="Foothills")
				assert(original.layers[4].opacity==.75 and original.layers[4].operations[1].strength==6)`)

			// Move a single bend in the artist's copy with the actual layer,
			// operation and spline controls, then run the published follow-up.
			run(`return t.set_view{mode="Shaded",frame=true}`)
			onFrame(func() {
				layers, _ := w.Doc.GetElementById("layers")
				layers.Children[2].Children[1].UI.ExecuteEvent(ui.EventTypeClick)
				control("operations").ToSelect().PickOption(1)
			})
			artist("loadOperation", "")
			artist("pointIndex", "3")
			artist("point0", "8")
			artist("updateOperation", "")
			const checkRiver = `local function river(d, x, depth)
				local bed=d.layers[2].operations[2]
				assert(bed.label=="River bed" and #bed.points==10 and bed.points[3][1]==x)
				assert(math.abs(bed.value-depth)<.00001)
				assert(d.layers[2].operations[1].points[3][1]==7)
			end
			local d=t.current()
			`
			rev := run(checkRiver + `assert(d.dirty and d.active==2)
				river(d,8,.32)
				river(t.inspect{path=d.path},7,.32)
				return d.revision`)["value"]
			runSample("mesh_terrain_followup", session.Args{
				"live": true, "step": "preview", "label": "River bed", "depth": .48, "expectedRevision": rev,
			})
			run(checkRiver + `river(d,8,.32) river(t.review(),8,.48)`)
			onFrame(func() {
				shot, err := captureScreenshotImage(host)
				check(err)
				check(writeScreenshotImage(shot, "integration_test_mesh_terrain_proposal.png"))
			})
			artist("acceptProposal", "")
			action("meshTerrain.save")
			run(`return t.show{path="database/terrain/Foothills Copy.terrain.json"}`)
			run(checkRiver + `assert(not d.dirty and d.active==2)
				river(d,8,.48)
				river(t.inspect{path="database/terrain/Foothills.terrain.json"},7,.32)`)

			// A privately authored cave also opens from the picker. The artist
			// can rename its Boolean without losing the agent's custom cutter.
			runSample("mesh_terrain_cave", session.Args{"step": "save"})
			onFrame(func() {
				picker := control("sources").ToSelect()
				picker.PickOptionByLabel("Refresh list")
				picker.PickOptionByLabel("Sandstone")
			})
			onFrame(func() {
				layers, _ := w.Doc.GetElementById("layers")
				layers.Children[2].Children[1].UI.ExecuteEvent(ui.EventTypeClick)
			})
			artist("loadOperation", "")
			artist("opLabel", "East passage")
			artist("updateOperation", "")
			artist("save", "")
			run(`local d=t.current()
				assert(d.name=="Sandstone" and not d.dirty)
				local op=t.open{path=d.path}.layers[2].operations[1]
				assert(op.label=="East passage" and op.tool=="boolean" and op.mode=="subtract")
				assert(t.inspect{detail="source",layer=2,index=1}.detail.mesh.vertices==16)
				assert(t.inspect{detail="topology"}.detail.nonManifoldEdges==0)`)
			cancel()
			host.RunOnMainThread(func() {
				cleanup()
				check(os.RemoveAll(root))
				fmt.Println("mesh-terrain-handoff passed: authenticated MCP, artist save, stale rejection, proposal review, undo, redo, reopen, 4.5 summit lift, pick, capture, Stage publication, Save As, river bend and custom cave cutter")
				os.Exit(0)
			})
		}()
	})
}
