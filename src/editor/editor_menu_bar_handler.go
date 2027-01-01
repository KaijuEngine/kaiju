/******************************************************************************/
/* editor_menu_bar_handler.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

// WorkspaceSelected switches the active workspace to the one with the given
// id. Called by the menu bar when the user clicks a tab and by plugins via
// editor_workspace.WorkspaceEditorInterface.SelectWorkspace.
func (ed *Editor) WorkspaceSelected(id string) {
	ed.Actions().Run(editor_action.Request{
		ID:     ActionEditorOpenWorkspace,
		Params: editor_action.Params(workspaceActionArgs{Workspace: id}),
		Source: editor_action.SourceMenu,
	})
}

func (ed *Editor) Build(buildMode project.GameBuildMode) {
	ed.requestBuild(buildMode, false, false)
}

func (ed *Editor) BuildAndRun(buildMode project.GameBuildMode) {
	ed.requestBuild(buildMode, true, false)
}

func (ed *Editor) BuildAndRunCurrentStage() {
	ed.requestBuild(project.GameBuildModeDebug, true, true)
}

func (ed *Editor) requestBuild(mode project.GameBuildMode, play, currentStage bool) {
	id := ActionEditorBuild
	if play {
		id = ActionEditorBuildAndRun
	}
	args := buildActionArgs{Mode: "debug", CurrentStage: currentStage}
	if mode == project.GameBuildModeRelease {
		args.Mode = "release"
	}
	if r := ed.Actions().Run(editor_action.Request{ID: id, Source: editor_action.SourceMenu, Params: args}); !r.OK {
		slog.Error("cannot start build", "error", r.Error)
	}
}

// OpenCodeEditor will run a command specified in CodeEditor settings entry
// directly to the project top level folder.
// This is an exposed function to meet the interface needs of
// [menu_bar.MenuBarHandler].
// func (ed *Editor) OpenVSCodeProject() {
func (ed *Editor) OpenCodeEditor() {
	defer tracing.NewRegion("Editor.OpenCodeEditor").End()
	ed.OpenCodeEditorAt(ed.project.FileSystem().FullPath(""))
}

func (ed *Editor) CreateNewStage() {
	if ed.history.HasPendingChanges() {
		ed.BlurInterface()
		confirm_prompt.Show(ed.host, confirm_prompt.Config{
			Title:       ed.host.Messages.Label("editor.discard", "Discard changes"),
			Description: ed.host.Messages.Label("editor.discardAsk", "You have unsaved changes to your stage, would you like to discard them and create a new stage?"),
			ConfirmText: ed.host.Messages.Label("editor.yes", "Yes"),
			CancelText:  ed.host.Messages.Label("editor.no", "No"),
			OnConfirm: func() {
				ed.FocusInterface()
				ed.stageView.StopInteractiveTool()
				ed.stageView.Manager().NewStage()
			},
			OnCancel: func() { ed.FocusInterface() },
		})
	} else {
		ed.stageView.StopInteractiveTool()
		ed.stageView.Manager().NewStage()
	}
}

// SaveCurrentStage will save the currently open stage file. This is an exposed
// function to meet the interface needs of [menu_bar.MenuBarHandler].
func (ed *Editor) SaveCurrentStage() {
	ed.SaveCurrentStageWithCallback(func(bool) {})
}

func (ed *Editor) SaveCurrentStageWithCallback(cb func(bool)) {
	ed.saveForAction(func(err error) {
		if err != nil && err != errSaveCancelled {
			message := "Failed to save the stage."
			if ed.host != nil {
				message = ed.host.Messages.Label("editor.saveFailed", message)
			}
			slog.Error(message, "error", err)
		}
		cb(err == nil)
	})
}

var errSaveCancelled = errors.New("stage save cancelled")

func (ed *Editor) saveForAction(done func(error)) {
	defer tracing.NewRegion("Editor.SaveCurrentStage").End()
	if err := ed.stageView.Manager().CheckStageReady(); err != nil {
		done(err)
		return
	}
	if !ed.history.HasPendingChanges() {
		done(nil)
		return
	}
	ed.saveStageWithPrompt(done)
}

func (ed *Editor) saveStageWithPrompt(done func(error)) {
	sm := ed.stageView.Manager()
	if !sm.IsNew() {
		done(ed.saveStage(""))
		return
	}
	ed.BlurInterface()
	_, err := input_prompt.Show(ed.host, input_prompt.Config{
		Title: ed.host.Messages.Label("editor.stageName", "Name stage"), Description: ed.host.Messages.Label("editor.ask", "What would you like to name your stage?"),
		Placeholder: ed.host.Messages.Label("editor.placeholder", "Stage name..."), Value: ed.host.Messages.Label("editor.newStage.label", "New Stage"),
		ConfirmText: ed.host.Messages.Label("editor.save", "Save"), CancelText: ed.host.Messages.Label("editor.cancel", "Cancel"),
		OnConfirm: func(name string) {
			ed.FocusInterface()
			if strings.TrimSpace(name) == "" {
				done(errors.New(ed.host.Messages.Label("editor.emptyStage", "stage name cannot be empty")))
				return
			}
			done(ed.saveStage(strings.TrimSpace(name)))
		},
		OnCancel: func() {
			ed.FocusInterface()
			done(errSaveCancelled)
		},
	})
	if err != nil {
		ed.FocusInterface()
		done(err)
	}
}

func (ed *Editor) CreateNewCamera() {
	if s, ok := workspaceAs[*stage_workspace.StageWorkspace](ed, stage_workspace.ID); ok {
		s.CreateNewCamera()
	}
}

func (ed *Editor) CreateNewEntity() {
	s, ok := workspaceAs[*stage_workspace.StageWorkspace](ed, stage_workspace.ID)
	if !ok {
		return
	}
	ed.history.BeginTransaction()
	defer ed.history.CommitTransaction()
	e, _ := s.CreateNewEntity()
	m := ed.stageView.Manager()
	m.ClearSelection()
	m.SelectEntity(e)
}

func (ed *Editor) CreateNewLight() {
	if s, ok := workspaceAs[*stage_workspace.StageWorkspace](ed, stage_workspace.ID); ok {
		s.CreateNewLight()
	}
}

func (ed *Editor) CreatePrimitive(primitive rendering.PrimitiveMesh) {
	ed.StageWorkspace().CreatePrimitive(primitive)
}

func (ed *Editor) ConnectSelectedAsDistanceChain() {
	ed.StageWorkspace().ConnectSelectedAsDistanceChain()
}

func (ed *Editor) ConnectSelectedAsRope() {
	ed.StageWorkspace().ConnectSelectedAsRope()
}

func (ed *Editor) ConnectSelectedAsHingeChain() {
	ed.StageWorkspace().ConnectSelectedAsHingeChain()
}

func (ed *Editor) CreatePluginProject(path string) {
	if err := editor_plugin.CreatePluginProject(path); err != nil {
		slog.Error("failed to create plugin project", "path", path, "error", err)
		return
	}
	if s, ok := workspaceAs[*settings_workspace.SettingsWorkspace](ed, settings_workspace.ID); ok {
		s.RequestReload()
	}
	ed.OpenCodeEditorAt(path)
}

func (ed *Editor) CreateHtmlUiFile(name string) {
	tplPath := filepath.Join(project_file_system.ProjectFileTemplates,
		"html_file_template.html.txt")
	data, err := ed.project.FileSystem().ReadEngineFile(tplPath)
	if err != nil {
		slog.Error("failed to read the html template file", "file", tplPath, "error", err)
		return
	}
	t, err := template.New("Html").Parse(string(data))
	if err != nil {
		slog.Error("failed to parse the html template file", "file", tplPath, "error", err)
		return
	}
	sb := strings.Builder{}
	if err = t.Execute(&sb, name); err != nil {
		slog.Error("failed to execute the html template", "file", tplPath, "error", err)
		return
	}
	pfs := ed.ProjectFileSystem()
	cache := ed.Cache()
	ids := content_database.ImportRaw(name, []byte(sb.String()), content_database.Html{}, pfs, cache)
	if len(ids) > 0 {
		ed.events.OnContentAdded.Execute(ids)
		cc, err := cache.Read(ids[0])
		if err != nil {
			exec.Command("code", pfs.FullPath(""), pfs.FullPath(cc.ContentPath())).Run()
		}
	}
}

// SetGridVisible records the developer's preference for the editor viewport
// grid, persists it to the global editor settings, and applies the change to
// the live stage view if one is initialized.
func (ed *Editor) SetGridVisible(visible bool) {
	defer tracing.NewRegion("Editor.SetGridVisible").End()
	ed.stageView.SetGridVisible(visible)
	if ed.settings.ShowGrid == visible {
		return
	}
	ed.settings.ShowGrid = visible
	ed.settings.ViewportGrid.Visible = visible
	if err := ed.settings.Save(); err != nil {
		slog.Error("failed to save editor settings after grid toggle", "error", err)
	}
}

func (ed *Editor) CreateCssStylesheetFile(name string) {
	sb := strings.Builder{}
	sb.WriteString("/* ")
	sb.WriteString(name)
	sb.WriteString(" */")
	pfs := ed.ProjectFileSystem()
	cache := ed.Cache()
	ids := content_database.ImportRaw(name, []byte(sb.String()), content_database.Css{}, pfs, cache)
	if len(ids) > 0 {
		ed.events.OnContentAdded.Execute(ids)
		cc, err := cache.Read(ids[0])
		if err != nil {
			exec.Command("code", pfs.FullPath(""), pfs.FullPath(cc.ContentPath())).Run()
		}
	}
}

