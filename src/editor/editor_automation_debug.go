//go:build editor && debug

package editor

import (
	"context"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/animation_workspace"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	"kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/editor/editor_workspace/mesh_terrain_workspace"
	"kaijuengine.com/editor/editor_workspace/motion_workspace"
	"kaijuengine.com/editor/editor_workspace/scripting_workspace"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/engine"
)

// Closing the ordinary Settings workspace would persist this test's language
// selection and overwrite the developer's preferences.
type localizationSettings struct {
	settings_workspace.SettingsWorkspace
}

func (w *localizationSettings) Close() { w.CommonClose() }

// IntegrationLocalization uses the ordinary editor menus, shortcut dispatch
// and save dialogs without reading or writing user preferences.
func IntegrationLocalization(host *engine.Host, root string) (*Editor, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, err
	}
	ed.reconcileWorkspaces()
	ed.translateActions()
	ed.logging.Initialize(host, host.LogStream)
	ed.earlyLoadUI()
	shutdown, err := ed.integrationWorkspaces(new(motion_workspace.Workspace), new(mesh_terrain_workspace.Workspace), new(localizationSettings))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	host.Updater.AddUpdate(func(float64) {
		if ed.blurred == 0 && ed.currentWorkspace.ID() == stage_workspace.ID {
			ed.processActionKeyBindings(&host.Window.Keyboard)
		}
	})
	ed.workspaceOrder = append([]string(nil), defaultWorkspaceOrder...)
	ed.rebuildMenuBarTabs()
	return ed, func() { cleanup(); shutdown() }, nil
}

// IntegrationMeshTerrain opens a fresh document in an isolated editor.
func IntegrationMeshTerrain(host *engine.Host, root string) (*Editor, *mesh_terrain_workspace.Workspace, mcp.Handler, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	// The terrain picker blurs the editor menu and status bars while open.
	ed.logging.Initialize(host, host.LogStream)
	ed.earlyLoadUI()
	w := new(mesh_terrain_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	if err := ed.SelectWorkspace(w.ID()); err != nil {
		cleanup()
		w.Shutdown()
		return nil, nil, nil, nil, err
	}
	return ed, w, ed.automationSession().Handler(), func() { cleanup(); w.Shutdown() }, nil
}

// IntegrationLighting exposes the same editor to the workspace and MCP.
func IntegrationLighting(host *engine.Host, root string) (*Editor, *lighting_workspace.Workspace, mcp.Handler, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	w := new(lighting_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	if err := ed.SelectWorkspace(w.ID()); err != nil {
		cleanup()
		w.Shutdown()
		return nil, nil, nil, nil, err
	}
	return ed, w, ed.automationSession().Handler(), func() { cleanup(); w.Shutdown() }, nil
}

// IntegrationMotion starts in Stage so publication also tests the tab switch.
func IntegrationMotion(host *engine.Host, root string) (*motion_workspace.Workspace, mcp.Handler, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, err
	}
	w := new(motion_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	return w, ed.automationSession().Handler(), func() { cleanup(); w.Shutdown() }, nil
}

// IntegrationAnimation opens the same live adapter as the editor without
// loading a user's settings or plugins.
func IntegrationAnimation(host *engine.Host, root string) (*animation_workspace.Workspace, mcp.Handler, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, err
	}
	w := new(animation_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	return w, ed.automationSession().Handler(), func() { cleanup(); w.Shutdown() }, nil
}

// IntegrationUIStudio uses the live adapter without opening a user project.
func IntegrationUIStudio(host *engine.Host, root string) (*ui_workspace.UIWorkspace, mcp.Handler, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, nil, err
	}
	if err = ed.SelectWorkspace(ui_workspace.ID); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	return ed.currentWorkspace.(*ui_workspace.UIWorkspace), ed.automationSession().Handler(), cleanup, nil
}

// IntegrationAutomation opens Stage, Materials, VFX and UI against a temporary
// project. It never loads the user's settings, plugins, or recent projects.
func IntegrationAutomation(host *engine.Host, root string) (mcp.Handler, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, err
	}
	w := new(vfx_workspace.Workspace)
	if err := w.Initialize(ed); err != nil {
		cleanup()
		return nil, nil, err
	}
	ed.activeWorkspaces[w.ID()] = w
	studio := new(material_workspace.Workspace)
	if err := studio.Initialize(ed); err != nil {
		cleanup()
		w.Shutdown()
		return nil, nil, err
	}
	ed.activeWorkspaces[studio.ID()] = studio
	return ed.automationSession().Handler(), func() {
		cleanup()
		studio.Shutdown()
		w.Shutdown()
	}, nil
}

// IntegrationPlaytest enables build and launch only for the dedicated
// playtest fixture. Other automation fixtures keep their read/save grants.
func IntegrationPlaytest(host *engine.Host, root string) (mcp.Handler, func(), error) {
	ed, cleanup, err := integrationPlayEditor(host, root)
	if err != nil {
		return nil, nil, err
	}
	return ed.automationSession().Handler(), cleanup, nil
}

// IntegrationLivePreview gives only the live-preview fixture access to its
// own instrumented child. No editor credentials are read from disk.
func IntegrationLivePreview(host *engine.Host, root string) (mcp.Handler, func(string) (mcp.Handler, string, error), func(), error) {
	ed, cleanup, err := integrationPlayEditor(host, root)
	if err != nil {
		return nil, nil, nil, err
	}
	ed.settings.MCP.APIKey = editor_settings.GenerateMCPKey()
	return ed.automationSession().Handler(), ed.liveGameClient, cleanup, nil
}

