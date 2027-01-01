// Package scripting_workspace provides an interactive Lua editor for the
// same automation session used by MCP and the CLI.
package scripting_workspace

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
)

const (
	ID       = "scripting"
	template = "editor/ui/workspace/scripting_workspace.go.html"
	starter  = "local stage = kaiju.stage.current()\nreturn stage:summary()"
)

type Runner interface {
	RunAutomationScript(script string, done func(value any, err error)) (cancel func())
	AutomationHelp() string
}

type Workspace struct {
	common_workspace.CommonWorkspace
	editor                  editor_workspace.WorkspaceEditorInterface
	runner                  Runner
	code, result, reference *ui.TextArea
	form                    *toolForm
	cancel                  func()
	history                 []string
	cursor                  int
	draft                   string
	draftRecorded           bool
	savedScripts            map[string]bool
	recording               *recording
	recorded                bool
	variations              []variation
	selected                int
}

func init() { editor_workspace_registry.Register(&Workspace{}) }

func (w *Workspace) ID() string                         { return ID }
func (w *Workspace) DisplayName() string                { return "Scripting" }
func (w *Workspace) IsRequired() bool                   { return false }
func (w *Workspace) Hotkeys() []common_workspace.HotKey { return nil }

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.editor = ed
	w.runner, _ = ed.(Runner)
	return nil
}

func (w *Workspace) element(id string) *document.Element {
	e, _ := w.Doc.GetElementById(id)
	return e
}

func (w *Workspace) Open() {
	// Loading a project shouldn't initialize scripting controls or a VM.
	if w.Doc == nil {
		err := w.InitializeWithUI(w.editor.Host(), template, nil, map[string]func(*document.Element){
			"runScript":         func(*document.Element) { w.run(false) },
			"previewScript":     func(*document.Element) { w.run(true) },
			"review":            func(*document.Element) { w.review("") },
			"previousVariation": func(*document.Element) { w.showVariation(w.selected - 1) },
			"nextVariation":     func(*document.Element) { w.showVariation(w.selected + 1) },
			"accept":            func(*document.Element) { w.resolve(true) },
			"discard":           func(*document.Element) { w.resolve(false) },
			"cancelScript": func(*document.Element) {
				if w.cancel != nil {
					w.cancel()
				}
			},
			"copyScript": func(*document.Element) {
				if script, ok := w.currentScript(); ok {
					w.Host.Window.CopyToClipboard(script)
				}
			},
			"editTool": func(*document.Element) {
				if script, ok := w.currentScript(); ok {
					w.LoadTool(script)
				}
			},
			"closeTool": func(*document.Element) {
				w.closeToolForm()
				w.status(w.Host.Messages.Label("editor.studio.draft", "Draft"))
			},
			"copyResult":     func(*document.Element) { w.Host.Window.CopyToClipboard(w.result.Text()) },
			"previousScript": func(*document.Element) { w.browse(-1) },
			"nextScript":     func(*document.Element) { w.browse(1) },
			"searchHelp":     w.search,
			"recordScript":   w.record,
			"saveExtension":  w.saveExtension,
		})
		if err != nil {
			w.UiMan.Shutdown()
			slog.Error("Failed to open scripting workspace", "error", err)
			return
		}
		w.code = w.element("script").UI.ToTextArea()
		w.result = w.element("result").UI.ToTextArea()
		w.reference = w.element("reference").UI.ToTextArea()
		w.element("toolForm").UI.Hide()
		w.element("toolField").UI.Hide()
		w.code.SetWrap(false)
		w.code.SetTextWithoutEvent(starter)
		w.result.SetReadOnly(true)
		w.reference.SetReadOnly(true)
		// Let the reference wrap long Lua examples at the actual pane width.
		w.reference.SetWrap(true)
		w.result.SetWrap(false)
		w.controls()
	}
	w.CommonOpen()
	w.RefreshToolForm()
	w.search(w.element("search"))
}

func (w *Workspace) Close() {
	if w.Doc != nil {
		w.CommonClose()
	}
}

func (w *Workspace) Shutdown() {
	if w.cancel != nil {
		w.cancel()
	}
	if w.recording != nil {
		w.editor.Actions().OnExecuted.Remove(w.recording.subscription)
	}
	if w.Doc != nil {
		w.CommonShutdown()
	}
	*w = Workspace{}
}

func (w *Workspace) controls() {
	disabled := func(id string, state bool) {
		button := w.element(id)
		if button.UI.IsDisabled() == state {
			return
		}
		button.UI.SetDisabled(state)
		if state {
			w.Doc.SetElementClasses(button, "disabled")
		} else if id == "run" {
			w.Doc.SetElementClasses(button, "primary")
		} else {
			w.Doc.SetElementClasses(button)
		}
	}
	unavailable := w.cancel != nil || w.runner == nil || w.recording != nil
	disabled("run", unavailable)
	disabled("preview", unavailable)
	disabled("review", unavailable)
	disabled("record", w.cancel != nil || w.form != nil)
	disabled("saveExtension", unavailable || w.form != nil || !w.recorded)
	disabled("cancel", w.cancel == nil)
	disabled("previous", w.cursor == 0)
	disabled("next", w.cursor == len(w.history))
	disabled("previousVariation", unavailable || w.selected <= 0)
	disabled("nextVariation", unavailable || w.selected+1 >= len(w.variations))
	disabled("accept", unavailable || len(w.variations) == 0)
	disabled("discard", unavailable || len(w.variations) == 0)
}

