/******************************************************************************/
/* menu_bar.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package menu_bar

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/create_entity_data"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"

	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type MenuBar struct {
	host          *engine.Host
	doc           *document.Document
	uiMan         ui.Manager
	selectedPopup *document.Element
	handler       MenuBarHandler
	tabs          []WorkspaceTab
	activeTabID   string
	runStageLabel string
}

type menuBarTemplateData struct {
	ShowGrid      bool
	WorkspaceTabs []WorkspaceTab
	ActiveTabID   string
	ToolGroups    map[string][]session.ToolInfo
}

type extensionHandler interface {
	LuaExtensionTools() []session.ToolInfo
	Actions() *editor_action.Service
}

func (b *MenuBar) toolGroups() map[string][]session.ToolInfo {
	handler, ok := b.handler.(extensionHandler)
	if !ok {
		return nil
	}
	groups := make(map[string][]session.ToolInfo)
	for _, info := range handler.LuaExtensionTools() {
		if group := info.UI.Menu; group != "" {
			groups[group] = append(groups[group], info)
		}
	}
	return groups
}

func (b *MenuBar) openExtension(el *document.Element) {
	b.hidePopups()
	if handler, ok := b.handler.(extensionHandler); ok {
		handler.Actions().OpenLuaExtension(el.Attribute("data-extension"))
	}
}

func (b *MenuBar) Initialize(host *engine.Host, handler MenuBarHandler) error {
	defer tracing.NewRegion("MenuBar.Initialize").End()
	b.host = host
	b.handler = handler
	b.uiMan.Init(host)
	return b.renderDocument()
}

// RebuildWorkspaceTabs replaces the menu bar's workspace tab strip with the
// given ordered list and marks activeID as selected. Called by the editor
// after workspace registration / settings changes. Re-renders the document
// (popup state is rebuilt; this is rare enough that the cost is acceptable).
func (b *MenuBar) RebuildWorkspaceTabs(tabs []WorkspaceTab, activeID string) {
	defer tracing.NewRegion("MenuBar.RebuildWorkspaceTabs").End()
	b.tabs = make([]WorkspaceTab, len(tabs))
	for i, tab := range tabs {
		tab.DisplayName = common_workspace.WorkspaceLabel(b.host.Messages, tab.ID, tab.DisplayName)
		b.tabs[i] = tab
	}
	b.activeTabID = activeID
	if err := b.renderDocument(); err != nil {
		slog.Error("failed to rebuild menu bar tabs", "error", err)
	}
}

// SetActiveTab updates the selected tab styling without rebuilding the
// document. Used on every workspace switch.
func (b *MenuBar) SetActiveTab(id string) {
	defer tracing.NewRegion("MenuBar.SetActiveTab").End()
	b.activeTabID = id
	if b.doc == nil {
		return
	}
	menu, _ := b.doc.GetElementById("menu")
	if id == "stage" {
		b.doc.SetElementClassesWithoutApply(menu, "stageMenu")
	} else {
		b.doc.SetElementClassesWithoutApply(menu)
	}
	tabs := b.doc.GetElementsByGroup("tabs")
	for i := range tabs {
		if tabs[i].Attribute("data-workspace-id") == id {
			b.doc.SetElementClassesWithoutApply(tabs[i], "workspaceTab", "tabSelected")
		} else {
			b.doc.SetElementClassesWithoutApply(tabs[i], "workspaceTab")
		}
	}
	b.doc.ApplyStyles()
}

func (b *MenuBar) renderDocument() error {
	defer tracing.NewRegion("MenuBar.renderDocument").End()
	if b.doc != nil {
		b.hidePopups()
		b.doc.Destroy()
		b.doc = nil
	}
	tplData := menuBarTemplateData{
		ShowGrid:      b.handler.Settings().ShowGrid,
		WorkspaceTabs: append([]WorkspaceTab(nil), b.tabs...),
		ActiveTabID:   b.activeTabID,
		ToolGroups:    b.toolGroups(),
	}
	doc, err := markup.DocumentFromHTMLAsset(&b.uiMan, "editor/ui/global/menu_bar.go.html",
		tplData, map[string]func(*document.Element){
			"clickLogo":       b.openMenuTarget,
			"clickFile":       b.openMenuTarget,
			"clickEdit":       b.openMenuTarget,
			"clickCreate":     b.openMenuTarget,
			"clickView":       b.openMenuTarget,
			"clickTools":      b.openMenuTarget,
			"openExtension":   b.openExtension,
			"clickHelp":       b.openMenuTarget,
			"hoverMenuTarget": b.hoverMenuTarget,
			"clickToggleGrid": b.clickToggleGrid,
			"clickViewportDisplay": func(*document.Element) {
				b.hidePopups()
				if open := b.handler.StageView().OnOpenDisplay; open != nil {
					open()
				}
			},
			"clickScreenshot":          b.clickScreenshot,
			"clickWorkspace":           b.clickWorkspace,
			"hoverWorkspace":           b.hoverWorkspace,
			"clickNewStage":            b.clickNewStage,
			"clickOpenStage":           b.clickOpenStage,
			"clickSaveStage":           b.clickSaveStage,
			"clickOpenCodeEditor":      b.clickOpenCodeEditor,
			"clickProjectEngine":       b.clickProjectEngine,
			"clickRunCurrentStage":     b.clickRunCurrentStage,
			"clickRunPlaytest":         func(*document.Element) { b.hidePopups(); b.handler.RunPlaytest() },
			"clickExportProject":       b.clickExportProject,
			"clickDuplicate":           b.clickDuplicate,
			"clickCreateTemplate":      b.clickCreateTemplate,
			"clickCreateEntityData":    b.clickCreateEntityData,
			"clickCreateHtmlUi":        b.clickCreateHtmlUi,
			"clickCreateCssStylesheet": b.clickCreateCssStylesheet,
			"clickDistanceChain":       b.clickDistanceChain,
			"clickRope":                b.clickRope,
			"clickHingeChain":          b.clickHingeChain,
			"clickNewCamera":           b.clickNewCamera,
			"clickNewEntity":           b.clickNewEntity,
			"clickNewLight":            b.clickNewLight,
			"clickAction":              b.clickAction,
			"clickCreateSphere":        b.clickCreateSphere,
			"clickCreateCube":          b.clickCreateCube,
			"clickCreateCapsule":       b.clickCreateCapsule,
			"clickCreatePlane":         b.clickCreatePlane,
			"clickCreateCylinder":      b.clickCreateCylinder,
			"clickCreateCone":          b.clickCreateCone,
			"clickCreateArrow":         b.clickCreateArrow,
			"clickAbout":               b.clickAbout,
			"clickUpdates":             func(*document.Element) { b.hidePopups(); b.handler.EditorUpdates() },
			"clickLogs":                b.clickLogs,
			"clickIssues":              b.clickIssues,
			"clickRepository":          b.clickRepository,
			"clickJoinMailingList":     b.clickJoinMailingList,
			"clickMailArchives":        b.clickMailArchives,
			"clickCreatePluginProject": b.clickCreatePluginProject,
			"clickCloseEditor":         b.clickCloseEditor,
			"popupMiss":                b.popupMiss,
		})
	if err != nil {
		return err
	}
	b.doc = doc
	if b.runStageLabel != "" {
		b.applyRunStageProgress()
	}
	b.doc.Clean()
	for _, m := range b.doc.GetElementsByClass("menuEntry") {
		target := m.Attribute("data-target")
		pop, _ := b.doc.GetElementById(target)
		b.setPopupUiPos(m, pop)
	}
	b.doc.ApplyStyles()
	b.hidePopups()
	return nil
}

func (b *MenuBar) Focus() { b.uiMan.EnableUpdate() }
func (b *MenuBar) Blur()  { b.uiMan.DisableUpdate() }

func (b *MenuBar) IsFocusedOnInput() bool {
	return b.uiMan.Group.IsFocusedOnInput()
}

func (b *MenuBar) setPopupUiPos(e *document.Element, pop *document.Element) {
	defer tracing.NewRegion("MenuBar.setPopupUiPos").End()
	t := &e.UI.Entity().Transform
	x := float32(t.WorldPosition().X()) + float32(b.uiMan.Host.Window.Width())*0.5 -
		float32(e.UI.Layout().PixelSize().X())*0.5
	b.doc.SetElementStylePropertyWithoutApply(pop, "left", fmt.Sprintf("%gpx", x/b.uiMan.Host.UIScale()))
}

func (b *MenuBar) openMenuTarget(e *document.Element) {
	defer tracing.NewRegion("MenuBar.openMenuTarget").End()
	pop := b.popupForMenuTarget(e)
	if pop == nil {
		return
	}
	if pop.UI.Entity().IsActive() {
		b.hidePopups()
		return
	}
	b.showPopup(e, pop)
}

func (b *MenuBar) hoverMenuTarget(e *document.Element) {
	defer tracing.NewRegion("MenuBar.hoverMenuTarget").End()
	if b.selectedPopup == nil {
		return
	}
	pop := b.popupForMenuTarget(e)
	if pop == nil || pop == b.selectedPopup {
		return
	}
	b.showPopup(e, pop)
}

func (b *MenuBar) popupForMenuTarget(e *document.Element) *document.Element {
	target := e.Attribute("data-target")
	pop, _ := b.doc.GetElementById(target)
	return pop
}

func (b *MenuBar) showPopup(target, pop *document.Element) {
	defer tracing.NewRegion("MenuBar.showPopup").End()
	if b.selectedPopup == nil {
		b.handler.BlurInterface()
		b.uiMan.Host.RunOnMainThread(b.Focus)
	}
	b.setPopupUiPos(target, pop)
	b.doc.ApplySubtreeStyles(pop)
	b.updateShortcuts()
	if pop.Attribute("id") == "editPopup" {
		if history, ok := b.handler.(interface{ HistoryLabels() (string, string) }); ok {
			undo, redo := history.HistoryLabels()
			for id, label := range map[string]string{"menuUndo": historyCaption(b.host.Messages, false, undo), "menuRedo": historyCaption(b.host.Messages, true, redo)} {
				entry, _ := b.doc.GetElementById(id)
				entry.InnerLabel().SetText(label)
			}
		}
	}
	if pop.Attribute("id") == "filePopup" {
		entry, _ := b.doc.GetElementById("projectEngine")
		label := b.host.Messages.Label("editor.projectEngine", "Project engine...")
		if cfg, err := b.handler.Project().EngineConfig(); err == nil {
			label = strings.TrimSuffix(label, "...") + " (" + engineModeLabel(b.host.Messages, cfg.Mode) + ")..."
		}
		entry.InnerLabel().SetText(label)
	}
	if pop.Attribute("id") == "viewPopup" {
		display, _ := b.doc.GetElementById("viewportDisplay")
		display.UI.SetVisibility(b.handler.StageView().OnOpenDisplay != nil)
		grid, _ := b.doc.GetElementById("toggleGrid")
		label := b.host.Messages.Label("editor.showGrid", "Show Grid")
		if b.handler.StageView().IsGridVisible() {
			label = b.host.Messages.Label("editor.hideGrid", "Hide Grid")
		}
		grid.InnerLabel().SetText(label)
	}
	b.selectedPopup = pop
	pops := b.doc.GetElementsByClass("popup")
	for i := range pops {
		if pop == pops[i] {
			continue
		}
		pops[i].UI.Hide()
	}
	pop.UI.Show()
}

// Let the drag source decide which workspaces can receive it. Wait until
// both UI managers have processed the movement that crossed the drag threshold.
func (b *MenuBar) hoverWorkspace(e *document.Element) {
	win := b.host.Window
	if !win.Cursor.Held() || win.Cursor.Cancelled() {
		return
	}
	doc := b.doc
	b.host.RunNextFrame(func() {
		drag, ok := windowing.DragData().(interface{ DragEnterWorkspace(string) })
		if ok && b.doc == doc && win.Cursor.Held() && !win.Cursor.Cancelled() && e.UI.PaintContainsPoint(win.NavigationCenteredPosition()) {
			drag.DragEnterWorkspace(e.Attribute("data-workspace-id"))
		}
	})
}

// clickWorkspace is the single shared click handler for all workspace tabs.
// It reads the workspace id from the data-workspace-id attribute and asks the
// editor to switch. The editor's setWorkspaceState in turn calls SetActiveTab
// to keep the visual state in sync.
func (b *MenuBar) clickWorkspace(e *document.Element) {
	defer tracing.NewRegion("MenuBar.clickWorkspace").End()
	id := e.Attribute("data-workspace-id")
	if id == "" {
		return
	}
	b.handler.WorkspaceSelected(id)
}

func (b *MenuBar) clickNewStage(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickNewStage").End()
	b.hidePopups()
	b.handler.CreateNewStage()
}

func (b *MenuBar) clickOpenStage(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickOpenStage").End()
	b.hidePopups()
}

func (b *MenuBar) clickSaveStage(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickSaveStage").End()
	b.hidePopups()
	b.handler.SaveCurrentStage()
}

func (b *MenuBar) clickDuplicate(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickDuplicate").End()
	b.hidePopups()
	b.handler.StageView().DuplicateSelected(b.handler.Project())
}

func (b *MenuBar) clickCreateTemplate(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateTemplate").End()
	b.hidePopups()
	b.handler.StageView().Manager().CreateTemplateFromSelected(b.handler.Events(), b.handler.Project())
}

func (b *MenuBar) clickCreateEntityData(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateEntityData").End()
	b.hidePopups()
	b.handler.BlurInterface()
	_, err := create_entity_data.Show(b.uiMan.Host, b.handler.ProjectFileSystem(), create_entity_data.Config{
		OnCreate: func(path string) {
			go b.handler.Project().ReadSourceCode()
			b.handler.FocusInterface()
			b.handler.OpenCodeEditorAt(path)
		},
		OnCancel: b.handler.FocusInterface,
	})
	if err != nil {
		b.handler.FocusInterface()
		slog.Error("failed to open gameplay component dialog", "error", err)
	}
}

func (b *MenuBar) clickCreateHtmlUi(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateHtmlUi").End()
	b.hidePopups()
	b.handler.BlurInterface()
	input_prompt.Show(b.uiMan.Host, input_prompt.Config{
		Title:       b.uiMan.Host.Messages.Label("editor.shared.htmlTitle", "Name your HTML file"),
		Description: b.uiMan.Host.Messages.Label("editor.shared.htmlPrompt", "Give a friendly name to your html file"),
		Placeholder: b.uiMan.Host.Messages.Label("editor.namePlaceholder", "Name..."),
		ConfirmText: b.uiMan.Host.Messages.Label("editor.create", "Create"),
		CancelText:  b.uiMan.Host.Messages.Label("editor.cancel", "Cancel"),
		OnCancel:    b.handler.FocusInterface,
		OnConfirm: func(name string) {
			b.handler.FocusInterface()
			b.handler.CreateHtmlUiFile(name)
		},
	})
}
func (b *MenuBar) clickCreateCssStylesheet(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateCssStylesheet").End()
	b.hidePopups()
	b.handler.BlurInterface()
	input_prompt.Show(b.uiMan.Host, input_prompt.Config{
		Title:       b.uiMan.Host.Messages.Label("editor.shared.cssTitle", "Name your CSS file"),
		Description: b.uiMan.Host.Messages.Label("editor.shared.cssPrompt", "Give a friendly name to your css file"),
		Placeholder: b.uiMan.Host.Messages.Label("editor.namePlaceholder", "Name..."),
		ConfirmText: b.uiMan.Host.Messages.Label("editor.create", "Create"),
		CancelText:  b.uiMan.Host.Messages.Label("editor.cancel", "Cancel"),
		OnCancel:    b.handler.FocusInterface,
		OnConfirm: func(name string) {
			b.handler.FocusInterface()
			b.handler.CreateCssStylesheetFile(name)
		},
	})
}

func (b *MenuBar) clickDistanceChain(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickDistanceChain").End()
	b.hidePopups()
	b.handler.ConnectSelectedAsDistanceChain()
}

func (b *MenuBar) clickRope(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickRope").End()
	b.hidePopups()
	b.handler.ConnectSelectedAsRope()
}

func (b *MenuBar) clickHingeChain(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickHingeChain").End()
	b.hidePopups()
	b.handler.ConnectSelectedAsHingeChain()
}

func (b *MenuBar) clickOpenCodeEditor(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickOpenCodeEditor").End()
	b.hidePopups()
	b.handler.OpenCodeEditor()
}

// SetRunStageProgress shows the current launch step. An empty label restores Play.
func (b *MenuBar) SetRunStageProgress(label string) {
	if b.runStageLabel == label {
		return
	}
	b.runStageLabel = label
	if b.doc != nil {
		b.applyRunStageProgress()
	}
}

func (b *MenuBar) applyRunStageProgress() {
	button, _ := b.doc.GetElementById("runStage")
	icon, _ := b.doc.GetElementById("runStageIcon")
	label, _ := b.doc.GetElementById("runStageLabel")
	if b.runStageLabel == "" {
		b.doc.SetElementClasses(button)
		icon.InnerLabel().SetText("\ue037")
		label.InnerLabel().SetText(b.host.Messages.Label("editor.run", "Run stage"))
	} else {
		b.doc.SetElementClasses(button, "busy")
		icon.InnerLabel().SetText("\ue88b")
		label.InnerLabel().SetText(b.runStageLabel)
	}
}

func (b *MenuBar) clickRunCurrentStage(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickRunCurrentStage").End()
	b.hidePopups()
	if b.runStageLabel == "" {
		b.handler.BuildAndRunCurrentStage()
	}
}

func (b *MenuBar) clickExportProject(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickExportProject").End()
	b.hidePopups()
	b.handler.BlurInterface()
	file_browser.Show(b.uiMan.Host, file_browser.Config{
		Title:        b.host.Messages.Label("editor.enginePrompt.export", "Export project to..."),
		StartingPath: b.handler.ProjectFileSystem().FullPath(""),
		OnlyFolders:  true,
		OnConfirm: func(paths []string) {
			path := paths[0]
			name := "KaijuTemplate.zip"
			if _, err := os.Stat(filepath.Join(path, name)); err == nil {
				i := 0
				f := `KaijuTemplate (%d).zip`
				for {
					name = fmt.Sprintf(f, i)
					_, err := os.Stat(filepath.Join(path, fmt.Sprintf(name, i)))
					if err != nil {
						break
					}
				}
			}
			b.handler.FocusInterface()
			go b.handler.Project().ExportAsTemplate(path, name)
		},
		OnCancel: b.handler.FocusInterface,
	})
}

func (b *MenuBar) clickNewCamera(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickNewCamera").End()
	b.hidePopups()
	b.handler.CreateNewCamera()
}

func (b *MenuBar) clickNewEntity(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickNewEntity").End()
	b.hidePopups()
	b.handler.CreateNewEntity()
}

func (b *MenuBar) clickAction(el *document.Element) {
	b.hidePopups()
	result := b.handler.Actions().Run(editor_action.Request{ID: editor_action.ActionID(el.Attribute("data-action")), Source: editor_action.SourceMenu})
	if !result.OK {
		slog.Warn(result.Message)
	}
}

func (b *MenuBar) clickNewLight(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickNewLight").End()
	b.hidePopups()
	b.handler.CreateNewLight()
}

func (b *MenuBar) clickCreateSphere(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateSphere").End()
	b.createPrimitive(rendering.PrimitiveMeshSphere)
}

func (b *MenuBar) clickCreateCube(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateCube").End()
	b.createPrimitive(rendering.PrimitiveMeshTexturableCube)
}

func (b *MenuBar) clickCreateCapsule(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateCapsule").End()
	b.createPrimitive(rendering.PrimitiveMeshCapsule)
}

func (b *MenuBar) clickCreatePlane(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreatePlane").End()
	b.createPrimitive(rendering.PrimitiveMeshPlane)
}

func (b *MenuBar) clickCreateCylinder(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateCylinder").End()
	b.createPrimitive(rendering.PrimitiveMeshCylinder)
}

func (b *MenuBar) clickCreateCone(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateCone").End()
	b.createPrimitive(rendering.PrimitiveMeshCone)
}

func (b *MenuBar) clickCreateArrow(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreateArrow").End()
	b.createPrimitive(rendering.PrimitiveMeshArrow)
}

func (b *MenuBar) createPrimitive(primitive rendering.PrimitiveMesh) {
	b.hidePopups()
	b.handler.CreatePrimitive(primitive)
}

func (b *MenuBar) clickAbout(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickAbout").End()
	b.hidePopups()
}

func (b *MenuBar) clickLogs(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickIssues").End()
	b.hidePopups()
	if dir, err := logging.LogFolderPath(); err == nil {
		if err = filesystem.OpenFileBrowserToFolder(dir); err != nil {
			slog.Error("failed to open the file browser to the folder",
				"folder", dir, "error", err)
		}
	} else {
		slog.Error("failed to locate the log folder path", "error", err)
	}
}

func (b *MenuBar) clickIssues(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickIssues").End()
	b.hidePopups()
	klib.OpenWebsite("https://github.com/KaijuEngine/kaiju/issues")
}

func (b *MenuBar) clickRepository(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickRepository").End()
	b.hidePopups()
	klib.OpenWebsite("https://github.com/KaijuEngine/kaiju")
}

func (b *MenuBar) clickJoinMailingList(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickJoinMailingList").End()
	b.hidePopups()
	klib.OpenWebsite("https://www.freelists.org/list/kaijuengine")
}

func (b *MenuBar) clickMailArchives(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickMailArchives").End()
	b.hidePopups()
	klib.OpenWebsite("https://www.freelists.org/archive/kaijuengine/")
}

func (b *MenuBar) clickCreatePluginProject(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCreatePluginProject").End()
	b.hidePopups()
	folder, err := editor_plugin.PluginsFolder()
	if err != nil {
		slog.Error("failed to open plugins folder", "error", err)
		return
	}
	b.handler.BlurInterface()
	_, err = file_browser.Show(b.uiMan.Host, file_browser.Config{
		Title:        b.host.Messages.Label("editor.enginePrompt.plugin", "Choose an empty folder inside the plugins folder"),
		StartingPath: folder,
		OnlyFolders:  true,
		OnConfirm: func(paths []string) {
			b.handler.FocusInterface()
			if len(paths) == 0 || filepath.Clean(paths[0]) == filepath.Clean(folder) {
				slog.Error("select a new subfolder for the plugin")
				return
			}
			b.handler.CreatePluginProject(paths[0])
		},
		OnCancel: b.handler.FocusInterface,
	})
	if err != nil {
		b.handler.FocusInterface()
		slog.Error("failed to show plugin folder picker", "error", err)
	}
}

func (b *MenuBar) clickCloseEditor(*document.Element) {
	defer tracing.NewRegion("MenuBar.clickCloseEditor").End()
	b.hidePopups()
	b.uiMan.Host.Window.RequestClose()
}

func (b *MenuBar) clickToggleGrid(e *document.Element) {
	defer tracing.NewRegion("MenuBar.clickToggleGrid").End()
	visible := !b.handler.StageView().IsGridVisible()
	b.handler.SetGridVisible(visible)
	if lbl := e.InnerLabel(); lbl != nil {
		if visible {
			lbl.SetText(b.host.Messages.Label("editor.hideGrid", "Hide Grid"))
		} else {
			lbl.SetText(b.host.Messages.Label("editor.showGrid", "Show Grid"))
		}
	}
	b.hidePopups()
}

func (b *MenuBar) clickScreenshot(e *document.Element) {
	defer tracing.NewRegion("MenuBar.clickScreenshot").End()
	b.hidePopups()
	host := e.UI.Host()
	host.RunNextFrame(func() {
		var pixels []byte
		var width, height int
		var err error
		host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			pixels, err = device.Screenshot()
			if err == nil {
				size := device.LogicalDevice.SwapChain.Extent
				width, height = int(size.X()), int(size.Y())
			}
		})
		if err != nil {
			slog.Error("Failed to capture the screenshot", "error", err)
			return
		}
		if len(pixels) == 0 {
			slog.Error("No pixels were returned for the frame")
			return
		}
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		copy(img.Pix, pixels)
		var buf bytes.Buffer
		if err = png.Encode(&buf, img); err != nil {
			slog.Error("Failed to encode the png file", "error", err)
			return
		}
		fs := b.handler.Project().FileSystem()
		fs.Mkdir("screenshots", os.ModePerm)
		path := fmt.Sprintf("screenshots/%s.png", time.Now().Format("2006-01-02-03-04-05"))
		if err := fs.WriteFile(path, buf.Bytes(), os.ModePerm); err != nil {
			slog.Error("Failed to write the screenshot file", "error", err)
			return
		}
		slog.Info("Screenshot captured", "path", path)
	})
}

func (b *MenuBar) popupMiss(e *document.Element) {
	defer tracing.NewRegion("MenuBar.popupMiss").End()
	if e == b.selectedPopup {
		b.hidePopups()
	}
}

func (b *MenuBar) hidePopups() {
	defer tracing.NewRegion("MenuBar.hidePopups").End()
	pops := b.doc.GetElementsByClass("popup")
	for i := range pops {
		pops[i].UI.Hide()
	}
	if b.selectedPopup != nil {
		b.selectedPopup = nil
		b.handler.FocusInterface()
	}
}

func (b *MenuBar) updateShortcuts() {
	actions := b.handler.Actions()
	if actions == nil {
		return
	}
	bindings := actions.ActiveBindings(b.handler.Settings().ActionBindings)
	for _, label := range b.doc.GetElementsByGroup("menuShortcuts") {
		id := editor_action.ActionID(label.Attribute("data-binding"))
		label.InnerLabel().SetText(editor_action.ShortcutLabel(bindings, id, b.activeTabID))
	}
}

func (b *MenuBar) SetTabUnsaved(id string, dirty bool) {
	if b.doc == nil {
		return
	}
	for _, tab := range b.tabs {
		if tab.ID != id {
			continue
		}
		elm, ok := b.doc.GetElementById("tab_" + id)
		if !ok {
			return
		}
		name := tab.DisplayName
		if dirty {
			name += " •"
		}
		if label := elm.InnerLabel(); label != nil && label.Text() != name {
			label.SetText(name)
		}
		return
	}
}
