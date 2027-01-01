/******************************************************************************/
/* settings_workspace.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package settings_workspace

import (
	"log/slog"
	"reflect"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

const (
	ID          = "settings"
	DisplayName = "Settings"

	uiFile = "editor/ui/workspace/settings_workspace.go.html"
)

func init() {
	editor_workspace_registry.Register(&SettingsWorkspace{})
}

// editorRecompiler is a typed-service interface the settings workspace
// asserts onto the editor to trigger a plugin-aware recompile. Defined here
// (not on WorkspaceEditorInterface) because only this workspace needs it —
// the editor satisfies it implicitly by having the matching method.
type editorRecompiler interface {
	RecompileWithPlugins(plugins []editor_plugin.PluginInfo, onComplete func(err error)) error
}

// editorWorkspaceController is the typed-service interface for live
// workspace lifecycle management (apply enable/visible/order changes from
// settings UI). The editor satisfies it implicitly.
type editorWorkspaceController interface {
	ApplyWorkspaceConfigChanges()
}

type SettingsWorkspace struct {
	common_workspace.CommonWorkspace
	tooltips            common_workspace.RowTooltips
	packageDialog       *packageDialog
	packageDelay        float64
	page                string
	collapsed           map[string]bool
	editor              editor_workspace.WorkspaceEditorInterface
	editorSettings      *editor_settings.Settings
	projectSettings     *project.Settings
	geometryOnOpen      vg.Settings
	plugins             []editor_plugin.PluginInfo
	extensions          []editor_plugin.LuaExtension
	luaInstallStatus    string
	reloadRequested     bool
	recompiling         bool
	downloadingPlugin   bool
	shortcutCapture     *shortcutCaptureState
	isSettingKeybinding bool
	inputs              inputEditor
	projectBeforeEdit   []inspectorGroup
	editorBeforeEdit    []inspectorGroup
}

// workspaceRowData is the per-row data the Workspaces panel template loops over.
// Built fresh on every UI render so the displayed state reflects what's
// actually persisted in settings + what's actually registered.
type workspaceRowData struct {
	ID          string
	DisplayName string
	Enabled     bool
	IsRequired  bool
}

type settingsWorkspaceData struct {
	Editor, Project inspectorPage
	Plugins         []editor_plugin.PluginInfo
	Extensions      []editor_plugin.LuaExtension
	ExtensionError  string
	InstallStatus   string
	Workspaces      []workspaceRowData
	Shortcuts       []shortcutSectionData
}

func (w *SettingsWorkspace) ID() string          { return ID }
func (w *SettingsWorkspace) DisplayName() string { return DisplayName }
func (w *SettingsWorkspace) IsRequired() bool    { return true }

func (w *SettingsWorkspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	host := ed.Host()
	// uiData needs the catalog before InitializeWithUI creates the document.
	w.Host = host
	w.editor = ed
	w.editorSettings = ed.Settings()
	w.projectSettings = &ed.Project().Settings
	if err := w.CommonWorkspace.InitializeWithUI(host, uiFile, w.uiData(), w.funcMap()); err != nil {
		return err
	}
	w.tooltips.Init(&w.UiMan)
	w.reloadedUI()
	w.editor.Events().OnContentRemoved.Add(func(ids []string) {
		for i := range ids {
			if ids[i] == w.projectSettings.EntryPointStage {
				w.projectSettings.EntryPointStage = ""
				if err := w.projectSettings.Save(w.editor.Project().FileSystem()); err == nil {
					w.projectBeforeEdit = nil
				}
				w.RequestReload()
			}
		}
	})
	return nil
}

func (w *SettingsWorkspace) Shutdown() {
	defer tracing.NewRegion("SettingsWorkspace.Shutdown").End()
	w.closePackageDialog()
	w.stopShortcutCapture()
	w.tooltips = common_workspace.RowTooltips{}
	w.CommonShutdown()
}

func (w *SettingsWorkspace) Blur() {
	w.tooltips.Hide()
	w.CommonWorkspace.Blur()
}

func (w *SettingsWorkspace) IsFocusedOnInput() bool {
	return w.isSettingKeybinding || w.CommonWorkspace.IsFocusedOnInput()
}

func (w *SettingsWorkspace) Open() {
	defer tracing.NewRegion("SettingsWorkspace.Open").End()
	w.geometryOnOpen = w.projectSettings.VirtualizedGeometry.Normalized()
	if w.reloadRequested {
		w.ReloadUI(uiFile, w.uiData(), w.funcMap())
		w.reloadedUI()
	}
	w.CommonOpen()
	w.loadInputMap(false)
	grid := w.element("ShowGrid")
	grid.UI.ToCheckbox().SetCheckedWithoutEvent(w.editorSettings.ShowGrid)
	w.syncToggle(grid)
	// A Stage prompt can change the preference while Settings is closed.
	w.syncStagePreview()
	w.refreshMCPStatus()
	w.refreshStages()
	w.reviewPackaging()
	w.showPage(w.element("navProject"))
}

func (w *SettingsWorkspace) Close() {
	defer tracing.NewRegion("SettingsWorkspace.Close").End()
	w.closePackageDialog()
	w.stopShortcutCapture()
	w.tooltips.Hide()
	w.maskSecrets()
	w.CommonClose()
	if err := w.saveProjectSettings(); err != nil {
		slog.Error("Saving project settings", "error", err)
	}
	w.editor.UpdateSettings()
}

func (w *SettingsWorkspace) saveProjectSettings() error {
	s := w.projectSettings.VirtualizedGeometry.Normalized()
	if s != w.projectSettings.VirtualizedGeometry {
		w.projectSettings.VirtualizedGeometry = s
		w.RequestReload()
	}
	if err := w.projectSettings.Save(w.editor.ProjectFileSystem()); err != nil {
		return err
	}
	if w.Host != nil && w.Host.PixelsPerUnit() != w.projectSettings.PixelsPerUnit {
		data_binding_renderer.ApplyProjectPPU(w.Host, w.editor.StageView().Manager(), w.projectSettings.PixelsPerUnit)
	}
	w.projectBeforeEdit = nil
	if w.geometryOnOpen != s {
		w.Host.MeshCache().SetGeometrySettings(s)
		if w.geometryOnOpen.Enabled != s.Enabled || w.geometryOnOpen.MinimumTriangles != s.MinimumTriangles {
			if err := editor_workspace.RebuildVirtualizedGeometry(w.editor, ""); err != nil {
				return err
			}
		}
	}
	w.geometryOnOpen = s
	return nil
}

// Ordinary inspector fields are persisted when switching away from Settings.
// A window close while this tab is active bypasses that lifecycle event.
func (w *SettingsWorkspace) UnsavedChanges() []editor_workspace.PendingChange {
	var items []editor_workspace.PendingChange
	if w.projectBeforeEdit != nil && !reflect.DeepEqual(w.projectBeforeEdit, projectGroups(w.projectSettings)) {
		items = append(items, editor_workspace.PendingChange{Name: w.messages().Label("editor.settings.projectSettings", "Project settings"), Save: func(done func(error)) {
			done(w.saveProjectSettings())
		}})
	}
	if w.editorBeforeEdit != nil && !reflect.DeepEqual(w.editorBeforeEdit, editorGroups(w.editorSettings)) {
		items = append(items, editor_workspace.PendingChange{Name: w.messages().Label("editor.settings.prefs", "Editor preferences"), Save: func(done func(error)) {
			done(w.saveEditorSettings())
		}})
	}
	if w.inputs.dirty {
		cfg, err := w.inputs.config()
		if err != nil || !reflect.DeepEqual(cfg, w.inputs.saved) {
			items = append(items, editor_workspace.PendingChange{Name: w.messages().Label("editor.inputActions", "Input actions"), Save: func(done func(error)) {
				done(w.saveInputMap())
			}})
		}
	}
	return items
}

func (w *SettingsWorkspace) EditorSettingsSaved() { w.editorBeforeEdit = nil }

func (w *SettingsWorkspace) saveEditorSettings() error {
	err := w.editorSettings.Save()
	if err == nil {
		w.EditorSettingsSaved()
	}
	return err
}

func (w *SettingsWorkspace) Hotkeys() []common_workspace.HotKey {
	return []common_workspace.HotKey{}
}

func (w *SettingsWorkspace) RequestReload() { w.reloadRequested = true }

func (w *SettingsWorkspace) ContentGuidChanged(project.ContentGuidChange) { w.RequestReload() }

// toggleWorkspaceEnabled toggles a non-required workspace's enabled flag.
// Required workspaces don't render a checkbox in the template, so this
// handler never sees them — the registry-side IsRequired check is just
// belt-and-suspenders against a malformed template.
func (w *SettingsWorkspace) toggleWorkspaceEnabled(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.toggleWorkspaceEnabled").End()
	idx, err := strconv.Atoi(e.Attribute("data-idx"))
	if err != nil || idx < 0 || idx >= len(w.editorSettings.Workspaces) {
		return
	}
	cfg := &w.editorSettings.Workspaces[idx]
	if ws, ok := w.registeredWorkspace(cfg.ID); ok && ws.IsRequired() {
		return // required: ignore and let reconcile force it back next pass
	}
	cfg.Enabled = !cfg.Enabled
	w.applyWorkspaceChanges(false)
}

func (w *SettingsWorkspace) moveWorkspaceUp(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.moveWorkspaceUp").End()
	idx, err := strconv.Atoi(e.Attribute("data-idx"))
	if err != nil || idx <= 0 || idx >= len(w.editorSettings.Workspaces) {
		return
	}
	ws := w.editorSettings.Workspaces
	ws[idx-1], ws[idx] = ws[idx], ws[idx-1]
	w.applyWorkspaceChanges(true)
}

func (w *SettingsWorkspace) moveWorkspaceDown(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.moveWorkspaceDown").End()
	idx, err := strconv.Atoi(e.Attribute("data-idx"))
	if err != nil || idx < 0 || idx >= len(w.editorSettings.Workspaces)-1 {
		return
	}
	ws := w.editorSettings.Workspaces
	ws[idx], ws[idx+1] = ws[idx+1], ws[idx]
	w.applyWorkspaceChanges(true)
}

// applyWorkspaceChanges persists settings and asks the editor to reconcile
// (which may shut down disabled workspaces, initialize newly-enabled ones,
// and rebuild the menu bar tab strip).
//
// reloadUI=true triggers an immediate UI rebuild of the Workspaces panel so
// reorder buttons feel responsive. Toggle handlers pass false because the
// checkbox already updated the checkbox state visually.
func (w *SettingsWorkspace) applyWorkspaceChanges(reloadUI bool) {
	if err := w.saveEditorSettings(); err != nil {
		slog.Error("failed to persist workspace settings", "error", err)
	}
	if c, ok := w.editor.(editorWorkspaceController); ok {
		c.ApplyWorkspaceConfigChanges()
	}
	if reloadUI {
		// Defer to next frame so we're not destroying the document from
		// inside a click handler that's still iterating through the DOM.
		w.Host.RunNextFrame(func() {
			query := w.element("settingsSearch").UI.ToInput().Text()
			w.ReloadUI(uiFile, w.uiData(), w.funcMap())
			w.reloadedUI()
			w.element("settingsSearch").UI.ToInput().SetTextWithoutEvent(query)
			w.CommonOpen()
			w.refreshStages()
			w.filterSettings(nil)
		})
	}
}

func (w *SettingsWorkspace) valueChanged(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.valueChanged").End()
	path := e.Attribute("data-path")
	if strings.HasPrefix(path, "MCP.") {
		w.mcpValueChanged(e)
	} else if e.Attribute("data-page") == "project" {
		if w.projectBeforeEdit == nil {
			w.projectBeforeEdit = projectGroups(w.projectSettings)
		}
		if path == "Display.AndroidRenderPercent" {
			n, err := strconv.Atoi(e.UI.ToInput().Text())
			if err != nil || n != 0 && (n < 25 || n > 100) {
				w.setHelp(w.messages().Label("editor.settings.badAndroid", "Invalid Android render scale"), w.messages().Label("editor.settings.badAndroidHelp", "Use 0 for native or a whole percentage from 25 through 100."))
				e.UI.ToInput().SetTextWithoutEvent(strconv.Itoa(w.projectSettings.Display.AndroidRenderPercent))
				return
			}
			w.projectSettings.Display.AndroidRenderPercent = n
		} else if path == "WebChunkSizeMB" {
			v, err := strconv.ParseUint(e.UI.ToInput().Text(), 10, 32)
			if err != nil || v == 0 {
				w.setHelp(w.messages().Label("editor.settings.badWeb", "Invalid web archive chunk size"), w.messages().Label("editor.settings.badWebHelp", "Enter a positive whole number of megabytes."))
				e.UI.ToInput().SetTextWithoutEvent(strconv.FormatUint(uint64(w.projectSettings.EffectiveWebChunkSizeMB()), 10))
				return
			}
			w.projectSettings.WebChunkSizeMB = uint32(v)
		} else if path == "PixelsPerUnit" {
			v, err := strconv.ParseFloat(e.UI.ToInput().Text(), 32)
			if err != nil || !textures.ValidPPU(float32(v)) {
				w.setHelp(w.messages().Label("editor.settings.badUnits", "Invalid pixels per unit"), w.messages().Label("editor.settings.badUnitsHelp", "Enter a positive number."))
				e.UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(w.projectSettings.PixelsPerUnit), 'f', -1, 32))
				return
			}
			w.projectSettings.PixelsPerUnit = float32(v)
		} else {
			common_workspace.SetObjectValueFromUI(w.projectSettings, e)
		}
		if strings.HasPrefix(path, "Display.") || path == "PreviewPresets" {
			if err := w.projectSettings.ValidateDisplay(); err != nil {
				w.setHelp(w.messages().Label("editor.settings.badDisplay", "Invalid display settings"), displayDiagnostic(w.messages(), err.Error()))
			} else {
				w.fieldHelp(e)
			}
		}
		if path == "KeepAssets" {
			w.packageDelay = .18
		}
		if path == "Name" && w.page == "project" && w.element("settingsSearch").UI.ToInput().Text() == "" {
			w.element("scope").InnerLabel().SetText(w.projectSettings.Name)
		}
	} else {
		if w.editorBeforeEdit == nil {
			w.editorBeforeEdit = editorGroups(w.editorSettings)
		}
		common_workspace.SetObjectValueFromUI(w.editorSettings, e)
		switch path {
		case "Language":
			w.setHelp(w.Host.Messages.Label("editor.language", "Language"), w.Host.Messages.Label("editor.restart", "Applies after restarting the editor."))
		case "StagePreview":
			w.editor.StageView().SetPreviewPromptShown(false)
		case "EditorCamera.ViewDistance":
			camera := &w.editorSettings.EditorCamera
			if distance := camera.EffectiveViewDistance(); camera.ViewDistance != distance {
				camera.ViewDistance = distance
				w.RequestReload()
			}
			view := w.editor.StageView()
			display := view.ViewportDisplay()
			display.ViewDistance = camera.ViewDistance
			if err := view.SetViewportDisplay(display); err != nil {
				slog.Error("Applying editor view distance", "error", err)
			}
		case "ShowGrid":
			w.editorSettings.ViewportGrid.Visible = w.editorSettings.ShowGrid
			w.editor.StageView().SetGridVisible(w.editorSettings.ShowGrid)
		}
	}
	if e.UI.Type() == ui.ElementTypeCheckbox {
		w.syncToggle(e)
	}
}

func (w *SettingsWorkspace) mcpValueChanged(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.mcpValueChanged").End()
	common_workspace.SetObjectValueFromUI(w.editorSettings, e)
	w.editorSettings.NormalizeMCP()
	w.syncMCPInputs()
	w.editor.UpdateSettings()
	w.refreshMCPStatus()
}

func (w *SettingsWorkspace) rotateMCPKey(*document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.rotateMCPKey").End()
	w.editorSettings.MCP.APIKey = editor_settings.GenerateMCPKey()
	w.syncMCPInputs()
	w.editor.UpdateSettings()
	w.refreshMCPStatus()
}

func (w *SettingsWorkspace) openPluginWebsite(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.openPluginWebsite").End()
	klib.OpenWebsite(e.InnerLabel().Text())
}

func (w *SettingsWorkspace) togglePlugin(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.togglePlugin").End()
	idx, err := strconv.Atoi(e.Attribute("data-idx"))
	if err != nil {
		return
	}

	plugin := &w.plugins[idx]

	// Handle Git plugins differently - remove from storage when disabled
	if strings.HasPrefix(plugin.Path, "git://") {
		if plugin.Config.Enabled {
			// Disable Git plugin by removing from storage
			gitPlugin := strings.TrimPrefix(plugin.Path, "git://")
			if err := editor_plugin.RemoveGitPluginFromStorage(gitPlugin); err != nil {
				slog.Error("failed to remove Git plugin from storage", "plugin", gitPlugin, "error", err)
				return
			}
			plugin.Config.Enabled = false
			slog.Info("Git plugin removed from storage", "plugin", gitPlugin)
		}
		// Note: Re-enabling Git plugins would require re-adding their URL,
		// so we don't handle that case here
		return
	}

	// Local plugin: flip in-memory state AND persist to plugin.json
	// immediately. The RecompileWithPlugins flow only writes plugin.json
	// for *enabled* plugins (it skips disabled ones in its main loop), so
	// without this disk write a disable never sticks across editor sessions
	// and the user would have to hand-edit the file.
	plugin.Config.Enabled = !plugin.Config.Enabled
	if err := editor_plugin.UpdatePluginConfigState(*plugin); err != nil {
		slog.Error("failed to persist plugin enabled state",
			"name", plugin.Config.Name, "package", plugin.Config.PackageName, "error", err)
	}
}

func (w *SettingsWorkspace) clickOpenPlugins(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.togglePlugin").End()
	folder, err := editor_plugin.PluginsFolder()
	if err != nil {
		slog.Error("failed to find the plugins folder", "error", err)
		return
	}
	if err = filesystem.OpenFileBrowserToFolder(folder); err != nil {
		slog.Error("failed to open the file browser to folder", "folder", folder, "error", err)
	}
}

func (w *SettingsWorkspace) recompileEditor(*document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.recompileEditor").End()
	if w.recompiling {
		slog.Warn("the editor is already in the process of recompiling, please wait")
		return
	}
	// An explicit rebuild also picks up source edits and retries failed builds
	// without requiring a change to the enabled set.
	r, ok := w.editor.(editorRecompiler)
	if !ok {
		slog.Error("editor does not support plugin recompilation")
		return
	}
	w.recompiling = true
	err := r.RecompileWithPlugins(w.plugins, func(err error) {
		w.recompiling = false
	})
	if err != nil {
		slog.Error("failed to compile the editor", "error", err)
		w.recompiling = false
	}
}

func (w *SettingsWorkspace) addPluginFromGit(e *document.Element) {
	defer tracing.NewRegion("SettingsWorkspace.addPluginFromGit").End()

	if w.downloadingPlugin {
		slog.Warn("a plugin download is already in progress, please wait")
		return
	}
	if w.recompiling {
		slog.Warn("the editor is already in the process of recompiling, please wait")
		return
	}

	// Get Git URL from the input field
	gitUrlElement, found := w.Doc.GetElementById("gitPluginUrl")
	if !found {
		slog.Error("Git URL input element not found")
		return
	}
	gitUrlElement.UI.ToInput().SetPlaceholder(w.messages().Label("editor.settings.processing", "Processing..."))

	gitURL := gitUrlElement.UI.ToInput().Text()
	if gitURL == "" {
		slog.Warn("Git URL is empty")
		return
	}

	r, ok := w.editor.(editorRecompiler)
	if !ok {
		slog.Error("editor does not support plugin recompilation")
		return
	}

	w.downloadingPlugin = true

	// Show processing status
	statusElement, found := w.Doc.GetElementById("pluginDownloadStatus")
	if found && statusElement.UI != nil {
		if innerLabel := statusElement.InnerLabel(); innerLabel != nil {
			innerLabel.SetText(w.messages().Label("editor.settings.processingGit", "Processing Git URL..."))
		}
		statusElement.UI.Show()
	}

	// Process the Git URL to get module path
	modulePath, err := editor_plugin.AddPluginFromGit(gitURL)
	if err != nil {
		w.downloadingPlugin = false
		slog.Error("failed to process Git URL", "url", gitURL, "error", err)
		if statusElement, found := w.Doc.GetElementById("pluginDownloadStatus"); found && statusElement.UI != nil {
			if innerLabel := statusElement.InnerLabel(); innerLabel != nil {
				innerLabel.SetText(w.messages().Label("editor.settings.badGit", "Failed to process Git URL") + ": " + err.Error())
			}
		}
		return
	}

	// Update status before recompilation
	if statusElement, found := w.Doc.GetElementById("pluginDownloadStatus"); found && statusElement.UI != nil {
		if innerLabel := statusElement.InnerLabel(); innerLabel != nil {
			innerLabel.SetText(modulePath + " · " + w.messages().Label("editor.settings.gitAdded", "Git plugin added. Recompiling editor..."))
		}
	}

	// Clear the input field
	if urlElement, found := w.Doc.GetElementById("gitPluginUrl"); found {
		urlElement.UI.ToInput().SetText("")
	}

	// Refresh the plugins list and recompile immediately
	w.plugins = editor_plugin.AvailablePlugins()
	w.recompiling = true
	if err := r.RecompileWithPlugins(w.plugins, func(err error) {
		w.recompiling = false
		if err != nil {
			slog.Error("failed to compile the editor", "error", err)
			if statusElement, found := w.Doc.GetElementById("pluginDownloadStatus"); found && statusElement.UI != nil {
				if innerLabel := statusElement.InnerLabel(); innerLabel != nil {
					innerLabel.SetText(w.messages().Label("editor.settings.badCompile", "Failed to compile editor") + ": " + err.Error())
				}
			}
		}
	}); err != nil {
		w.recompiling = false
		w.downloadingPlugin = false
		slog.Error("failed to compile the editor", "error", err)
		if statusElement, found := w.Doc.GetElementById("pluginDownloadStatus"); found && statusElement.UI != nil {
			if innerLabel := statusElement.InnerLabel(); innerLabel != nil {
				innerLabel.SetText(w.messages().Label("editor.settings.badCompile", "Failed to compile editor") + ": " + err.Error())
			}
		}
		return
	}

	w.downloadingPlugin = false
	slog.Info("Git plugin added and recompilation started", "module", modulePath)
}

func (w *SettingsWorkspace) uiData() settingsWorkspaceData {
	defer tracing.NewRegion("SettingsWorkspace.uiData").End()
	w.plugins = editor_plugin.AvailablePlugins()
	var problem string
	if controller, ok := w.editor.(extensionController); ok {
		w.extensions, problem = controller.LuaExtensions()
	}
	groups := localizedEditorGroups(w.editorSettings, w.messages())
	return settingsWorkspaceData{
		Editor:         inspectorPage{"editor", groups},
		Project:        inspectorPage{"project", localizedProjectGroups(w.projectSettings, w.messages())},
		Plugins:        w.plugins,
		Extensions:     w.extensions,
		ExtensionError: problem,
		InstallStatus:  w.luaInstallStatus,
		Workspaces:     w.buildWorkspaceRows(),
		Shortcuts:      w.buildShortcutSections(),
	}
}

// buildWorkspaceRows joins the persisted settings.Workspaces order with the
// live registry to produce display data for the Workspaces panel. Settings
// is the source of truth for order; if settings is empty the registry's
// registration order is used as a fallback (the editor reconcile step
// should have populated settings during postProjectLoad, but render before
// that should still produce a sensible list).
func (w *SettingsWorkspace) buildWorkspaceRows() []workspaceRowData {
	rows := make([]workspaceRowData, 0, len(w.editorSettings.Workspaces))
	for _, cfg := range w.editorSettings.Workspaces {
		ws, ok := w.registeredWorkspace(cfg.ID)
		if !ok {
			// Stale entry — show id only so the user knows it exists, but
			// it's effectively unmanageable until the workspace is restored.
			rows = append(rows, workspaceRowData{
				ID:          cfg.ID,
				DisplayName: cfg.ID + " (" + w.messages().Label("editor.settings.missing", "missing") + ")",
				Enabled:     cfg.Enabled,
				IsRequired:  false,
			})
			continue
		}
		rows = append(rows, workspaceRowData{
			ID:          cfg.ID,
			DisplayName: common_workspace.WorkspaceLabel(w.messages(), cfg.ID, ws.DisplayName()),
			Enabled:     cfg.Enabled,
			IsRequired:  ws.IsRequired(),
		})
	}
	return rows
}

func (w *SettingsWorkspace) registeredWorkspace(id string) (editor_workspace.Workspace, bool) {
	if registry, ok := w.editor.(interface {
		RegisteredWorkspace(string) (editor_workspace.Workspace, bool)
	}); ok {
		return registry.RegisteredWorkspace(id)
	}
	return editor_workspace_registry.Get(id)
}

func (w *SettingsWorkspace) funcMap() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"showPage":               w.showPage,
		"filterSettings":         w.filterSettings,
		"toggleGroup":            w.toggleGroup,
		"jumpToGroup":            w.jumpToGroup,
		"fieldHelp":              w.fieldHelp,
		"toggleSecret":           w.toggleSecret,
		"valueChanged":           w.valueChanged,
		"selectUIScale":          w.selectUIScale,
		"submitUIScale":          w.submitUIScale,
		"showPackaging":          w.showPackaging,
		"previewCrash":           w.previewCrash,
		"openPluginWebsite":      w.openPluginWebsite,
		"togglePlugin":           w.togglePlugin,
		"toggleExtension":        w.toggleExtension,
		"installLua":             w.installLua,
		"clickOpenPlugins":       w.clickOpenPlugins,
		"recompileEditor":        w.recompileEditor,
		"addPluginFromGit":       w.addPluginFromGit,
		"toggleWorkspaceEnabled": w.toggleWorkspaceEnabled,
		"moveWorkspaceUp":        w.moveWorkspaceUp,
		"moveWorkspaceDown":      w.moveWorkspaceDown,
		"rotateMCPKey":           w.rotateMCPKey,
		"captureShortcut":        w.captureShortcut,
		"clearShortcut":          w.clearShortcut,
		"resetShortcut":          w.resetShortcut,
		"resetShortcuts":         w.resetShortcuts,
		"exportShortcuts":        w.exportShortcuts,
		"importShortcuts":        w.importShortcuts,
		"editInputMap":           w.editInputMap,
		"inputChanged":           w.inputChanged,
	}
}

func (w *SettingsWorkspace) previewCrash(*document.Element) {
	if err := crashreport.Preview(w.projectSettings.CrashReporting, w.projectSettings.Name); err != nil {
		slog.Error("Preview crash report", "error", err)
		w.setHelp(w.messages().Label("editor.settings.crashReporting", "Crash reporting"), err.Error())
	}
}

func (w *SettingsWorkspace) reloadedUI() {
	defer tracing.NewRegion("SettingsWorkspace.reloadedUI").End()
	w.setupProjectSelectors()
	w.setupUIScale()
	w.tooltips.Bind(w.Doc, "propertyRow", "listRow", "shortcutRow", "actionRow")
	w.reloadRequested = false
	if w.collapsed == nil {
		w.collapsed = make(map[string]bool)
	}
	w.element("BatteryRefreshRate").UI.SetDisabled(!w.editorSettings.UseBatteryRefreshRate)
	if w.inputs.revision != "" {
		w.showInputMap()
	}
}

func (w *SettingsWorkspace) refreshMCPStatus() {
	if status, ok := w.editor.(interface{ MCPStatus() string }); ok && w.Doc != nil {
		if e := w.element("mcpStatus"); e != nil {
			e.InnerLabel().SetText(status.MCPStatus())
		}
	}
}

func (w *SettingsWorkspace) syncMCPInputs() {
	if w.Doc == nil {
		return
	}
	if elm, ok := w.Doc.GetElementById("MCP.Enabled"); ok && elm.UI != nil {
		elm.UI.ToCheckbox().SetCheckedWithoutEvent(w.editorSettings.MCP.Enabled)
	}
	if elm, ok := w.Doc.GetElementById("MCP.Port"); ok && elm.UI != nil {
		elm.UI.ToInput().SetTextWithoutEvent(strconv.Itoa(int(w.editorSettings.MCP.Port)))
	}
	if elm, ok := w.Doc.GetElementById("MCP.APIKey"); ok && elm.UI != nil {
		elm.UI.ToInput().SetTextWithoutEvent(w.editorSettings.MCP.APIKey)
	}
}
