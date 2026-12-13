//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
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
	tools  session.Toolbox
}

func (e *scriptTestEditor) LookupScriptTool(name string) (session.ToolInfo, bool) {
	return e.tools.Lookup(name)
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
	test := &scriptTestEditor{renderGraphWorkspaceTestEditor: ed}
	s.Tools = &test.tools
	test.handle = s.Handler()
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
	testForm := func() {
		const source = `return kaiju.editor.tool{
			name="Generate Blocks",
			parameters={count={type="int",default=2,min=1,max=4},enabled={type="bool",default=true},
				label={type="string",default="Stone"},material={type="material"},spacing={type="float",default=1.5}},
			execute=function(p)
				assert(p.enabled and p.spacing==1.5 and p.material=="")
				for i=1,p.count do kaiju.stage.current():create("cube",{name=p.label .. i}) end
			end
		}`
		const id = "example.blocks"
		p, err := session.PrepareExtension(context.Background(), id, source)
		if err != nil {
			fail(err.Error())
		}
		test.tools.InstallExtension(p)
		original := script.Text()
		w.LoadToolForm(p.Info())
		host.RunAfterFrames(6, func() {
			fields, _ := w.Doc.GetElementById("toolFields")
			if len(fields.Children) != 7 || script.Base().IsActive() {
				fail("parameter form not displayed")
			}
			count := fields.Children[2].Children[1].UI.ToInput()
			if count.Text() != "2" || !count.Base().IsActive() {
				fail("missing count default")
			}
			takeScreenshotToFile(host, "integration_test_scripting_tool.png")
			count.SetTextWithoutEvent("7")
			run.ExecuteEvent(ui.EventTypeClick)
			if !strings.Contains(result.Text(), "count") || run.IsDisabled() {
				fail("out-of-range input accepted")
			}
			count.SetTextWithoutEvent("3")
			element("preview").ExecuteEvent(ui.EventTypeClick)
			wait(func() {
				if !strings.Contains(result.Text(), "Added 3") || len(offline.Current.Stage.Entities) != 0 {
					fail("preview form: " + result.Text())
				}
				element("accept").ExecuteEvent(ui.EventTypeClick)
				wait(func() {
					if len(offline.Current.Stage.Entities) != 3 {
						fail("accept form: " + result.Text())
					}
					test.tools.RemoveExtension(id)
					w.RefreshToolForm()
					if script.Text() != original || !script.Base().IsActive() || len(fields.Children) != 2 {
						fail("tool removal did not restore script draft")
					}
					w.Close()
					w.Shutdown()
					ed.cleanup()
					fmt.Println("scripting-workspace passed")
					os.Exit(0)
				})
			})
		})
	}
	var step func()
	step = func() {
		if len(steps) == 0 {
			testForm()
			return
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
