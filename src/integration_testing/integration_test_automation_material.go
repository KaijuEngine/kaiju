//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
)

func init() { tests["automation-material"] = integrationAutomationMaterial }

// Run the attached-session authoring loop against an actual project, editor
// history and Vulkan viewport. An immediate capture after each command catches
// the previous-frame and most-recent-good-preview failure modes.
func integrationAutomationMaterial(host *engine.Host) {
	check := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root := automationEditorFixture()
	handler, cleanup, err := editor.IntegrationAutomation(host, root)
	check(err)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	token := rand.Text()
	server, err := session.Listen(ctx, 0, token, handler)
	check(err)
	client := mcp.Client("http://"+server.Addr+"/mcp", token)
	host.RunAfterFrames(6, func() {
		go func() {
			defer cancel()
			run := func(script string) error {
				raw, err := json.Marshal(session.Args{"script": "local m=kaiju.material\n" + script})
				check(err)
				_, err = client(ctx, "execute", raw)
				return err
			}
			shot := func(red, blue bool) {
				r, err := client(ctx, "capture", json.RawMessage(`{"target":"studio"}`))
				check(err)
				img, err := png.Decode(bytes.NewReader(r.PNG))
				check(err)
				check(run(`local state=kaiju.editor.state()
   assert(state.workspace=="material" and state.previewReady)
   assert(state.captures.studio.ready and not state.captures.viewport.ready)`))
				var reds, blues int
				b := img.Bounds()
				for y := b.Min.Y; y < b.Max.Y; y++ {
					for x := b.Min.X; x < b.Max.X; x++ {
						r, g, b, _ := img.At(x, y).RGBA()
						if r > 0x8000 && r > 2*g && r > 2*b {
							reds++
						}
						if b > 0x8000 && b > 2*g && b > 2*r {
							blues++
						}
					}
				}
				if (reds > 200) != red || (blues > 200) != blue {
					panic(fmt.Sprintf("unexpected material capture %v red=%d blue=%d", b, reds, blues))
				}
			}
			_, err := client(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			check(err)
			_, err = client(ctx, "help", json.RawMessage(`{"query":"material"}`))
			check(err)
			check(run(`kaiju.stage.current():create("cube",{name="Gem"})`))
			check(run(`actions.run("stage.selectAll")`))
			check(run(`m.create{name="Ruby"}
				m.expose{id="base"}
				m.patch{edits={{op="set",id="base",value={1,0,0}}}}
				m.preview{mesh="selected",rig="daylight"}`))
			shot(true, false)
			check(run(`kaiju.history.undo()`))
			check(run(`local source=m.current().source.document
				assert(source.name=="Ruby" and source.nodes[1].op=="const")`))
			check(run(`kaiju.history.redo()`))
			shot(true, false)
			const recolor = `local current=m.current()
				assert(current.source.document.name=="Ruby")
				m.patch{revision=current.revision,edits={
					{op="settings",settings={name="Sapphire"}},
					{op="set",id="base",value={0,0,1}}}}`
			for _, script := range []string{
				recolor + `;m.preview{};error("abort")`,
				recolor + `;m.preview{node="missing"}`,
				recolor + `;m.preview{mesh="missing"}`,
			} {
				if run(script) == nil {
					panic("invalid material command committed")
				}
			}
			check(run(recolor + `;m.variation{name="Blue"}`))
			shot(true, false)
			check(run(`local d=m.current()
				local diff=m.compare{variation="Blue"}
				assert(#diff.available==2 and #diff.conflicts==0)
				m.accept{revision=d.revision,variation="Blue",proposalRevision=diff.proposalRevision}
				m.preview{compare=true,mesh="sphere",rig="night",exposure=1.1}`))
			shot(true, true)
			check(run(`m.current();m.preview{compare=false,node="base"}`))
			shot(false, true)
			check(run(`kaiju.history.undo()`))
			check(run(`assert(m.current().source.document.name=="Ruby")`))
			shot(true, false)
			check(run(`kaiju.history.redo()`))
			shot(false, true)
			check(run(`m.current();m.save{path="Content/Sapphire.material"}`))
			check(run(`local s=m.current()
				assert(s.id~="" and not s.dirty and s.path=="Content/Sapphire.material")
				assert(m.inspect{id=s.id}.revision==s.revision)
				m.patch{edits={{op="set",id="base",value={1,0,0}}}}
				m.preview{mesh="capsule"}`))
			shot(true, false)
			if run(`m.open{path="Content/Sapphire.material"};m.save{}`) == nil {
				panic("blind save overwrote unsaved live edits")
			}
			check(run(`m.current();m.save{}`))
			check(run(`local s=m.current()
				assert(not s.dirty and m.inspect{id=s.id}.revision==s.revision)
				m.apply{entity="Gem",id=s.id,revision=s.revision}`))
			check(run(`local e=kaiju.stage.current():get("Gem"):describe()
				assert(e.material==m.current().id and #e.shaderProperties>0)`))
			// Change both the pipeline and the vertex graph on the bound asset.
			check(run(`m.current()
				m.patch{edits={
					{op="settings",settings={blend="additive",twoSided=true}},
					{op="node.add",node={id="pos",op="position"}},
					{op="node.add",node={id="axis",op="object_normal"}},
					{op="node.add",node={id="coords",op="uv"}},
					{op="node.add",node={id="polar",op="polar_uv",args={"coords"}}},
					{op="node.add",node={id="radius",op="y",args={"polar"}}},
					{op="node.add",node={id="offset",op="mul",args={"axis","radius"}}},
					{op="node.add",node={id="moved",op="add",args={"pos","offset"}}},
					{op="connect",target="@output",pin="position",source="moved"}
				}}
				assert(m.validate().valid)
				m.preview{mesh="sphere",rig="night"}`))
			shot(true, false)
			check(run(`m.current();m.save{}`))
			check(run(`local d=m.open{path="Content/Sapphire.material"}
				assert(d.source.blend=="additive" and d.source.twoSided)
				assert(d.source.document.outputs.position=="moved" and m.validate().valid)
				assert(kaiju.stage.current():get("Gem"):describe().material==d.id)`))
			host.RunOnMainThread(func() {
				cleanup()
				os.RemoveAll(root)
				fmt.Println("automation-material passed")
				os.Exit(0)
			})
		}()
	})
}
