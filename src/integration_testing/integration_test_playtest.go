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
)

// Set KAIJU_PLAYTEST_PROJECT to a disposable trusted project with a saved
// entry point and Playtest/default.lua. The integration builds and runs it.
func init() { tests["playtest"] = integrationPlaytest }
func integrationPlaytest(host *engine.Host) {
	root := os.Getenv("KAIJU_PLAYTEST_PROJECT")
	if !filepath.IsAbs(root) {
		panic("set KAIJU_PLAYTEST_PROJECT to an absolute test project path")
	}
	call, closeEditor, err := editor.IntegrationPlaytest(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(5, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			defer cancel()
			invoke := func(tool string, args session.Args) session.Args {
				raw, err := json.Marshal(args)
				if err != nil {
					panic(err)
				}
				r, err := call(ctx, tool, raw)
				if err != nil {
					panic(err)
				}
				if tool == "help" {
					return nil
				}
				data, err := json.Marshal(r.Data)
				if err != nil {
					panic(err)
				}
				var result session.Args
				if err = json.Unmarshal(data, &result); err != nil {
					panic(err)
				}
				return result
			}
			invoke("inspect", session.Args{"query": "session"})
			invoke("help", session.Args{"query": "editor.runPlaytest"})
			invoke("execute", session.Args{"script": "kaiju.viewport.camera{width=640,height=360}"})
			preview, err := call(ctx, "capture", json.RawMessage(`{"target":"editor","settle":5}`))
			if err != nil {
				panic(err)
			}
			if err := os.WriteFile(filepath.Join(root, "build", "playtest-stage.png"), preview.PNG, 0600); err != nil {
				panic(err)
			}
			invoke("execute", session.Args{"script": "kaiju.viewport.camera{}"})
			viewport, err := call(ctx, "capture", json.RawMessage(`{"target":"viewport","settle":4}`))
			if err != nil {
				panic(err)
			}
			if err := os.WriteFile(filepath.Join(root, "build", "playtest-viewport.png"), viewport.PNG, 0600); err != nil {
				panic(err)
			}
			run := func(profile string, want string) {
				args := fmt.Sprintf("('editor.runPlaytest',{profile=%q})", profile)
				invoke("execute", session.Args{"script": "assert(actions.can_run" + args + ".ok)"})
				r := invoke("execute", session.Args{"script": "actions.run" + args})
				id := r["action"].(session.Args)["data"].(session.Args)["jobId"]
				for {
					time.Sleep(200 * time.Millisecond)
					status := invoke("inspect", session.Args{"query": "actions.status", "params": session.Args{"id": id}})["result"].(session.Args)
					if status["state"] == "failed" || status["state"] == "succeeded" {
						fmt.Println("Playtest", profile, status)
						if status["state"] != want {
							panic(fmt.Sprint(status))
						}
						dir := filepath.Dir(filepath.Join(root, status["report"].(string)))
						for _, name := range []string{"report.json", "final.png", "game.log"} {
							if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
								panic(err)
							}
						}
						return
					}
				}
			}
			run("default", "succeeded")
			run("default", "succeeded")
			if _, err := os.Stat(filepath.Join(root, "Playtest", "fail.lua")); err == nil {
				run("fail", "failed")
			}
			host.RunOnMainThread(func() { closeEditor(); fmt.Println("playtest integration passed"); os.Exit(0) })
		}()
	})
}
