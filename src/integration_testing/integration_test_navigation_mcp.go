//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/navpreview"
	"kaijuengine.com/engine"
)

func init() { tests["navigation-mcp"] = integrationNavigationMCP }

// Use a disposable live editor. Verify preview publication, path invalidation,
// and captures through the same authenticated listener used by MCP clients.
func integrationNavigationMCP(host *engine.Host) {
	root := automationEditorFixture()
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	handler, cleanup, err := editor.IntegrationAutomation(host, root)
	must(err)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	token := rand.Text()
	server, err := session.Listen(ctx, 0, token, handler)
	must(err)
	h := mcp.Client("http://"+server.Addr+"/mcp", token)
	host.RunAfterFrames(6, func() {
		host.Window.Mouse.SetPosition(8, 8, float32(host.Window.Width()), float32(host.Window.Height()))
		go func() {
			defer cancel()
			call := func(tool string, args session.Args) mcp.Result {
				raw, err := json.Marshal(args)
				must(err)
				res, err := h(ctx, tool, raw)
				must(err)
				return res
			}
			call("inspect", session.Args{"query": "session"})
			call("help", session.Args{"query": "navigation.overlay"})
			run := func(s string) { call("execute", session.Args{"script": s}) }
			capture := func(target, tag string) []byte {
				r := call("capture", session.Args{"target": target, "settle": 4})
				must(os.WriteFile("integration_test_navigation_mcp_"+tag+".png", r.PNG, 0600))
				return r.PNG
			}
			wait := func(want string) {
				deadline := time.Now().Add(10 * time.Second)
				for {
					res := call("inspect", session.Args{"query": "navigation.overlay_status"})
					raw, err := json.Marshal(res.Data)
					must(err)
					var s struct{ Result navpreview.State }
					must(json.Unmarshal(raw, &s))
					if s.Result.Status == "ready" && s.Result.PathStatus == want {
						return
					}
					if time.Now().After(deadline) || s.Result.Error != "" {
						panic(fmt.Sprintf("waiting for %s: %s", want, raw))
					}
					time.Sleep(50 * time.Millisecond)
				}
			}
			src, err := os.ReadFile("docs/examples/automation/navigation_stage.lua")
			must(err)
			run(string(src))
			run("kaiju.viewport.frame_all()")
			off := capture("viewport", "off")
			run("kaiju.navigation.overlay{panel=true,xRay=true,tiles=true,clearance=true,start={12,0,2},goal={20,0,2}}")
			wait("blocked")
			capture("editor", "panel")
			run("kaiju.navigation.overlay{tab='planner',collapsed=true}")
			run("local p=kaiju.navigation.overlay_status().panel assert(p.open and p.collapsed and p.tab=='planner')")
			run("kaiju.navigation.overlay{tab='baker',collapsed=false}")
			run("local p=kaiju.navigation.overlay_status().panel assert(p.open and not p.collapsed and p.tab=='baker')")
			run("kaiju.navigation.overlay{panel=false,tiles=false}")
			blocked := capture("viewport", "blocked")
			run("local s=kaiju.stage.current() s:get('Gate').components={NavigationSilhouette={Owner=s:get('Door').id,Disabled=true}}")
			wait("ready")
			run("local state=kaiju.navigation.overlay_status() assert(state.distance>7 and not state.options.tiles and state.primitives>0)")
			ready := capture("viewport", "ready")
			if bytes.Equal(off, blocked) || bytes.Equal(ready, blocked) {
				panic("navigation overlay did not affect the viewport")
			}
			run("kaiju.history.undo()")
			wait("blocked")
			run("kaiju.navigation.overlay{heightfield=true,compact=true,contours=true,tileCache=true,regions=true,bvTree=true,nodes=true,connectivity=true,sectors=true}")
			capture("viewport", "diagnostics")
			run("assert(kaiju.navigation.overlay_status().primitives>0)")
			run("kaiju.navigation.overlay{action='clear',panel=false}")
			run("assert(not kaiju.navigation.overlay_status().options.visible)")
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("navigation-mcp passed"); os.Exit(0) })
		}()
	})
}
