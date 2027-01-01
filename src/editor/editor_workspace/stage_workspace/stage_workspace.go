/******************************************************************************/
/* stage_workspace.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_overlay/texture_preview"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace/viewport_display"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/audio"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

const (
	// ID is the stable workspace identifier used for registration, settings
	// persistence, and SelectWorkspace calls. Exported so other packages can
	// reference the stage workspace without using a magic string.
	ID = "stage"

	// DisplayName is the label shown on the stage workspace's menu bar tab.
	DisplayName = "Stage"

	maxContentDropDistance = 10
)

// init registers the stage workspace singleton with the global registry.
// The editor reads the registry during postProjectLoad to decide which
// workspaces are active.
func init() {
	editor_workspace_registry.Register(&StageWorkspace{})
}

type StageWorkspace struct {
	common_workspace.CommonWorkspace
	audioPreview     audio.VoiceHandle
	ed               editor_workspace.WorkspaceEditorInterface
	stageView        *editor_stage_view.StageView
	pageData         WorkspaceUIData
	hierarchyDoc     *document.Document
	detailsDoc       *document.Document
	contentDoc       *document.Document
	contentUI        WorkspaceContentUI
	hierarchyUI      WorkspaceHierarchyUI
	detailsUI        WorkspaceDetailsUI
	stageViewport    stageWorkspaceStageViewport
	panels           stagePanels
	viewMenu         stageViewMenu
	DisplayPanel     viewport_display.Panel
	NavigationPanel  navigationPanel
	tooltips         common_workspace.RowTooltips
	cameraPreview    stageWorkspaceCameraPreview
	texturePreview   *texture_preview.Overlay
	live             liveGame
	isOpen           bool
	toolbar          *document.Element
	hideTree         bool
	hideDetails      bool
	maximized        bool
	openStageSubID   events.Id
	effectSavedSubID events.Id
}

func (w *StageWorkspace) messages() *localization.Messages {
	if w.Host == nil {
		return nil
	}
	return w.Host.Messages
}

func (w *StageWorkspace) ID() string          { return ID }
func (w *StageWorkspace) DisplayName() string { return DisplayName }
func (w *StageWorkspace) IsRequired() bool    { return true }

func (w *StageWorkspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	defer tracing.NewRegion("StageWorkspace.Initialize").End()
	host := ed.Host()
	w.ed = ed
	w.stageView = ed.StageView()
	w.stageView.Initialize(host, ed)
	w.pageData.SetupUIData(w.ed.Cache(), ed.StageView().Camera().ModeString())
	w.pageData.ViewPages = stageViewPages(host.Messages)
	funcs := map[string]func(*document.Element){
		"stopViewportTool":     func(*document.Element) { w.stageView.StopInteractiveTool() },
		"toggleViewMenu":       func(*document.Element) { w.DisplayPanel.Close(); w.toggleViewMenu() },
		"toggleDisplay":        func(*document.Element) { w.toggleDisplay() },
		"toggleNavigation":     func(*document.Element) { w.toggleNavigation() },
		"toggleCompare":        func(*document.Element) { w.toggleCompare() },
		"viewAction":           w.viewAction,
		"previewView":          w.previewView,
		"leaveView":            w.leaveView,
		"toggleDimension":      w.toggleDimension,
		"toggleTransformSpace": func(*document.Element) { w.stageView.SetLocalAxes(!w.stageView.LocalAxes()) },
		"dismissWelcome":       func(*document.Element) { w.removeFtde() },
		"openContent":          func(*document.Element) { w.removeFtde(); w.ed.SelectWorkspace("content") },
		"toggleSplit":          func(*document.Element) { w.ToggleViewportSplitFocus() },
		"toggleGrid":           func(*document.Element) { w.setGridVisible(!w.stageView.IsGridVisible()) },
		"maximizeViewport":     func(*document.Element) { w.maximized = !w.maximized; w.layoutPanels() },
		"setTool": func(el *document.Element) {
			for i, tool := range w.Doc.GetElementsByGroup("tools") {
				if tool == el {
					w.stageView.EnableTransformTool(editor_stage_view.ToolState(i))
					break
				}
			}
		},
	}
	if err := w.CommonWorkspace.InitializeWithUI(host,
		"editor/ui/workspace/stage_workspace.go.html", w.pageData, funcs); err != nil {
		return err
	}
	if err := w.loadPanelDocuments(); err != nil {
		w.destroyPanelDocuments()
		w.CommonShutdown()
		return err
	}
	w.toolbar, _ = w.Doc.GetElementById("stageToolbar")
	if err := w.DisplayPanel.Init(ed, &w.UiMan, w.viewElement("stageDisplay"), false); err != nil {
		w.destroyPanelDocuments()
		w.CommonShutdown()
		return err
	}
	if err := w.NavigationPanel.init(w); err != nil {
		w.DisplayPanel.Destroy()
		w.destroyPanelDocuments()
		w.CommonShutdown()
		return err
	}
	w.initTooltips()
	w.initViewMenu()
	w.stageViewport.init(w)
	w.cameraPreview.init(&w.UiMan, w.stageView, w)
	w.hideManualRenderTargetUI()
	w.contentUI.setup(w, w.ed.Events())
	w.hierarchyUI.setup(w)
	w.detailsUI.setup(w)
	w.initPanelResize()
	// Subscribe to cross-workspace requests. The content workspace publishes
	// OnRequestOpenStage when the user picks a stage asset; we open it and
	// switch ourselves active.
	w.openStageSubID = ed.Events().OnRequestOpenStage.Add(func(stageID string) {
		w.OpenStage(stageID)
		ed.SelectWorkspace(ID)
	})
	w.effectSavedSubID = ed.Events().OnContentChangesSaved.Add(func(id string) {
		data_binding_renderer.ReloadRVT(w.Host, w.stageView.Manager(), id)
		w.refreshModel(id)
		w.refreshEffect(id)
		w.refreshMotion(id)
		w.refreshSprite(id)
		if w.isOpen && w.stageView.Navigation.State().Options.Visible {
			w.stageView.Navigation.Bake(false)
		}
	})
	w.loadLastOpenStage()
	return nil
}

func (w *StageWorkspace) loadPanelDocuments() error {
	defer tracing.NewRegion("StageWorkspace.loadPanelDocuments").End()
	var err error
	w.hierarchyDoc, err = markup.DocumentFromHTMLAsset(&w.UiMan,
		"editor/ui/workspace/stage_workspace_hierarchy.go.html", nil, w.hierarchyUI.setupFuncs())
	if err != nil {
		return err
	}
	w.hierarchyDoc.Deactivate()
	w.detailsDoc, err = markup.DocumentFromHTMLAsset(&w.UiMan,
		"editor/ui/workspace/stage_workspace_details.go.html", nil, w.detailsUI.setupFuncs())
	if err != nil {
		return err
	}
	w.detailsDoc.Deactivate()
	w.contentDoc, err = markup.DocumentFromHTMLAsset(&w.UiMan,
		"editor/ui/workspace/stage_workspace_content.go.html", w.pageData, w.contentUI.setupFuncs())
	if err != nil {
		return err
	}
	w.contentDoc.Deactivate()
	return nil
}

func (w *StageWorkspace) activatePanelDocuments() {
	defer tracing.NewRegion("StageWorkspace.activatePanelDocuments").End()
	for _, doc := range w.panelDocuments() {
		doc.Activate()
	}
}

func (w *StageWorkspace) deactivatePanelDocuments() {
	defer tracing.NewRegion("StageWorkspace.deactivatePanelDocuments").End()
	for _, doc := range w.panelDocuments() {
		doc.Deactivate()
	}
}

func (w *StageWorkspace) markPanelDocumentsDirty() {
	defer tracing.NewRegion("StageWorkspace.markPanelDocumentsDirty").End()
	for _, doc := range w.panelDocuments() {
		doc.MarkDirty()
	}
}

func (w *StageWorkspace) destroyPanelDocuments() {
	defer tracing.NewRegion("StageWorkspace.destroyPanelDocuments").End()
	if w.hierarchyDoc != nil {
		w.hierarchyDoc.Destroy()
		w.hierarchyDoc = nil
	}
	if w.detailsDoc != nil {
		w.detailsDoc.Destroy()
		w.detailsDoc = nil
	}
	if w.contentDoc != nil {
		w.contentDoc.Destroy()
		w.contentDoc = nil
	}
}

func (w *StageWorkspace) panelDocuments() []*document.Document {
	docs := make([]*document.Document, 0, 3)
	if w.hierarchyDoc != nil {
		docs = append(docs, w.hierarchyDoc)
	}
	if w.detailsDoc != nil {
		docs = append(docs, w.detailsDoc)
	}
	if w.contentDoc != nil {
		docs = append(docs, w.contentDoc)
	}
	return docs
}

func (w *StageWorkspace) Shutdown() {
	if w.panels.deactivateID != 0 {
		w.Host.Window.OnDeactivate.Remove(w.panels.deactivateID)
		w.panels = stagePanels{}
	}
	w.detailsUI.motionPreview.close()
	w.tooltips.Hide()
	w.tooltips = common_workspace.RowTooltips{}
	w.StopLiveGame()
	w.StopAudioPreview()
	w.CloseTexturePreview()
	defer tracing.NewRegion("StageWorkspace.Shutdown").End()
	w.closeDiagnostics()
	w.contentUI.contentLoader.Stop()
	if w.ed != nil {
		w.ed.Events().OnRequestOpenStage.Remove(w.openStageSubID)
		w.ed.Events().OnContentChangesSaved.Remove(w.effectSavedSubID)
	}
	w.destroyPanelDocuments()
	w.DisplayPanel.Destroy()
	w.NavigationPanel.destroy()
	w.CommonShutdown()
}

func (w *StageWorkspace) ContentGuidChanged(c project.ContentGuidChange) {
	w.contentUI.tooltip.Hide()
	w.contentUI.contentLoader.Remap(w.contentDoc, c.From, c.To)
	w.contentUI.refreshFilterOnContentChange()
	w.contentUI.deactivateDocumentWhenWorkspaceClosed()
}

func (w *StageWorkspace) loadLastOpenStage() {
	defer tracing.NewRegion("StageWorkspace.loadLastOpenStage").End()
	p := w.ed.Project()
	lastStage := p.Settings.EditorSettings.LatestOpenStage
	if lastStage != "" {
		w.OpenStage(lastStage)
	}
}

func (w *StageWorkspace) Open() {
	defer tracing.NewRegion("StageWorkspace.Open").End()
	w.isOpen = true
	w.CommonOpen()
	w.activatePanelDocuments()
	w.contentUI.open()
	w.hierarchyUI.open()
	w.detailsUI.open()
	w.stageViewport.bind(w.stageView)
	w.layoutPanels()
	w.stageView.OpenStage()
	w.stageView.OnOpenDisplay = w.toggleDisplay
	w.stageView.OnNavigationPanel = w.NavigationPanel.control
	w.stageView.OnPickEntities = w.chooseEntity
	w.stageView.AudioMarkerLabel = w.audioMarkerLabel
	w.stageView.AudioRadius.OnEdit = w.recordSoundRadius
	w.updateToolbar()
	if !w.ed.Settings().ShowFirstTimePopups {
		w.removeFtde()
	}
	w.Doc.MarkDirty()
	w.markPanelDocumentsDirty()
}

func (w *StageWorkspace) Blur() {
	w.panels.drag.Cancel()
	w.tooltips.Hide()
	w.contentUI.tooltip.Hide()
	w.CommonWorkspace.Blur()
}

func (w *StageWorkspace) Close() {
	w.panels.drag.Cancel()
	w.detailsUI.motionPreview.close()
	w.tooltips.Hide()
	w.StopLiveGame()
	w.StopAudioPreview()
	w.CloseTexturePreview()
	defer tracing.NewRegion("StageWorkspace.Close").End()
	w.closeDiagnostics()
	w.isOpen = false
	w.contentUI.tooltip.Hide()
	w.DisplayPanel.Close()
	w.detailsUI.closeEntityDataSelector(nil)
	w.stageView.Close()
	w.stageView.OnNavigationPanel = nil
	w.hideManualRenderTargetUI()
	w.deactivatePanelDocuments()
	w.CommonClose()
}

func (w *StageWorkspace) Hotkeys() []common_workspace.HotKey {
	return nil
}

func (w *StageWorkspace) IsFocusedOnInput() bool {
	// The selector owns shortcuts even when its search field loses focus.
	return elementIsActive(w.detailsUI.entityDataSelectorOverlay) || w.CommonWorkspace.IsFocusedOnInput()
}

func (w *StageWorkspace) FocusRename() bool {
	if len(w.stageView.Manager().Selection()) == 0 {
		return false
	}
	if w.detailsUI.pinned != nil {
		w.detailsUI.unpin()
	}
	w.detailsUI.focusRename()
	return true
}

func (w *StageWorkspace) Update(deltaTime float64) {
	defer tracing.NewRegion("StageWorkspace.update").End()
	if !w.isOpen {
		return
	}
	w.updateToolbar()
	if ids := w.contentUI.contentLoader.VisiblePreviews(w.contentUI.contentPreviewArea); len(ids) != 0 {
		w.ed.ContentPreviewer().GeneratePreviews(ids)
	}
	w.hierarchyUI.update()
	resizing := w.updatePanelSizes()
	// Styles (including responsive media queries) settle in the UI update,
	// after the window's resize notification.
	if area := w.viewportArea(); area != w.stageViewport.area {
		w.stageViewport.applyLayout(w, area)
		w.cameraPreview.updatePlacement(w)
	}
	w.UpdateLiveGame()
	if resizing {
		w.tooltips.Hide()
		w.stageView.SyncStageViewport()
		return
	}
	w.NavigationPanel.update()
	if w.UiMan.IsUpdateDisabled() || windowing.HasDragData() || w.IsBlurred {
		w.tooltips.Hide()
		return
	}
	selectorOpen := elementIsActive(w.detailsUI.entityDataSelectorOverlay)
	for _, press := range w.Host.Window.Keyboard.KeyPresses() {
		if press.Key == hid.KeyboardKeyEscape {
			if selectorOpen {
				w.detailsUI.closeEntityDataSelector(nil)
			} else {
				w.removeFtde()
			}
			break
		}
	}
	if selectorOpen {
		w.tooltips.Hide()
		return
	}
	w.tooltips.Update(deltaTime)
	w.stageView.SyncStageViewport()
	if w.stageView.IsManipulatingGizmo() {
		w.stageView.Update(deltaTime, w.ed.Project())
		w.detailsUI.update()
		return
	}
	if w.DisplayPanel.Update() {
		w.stageView.HideOrientation()
		return
	}
	if w.updateDiagnostics(deltaTime) || w.NavigationPanel.intercepts() {
		return
	}
	if w.IsFocusedOnInput() && w.stageView.IsCameraDragStarting() {
		w.UiMan.Group.ClearFocus()
	} else if w.UiMan.Group.HasRequests() {
		// Moving the UI cursor from another panel to the gesture midpoint
		// can queue hover/exit events on the same frame as touch capture.
		if w.Host.Window.Navigation.DirectPending() {
			w.stageView.Camera().ApplyNavigation(w.Host)
		}
		return
	}
	if !w.IsFocusedOnInput() {
		w.hierarchyUI.updateKeyboardSelection()
	}
	w.detailsUI.update()
	busy := w.stageView.Update(deltaTime, w.ed.Project())
	w.cameraPreview.updatePlacement(w)
	if !busy && w.stageView.SlowPreviewPending() {
		w.offerFasterPreview()
	}
}

func (w *StageWorkspace) ToggleViewportSplitFocus() bool {
	defer tracing.NewRegion("StageWorkspace.ToggleViewportSplitFocus").End()
	w.closeViewMenu()
	if w.stageView == nil {
		return false
	}
	w.stageViewport.toggleSplitFocus(w.stageView)
	w.applyViewportLayout()
	w.stageView.SyncStageViewport()
	w.stageView.RefreshTransformGizmoVisibility()
	return true
}

func (w *StageWorkspace) ToggleContentPanel() bool {
	defer tracing.NewRegion("StageWorkspace.ToggleContentPanel").End()
	if w.contentUI.contentArea == nil || w.contentUI.contentArea.UI == nil {
		return false
	}
	w.maximized = false
	w.contentUI.collapsed = !w.contentUI.collapsed
	w.layoutPanels()
	return true
}

func (w *StageWorkspace) ToggleHierarchyPanel() bool {
	defer tracing.NewRegion("StageWorkspace.ToggleHierarchyPanel").End()
	if w.hierarchyUI.hierarchyArea == nil || w.hierarchyUI.hierarchyArea.UI == nil {
		return false
	}
	w.maximized = false
	w.hideTree = !w.hideTree
	w.layoutPanels()
	return true
}

func (w *StageWorkspace) ToggleDetailsPanel() bool {
	defer tracing.NewRegion("StageWorkspace.ToggleDetailsPanel").End()
	if w.detailsUI.detailsArea == nil || w.detailsUI.detailsArea.UI == nil {
		return false
	}
	w.maximized = false
	w.hideDetails = !w.hideDetails
	w.layoutPanels()
	return true
}

func (w *StageWorkspace) applyViewportLayout() {
	defer tracing.NewRegion("StageWorkspace.applyViewportLayout").End()
	w.Doc.Clean()
	w.contentDoc.Clean()
	w.stageViewport.applyLayout(w, w.viewportArea())
	w.cameraPreview.updatePlacement(w)
}

func (w *StageWorkspace) hideManualRenderTargetUI() {
	w.stageViewport.hide()
	w.cameraPreview.hide()
}

func elementIsActive(elm *document.Element) bool {
	return elm != nil && elm.UI != nil && elm.UI.Entity().IsActive()
}

func (w *StageWorkspace) toggleDimension(e *document.Element) {
	defer tracing.NewRegion("StageWorkspace.toggleDimension").End()
	lbl := e.UI.ToButton().Label()
	switch lbl.Text() {
	case "3D":
		lbl.SetText("2D")
		w.stageView.SetCameraMode(editor_controls.EditorCameraMode2d)
	case "2D":
		lbl.SetText("3D")
		w.stageView.SetCameraMode(editor_controls.EditorCameraMode3d)
	}
}

func (w *StageWorkspace) setGridVisible(visible bool) {
	if actions := w.ed.Actions(); actions != nil {
		actions.Run(editor_action.Request{ID: "stage.setGridVisible", Source: editor_action.SourceMenu, Params: map[string]bool{"visible": visible}})
	} else {
		w.stageView.SetGridVisible(visible)
	}
}

func (w *StageWorkspace) toggleDisplay() {
	w.closeViewMenu()
	w.NavigationPanel.show(false)
	w.DisplayPanel.Toggle(w.hideDetails || w.maximized)
}

func (w *StageWorkspace) layoutPanels() {
	w.panels.drag.Cancel()
	w.updatePanelSizes()
	w.DisplayPanel.Close()
	w.closeViewMenu()
	tree, details := !w.hideTree && !w.maximized, !w.hideDetails && !w.maximized
	w.hierarchyUI.hierarchyArea.UI.SetVisibility(tree)
	w.detailsUI.detailsArea.UI.SetVisibility(details)
	w.contentUI.contentArea.UI.SetVisibility(!w.maximized)
	w.contentUI.layout(!details)
	if w.contentUI.collapsed {
		w.hierarchyUI.extendHeight()
	} else {
		w.hierarchyUI.standardHeight()
	}
	w.applyViewportLayout()
}

func (w *StageWorkspace) updateToolbar() {
	changed := false
	setActive := func(el *document.Element, on bool) {
		if el.HasClass("active") == on {
			return
		}
		classes := []string{"icon"}
		if on {
			classes = append(classes, "active")
		}
		w.Doc.SetElementClassesWithoutApply(el, classes...)
		changed = true
	}
	if el, ok := w.Doc.GetElementById("transformSpace"); ok {
		label := el.UI.ToButton().Label()
		name := w.Host.Messages.Label("editor.world", "World")
		if w.stageView.LocalAxes() {
			name = w.Host.Messages.Label("editor.local", "Local")
		}
		if label.Text() != name {
			label.SetText(name)
		}
	}
	active := w.stageView.TransformToolState()
	tool := w.stageView.InteractiveToolLabel()
	if stop, found := w.Doc.GetElementById("viewportToolStop"); found {
		if stop.HasClass("active") != (tool != "") {
			if tool != "" {
				w.Doc.SetElementClassesWithoutApply(stop, "active")
			} else {
				w.Doc.SetElementClassesWithoutApply(stop)
			}
			changed = true
		}
		if tool != "" {
			label := stop.UI.ToButton().Label()
			if title := w.Host.Messages.Label("editor.stage.stopTool", "Stop (Esc)") + "  •  " + tool; label.Text() != title {
				label.SetText(title)
			}
		}
	}
	for i, el := range w.Doc.GetElementsByGroup("tools") {
		if tool != "" {
			if !el.HasClass("toolHidden") {
				w.Doc.SetElementClassesWithoutApply(el, "icon", "toolHidden")
				changed = true
			}
			continue
		}
		if el.HasClass("toolHidden") {
			w.Doc.SetElementClassesWithoutApply(el, "icon")
			changed = true
		}
		setActive(el, int(active) == i)
	}
	grid, _ := w.Doc.GetElementById("stageGrid")
	split, _ := w.Doc.GetElementById("stageSplit")
	expand, _ := w.Doc.GetElementById("stageExpand")
	setActive(grid, w.stageView.IsGridVisible())
	setActive(w.viewElement("stageNavigation"), w.NavigationPanel.open || w.stageView.Navigation.State().Options.Visible)
	d := w.stageView.ViewportDisplay()
	display := w.viewElement("stageDisplay")
	overridden := d.Environment != rendering.DefaultViewportDisplay().Environment || !d.Helpers
	setActive(display, w.DisplayPanel.IsOpen() || overridden)
	title := w.Host.Messages.Label("editor.display", "Viewport Display")
	if w.stageView.ReducedPreview() {
		title += " · " + w.Host.Messages.Label("editor.stage.fasterHelp", "Faster preview · Environment for full quality")
	} else if overridden {
		title += " · " + w.Host.Messages.Label("editor.stage.overrideActive", "Override active")
	}
	if display.Attribute("title") != title {
		display.SetAttribute("title", title)
	}
	setActive(split, w.stageViewport.layoutMode == stageViewportLayoutQuad)
	setActive(expand, w.maximized)
	w.updateViewToolbar(setActive)
	if changed {
		w.Doc.ApplyStyles()
	}
	name, _ := w.Doc.GetElementById("stageName")
	title = w.stageView.Manager().StageName()
	if title == "" {
		title = w.Host.Messages.Label("editor.untitled", "Untitled")
	}
	if name.InnerLabel().Text() != title {
		name.InnerLabel().SetText(title)
	}
}

func (w *StageWorkspace) removeFtde() {
	defer tracing.NewRegion("StageWorkspace.hideFtde").End()
	if ftde, ok := w.Doc.GetElementById("ftdePrompt"); ok {
		w.Doc.RemoveElement(ftde)
	}
}
