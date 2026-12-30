package editor

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/internal/pluginrestart"
	"kaijuengine.com/editor/internal/updater"
)

const ActionEditorRebuildPlugins editor_action.ActionID = "editor.rebuildPlugins"

func init() {
	registerEditorActionProvider(func(ed *Editor, register editorActionRegistrar) {
		register(editor_action.Definition{
			ID: ActionEditorRebuildPlugins, Label: "Rebuild Go plugins and restart editor",
			Description: "Compile enabled Go plugins, reopen this project and restore the workspace. Blocks on unsaved changes. Poll actions.status with the returned jobId.",
			Category:    "Editor", Tags: []string{"plugins", "recompile", "restart"}, Unbindable: true, UndoPolicy: editor_action.UndoPolicyNone,
		}, ed.rebuildPlugins, ed.canRebuildPlugins)
	})
}

func rebuildSelection() ([]editor_plugin.PluginInfo, error) {
	plugins, err := editor_plugin.EnabledForUpdate()
	if err == nil && len(plugins) == 0 {
		err = errors.New("no enabled Go plugins")
	}
	return plugins, err
}

func (ed *Editor) checkPluginRestart() error {
	cfg := ed.settings.MCP
	if !cfg.Enabled || !cfg.AllowPluginRebuild || !cfg.AllowBuild || !cfg.AllowLaunch {
		return errors.New("pluginRebuild, build and launch permissions required")
	}
	if ed.mcpServer == nil || ed.mcpServer.unlock == nil || !ed.projectSelected || !ed.project.IsValid() || ed.currentWorkspace == nil {
		return errors.New("open a project with the editor write lock first")
	}
	if ed.closePending || ed.savingAll || ed.updateOpen || ed.pendingUpdate != nil || ed.blurred != 0 || ed.history.IsInTransaction() || ed.host.Closing {
		return errors.New("finish the current editor operation before rebuilding plugins")
	}
	if ed.IsInputFocused() {
		return errors.New("finish the focused input before rebuilding plugins")
	}
	if pending := ed.pendingChanges(); len(pending) > 0 {
		names := make([]string, len(pending))
		for i, item := range pending {
			names[i] = item.Name
		}
		return fmt.Errorf("unsaved changes in %s", strings.Join(names, ", "))
	}
	return nil
}

func (ed *Editor) canRebuildPlugins(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	if req.Source != editor_action.SourceMCP {
		return editor_action.Failure("use an attached editor MCP session")
	}
	if ed.buildJobs.active() {
		return editor_action.Failure("a build is already in progress")
	}
	if err := ed.checkPluginRestart(); err != nil {
		return editor_action.Failure(err.Error())
	}
	plugins, err := rebuildSelection()
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	return editor_action.Result{OK: true, Data: map[string]any{"willSave": false, "workspace": ed.currentWorkspace.ID(), "pluginCount": len(plugins)}}
}

func (ed *Editor) rebuildPlugins(_ editor_action.Context, _ editor_action.Request) editor_action.Result {
	root, err := filepath.Abs(ed.ProjectFileSystem().Name())
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	plugins, err := rebuildSelection()
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	i, err := updater.Current()
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	lease, err := i.Writer()
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	job := buildJob{ID: "plugin-" + rand.Text(), Mode: "plugins", State: "building", Workspace: ed.currentWorkspace.ID(), action: ActionEditorRebuildPlugins}
	ed.buildJobs.publish(job)
	cfg := ed.settings.MCP
	go func() {
		r := pluginrestart.Request{ID: job.ID, Project: root, Workspace: job.Workspace}
		pipe, err := preparePluginBuild(i, &r, plugins)
		ed.host.RunOnMainThread(func() {
			fail := func(err error) {
				if pipe != nil {
					pipe.Close()
				}
				lease.Close()
				os.Remove(r.Candidate(i))
				ed.buildJobs.finish(job, err)
			}
			if err != nil {
				fail(err)
				return
			}
			var resume func()
			if w, ok := ed.currentWorkspace.(interface{ PrepareForClose() func() }); ok {
				resume = w.PrepareForClose()
			}
			// Let the last blur/change callbacks run before the final check.
			ed.host.RunAfterUI(func() {
				if err := ed.armPluginRestart(i, r, plugins, cfg == ed.settings.MCP, pipe); err != nil {
					if resume != nil {
						resume()
					}
					fail(err)
					return
				}
				job.State = "restarting"
				ed.buildJobs.publish(job)
				// Keep the writer lock until shutdown, alongside the pipe.
				ed.pluginWriter = lease
				ed.host.Close()
			})
		})
	}()
	return editor_action.Result{OK: true, Data: map[string]any{"jobId": job.ID, "willSave": false}}
}

func preparePluginBuild(i updater.Install, r *pluginrestart.Request, plugins []editor_plugin.PluginInfo) (io.WriteCloser, error) {
	for _, p := range plugins {
		path, err := modulePathFromInfo(p)
		if err != nil {
			return nil, err
		}
		r.Modules = append(r.Modules, path)
	}
	pluginrestart.CleanupRetired(i)
	sources, err := localFingerprint(plugins)
	if err != nil {
		return nil, err
	}
	r.Old, err = updater.Digest(i.Exe)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "kaiju-plugin-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err = compilePlugins(plugins, filepath.Join(dir, "src"), r.Candidate(i), false); err != nil {
		return nil, err
	}
	after, err := localFingerprint(plugins)
	if err != nil {
		return nil, err
	}
	if after != sources {
		return nil, errors.New("Go plugin sources changed during compilation, retry the rebuild")
	}
	r.New, err = updater.Digest(r.Candidate(i))
	if err != nil {
		return nil, err
	}
	return pluginrestart.Prepare(i, *r)
}

func (ed *Editor) armPluginRestart(i updater.Install, r pluginrestart.Request, plugins []editor_plugin.PluginInfo, sameSettings bool, pipe io.WriteCloser) error {
	if err := ed.checkPluginRestart(); err != nil {
		return err
	}
	if !sameSettings {
		return errors.New("MCP settings changed during compilation")
	}
	root, err := filepath.Abs(ed.ProjectFileSystem().Name())
	if err != nil || root != r.Project || ed.currentWorkspace.ID() != r.Workspace {
		return errors.New("project or workspace changed during compilation")
	}
	current, err := editor_plugin.EnabledForUpdate()
	if err != nil {
		return err
	}
	if !slices.Equal(current, plugins) {
		return errors.New("enabled plugins changed during compilation")
	}
	if updater.Enabled() {
		if err := i.CheckSessions(&installationLease); err != nil {
			return err
		}
	}
	return pluginrestart.Arm(pipe)
}
