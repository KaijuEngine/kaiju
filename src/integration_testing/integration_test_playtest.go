//go:build editor && debug

package integration_testing

import (
	"bytes"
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
			invoke("execute", session.Args{"script": `local sdk=kaiju.sdk
				local r=sdk.search{query="engine.Host",limit=1}
				assert(sdk.describe{symbol=r.matches[1].symbol}.importPath=="kaijuengine.com/engine")`})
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
			var baseline string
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
						result := invoke("inspect", session.Args{"query": "playtest.results", "params": session.Args{"jobId": id}})["result"].(session.Args)
						report := result["report"].(session.Args)
						if result["final"] != true || result["state"] != want || report["profile"] != profile || report["revision"] != status["revision"] {
							panic(fmt.Sprint(result))
						}
						checkFrame := func(args session.Args, name string) {
							raw, err := json.Marshal(args)
							if err != nil {
								panic(err)
							}
							frame, err := call(ctx, "capture", raw)
							if err != nil {
								panic(err)
							}
							saved, err := os.ReadFile(filepath.Join(dir, name))
							if err != nil || len(frame.PNG) == 0 || !bytes.Equal(frame.PNG, saved) {
								panic(fmt.Sprintf("playtest capture mismatch: %s (%v)", name, err))
							}
						}
						checkFrame(session.Args{"target": "playtest", "jobId": id}, "final.png")
						for _, checkpoint := range result["checkpoints"].([]any) {
							checkFrame(session.Args{"target": "playtest", "jobId": id, "checkpoint": checkpoint}, "frames/"+checkpoint.(string)+".png")
						}
						if opts, ok := result["captures"].(session.Args)["sheet"].(session.Args); ok && want == "succeeded" {
							if baseline != "" {
								opts["against"] = baseline
							}
							raw, err := json.Marshal(opts)
							if err != nil {
								panic(err)
							}
							sheet, err := call(ctx, "capture", raw)
							if err != nil {
								panic(err)
							}
							if len(sheet.PNG) == 0 {
								panic("missing playtest sheet")
							}
							if err := os.WriteFile(filepath.Join(dir, "sheet.png"), sheet.PNG, 0600); err != nil {
								panic(err)
							}
							baseline = id.(string)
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
