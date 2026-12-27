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
	"path/filepath"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["automation-editor"] = integrationAutomationEditor }

func automationEditorFixture() string {
	root, err := os.MkdirTemp("", "kaiju-automation-")
	if err != nil {
		panic(err)
	}
	for _, dir := range []string{"Content", "database", "database/stock", "src", "kaiju", "kaiju/engine_entity_data"} {
		if err = os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			panic(err)
		}
	}
	sdk, err := filepath.Abs("src")
	if err != nil {
		panic(err)
	}
	for name, data := range map[string]string{
		"database/project.json": `{"Name":"Fixture"}`,
		"go.work":               fmt.Sprintf("go 1.27.0\nuse ./src\nuse %q\n", filepath.ToSlash(sdk)),
		"src/go.mod":            "module game\ngo 1.27.0\n",
		"src/components.go": `package main
import "kaijuengine.com/engine"
type Spinner struct{ Speed int }
func (*Spinner) Init(*engine.Entity, *engine.Host) {}`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			panic(err)
		}
	}
	return root
}

// Drive the live adapter over an authenticated ephemeral MCP listener, then
// reopen the saved stage independently of the editor to check interoperability.
func integrationAutomationEditor(host *engine.Host) {
	root := automationEditorFixture()
	handler, cleanup, err := editor.IntegrationAutomation(host, root)
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	token := rand.Text()
	server, err := session.Listen(ctx, 0, token, handler)
	if err != nil {
		panic(err)
	}
	h := mcp.Client("http://"+server.Addr+"/mcp", token)
	host.RunAfterFrames(6, func() {
		go func() {
			check := func(e error) {
				if e != nil {
					panic(e)
				}
			}
			run := func(s string) error {
				raw, _ := json.Marshal(session.Args{"script": s})
				_, e := h(ctx, "execute", raw)
				return e
			}
			identity, err := h(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			check(err)
			data, err := json.Marshal(identity.Data)
			check(err)
			var info struct {
				Project       struct{ Root, Name string }
				Workspace     string
				EditorVersion float64
			}
			check(json.Unmarshal(data, &info))
			if filepath.Clean(info.Project.Root) != filepath.Clean(root) || info.Project.Name != "Fixture" || info.Workspace != "stage" || info.EditorVersion != editor.EditorVersion {
				panic(fmt.Sprintf("incorrect session identity: %s", data))
			}
			check(run(`local s=kaiju.session()
   assert(s.project.root==nil and s.sdk.mode=="embedded" and s.permissions.save)
   local state=kaiju.editor.state()
   assert(state.workspace=="stage" and state.captures.viewport.ready)
   assert(not state.captures.camera_preview.ready and not state.captures.studio.ready)
   assert(not state.captures.playtest.ready)`))
			// The picking target renders on demand. Read back the empty Stage
			// through the live Lua binding after the next frame.
			if run(`kaiju.viewport.pick_all(-1,0)`) == nil {
				panic("accepted an out-of-bounds pick")
			}
			if run(`kaiju.viewport.pick_all(10,10)`) == nil {
				panic("expected a pending picking target")
			}
			check(run(`assert(#kaiju.viewport.pick_all(10,10)==0)`))
			check(run(`kaiju.viewport.camera{width=320,height=180}`))
			check(run(`local state=kaiju.editor.state()
   assert(state.camera.pinned and state.camera.width==320)
   assert(kaiju.capture.targets{target="camera_preview"}.ready)`))
			check(run(`kaiju.viewport.camera{}`))
			_, err = h(ctx, "help", json.RawMessage(`{"query":"render"}`))
			check(err)
			check(run(`local matches=kaiju.components.list{query="Spinner"}
   assert(#matches==1)
   local spinner=kaiju.components.describe{id=matches[1].id}
   assert(spinner.name=="Spinner" and spinner.fields[1].name=="Speed")
   local rows=kaiju.stage.components{query="Spinner"}
   assert(#rows==1 and rows[1].name==spinner.id and rows[1].fields.Speed==0)`))
			check(run(`local s=kaiju.stage.current()
   s:create('cube',{name='Block',shader={Color={1,0.2,0.1,1}}})
   local b=s:create('sphere',{name='Ball',position=vec3(2,0,0)})
   kaiju.viewport.frame_all()
   return s:summary()`))
			check(run(`local s=kaiju.stage.current()
   local e=s:get('Block')
   e.position=vec3(-1,0,0)
   e.name="Moved"
   s:save("Main")`))
			if run(`kaiju.stage.current():create('sphere');error('cancel')`) == nil {
				panic("script error ignored")
			}
			check(run(`assert(kaiju.stage.current():summary().count==2)`))
			check(run(`kaiju.history.undo()`))
			check(run(`assert(kaiju.stage.current():get('Block').position.x==0)`))
			check(run(`kaiju.history.redo()`))
			check(run(`assert(kaiju.stage.current():get('Moved').position.x==-1)`))
			check(run(`kaiju.render.configure{stage=true,preset="balanced",shadows={distance=333},skylight={resolution=16,interval=3}}`))
			check(run(`assert(kaiju.render.settings().effective.distance==333)
 local caps=kaiju.render.capabilities{}
 assert(caps.deviceName~="" and caps.activeBackend~=nil)
 local r=kaiju.render.profile{frames=3,budgets={recordMaxMS=0}}
 assert(#r.samples==3 and r.samples[3].sequence==r.samples[1].sequence+2)
 assert(r.samples[1].rayTracing and r.metrics.recordMaxMS>0)
 assert(not r.budgetPassed and r.violations[1]=="recordMaxMS")
 assert(r.frame.samples==3 and r.skyBufferBytes>0)`))
			check(run(`kaiju.render.bake{center={0,1,2}}`))
			check(run(`assert(kaiju.render.settings().bake.matches)`))
			check(run(`kaiju.render.bake{remove=true}`))
			check(run(`kaiju.render.save{}`))
			shot, err := h(ctx, "capture", json.RawMessage(`{"target":"viewport","settle":4}`))
			check(err)
			if len(shot.PNG) == 0 {
				panic("no capture")
			}
			check(os.WriteFile("integration_test_automation_editor.png", shot.PNG, 0600))
			doc, err := authoring.Open(root, "Main")
			check(err)
			cfg, err := lighting.ReadProject(doc.Files)
			check(err)
			if cfg.Resolve(doc.Stage.Id, "").Distance != 333 {
				panic("live lighting did not round trip")
			}
			_, err = doc.Call("stage.get", session.Args{"name": "Moved"})
			check(err)
			doc.Close()
			// Exercise the very same script that the headless CLI uses.
			example, err := os.ReadFile("docs/examples/automation/courtyard.lua")
			check(err)
			check(run(`local s=kaiju.stage.current(); s:get("Ball"):delete(); s:get("Moved"):delete()`))
			check(run("kaiju.history.preview('Trial')\n" + string(example)))
			check(run(`assert(kaiju.stage.current():summary().count==0)`))
			check(run(`kaiju.history.discard('Trial')`))
			raw, _ := json.Marshal(session.Args{"script": string(example), "capture": session.Args{"target": "viewport", "settle": 6}})
			shot, err = h(ctx, "execute", raw)
			check(err)
			check(os.WriteFile("integration_test_courtyard.png", shot.PNG, 0600))
			check(run(`assert(kaiju.stage.current():summary().count==15)`))
			check(run(`kaiju.history.undo()`))
			check(run(`assert(kaiju.stage.current():summary().count==0)`))
			check(run(`kaiju.history.redo()`))
			check(run(`assert(kaiju.stage.current():summary().count==15)`))
			exerciseContent(ctx, h, root)
			cancel()
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("automation-editor passed"); os.Exit(0) })
		}()
	})
}