func (w *Workspace) status(text string) { w.element("status").InnerLabel().SetText(text) }

func (w *Workspace) LoadTool(script string) {
	if w.Doc == nil {
		return
	}
	w.closeToolForm()
	w.remember(w.code.Text())
	w.code.SetTextWithoutEvent(script)
	w.recorded = false
	w.status(w.Host.Messages.Label("editor.studio.editParametersAndChooseRun", "Edit parameters and choose Run"))
	w.controls()
}

func (w *Workspace) run(preview bool) {
	if w.cancel != nil || w.runner == nil || w.recording != nil {
		return
	}
	script, ok := w.currentScript()
	if !ok {
		return
	}
	if strings.TrimSpace(script) == "" {
		w.status(w.Host.Messages.Label("editor.studio.enterALuaScript", "Enter a Lua script"))
		return
	}
	w.remember(script)
	if preview {
		name := "Draft " + time.Now().Format("15-04-05.000")
		w.execute(fmt.Sprintf("kaiju.history.preview(%q)\n%s", name, script), func(any) {
			w.review(name)
		})
		return
	}
	w.execute(script, func(value any) {
		w.status(w.Host.Messages.Label("editor.studio.completed", "Completed"))
		w.result.SetTextWithoutEvent(formatResult(value))
		w.search(w.element("search"))
	})
}

func (w *Workspace) execute(script string, done func(any)) {
	if w.cancel != nil || w.runner == nil || w.recording != nil {
		return
	}
	w.variations, w.selected = nil, 0
	w.status(w.Host.Messages.Label("editor.studio.running", "Running"))
	w.result.SetTextWithoutEvent("")
	doc := w.Doc
	w.cancel = w.runner.RunAutomationScript(script, func(value any, err error) {
		// The workspace may have been disabled and reinitialized.
		if w.Doc != doc {
			return
		}
		w.cancel = nil
		w.controls()
		if err != nil {
			w.status(w.Host.Messages.Label("editor.studio.stopped", "Stopped"))
			w.result.SetTextWithoutEvent(err.Error())
			return
		}
		done(value)
	})
	w.controls()
}

func formatResult(value any) string {
	var output string
	if data, ok := value.(map[string]any); ok {
		if out, ok := data["output"].(string); ok {
			if data["action"] != nil {
				if data["value"] == nil || data["value"] == true {
					value = data["action"]
				} else {
					value = map[string]any{"value": data["value"], "action": data["action"]}
				}
			} else if data["value"] != nil {
				value = data["value"]
			} else if data["changes"] != nil {
				value = data["changes"]
			} else {
				return out
			}
			output = out
		}
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return output + fmt.Sprint(value)
	}
	return output + string(b)
}

func (w *Workspace) remember(script string) {
	if len(w.history) == 0 || w.history[len(w.history)-1] != script {
		w.history = append(w.history, script)
		if len(w.history) > 32 {
			w.history[0] = ""
			w.history = w.history[1:]
		}
	}
	w.cursor = len(w.history)
}

func (w *Workspace) browse(delta int) {
	w.closeToolForm()
	if w.cursor == len(w.history) {
		w.draft = w.code.Text()
		w.draftRecorded = w.recorded
	}
	w.cursor = max(0, min(len(w.history), w.cursor+delta))
	if w.cursor == len(w.history) {
		w.code.SetTextWithoutEvent(w.draft)
		w.recorded = w.draftRecorded
		w.status(w.Host.Messages.Label("editor.studio.draft", "Draft"))
	} else {
		w.code.SetTextWithoutEvent(w.history[w.cursor])
		w.recorded = false
		w.status(fmt.Sprintf("%s %d / %d", w.Host.Messages.Label("editor.studio.infoHistory", "History"), w.cursor+1, len(w.history)))
	}
	w.controls()
}

// Give compact Lua argument lists and tables natural wrap points without
// changing commas in quoted arguments or inserting hard line breaks.
func wrapHelpArgs(usage string) string {
	var out strings.Builder
	var quote byte
	for i := 0; i < len(usage); i++ {
		ch := usage[i]
		out.WriteByte(ch)
		if quote != 0 {
			if ch == '\\' && i+1 < len(usage) {
				i++
				out.WriteByte(usage[i])
			} else if ch == quote {
				quote = 0
			}
		} else if ch == '"' || ch == '\'' {
			quote = ch
		} else if ch == ',' && i+1 < len(usage) && usage[i+1] != ' ' {
			out.WriteByte(' ')
		}
	}
	return out.String()
}

func (w *Workspace) search(e *document.Element) {
	if w.runner == nil {
		w.reference.SetTextWithoutEvent(w.Host.Messages.Label("editor.studio.automationIsUnavailableInThisSession", "Automation is unavailable in this session."))
		return
	}
	query := e.UI.ToInput().Text()
	lines := strings.Split(strings.TrimSpace(w.runner.AutomationHelp()), "\n")
	var matches []string
	for _, line := range lines {
		name, usage, _ := strings.Cut(line, "  ")
		text := referenceUsage(w.Host.Messages, name, usage)
		if klib.ContainsAllTokens(line, query) || (text != usage && klib.ContainsAllTokens(name+" "+text, query)) {
			matches = append(matches, name, wrapHelpArgs(text), "")
		}
	}
	if len(matches) == 0 {
		matches = []string{w.Host.Messages.Label("editor.studio.reportNoOps", "No matching operations.")}
	}
	w.reference.SetTextWithoutEvent(strings.Join(matches, "\n"))
	w.reference.SetScrollY(0)
}
