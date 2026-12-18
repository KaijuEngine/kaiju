package editor

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace/dialogue_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

const panelIDPrefix = "lua."

// Lua workspaces belong to one editor. Never retain a project's extensions
// or their event handlers in the package-global Go workspace registry.
func (ed *Editor) registeredWorkspaces() []editor_workspace.Workspace {
	all := editor_workspace_registry.All()
	if ed.initializedWorkspaces == nil && ed.extensionPanels != nil {
		// A partial editor (e.g. an integration session) supplies its own
		// workspace instances and doesn't initialize the global registry.
		all = nil
		for _, id := range slices.Sorted(maps.Keys(ed.activeWorkspaces)) {
			w := ed.activeWorkspaces[id]
			if _, panel := w.(*extensionPanel); !panel && id != dialogue_workspace.ID {
				all = append(all, w)
			}
		}
	}
	if ed.dialoguePlugin != nil {
		all = append(all, ed.dialoguePlugin)
	}
	for _, id := range slices.Sorted(maps.Keys(ed.extensionPanels)) {
		all = append(all, ed.extensionPanels[id])
	}
	return all
}

// RegisteredWorkspace includes disabled tabs so Settings can re-enable them.
func (ed *Editor) RegisteredWorkspace(id string) (editor_workspace.Workspace, bool) {
	if ed.dialoguePlugin != nil && id == ed.dialoguePlugin.ID() {
		return ed.dialoguePlugin, true
	}
	if w := ed.extensionPanels[id]; w != nil {
		return w, true
	}
	return editor_workspace_registry.Get(id)
}

func (ed *Editor) refreshExtensionPanels() {
	next := make(map[string]*extensionPanel)
	for _, info := range ed.LuaExtensionTools() {
		if info.UI.Workspace == "" {
			continue
		}
		id := panelIDPrefix + info.ID
		if _, exists := editor_workspace_registry.Get(id); exists {
			ed.extensions.report("workspace ID already in use: " + id)
			continue
		}
		def := ed.extensions.active[info.ID]
		w := ed.extensionPanels[id]
		if w == nil {
			w = &extensionPanel{editor: ed}
		}
		if w.definition != def {
			if w.definition != nil {
				ed.actions.Unregister(openWorkspaceActionID(id))
				w.Shutdown()
			}
			w.definition, w.info = def, info
			if ed.currentWorkspace == w {
				w.Open()
			}
		}
		next[id] = w
	}
	for id := range ed.extensionPanels {
		if next[id] == nil {
			ed.actions.Unregister(openWorkspaceActionID(id))
		}
	}
	if len(ed.extensionPanels) == 0 && len(next) == 0 && ed.initializedWorkspaces == nil {
		return
	}
	ed.extensionPanels = next
	if ed.activeWorkspaces == nil {
		ed.activeWorkspaces = make(map[string]editor_workspace.Workspace)
	}
	ed.reconcileWorkspaces()
	if ed.initializedWorkspaces != nil {
		ed.initializeWorkspaces()
	}
	if _, panel := ed.currentWorkspace.(*extensionPanel); panel && next[ed.workspaceState] == nil {
		ed.workspaceState, ed.currentWorkspace = WorkspaceStateNone, nil
		ed.setWorkspaceState(ed.firstSelectableWorkspaceID())
	}
}

type extensionPanel struct {
	common_workspace.CommonWorkspace
	editor     *Editor
	definition *session.PreparedExtension
	info       session.ToolInfo
	cancel     context.CancelFunc
}

func (w *extensionPanel) ID() string                                               { return panelIDPrefix + w.info.ID }
func (w *extensionPanel) DisplayName() string                                      { return w.info.UI.Workspace }
func (*extensionPanel) IsRequired() bool                                           { return false }
func (*extensionPanel) Hotkeys() []common_workspace.HotKey                         { return nil }
func (*extensionPanel) Initialize(editor_workspace.WorkspaceEditorInterface) error { return nil }
func (w *extensionPanel) PanelDocument() *document.Document                        { return w.Doc }