func (ed *Editor) saveStage(name string) error {
	if err := ed.writeStage(name); err != nil {
		return err
	}
	return ed.recordStageSave()
}

// An automation transaction can roll back until the stage is on disk. Record
// its history position only after the caller commits that transaction.
func (ed *Editor) writeStage(name string) error {
	sm := ed.stageView.Manager()
	if err := sm.CheckStageReady(); err != nil {
		return err
	}
	fresh := sm.IsNew()
	if fresh {
		if name == "" {
			return errors.New("stage name cannot be empty")
		}
		if err := sm.SetStageId(name, ed.Cache()); err != nil {
			return err
		}
	}
	if err := sm.SaveStage(ed.Cache(), ed.ProjectFileSystem()); err != nil {
		if fresh {
			sm.ResetUnsavedIdentity()
		}
		return err
	}
	if fresh {
		ed.events.OnContentAdded.Execute([]string{sm.StageId()})
	} else {
		ed.events.OnContentChangesSaved.Execute(sm.StageId())
	}
	return nil
}

func (ed *Editor) recordStageSave() error {
	ed.history.SetSavePosition()
	first := ed.project.Settings.EntryPointStage == ""
	if err := ed.project.StageSaved(ed.stageView.Manager().StageId()); err != nil {
		return fmt.Errorf("stage saved, refreshing project: %w", err)
	}
	if first {
		if s, ok := workspaceAs[*settings_workspace.SettingsWorkspace](ed, settings_workspace.ID); ok {
			s.RequestReload()
		}
	}
	return nil
}

func (ed *Editor) OpenCodeEditorAt(path string) {
	defer tracing.NewRegion("Editor.OpenCodeEditorAt").End()
	// TODO:  If this is a file path, the space split won't be enough
	fullArgs := strings.Fields(ed.settings.CodeEditor)
	if len(fullArgs) == 0 {
		slog.Error("failed to launch code editor", "error", "code editor command is empty")
		return
	}
	command := fullArgs[0]
	var args []string
	if len(fullArgs) > 1 {
		args = append(args, fullArgs[1:]...)
	}
	args = append(args, path)
	go func() {
		if err := exec.Command(command, args...).Run(); err != nil {
			slog.Error("failed to launch code editor", "command", command, "path", path, "error", err)
		}
	}()
}
