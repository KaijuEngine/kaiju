/******************************************************************************/
/* editor.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_logging"
	"kaijuengine.com/editor/editor_overlay/build_dialog"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/global_interface/menu_bar"
	"kaijuengine.com/editor/global_interface/status_bar"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_previews"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	platformPower "kaijuengine.com/platform/power"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	profiles "kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"

	// Built-in workspace packages register themselves with
	// editor_workspace_registry from their init(). Blank-imported here for
	// the side effect; files in this package that need the concrete types
	// (e.g. editor_menu_bar_handler.go) re-import them by name.
	_ "kaijuengine.com/editor/editor_workspace/content_workspace"
	_ "kaijuengine.com/editor/editor_workspace/lighting_workspace"
	_ "kaijuengine.com/editor/editor_workspace/material_workspace"
	_ "kaijuengine.com/editor/editor_workspace/mesh_terrain_workspace"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	_ "kaijuengine.com/editor/editor_workspace/ui_workspace"
	_ "kaijuengine.com/editor/editor_workspace/vfx_workspace"
)

// Editor is the entry point structure for the entire editor. It acts as the
// delegate to the various systems and holds the primary members that make up
// the bulk of the editor identity.
//
// The design goal of the editor is different than that of the [engine.Host], as
// it is not intended to be passed around for access to the system. Instead it
// will supply interface functions that are needed to the systems that it holds
// internally.
type Editor struct {
	closePending          bool
	savingAll             bool
	closeAfterSave        bool
	tabRefresh            float64
	stageTabRevision      uint64
	stageTabDirty         bool
	stageTabChecked       bool
	pendingUpdate         *editorUpdate
	updateOpen            bool
	resumeAfterClose      func()
	projectSelected       bool
	opening               *openingStage
	contentScan           contentScan
	buildJobs             buildJobs
	pluginWriter          *os.File
	pluginTrial           *pluginTrial
	playtestThrottled     bool
	audioMonitor          *gameAudioMonitor
	buildDialog           *build_dialog.Dialog
	host                  *engine.Host
	settings              editor_settings.Settings
	project               project.Project
	workspaceState        WorkspaceState
	activeWorkspaces      map[string]editor_workspace.Workspace
	extensionPanels       map[string]*extensionPanel
	workspaceOrder        []string
	initializedWorkspaces map[string]struct{}
	globalInterfaces      globalUI
	currentWorkspace      editor_workspace.Workspace
	logging               editor_logging.Logging
	history               memento.History
	events                editor_events.EditorEvents
	stageView             editor_stage_view.StageView
	plugins               []editor_plugin.EditorPlugin
	fileDropRouter        FileDropRouter
	window                struct {
		activateId     events.Id
		deactivateId   events.Id
		lastActiveTime time.Time
	}
	contentPreviewer content_previews.ContentPreviewer
	updateId         engine.UpdateId
	mcpServer        *editorMCP
	extensions       luaExtensionManager
	actions          *editor_action.Service
	blurred          int
	actionPaletteKey struct {
		pending bool
		moved   bool
	}
	power powerState
	// sessionDisabledPlugins holds module paths of plugins the user chose
	// to skip via the startup-validation modal's "Continue" button (only
	// MISSING plugins are recorded here — stale plugins are not tracked,
	// see editor_plugin_validation.go for the rationale). Process-local
	// only; never persisted to plugin.json. Cleared at next process start.
	// Read by MissingCompiledPlugins to suppress repeat modals within the
	// same process. Touched only from the main UI goroutine — no lock
	// needed.
	sessionDisabledPlugins map[string]struct{}
}

type globalUI struct {
	menuBar   menu_bar.MenuBar
	statusBar status_bar.StatusBar
}

const (
	editorPowerPollInterval         = 5.0
	launchMaxTextureCreatesPerFrame = 8
	launchMaxTextureBytesPerFrame   = 32 * 1024 * 1024
)

type powerStatusQuery func() (platformPower.Status, error)

type powerState struct {
	query       powerStatusQuery
	lastStatus  platformPower.Status
	initialized bool
	pollElapsed float64
}

func (ed *Editor) Host() *engine.Host { return ed.host }

func (ed *Editor) ContentPreviewer() *content_previews.ContentPreviewer {
	return &ed.contentPreviewer
}

// FocusInterface is responsible for enabling the input on the various
// interfaces that are currently presented to the developer. This primarily
// includes the menu bar, status bar, and whichever workspace is active.
func (ed *Editor) FocusInterface() {
	defer tracing.NewRegion("Editor.FocusInterface").End()
	if ed.blurred == 0 {
		return
	}
	ed.blurred--
	if ed.blurred > 0 {
		return
	}
	ed.globalInterfaces.menuBar.Focus()
	ed.globalInterfaces.statusBar.Focus()
	if ed.currentWorkspace != nil {
		ed.currentWorkspace.Focus()
	}
}

// BlurInterface is responsible for disabling the input on the various
// interfaces that are currently presented to the developer. This primarily
// includes the menu bar, status bar, and whichever workspace is active.
func (ed *Editor) BlurInterface() {
	defer tracing.NewRegion("Editor.BlurInterface").End()
	if ed.host != nil && ed.host.Window != nil {
		ed.host.Window.Navigation.Cancel()
	}
	ed.blurred++
	if ed.blurred > 1 {
		return
	}
	ed.globalInterfaces.menuBar.Blur()
	ed.globalInterfaces.statusBar.Blur()
	if ed.currentWorkspace != nil {
		ed.currentWorkspace.Blur()
	}
}

func (ed *Editor) IsInputFocused() bool {
	if ui.AnyInputFocused() {
		return true
	}
	if ed.globalInterfaces.menuBar.IsFocusedOnInput() {
		return true
	} else if ed.globalInterfaces.statusBar.IsFocusedOnInput() {
		return true
	}
	if ed.currentWorkspace == nil {
		return false
	}
	return ed.currentWorkspace.IsFocusedOnInput()
}

func (ed *Editor) earlyLoadUI() {
	defer tracing.NewRegion("Editor.earlyLoadUI").End()
	ed.globalInterfaces.menuBar.Initialize(ed.host, ed)
	ed.globalInterfaces.statusBar.Initialize(ed.host, &ed.logging, ed)
}

func (ed *Editor) UpdateSettings() {
	ed.host.Window.SetUIScaleOverride(float32(ed.settings.UIScalePercent) / 100)
	ed.setFrameRateLimitForPowerStatus(ed.queryAndCachePowerStatus())
	if matrix.Approx(ed.settings.UIScrollSpeed, 0) {
		ed.settings.UIScrollSpeed = 1
	}
	ed.settings.NormalizeMCP()
	ui.UIScrollSpeed = ed.settings.UIScrollSpeed
	ed.updateMCP()
	if err := ed.settings.Save(); err != nil {
		slog.Error("failed to save the editor settings", "error", err)
		return
	}
	if w, ok := workspaceAs[*settings_workspace.SettingsWorkspace](ed, settings_workspace.ID); ok {
		w.EditorSettingsSaved()
	}
}

func (ed *Editor) queryAndCachePowerStatus() platformPower.Status {
	status := ed.queryPowerStatus()
	ed.power.lastStatus = status
	ed.power.initialized = true
	ed.power.pollElapsed = 0
	return status
}

func (ed *Editor) queryPowerStatus() platformPower.Status {
	query := ed.power.query
	if query == nil {
		query = platformPower.Query
	}
	status, err := query()
	if err != nil {
		slog.Debug("failed to query power status", "error", err)
		return platformPower.Status{Source: platformPower.SourceUnknown, BatteryPercent: -1}
	}
	return status
}

func (ed *Editor) setFrameRateLimitForPowerStatus(status platformPower.Status) {
	if ed.host == nil {
		return
	}
	ed.host.SetFrameRateLimit(int64(ed.effectiveRefreshRate(status)))
}

func (ed *Editor) effectiveRefreshRate(status platformPower.Status) int32 {
	refreshRate := ed.settings.RefreshRate
	if ed.settings.UseBatteryRefreshRate && status.OnBattery() {
		refreshRate = ed.settings.BatteryRefreshRate
	}
	refreshRate = klib.Clamp(refreshRate, 0, 320)
	const playtestFPS = 3
	if ed.playtestThrottled && (refreshRate == 0 || refreshRate > playtestFPS) {
		return playtestFPS
	}
	return refreshRate
}

func (ed *Editor) postProjectLoad(blank bool, closeChooser func()) {
	defer tracing.NewRegion("Editor.lateLoadUI").End()
	if err := ed.beginProjectEditing(); err != nil {
		ed.retryNewProjectOverlay(err)
		return
	}
	path := ed.project.FileSystem().FullPath("")
	if err := ed.settings.AddRecentProject(path); err != nil {
		slog.Warn("failed to save recent project", "error", err)
	}
	if !autoTestEnabled() {
		ed.refreshTaskbar(path)
	}
	ed.host.RunOnMainThread(func() {
		var load *openingStage
		if blank {
			ed.project.LoadBuiltInBindings()
		} else {
			load = ed.beginStageDiscovery()
		}
		editorContent := ed.host.AssetDatabase().(*editor_embedded_content.EditorContent)
		editorContent.Pfs = ed.project.FileSystem()
		ed.contentScan = contentScan{ready: true}
		editorContent.SetProjectContentIndex(ed.project.CacheDatabase().List())
		ed.events.OnContentAdded.Add(func(ids []string) {
			editorContent.SetProjectContentIndex(ed.project.CacheDatabase().List())
		})
		// Make the new metadata visible before Stage rebuilds its sprites,
		// regardless of workspace order or whether Content is open.
		ed.events.OnContentChangesSaved.Add(func(id string) {
			cc, err := ed.Cache().Read(id)
			if err != nil || !cc.CanSetTextureFilter() {
				return
			}
			streamingChanged := editorContent.VirtualTextureProduct(id) != cc.VirtualTextureProduct
			if streamingChanged || editorContent.ContentFilter(id) != cc.Filter() || editorContent.TextureMeta(id) != cc.TextureMetaJSON() {
				editorContent.SetProjectContentIndex(ed.Cache().List())
			}
			if streamingChanged {
				editor_workspace.RefreshTexture(ed.host, cc)
			}
		})
		ed.events.OnContentRenamed.Add(func(string) { editorContent.SetProjectContentIndex(ed.project.CacheDatabase().List()) })
		ed.events.OnContentRemoved.Add(func([]string) { editorContent.SetProjectContentIndex(ed.project.CacheDatabase().List()) })
		ed.events.OnContentGuidChanged.Add(func(change project.ContentGuidChange) {
			editorContent.SetProjectContentIndex(ed.project.CacheDatabase().List())
			editor_workspace.ApplyContentGuidChange(ed, change)
		})
		if err := ed.loadLighting(); err != nil {
			slog.Error("Loading lighting", "error", err)
		}
		ed.host.SetPixelsPerUnit(ed.project.Settings.PixelsPerUnit)
		ed.host.MeshCache().SetGeometrySettings(ed.project.Settings.VirtualizedGeometry)
		ed.host.TextureCache().SetUploadBudget(rendering.TextureUploadBudget{
			MaxCreatesPerFrame: launchMaxTextureCreatesPerFrame,
			MaxBytesPerFrame:   launchMaxTextureBytesPerFrame,
		})
		ed.activeWorkspaces = map[string]editor_workspace.Workspace{}
		ed.initializedWorkspaces = map[string]struct{}{}
		ed.reconcileWorkspaces()
		ed.initializeWorkspaces()
		ed.rebuildMenuBarTabs()

		// Close the project chooser, but keep all editor input disabled
		// until every component and its preview have been restored.
		if closeChooser != nil {
			closeChooser()
		}
		finish := func() {
			ed.finishProjectLoad(blank)
			ed.FocusInterface()
			if ed.pluginTrial != nil {
				ed.resumePluginWorkspace()
			}
		}
		if load != nil {
			ed.showStagePreview(load, finish)
		} else {
			finish()
		}
	})
}

func (ed *Editor) finishProjectLoad(blank bool) {
	ed.host.Window.OnCloseRequest = ed.requestClose
	ed.setupWindowActivity()
	ed.watchLuaExtensions()
	ed.connectFileDropRouter()
	if id := ed.firstSelectableWorkspaceID(); id != WorkspaceStateNone {
		ed.setWorkspaceState(id)
	}
	var autoTestBuild chan error
	if autoTestEnabled() {
		autoTestBuild = make(chan error, 1)
		ed.updateId = ed.host.Updater.AddUpdate(ed.autoTestUpdate(autoTestBuild))
	} else {
		ed.updateId = ed.host.Updater.AddUpdate(ed.update)
	}
	for k, v := range editorPluginRegistry {
		if err := v.Launch(ed); err != nil {
			slog.Error("failed to launch plugin", "key", k, "error", err)
			if ed.pluginTrial != nil {
				ed.pluginTrial.failed(k, err)
			}
			continue
		}
		ed.plugins = append(ed.plugins, v)
	}
	// A plugin's Launch may have called RegisterWorkspace late. Pick up any
	// new entries, initialize them, and refresh the menu bar.
	if ed.reconcileWorkspaces() {
		ed.initializeWorkspaces()
		ed.rebuildMenuBarTabs()
	}
	// Pre-warm the, quite large, material icons PNG file
	ed.host.TextureCache().Texture("MaterialIcons-Regular.png", textures.TextureFilterLinear)

	// A blank project already has all its bindings. Script edits trigger
	// discovery, and Play/Build type-check the target before compiling.
	if autoTestBuild != nil {
		go func() { autoTestBuild <- ed.project.CompileChecked("debug") }()
	} else if !blank {
		go ed.project.CompileDebug()
	}
}

// defaultWorkspaceOrder is the canonical first-time ordering of the built-in
// workspaces. Used by reconcileWorkspaces when a workspace has no entry in
// persisted settings yet (first run, or a workspace was just registered).
// Plugin workspaces and any built-ins not listed here are appended at the
// end in registration order. The user's drag-reorder choices override this.
var defaultWorkspaceOrder = []string{
	"stage",
	"content",
	"ui",
	"animation",
	"vfx",
	"motion",
	"material",
	"lighting",
	"mesh-terrain",
	"scripting",
	"settings",
}

// reconcileWorkspaces walks the global registry and the persisted
// settings.Workspaces slice and produces a single source of truth for which
// workspaces should be active and in what order. Returns true if the active
// set changed (a new workspace appeared, e.g. a plugin registered late).
//
// The reconciliation rules are:
//   - any workspace in the registry that has no settings entry yet is
//     inserted into settings.Workspaces with Enabled=true. Insertion order
//     follows defaultWorkspaceOrder when the new id is in that list;
//     otherwise the entry is appended last (in registry registration order).
//   - any settings entry whose ID is no longer in the registry is dropped
//     (a plugin was uninstalled).
//   - any required workspace (IsRequired() == true) is force-enabled
//     regardless of stored state, so the user cannot brick the editor.
func (ed *Editor) reconcileWorkspaces() bool {
	defer tracing.NewRegion("Editor.reconcileWorkspaces").End()
	registered := map[string]editor_workspace.Workspace{}
	all := ed.registeredWorkspaces()
	for _, w := range all {
		registered[w.ID()] = w
	}
	// The first Lua scan runs asynchronously. Keep saved tab order and
	// activation settings for those workspaces until discovery finishes.
	pruned := ed.settings.Workspaces[:0]
	for _, cfg := range ed.settings.Workspaces {
		if _, ok := registered[cfg.ID]; ok || (ed.extensionPanels == nil && strings.HasPrefix(cfg.ID, panelIDPrefix)) {
			pruned = append(pruned, cfg)
		}
	}
	ed.settings.Workspaces = pruned
	// Compute the set of registered workspaces missing from settings.
	known := map[string]bool{}
	for _, cfg := range ed.settings.Workspaces {
		known[cfg.ID] = true
	}
	missing := map[string]bool{}
	for _, w := range all {
		if !known[w.ID()] {
			missing[w.ID()] = true
		}
	}
	// Insert missing entries: first walk defaultWorkspaceOrder so we honor
	// the canonical first-time ordering, then append everything else in
	// registration order so plugin workspaces show up at the end.
	for _, id := range defaultWorkspaceOrder {
		if !missing[id] {
			continue
		}
		// Upgrading a layout that predates Animation should also put the
		// new tab beside VFX. Never reorder an existing user configuration.
		at := len(ed.settings.Workspaces)
		if id == "animation" && known["vfx"] {
			at = slices.IndexFunc(ed.settings.Workspaces, func(cfg editor_settings.WorkspaceConfig) bool {
				return cfg.ID == "vfx"
			})
		}
		if id == "motion" && known["vfx"] {
			at = 1 + slices.IndexFunc(ed.settings.Workspaces, func(cfg editor_settings.WorkspaceConfig) bool {
				return cfg.ID == "vfx"
			})
		}
		if id == "mesh-terrain" && known["lighting"] {
			at = 1 + slices.IndexFunc(ed.settings.Workspaces, func(cfg editor_settings.WorkspaceConfig) bool {
				return cfg.ID == "lighting"
			})
		}
		ed.settings.Workspaces = slices.Insert(ed.settings.Workspaces, at, editor_settings.WorkspaceConfig{ID: id, Enabled: true})
		delete(missing, id)
	}
	for _, w := range all {
		id := w.ID()
		if !missing[id] {
			continue
		}
		ed.settings.Workspaces = append(ed.settings.Workspaces, editor_settings.WorkspaceConfig{
			ID:      id,
			Enabled: true,
		})
		delete(missing, id)
	}
	// Force required workspaces enabled.
	for i := range ed.settings.Workspaces {
		w := registered[ed.settings.Workspaces[i].ID]
		if w != nil && w.IsRequired() {
			ed.settings.Workspaces[i].Enabled = true
		}
	}
	// Recompute active set + order.
	changed := false
	newOrder := make([]string, 0, len(ed.settings.Workspaces))
	for _, cfg := range ed.settings.Workspaces {
		if !cfg.Enabled || registered[cfg.ID] == nil {
			continue
		}
		newOrder = append(newOrder, cfg.ID)
		if _, already := ed.activeWorkspaces[cfg.ID]; !already {
			ed.activeWorkspaces[cfg.ID] = registered[cfg.ID]
			changed = true
		}
	}
	// Drop active entries that were disabled.
	for id := range ed.activeWorkspaces {
		stillActive := false
		for _, keep := range newOrder {
			if keep == id {
				stillActive = true
				break
			}
		}
		if !stillActive {
			ed.activeWorkspaces[id].Shutdown()
			delete(ed.activeWorkspaces, id)
			delete(ed.initializedWorkspaces, id)
			changed = true
		}
	}
	if !sliceEqual(ed.workspaceOrder, newOrder) {
		ed.workspaceOrder = newOrder
		changed = true
	}
	ed.registerRegisteredWorkspaceActions()
	return changed
}

// initializeWorkspaces calls Initialize on any active workspace that has not
// yet been initialized. Idempotent — safe to call repeatedly after
// reconciliation; previously-initialized workspaces are skipped via the
// initializedWorkspaces tracker.
func (ed *Editor) initializeWorkspaces() {
	defer tracing.NewRegion("Editor.initializeWorkspaces").End()
	for _, id := range ed.workspaceOrder {
		if _, done := ed.initializedWorkspaces[id]; done {
			continue
		}
		w := ed.activeWorkspaces[id]
		if err := w.Initialize(ed); err != nil {
			slog.Error("failed to initialize workspace", "id", id, "error", err)
			continue
		}
		ed.initializedWorkspaces[id] = struct{}{}
	}
}

// firstSelectableWorkspaceID returns the id of the first enabled workspace
// in load order. Returns WorkspaceStateNone if nothing is enabled (which
// should be impossible because Stage, Content, and Settings are required).
func (ed *Editor) firstSelectableWorkspaceID() WorkspaceState {
	for _, cfg := range ed.settings.Workspaces {
		if cfg.Enabled && ed.activeWorkspaces[cfg.ID] != nil {
			return cfg.ID
		}
	}
	return WorkspaceStateNone
}

// ApplyWorkspaceConfigChanges is called by the settings workspace after the
// user toggles enable/visible or reorders a workspace. Re-runs reconciliation
// (which may shut down workspaces that are now disabled, initialize newly-
// enabled ones), rebuilds the menu bar tab strip, and switches the active
// workspace if the current one has been disabled.
func (ed *Editor) ApplyWorkspaceConfigChanges() {
	defer tracing.NewRegion("Editor.ApplyWorkspaceConfigChanges").End()
	ed.reconcileWorkspaces()
	ed.initializeWorkspaces()
	ed.rebuildMenuBarTabs()
	if _, ok := ed.activeWorkspaces[ed.workspaceState]; !ok {
		// Current workspace was disabled. Fall back to first selectable.
		if id := ed.firstSelectableWorkspaceID(); id != WorkspaceStateNone {
			ed.workspaceState = WorkspaceStateNone // force setWorkspaceState to switch
			ed.setWorkspaceState(id)
		}
	}
}

// rebuildMenuBarTabs pushes the current ordered, enabled workspace set into
// the menu bar. Called on initial load, when a plugin registers a workspace
// late, and when the user toggles enable/order in settings.
func (ed *Editor) rebuildMenuBarTabs() {
	defer tracing.NewRegion("Editor.rebuildMenuBarTabs").End()
	tabs := make([]menu_bar.WorkspaceTab, 0, len(ed.workspaceOrder))
	for _, id := range ed.workspaceOrder {
		w := ed.activeWorkspaces[id]
		tabs = append(tabs, menu_bar.WorkspaceTab{
			ID:          id,
			DisplayName: w.DisplayName(),
		})
	}
	ed.globalInterfaces.menuBar.RebuildWorkspaceTabs(tabs, ed.workspaceState)
}

func sliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (ed *Editor) update(deltaTime float64) {
	ed.updatePowerState(deltaTime)
	ed.tabRefresh -= deltaTime
	if ed.tabRefresh <= 0 {
		ed.tabRefresh = 0.35
		ed.refreshUnsavedTabs()
	}
	ed.globalInterfaces.menuBar.SetRunStageProgress(ed.buildJobs.localizedProgress(ed.dialogMessages()))
	if ed.buildDialog != nil {
		ed.updateBuildDialog()
	}
	if ed.blurred == 0 {
		ed.pollContent(deltaTime)
	}
	if ed.blurred > 0 {
		// A modal such as the audio monitor blocks Stage input. Keep the
		// read-only game feed draining so it can detect a closed game.
		if w, ok := ed.currentWorkspace.(*stage_workspace.StageWorkspace); ok {
			w.UpdateLiveGame()
		}
		return
	}
	if context_menu.IsOpen() {
		if ed.currentWorkspace != nil {
			ed.currentWorkspace.Update(deltaTime)
		}
		return
	}
	// A transform drag owns keyboard entry, including numeric workspace
	// shortcuts, until it is committed or cancelled.
	if ed.stageView.IsManipulatingGizmo() && ed.currentWorkspace != nil {
		ed.currentWorkspace.Update(deltaTime)
		return
	}
	kb := &ed.host.Window.Keyboard
	if ed.processActionPaletteShortcut(kb) {
		return
	}
	if ed.processActionKeyBindings(kb) {
		return
	}
	if ed.currentWorkspace != nil {
		if !ed.stageView.IsFlyCameraInputActive() {
			processWorkspaceHotkeys(ed, kb)
		}
		ed.currentWorkspace.Update(deltaTime)
	}
}

func (ed *Editor) updatePowerState(deltaTime float64) {
	// Only the editor thread may change the host ticker. Keep polling input
	// and attached commands while leaving most GPU time to the child.
	if active := ed.buildJobs.playtestRunning(); active != ed.playtestThrottled {
		ed.playtestThrottled = active
		ed.setFrameRateLimitForPowerStatus(ed.power.lastStatus)
	}
	if !ed.settings.UseBatteryRefreshRate {
		return
	}
	if !ed.power.initialized {
		ed.setFrameRateLimitForPowerStatus(ed.queryAndCachePowerStatus())
		return
	}
	ed.power.pollElapsed += deltaTime
	if ed.power.pollElapsed < editorPowerPollInterval {
		return
	}
	ed.power.pollElapsed = 0
	status := ed.queryPowerStatus()
	if status.Source == ed.power.lastStatus.Source && status.HasBattery == ed.power.lastStatus.HasBattery {
		ed.power.lastStatus = status
		return
	}
	ed.power.lastStatus = status
	ed.setFrameRateLimitForPowerStatus(status)
}

func processWorkspaceHotkeys(ed *Editor, kb *hid.Keyboard) {
	for _, hk := range ed.currentWorkspace.Hotkeys() {
		if matchesKeyPress(kb, hk.Keys, func(p hid.KeyPress) bool {
			return (!hk.Ctrl || p.Ctrl) && (!hk.Meta || p.Meta) && (!hk.Shift || p.Shift) && (!hk.Alt || p.Alt)
		}) {
			hk.Call()
		}
	}
}

func (ed *Editor) loadLighting() error {
	cfg, err := profiles.ReadProject(ed.ProjectFileSystem())
	if err != nil {
		return err
	}
	ed.host.LightingProfiles = cfg
	ed.stageView.SavedLighting = cfg
	return nil
}
