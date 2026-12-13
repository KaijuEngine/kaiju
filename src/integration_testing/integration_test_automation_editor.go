//go:build editor && debug

package integration_testing

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
)

func init() { tests["automation-editor"] = integrationAutomationEditor }

// Drive the live adapter over an authenticated ephemeral MCP listener, then
// reopen the saved stage independently of the editor to check interoperability.
func integrationAutomationEditor(host *engine.Host) {
	root, err := os.MkdirTemp("", "kaiju-automation-")
	if err != nil {
		panic(err)
	}
	for _, dir := range []string{"Content", "database", "database/stock", "src", "kaiju", "kaiju/engine_entity_data"} {
		if err = os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			panic(err)
		}
	}
	if err = os.WriteFile(filepath.Join(root, "database", "project.json"), []byte(`{"Name":"Fixture"}`), 0600); err != nil {
		panic(err)
	}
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
			shot, err := h(ctx, "capture", json.RawMessage(`{"target":"viewport","settle":4}`))
			check(err)
			if len(shot.PNG) == 0 {
				panic("no capture")
			}
			check(os.WriteFile("integration_test_automation_editor.png", shot.PNG, 0600))
			doc, err := authoring.Open(root, "Main")
			check(err)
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
			cancel()
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("automation-editor passed"); os.Exit(0) })
		}()
	})
}
