//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_workspace/scripting_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["scripting-workspace"] = testScriptingWorkspace }

// The temporary editor has no automation server. Drive the real script session
// directly with a private document and marshal results back to the main thread.
type scriptTestEditor struct {
	*renderGraphWorkspaceTestEditor
	handle mcp.Handler
	help   string
}

func (e *scriptTestEditor) AutomationHelp() string { return e.help }
func (e *scriptTestEditor) RunAutomationScript(script string, done func(any, error)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer cancel()
		raw, _ := json.Marshal(map[string]string{"script": script})
		result, err := e.handle(ctx, "execute", raw)
		e.host.RunOnMainThread(func() { done(result.Data, err) })
	}()
	return cancel
}

func testScriptingWorkspace(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) { ed.cleanup(); panic("scripting-workspace: " + msg) }
	offline := &automation.Offline{Current: &automation.Document{Name: "Test", Cache: ed.Cache()}}
	s := automation.Session("headless", offline, automation.Permissions{})
	test := &scriptTestEditor{renderGraphWorkspaceTestEditor: ed, handle: s.Handler()}
	for _, op := range s.Operations {
		test.help += op.Name + "  " + op.Usage + "\n"
	}
	var w scripting_workspace.Workspace
	if err := w.Initialize(test); err != nil {
		fail(err.Error())
	}
	w.Open()
	host.Updater.AddUpdate(w.Update)
	element := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			fail("missing " + id)
		}
		return e.UI
	}
	script := element("script").ToTextArea()
	result := element("result").ToTextArea()
	run := element("run")
	wait := func(done func()) {
		var poll func()
		poll = func() {
			if run.IsDisabled() {
				host.RunNextFrame(poll)
				return
			}
			done()
		}
		host.RunAfterFrames(3, poll)
	}
	const draft = "local stage = kaiju.stage.current()\nreturn stage:create('cube', {name='Preview'})"
	steps := []struct {
		button, code, output string
		entities             int
	}{
		{"run", "kaiju.history.preview('Alternative')\nreturn kaiju.stage.current():create('plane')", "", 0},
		{"preview", draft, "Added 1", 0},
		{"previousVariation", "", "Alternative", 0},
		{"nextVariation", "", "Preview", 0},
		{"accept", "", "Accepted", 1},
		{"review", "", "Alternative", 1},
		{"discard", "", "Discarded", 1},
		{"run", "return kaiju.history.undo()", "", 0},
	}
	var step func()
	step = func() {
		if len(steps) == 0 {
			w.Close()
			w.Shutdown()
			ed.cleanup()
			fmt.Println("scripting-workspace passed")
			os.Exit(0)
		}
		current := steps[0]
		steps = steps[1:]
		if current.code != "" {
			script.SetTextWithoutEvent(current.code)
		}
		button := element(current.button)
		if button.IsDisabled() {
			fail(current.button + " disabled: " + result.Text())
		}
		button.ExecuteEvent(ui.EventTypeClick)
		wait(func() {
			if !strings.Contains(result.Text(), current.output) || len(offline.Current.Stage.Entities) != current.entities {
				fail(current.button + ": " + result.Text())
			}
			if current.button != "run" && script.Text() != draft {
				fail("draft overwritten")
			}
			if current.button == "nextVariation" {
				takeScreenshotToFile(host, "integration_test_scripting_workspace.png")
			}
			step()
		})
	}
	host.RunAfterFrames(600, func() { fail("timeout") })
	host.RunAfterFrames(6, func() {
		if !strings.Contains(element("reference").ToTextArea().Text(), "stage.create") {
			fail("missing API documentation")
		}
		step()
	})
}
