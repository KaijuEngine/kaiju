package editor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_workspace/scripting_workspace"
)

type luaExtensionManager struct {
	runtimes         map[string]*extensionRuntime
	viewport         *luaViewportTool
	viewportCommands map[string]string
	refresh          chan struct{}
	active           map[string]*session.PreparedExtension
	entries          []editor_plugin.LuaExtension
	problem          string
}

type extensionCandidate struct {
	extension editor_plugin.LuaExtension
	prepared  *session.PreparedExtension
	problem   string
}

type extensionScan struct {
	candidates map[string]extensionCandidate
	problem    string
}

// ReloadLuaExtensions wakes the worker after an install or toggle. Local
// source edits are discovered even when the Settings workspace is closed.
func (ed *Editor) ReloadLuaExtensions() {
	select {
	case ed.extensions.refresh <- struct{}{}:
	default:
	}
}

func (ed *Editor) LuaExtensions() ([]editor_plugin.LuaExtension, string) {
	return slices.Clone(ed.extensions.entries), ed.extensions.problem
}

func (ed *Editor) watchLuaExtensions() {
	if ed.extensions.refresh != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	ed.host.OnClose.Add(cancel)
	refresh := make(chan struct{}, 1)
	ed.extensions.refresh = refresh
	projectRoot := ed.ProjectFileSystem().FullPath("")
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var previous extensionScan
		var entries []editor_plugin.LuaExtension
		var err error
		for {
			entries, err = editor_plugin.LuaExtensions(entries)
			all, projectErr := editor_plugin.ProjectLuaExtensions(projectRoot, entries...)
			next := prepareExtensions(ctx, previous, all, errors.Join(err, projectErr))
			if ctx.Err() != nil {
				return
			}
			if previous.candidates == nil || previous.problem != next.problem || !maps.Equal(previous.candidates, next.candidates) {
				// Frame callbacks can run out of order. Publish only one scan
				// at a time, including while the editor is waiting for input.
				applied := make(chan struct{})
				ed.host.RunOnMainThread(func() {
					defer close(applied)
					if ctx.Err() == nil {
						ed.applyExtensions(next)
					}
				})
				select {
				case <-ctx.Done():
					return
				case <-applied:
				}
				previous = next
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-refresh:
			}
		}
	}()
}

// Prepare only changed definitions off the UI thread. Cache failures too,
// so a broken file doesn't start a VM on every poll. Published scans are immutable.
func prepareExtensions(ctx context.Context, previous extensionScan, entries []editor_plugin.LuaExtension, scanErr error) extensionScan {
	next := extensionScan{candidates: make(map[string]extensionCandidate)}
	for _, ext := range entries {
		if ctx.Err() != nil {
			break
		}
		old := previous.candidates[ext.ID]
		c := extensionCandidate{extension: ext}
		if ext.Enabled {
			if ext == old.extension {
				c = old
			} else {
				p, err := session.PrepareExtension(ctx, ext.ID, ext.Source)
				if err != nil {
					c.problem = err.Error()
					if old.extension.Path == ext.Path {
						c.prepared = old.prepared
					}
				} else {
					c.prepared = p
				}
			}
		}
		next.candidates[ext.ID] = c
	}
	if scanErr != nil {
		next.problem = scanErr.Error()
	}
	return next
}

func extensionCommand(id string) editor_action.ActionID {
	return editor_action.LuaExtensionID(id)
}

func (ed *Editor) LuaExtensionTools() []session.ToolInfo {
	active := ed.extensions.active
	tools := make([]session.ToolInfo, 0, len(active))
	for _, id := range slices.Sorted(maps.Keys(active)) {
		tools = append(tools, active[id].Info())
	}
	return tools
}

// Only the main thread changes editor registrations. A plugin owns exactly
// one stable command ID, independent of its user-facing Lua tool name.
func (ed *Editor) applyExtensions(scan extensionScan) {
	m := &ed.extensions
	if m.active == nil {
		m.active = make(map[string]*session.PreparedExtension)
		m.runtimes = make(map[string]*extensionRuntime)
		if ed.host != nil {
			ed.host.OnClose.Add(func() {
				for _, r := range m.runtimes {
					r.stop()
				}
			})
		}
	}
	changed := false
	for id := range m.active {
		if scan.candidates[id].prepared == nil {
			m.runtimes[id].stop()
			delete(m.runtimes, id)
			changed = true
			ed.mcpServer.tools.RemoveExtension(id)
			ed.Actions().Unregister(extensionCommand(id))
			delete(m.active, id)
		}
	}
	m.entries = nil
	m.problem = scan.problem
	for _, id := range slices.Sorted(maps.Keys(scan.candidates)) {
		c := scan.candidates[id]
		m.entries = append(m.entries, c.extension)
		if c.problem != "" {
			msg := fmt.Sprintf("%s: %s", id, c.problem)
			if c.prepared != nil {
				msg += " (keeping previous version)"
			}
			m.report(msg)
		}
		if c.prepared == nil || c.prepared == m.active[id] {
			continue
		}
		info := c.prepared.Info()
		if m.active[id] != nil {
			ed.Actions().Unregister(extensionCommand(id))
		}
		if err := ed.addToolCommand(extensionCommand(id), info.Name, info.Label, id); err != nil {
			m.report(err.Error())
			continue
		}
		ed.mcpServer.tools.InstallExtension(c.prepared)
		if old := m.runtimes[id]; old != nil {
			old.stop()
		}
		m.active[id] = c.prepared
		m.runtimes[id] = ed.startExtensionRuntime(info, c.extension.Project)
		changed = true
	}
	if ed.host != nil && (changed || ed.extensionPanels == nil && ed.initializedWorkspaces != nil) {
		ed.refreshExtensionPanels()
		ed.refreshExtensionViewportTools()
		ed.rebuildMenuBarTabs()
		if w, ok := ed.activeWorkspaces["stage"].(interface{ RefreshExtensionTools() }); ok {
			w.RefreshExtensionTools()
		}
	}
	if m.problem != "" {
		slog.Warn("Lua extension reload", "error", m.problem)
	}
	if w, ok := ed.activeWorkspaces[scripting_workspace.ID].(*scripting_workspace.Workspace); ok {
		w.RefreshToolForm()
	}
	if settings, ok := ed.activeWorkspaces["settings"].(interface{ RequestReload() }); ok {
		settings.RequestReload()
	}
}

func (m *luaExtensionManager) report(problem string) {
	if m.problem != "" {
		m.problem += "\n"
	}
	m.problem += problem
}