// Follow the same path as an attached agent, including durable project content,
// editor history and the embedded asset database used by the live renderer.
func exerciseContent(ctx context.Context, h mcp.Handler, root string) {
	check := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	run := func(script string) mcp.Result {
		raw, _ := json.Marshal(session.Args{"script": script})
		r, err := h(ctx, "execute", raw)
		check(err)
		return r
	}
	example := func(name string) string {
		raw, err := os.ReadFile("docs/examples/automation/" + name + ".lua")
		check(err)
		return string(raw)
	}
	// Exercise the live writer grant, editor snapshot and multi-frame commit
	// through MCP. An unrelated Stage must keep its current undo history.
	run(example("motion-showcase") + "\nkaiju.motion.save{name='Showcase'}")
	run(`local m=kaiju.motion
      m.open{name='Showcase'}
      assert(m.validate{times={2.5,18.5},width=384,height=216}.valid)
      m.export{name='Poses',time=2.5,frames=2,fps=1,width=384,height=216}`)
	pose, err := h(ctx, "capture", json.RawMessage(`{"target":"motion","time":3.5,"width":384,"height":216}`))
	check(err)
	exported, err := os.ReadFile(filepath.Join(root, "Motion", "Poses", "000001.png"))
	check(err)
	if !bytes.Equal(pose.PNG, exported) {
		panic("live Motion export differs from capture after reopen")
	}
	run(`kaiju.stage.current():get('Courtyard'):delete()`)
	run(example("moving_platform"))
	run(`kaiju.animation.seek{id='Lift',time=1}
      assert(kaiju.stage.current():get('Lift').position.y==1)`)
	run(`kaiju.history.undo()`)
	run(`assert(kaiju.stage.current():get('Lift').position.y==0)
      assert(kaiju.animation.get{id='Lift'}.count==3)`)
	doc, err := authoring.Open(root, "Main")
	check(err)
	_, err = doc.Animation("animation.get", session.Args{"id": "Lift"})
	doc.Close()
	check(err)
	const obj = "o Flag\nv 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvt 1 0\nvt 0 1\nvn 0 0 1\nf 1/1/1 2/2/1 3/3/1\n"
	check(os.WriteFile(filepath.Join(root, "Flag.obj"), []byte(obj), 0600))
	run(`local plan=kaiju.assets.plan_import{source='Flag.obj'}
      kaiju.assets.import{source=plan.source,revision=plan.revision}`)
	run(`local asset=kaiju.assets.get('Content/Flag.obj')
      local s=kaiju.stage.current()
      s:create('mesh',{name='Flag',mesh=asset,position=vec3(0,0,1)})
      assert(s:get('Flag').kind=='mesh')
      kaiju.viewport.frame_all()`)
	r := run(example("hud"))
	img, err := png.Decode(bytes.NewReader(r.PNG))
	check(err)
	// Verify that capture includes the light label in the upper left. A
	// viewport computed without CSS transforms can contain only the backdrop.
	bright := 0
	for y := 0; y < min(img.Bounds().Dy(), 210); y++ {
		for x := 0; x < min(img.Bounds().Dx(), 390); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r > 0xc000 && g > 0xc000 && b > 0xc000 {
				bright++
			}
		}
	}
	if bright < 30 {
		panic("UI preview omitted the label")
	}
	check(os.WriteFile("integration_test_automation_ui.png", r.PNG, 0600))
	run(`local ui=kaiju.ui
      ui.create{path='Content/UI/Saved.html'}
      ui.append{parent='root',tag='div',id='score',text='100'}
      ui.save{}`)
	run(`assert(kaiju.ui.inspect{path='Content/UI/Saved.html',id='score'}.text=='100')`)
}
