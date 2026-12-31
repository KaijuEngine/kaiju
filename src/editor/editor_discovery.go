package editor

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"runtime/debug"
	"slices"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/internal/updater"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering"
)

// Keep this allowlist small. Project settings may contain encryption keys
// and engine.json can reference paths outside the project.
type projectIdentity struct {
	Name            string
	EntryPointStage string
	Renderer        string
	EditorVersion   float64
}

func identity(fs *pfs.FileSystem, project projectIdentity, grants automation.Permissions, paths bool) session.Args {
	info := session.Args{"editorVersion": EditorVersion, "permissions": session.Args{"save": grants.Save, "build": grants.Build, "launch": grants.Launch, "pluginRebuild": grants.PluginRebuild}}
	info["nightly"] = session.Args{"tag": updater.Tag, "revision": updater.Revision, "enabled": updater.Enabled()}
	if b, ok := debug.ReadBuildInfo(); ok {
		for _, v := range b.Settings {
			switch v.Key {
			case "vcs.revision":
				info["editorRevision"] = v.Value
			case "vcs.modified":
				info["editorModified"] = v.Value == "true"
			}
		}
	}
	if fs == nil || fs.Root == nil {
		return info
	}
	p := session.Args{"name": project.Name, "entryStage": project.EntryPointStage, "editorVersion": project.EditorVersion, "source": "src", "content": "Content", "imports": "Imports", "build": "build"}
	p["renderer"] = rendering.BackendVulkan
	if project.Renderer == rendering.BackendD3D12 {
		p["renderer"] = project.Renderer
	}
	if paths {
		if root, err := filepath.Abs(fs.Name()); err == nil {
			p["root"] = root
		}
	}
	if c, err := fs.EngineConfig(); err == nil {
		sdk := session.Args{"mode": c.Mode}
		if c.Mode == "managed" {
			sdk["version"] = c.Version
		}
		info["sdk"] = sdk
	} else {
		info["sdk"] = session.Args{"mode": "unknown", "error": "check engine.json"}
	}
	info["project"] = p
	return info
}

func offlineMetadata(a *automation.Offline, save bool) func(context.Context, bool) (session.Args, error) {
	return func(_ context.Context, paths bool) (session.Args, error) {
		d := a.Current
		var p projectIdentity
		if d.Files != nil && d.Files.Root != nil {
			data, err := d.Files.ReadFile(pfs.ProjectConfigFile)
			if err != nil {
				return nil, err
			}
			if err = json.Unmarshal(data, &p); err != nil {
				return nil, err
			}
		}
		info := identity(d.Files, p, automation.Permissions{Save: save}, paths)
		info["stage"] = session.Args{"id": d.Stage.Id, "name": d.Name}
		return info, nil
	}
}

func (l *liveAdapter) sessionMetadata(ctx context.Context, paths bool) (session.Args, error) {
	value, err := l.onEditorThread(ctx, func() (any, error) {
		ed := l.ed
		p := ed.project.Settings
		info := identity(ed.ProjectFileSystem(), projectIdentity{
			Name: p.Name, EntryPointStage: p.EntryPointStage, Renderer: p.Renderer, EditorVersion: p.EditorVersion,
		}, l.effectivePermissions(), paths)
		info["workspace"] = ed.workspaceState
		if ed.currentWorkspace != nil {
			info["workspace"] = ed.currentWorkspace.ID()
		}
		if ed.stageView.WorkspaceHost() != nil {
			info["stage"] = l.stageState()
		}
		return info, nil
	})
	if err != nil {
		return nil, err
	}
	return value.(session.Args), nil
}

func (l *liveAdapter) stageState() session.Args {
	m := l.ed.stageView.Manager()
	return session.Args{"id": m.StageId(), "name": m.StageName(), "dirty": l.ed.history.HasPendingChanges()}
}

// Only called on the editor thread. Do not clone material graphs, sample
// animations or switch workspaces just to answer a readiness query.
func (l *liveAdapter) workspaceState() session.Args {
	ed := l.ed
	state := session.Args{"workspace": "", "workspaces": slices.Sorted(maps.Keys(ed.activeWorkspaces)), "stage": l.stageState()}
	state["renderer"] = ed.host.Window.GpuInstance.PrimaryDevice().Backend()
	state["rendererPreference"] = ed.settings.EditorRenderer
	state["playtestAllowed"] = l.authorize(ActionEditorRunPlaytest) == nil
	if ed.currentWorkspace == nil {
		return state
	}
	id := ed.currentWorkspace.ID()
	state["workspace"] = id
	if id == "stage" || id == "lighting" || id == "animation" {
		_, _, w, h := ed.stageView.ViewportRect()
		state["viewportReady"] = w > 0 && h > 0
	}
	if id == "stage" {
		state["camera"], _ = l.cameraPreviewStatus()
		state["cameraReady"] = ed.stageView.CameraPreviewRenderView() != nil
	}
	if w, ok := ed.currentWorkspace.(interface{ AutomationPreviewStatus() (bool, bool) }); ok {
		ready, dirty := w.AutomationPreviewStatus()
		state["previewReady"], state["previewDirty"] = ready, dirty
	}
	return state
}
