//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
)

// Use an isolated project saved by docs/examples/automation/navigation_stage.lua.
func init() { tests["navigation-play"] = integrationNavigationPlay }

func integrationNavigationPlay(host *engine.Host) {
	root := os.Getenv("KAIJU_PLAYTEST_PROJECT")
	if !filepath.IsAbs(root) {
		panic("set KAIJU_PLAYTEST_PROJECT to the disposable navigation project")
	}
	ed, attach, closeEditor, err := editor.IntegrationLivePreview(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(12, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			type args = session.Args
			must := func(e error) {
				if e != nil {
					panic(e)
				}
			}
			call := func(h mcp.Handler, tool string, a args) args {
				raw, err := json.Marshal(a)
				must(err)
				r, err := h(ctx, tool, raw)
				must(err)
				raw, err = json.Marshal(r.Data)
				must(err)
				var result args
				must(json.Unmarshal(raw, &result))
				return result
			}
			run := func(h mcp.Handler, s string) args { return call(h, "execute", args{"script": s}) }
			action := func(id string) args {
				result := run(ed, fmt.Sprintf("return actions.run(%q)", id))
				a, ok := result["action"].(args)
				if !ok || a["ok"] != true {
					panic(fmt.Sprint(result))
				}
				return a["data"].(args)
			}
			call(ed, "inspect", args{"query": "session"})
			run(ed, "local report=kaiju.project.validate(); assert(report.valid and report.editableMaterials==report.materials)")
			run(ed, "assert(kaiju.stage.current():get('Walker')); kaiju.viewport.frame_all()")
			const request = "('editor.runCurrentStage',{aiDriver=true,startPaused=true})"
			run(ed, "assert(actions.can_run"+request+".ok)")
			launch := run(ed, "actions.run"+request)["action"].(args)["data"].(args)
			for {
				time.Sleep(200 * time.Millisecond)
				job := call(ed, "inspect", args{"query": "actions.status", "params": args{"id": launch["jobId"]}})["result"].(args)
				if job["state"] == "succeeded" {
					break
				}
				if job["state"] == "failed" {
					panic(fmt.Sprint(job))
				}
			}
			game, _, err := attach(launch["jobId"].(string))
			must(err)
			closed := false
			defer func() {
				if closed {
					return
				}
				quit, stop := context.WithTimeout(context.Background(), 3*time.Second)
				defer stop()
				_, _ = game(quit, "execute", json.RawMessage(`{"script":"kaiju.game.quit()"}`))
			}()
			action("stage.liveGamePreview")
			wait := func(check func(args) bool) args {
				for i := 0; ; i++ {
					time.Sleep(300 * time.Millisecond)
					r := action("stage.gamePreviewStatus")
					if i == 3 || i == 20 {
						fmt.Println("preview", r)
					}
					if check(r) {
						return r
					}
					if r["state"] == "disconnected" || r["state"] == "off" || i >= 48 {
						panic(fmt.Sprint(r))
					}
				}
			}
			wait(func(r args) bool { return r["state"] == "live" })
			call(game, "inspect", args{"query": "session"})
			run(game, "kaiju.game.pause();kaiju.game.step(4)")
			capture := func(h mcp.Handler, target, name string) {
				r, err := h(ctx, "capture", json.RawMessage(fmt.Sprintf(`{"target":%q,"settle":4}`, target)))
				must(err)
				if len(r.PNG) == 0 {
					panic("empty capture")
				}
				must(os.WriteFile("integration_test_navigation_play_"+name+".png", r.PNG, 0600))
			}
			capture(game, "game", "off")
			run(ed, "kaiju.navigation.overlay{panel=true,clearance=true,avoidance=true,xRay=true,start={12,0,2},goal={20,0,2}}")
			action("stage.playNavigation")
			probe := func(want, name string) {
				wait(func(r args) bool {
					stats, _ := r["navigationStats"].(args)
					p, _ := stats["probe"].(args)
					n, _ := stats["primitives"].(float64)
					return n > 0 && p["status"] == want
				})
				capture(game, "game", name)
			}
			probe("blocked", "blocked")
			run(game, "local g=kaiju.game; g.move_to{id='Walker',goal={20,0,2}}; g.step(4); assert(g.nav_status{id='Walker'}.status=='blocked'); g.set_silhouette{id='Door',enabled=false}; g.step(60); assert(g.find('Walker').position[1]>12)")
			probe("ready", "ready")
			capture(ed, "editor", "inset")
			run(game, `
				local g=kaiju.game
				g.step(240)
				local walker=g.nav_status{id="Walker"}
				assert(walker.status=="arrived" and walker.position[1]>19)
				g.set_silhouette{id="Door",enabled=true}
				g.step(4)
				assert(g.nav_probe{start={2,0,2},goal={12,0,2}}.status=="unreachable")
			`)
			probe("blocked", "closed_again")
			action("stage.playNavigation")
			wait(func(r args) bool { return r["navigation"] == false && r["navigationStats"] == nil })
			run(game, "assert(not kaiju.game.nav_overlay_status().visible)")
			action("stage.stopGamePreview")
			run(game, "kaiju.game.quit()")
			closed = true
			fmt.Println("navigation-play passed", launch["jobId"])
			host.RunOnMainThread(func() { closeEditor(); os.Exit(0) })
		}()
	})
}