func (w *extensionPanel) Open() {
	if w.Doc == nil {
		panel, err := session.ParseExtensionPanel(w.info.UI.HTML, w.info.UI.CSS)
		if err != nil {
			w.editor.extensions.report(err.Error())
			return
		}
		handlers := make(map[string]func(*document.Element))
		var doc *document.Document
		for _, name := range panel.Actions {
			handlers[name] = func(button *document.Element) {
				if doc == w.Doc {
					w.click(button)
				}
			}
		}
		w.Host = w.editor.host
		w.UiMan.Init(w.Host)
		source := fmt.Sprintf(panelDocument, panel.CSS, panel.HTML)
		doc = markup.DocumentFromHTMLString(&w.UiMan, source, "", nil, handlers, nil)
		editor_theme.StyleNativeControls(doc)
		w.Doc = doc
		w.Doc.GetElementsByTagName("body")[0].UIPanel.SetSortKey(-1)
		w.Doc.SetupInputTabIndexs()
		w.loadInputs(w.editor.extensionPreferences(w.info.ID))
	}
	w.CommonOpen()
	if w.editor.blurred > 0 {
		w.Blur()
	}
}

func (w *extensionPanel) Close() {
	if w.Doc != nil {
		w.CommonClose()
	}
}

func (w *extensionPanel) Shutdown() {
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
	w.CommonShutdown()
}

func (w *extensionPanel) loadInputs(prefs session.Args) {
	for _, e := range w.Doc.GetElementsByTagName("input") {
		id := e.Attribute("id")
		value, exists := prefs[id]
		if !exists {
			if e.HasAttribute("value") || e.HasAttribute("checked") {
				continue
			}
			value = w.info.Parameters[id]["default"]
		}
		if value == nil {
			continue
		}
		if e.Attribute("type") == "checkbox" {
			e.UI.ToCheckbox().SetCheckedWithoutEvent(value == true)
		} else {
			e.UI.ToInput().SetTextWithoutEvent(fmt.Sprint(value))
		}
	}
}

func (ed *Editor) setExtensionPanelStatus(id, message string) {
	if w := ed.extensionPanels[panelIDPrefix+id]; w != nil && ed.currentWorkspace == w && w.cancel == nil {
		w.status(message)
	}
}

func (w *extensionPanel) status(message string) {
	if w.Doc != nil {
		status, _ := w.Doc.GetElementById("_panelStatus")
		status.InnerLabel().SetText(message)
	}
}

func (w *extensionPanel) click(button *document.Element) {
	if w.Doc == nil || w.cancel != nil || w.editor.currentWorkspace != w {
		return
	}
	raw := session.Args{}
	for _, e := range w.Doc.GetElementsByTagName("input") {
		if e.Attribute("type") == "checkbox" {
			raw[e.Attribute("id")] = e.UI.ToCheckbox().IsChecked()
		} else {
			raw[e.Attribute("id")] = e.UI.ToInput().Text()
		}
	}
	values, err := w.info.PanelValues(raw)
	if err != nil {
		w.status(err.Error())
		return
	}
	doc := w.Doc
	w.status("Running…")
	data := session.Args{"action": button.Attribute("onclick"), "values": values}
	w.cancel = w.editor.runExtensionEvent(w.info.ID, "panel", data, func(result session.Args, err error) {
		if w.Doc != doc {
			return
		}
		w.cancel = nil
		if err != nil {
			w.status(err.Error())
		} else if message, _ := result["message"].(string); message != "" {
			w.status(message)
		} else {
			w.status("Completed")
		}
	})
}

const panelDocument = `<!DOCTYPE html>
<html data-kaiju-trim-indent>
<head><link rel="stylesheet" href="kaiju:theme" />
<link rel="stylesheet" href="editor/ui/base.css" />
<style>
#_panel {
	position: absolute; top: var(--ed-menu-bar-height);
	width: 100%%; height: calc(100%% - var(--ed-menu-bar-height) - var(--ed-status-bar-height));
	background-color: var(--panel);
}
#_panelFields { height: calc(100%% - var(--field)); width: 100%%; overflow-y: auto; padding: 8px; }
#_panelFields button { width: 140px; background-color: var(--red); color: white; border: none; }
#_panelFields button:hover { background-color: var(--red-hover); }
#_panelFields input[type="text"] { width: 200px; }
#_panelStatus { height: var(--field); width: 100%%; padding: 4px 8px; color: var(--subtle); background-color: var(--base); }
%s
</style></head>
<body><div id="_panel"><div id="_panelFields">%s</div><div id="_panelStatus">Ready</div></div></body>
</html>`