func integrationPlayEditor(host *engine.Host, root string) (*Editor, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, err
	}
	ed.settings.MCP.AllowBuild = true
	ed.settings.MCP.AllowLaunch = true
	if id := ed.project.Settings.EntryPointStage; ed.stageView.Manager().StageId() != id {
		if err := ed.stageView.Manager().LoadStage(id, host, ed.Cache(), &ed.project); err != nil {
			cleanup()
			return nil, nil, err
		}
		ed.history.Clear()
	}
	return ed, cleanup, nil
}

// IntegrationVFXClip exercises the CLI encoder over an authenticated MCP
// connection. The caller supplies the path outside the Lua environment.
func IntegrationVFXClip(ctx context.Context, h mcp.Handler, path string) error {
	clip := effectClip{width: 960, height: 540, frames: 120, fps: 24, path: path}
	return clip.export(ctx, h)
}

// IntegrationToolEditor loads a single in-memory extension in a private editor.
func IntegrationToolEditor(host *engine.Host, root string, ext editor_plugin.LuaExtension) (*Editor, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, err
	}
	ed.logging.Initialize(host, host.LogStream)
	ed.earlyLoadUI()
	sw := &scripting_workspace.Workspace{}
	if err := sw.Initialize(ed); err != nil {
		return nil, nil, err
	}
	ed.activeWorkspaces[sw.ID()] = sw
	ed.workspaceOrder = []string{stage_workspace.ID, sw.ID()}
	ed.rebuildMenuBarTabs()
	ed.applyExtensions(prepareExtensions(context.Background(), extensionScan{}, []editor_plugin.LuaExtension{ext}, nil))
	return ed, func() {
		ed.applyExtensions(extensionScan{})
		cleanup()
		sw.Shutdown()
	}, nil
}

// IntegrationCloseEditor installs the normal close path in an isolated project.
func IntegrationCloseEditor(host *engine.Host, root string) (*Editor, func(), error) {
	ed, cleanup, err := integrationEditor(host, root)
	if err != nil {
		return nil, nil, err
	}
	ed.logging.Initialize(host, host.LogStream)
	ed.earlyLoadUI()
	shutdown, err := ed.integrationWorkspaces(new(settings_workspace.SettingsWorkspace))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	host.Window.OnCloseRequest = ed.requestClose
	return ed, func() {
		host.Window.OnCloseRequest = nil
		cleanup()
		shutdown()
	}, nil
}

func (ed *Editor) integrationWorkspaces(others ...editor_workspace.Workspace) (func(), error) {
	extra := []editor_workspace.Workspace{
		new(content_workspace.ContentWorkspace),
		new(animation_workspace.Workspace), new(vfx_workspace.Workspace),
		new(material_workspace.Workspace), new(lighting_workspace.Workspace),
		new(scripting_workspace.Workspace),
	}
	extra = append(extra, others...)
	ed.workspaceOrder = []string{stage_workspace.ID, ui_workspace.ID}
	for i, w := range extra {
		if err := w.Initialize(ed); err != nil {
			for _, initialized := range extra[:i] {
				initialized.Shutdown()
			}
			return nil, err
		}
		ed.activeWorkspaces[w.ID()] = w
		ed.workspaceOrder = append(ed.workspaceOrder, w.ID())
	}
	ed.initializedWorkspaces = map[string]struct{}{}
	for _, id := range ed.workspaceOrder {
		ed.initializedWorkspaces[id] = struct{}{}
	}
	ed.rebuildMenuBarTabs()
	return func() {
		for _, w := range extra {
			w.Shutdown()
		}
	}, nil
}

func integrationEditor(host *engine.Host, root string) (*Editor, func(), error) {
	ed := &Editor{host: host}
	if err := ed.project.Open(root); err != nil {
		return nil, nil, err
	}
	ed.settings.RefreshRate = 60
	ed.settings.MCP.AllowSave = true
	ed.history.Initialize(512)
	ed.project.ReadSourceCode()
	ed.contentPreviewer.Initialize(ed)
	ed.initializeMCP()
	if err := ed.beginProjectEditing(); err != nil {
		return nil, nil, err
	}
	if db, ok := host.AssetDatabase().(*editor_embedded_content.EditorContent); ok {
		db.Pfs = ed.ProjectFileSystem()
		db.SetProjectContentIndex(ed.Cache().List())
		ed.events.OnContentAdded.Add(func([]string) { db.SetProjectContentIndex(ed.Cache().List()) })
	}
	if err := ed.loadLighting(); err != nil {
		return nil, nil, err
	}
	ed.initializeActions()
	w := &stage_workspace.StageWorkspace{}
	uw := &ui_workspace.UIWorkspace{}
	ed.activeWorkspaces = map[string]editor_workspace.Workspace{stage_workspace.ID: w, ui_workspace.ID: uw}
	ed.workspaceState = stage_workspace.ID
	if err := uw.Initialize(ed); err != nil {
		return nil, nil, err
	}
	ed.currentWorkspace = w
	if err := w.Initialize(ed); err != nil {
		return nil, nil, err
	}
	w.Open()
	host.Updater.AddUpdate(func(dt float64) {
		// Exercise UI Studio shortcuts through the editor's normal dispatch
		// before the workspace gets a chance to handle local gestures.
		if ed.currentWorkspace == uw && ed.processActionKeyBindings(&host.Window.Keyboard) {
			return
		}
		ed.currentWorkspace.Update(dt)
	})
	return ed, func() {
		ed.currentWorkspace.Close()
		uw.Shutdown()
		w.Shutdown()
		ed.mcpServer.unlock()
		ed.mcpServer.unlock = nil
		ed.ProjectFileSystem().Close()
	}, nil
}
