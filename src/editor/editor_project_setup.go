/******************************************************************************/
/* editor_project_setup.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/new_project"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
)

func (ed *Editor) setProjectName(name string) {
	ed.host.RunOnMainThread(func() {
		ed.host.Window.SetTitle(fmt.Sprintf("%s - Kaiju Engine Editor", name))
	})
	ed.project.SetName(name)
}

// Only the editor instance that acquired the project lock can promote legacy
// sources. Project.Open also serves builds and other non-editing callers.
func (ed *Editor) beginProjectEditing() error {
	if err := ed.lockProject(); err != nil {
		return err
	}
	if err := ed.project.MigrateTerrainSources(); err != nil {
		slog.Warn("Some legacy terrain sources could not be moved into Content", "error", err)
	}
	return nil
}

func (ed *Editor) newProjectOverlay() {
	defer tracing.NewRegion("Editor.newProjectOverlay").End()
	cfg := ed.projectSelectConfig()
	cfg.Error = updateFailure()
	new_project.Show(ed.host, cfg)
}

func (ed *Editor) retryNewProjectOverlay(err error) {
	if ed.pluginTrial != nil {
		ed.finishPluginTrial(err)
	}
	if autoTestEnabled() {
		failAutoTestStartup(err)
	}
	ed.projectSelected = false
	cfg := ed.projectSelectConfig()
	cfg.Error = ed.host.Messages.Label("editor.noProject", "Could not open the project.") + " " + err.Error()
	new_project.Show(ed.host, cfg)
}

// projectSelectConfig builds the shared config for the project select
// overlay, wiring the first-time popups checkbox to the persisted settings.
func (ed *Editor) projectSelectConfig() new_project.Config {
	return new_project.Config{
		Language: ed.settings.Language, OnLanguage: ed.changeLauncherLanguage,
		OnUpdates:      ed.showUpdates,
		OnCreate:       ed.createProject,
		OnOpen:         ed.openProject,
		RecentProjects: ed.settings.RecentProjects,
		OnRemoveRecent: func(path string) ([]string, error) {
			if err := ed.settings.RemoveRecentProject(path); err != nil {
				return nil, err
			}
			if !autoTestEnabled() {
				ed.refreshTaskbar("")
			}
			return ed.settings.RecentProjects, nil
		},
		ShowFirstTimePopups: ed.settings.ShowFirstTimePopups,
		OnShowFirstTimePopupsChanged: func(enabled bool) {
			ed.settings.ShowFirstTimePopups = enabled
			if err := ed.settings.Save(); err != nil {
				slog.Error("failed to save the editor settings", "error", err)
			}
		},
	}
}

func (ed *Editor) createProject(name, path, templatePath string, closeFunc func()) {
	defer tracing.NewRegion("Editor.createProject").End()
	if ed.projectSelected {
		return
	}
	ed.projectSelected = true
	go func() {
		err := ed.project.Initialize(path, templatePath, EditorVersion)
		ed.host.RunOnMainThread(func() {
			if err != nil {
				if ed.project.IsValid() {
					ed.project.FileSystem().Close()
				}
				slog.Error("failed to create the project", "error", err)
				if closeFunc != nil {
					closeFunc()
				}
				ed.retryNewProjectOverlay(err)
				return
			}
			ed.setProjectName(name)
			ed.postProjectLoad(templatePath == "", closeFunc)
		})
	}()
}

// A moved checkout or an unavailable pin can block both opening and upgrading.
// Reconfiguration works without first loading the old engine.
func openEditorProject(p *project.Project, path string) error {
	err := p.Open(path)
	if err != nil && p.IsValid() {
		fs := p.FileSystem()
		if fs.Exists(project_file_system.EngineConfigFile) && !fs.HasEngineCode() {
			err = fmt.Errorf("%w\nTo select this editor's SDK, run the editor with -engineproject=\"%s\" -enginemode=managed", err, path)
		}
		fs.Close()
	}
	return err
}

func (ed *Editor) openProject(path string, closeFunc func()) {
	defer tracing.NewRegion("Editor.openProject").End()
	if ed.projectSelected {
		return
	}
	ed.projectSelected = true
	go func() {
		err := openEditorProject(&ed.project, path)
		hasEngineSource := err == nil && ed.project.FileSystem().HasEngineCode()
		ed.host.RunOnMainThread(func() {
			if err != nil {
				slog.Error("failed to open the project", "error", err)
				if klib.ErrorIs[project.ProjectOpenError](err) {
					if err := ed.settings.RemoveRecentProject(path); err != nil {
						slog.Warn("failed to remove recent project", "error", err)
					}
					if !autoTestEnabled() {
						ed.refreshTaskbar("")
					}
				}
				if closeFunc != nil {
					closeFunc()
				}
				ed.retryNewProjectOverlay(err)
				return
			}
			projectVersion := ed.project.Settings.EditorVersion
			finishLoad := func() {
				ed.setProjectName(ed.project.Name())
				ed.postProjectLoad(false, closeFunc)
			}
			// Shift or Ctrl/Cmd requests a refresh even on the current editor version.
			kb := &ed.host.Window.Keyboard
			forceRefresh := ed.pluginTrial == nil && (kb.HasShift() || kb.HasCtrlOrMeta())
			if projectVersion != EditorVersion || !hasEngineSource || forceRefresh {
				title := ed.dialogMessages().Label("editor.dialog.upgrade", "Upgrade project")
				description := ed.dialogMessages().Label("editor.dialog.upgradeDescription", "Refresh stock content and update managed projects to this editor's SDK? Existing embedded and custom engine sources will be preserved. Back up your project before continuing.")
				cancelMsg := ed.dialogMessages().Label("editor.dialog.refused", "Project upgrade refused, unable to open project")
				if !hasEngineSource {
					title = ed.dialogMessages().Label("editor.dialog.restoreEngine", "Restore embedded engine")
					description = ed.dialogMessages().Label("editor.dialog.restoreDescription", "The project's kaiju folder is missing. Restore the embedded engine and refresh stock content?")
					cancelMsg = ed.dialogMessages().Label("editor.dialog.restoreRefused", "Engine source import refused, unable to open project")
				}
				confirm_prompt.Show(ed.host, confirm_prompt.Config{
					Title:       title,
					Description: description,
					ConfirmText: ed.dialogMessages().Label("editor.yes", "Yes"),
					CancelText:  ed.dialogMessages().Label("editor.cancel", "Cancel"),
					OnConfirm: func() {
						go func() {
							err := ed.project.TryUpgrade()
							if err == nil {
								ed.project.Settings.EditorVersion = EditorVersion
								err = ed.project.Settings.Save(ed.ProjectFileSystem())
							}
							ed.host.RunOnMainThread(func() {
								if err != nil {
									if closeFunc != nil {
										closeFunc()
									}
									ed.retryNewProjectOverlay(err)
								} else {
									finishLoad()
								}
							})
						}()
					},
					OnCancel: func() {
						if closeFunc != nil {
							closeFunc()
						}
						ed.retryNewProjectOverlay(errors.New(cancelMsg))
					},
				})
			} else {
				finishLoad()
			}
		})
	}()
}
