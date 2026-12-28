/******************************************************************************/
/* editor_actions_editor.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	aw "kaijuengine.com/editor/editor_workspace/animation_workspace"
	"kaijuengine.com/editor/editor_workspace/material_workspace"
	mw "kaijuengine.com/editor/editor_workspace/motion_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/hid"
)

const (
	ActionEditorOpenStage       editor_action.ActionID = "editor.openStage"
	ActionEditorSaveAll         editor_action.ActionID = "editor.saveAll"
	ActionEditorSaveStage       editor_action.ActionID = "editor.saveStage"
	ActionVFXSave               editor_action.ActionID = "vfx.save"
	ActionMaterialSave          editor_action.ActionID = "material.save"
	ActionEditorUndo            editor_action.ActionID = "editor.undo"
	ActionEditorRedo            editor_action.ActionID = "editor.redo"
	ActionEditorOpenPalette     editor_action.ActionID = "editor.openActionPalette"
	ActionEditorValidate        editor_action.ActionID = "editor.validateAuthoring"
	ActionEditorPlaytestResults editor_action.ActionID = "editor.openPlaytestResults"
)

func init() {
	registerEditorActionProvider(registerEditorActions)
}

func registerEditorActions(ed *Editor, mustRegister editorActionRegistrar) {
	mustRegister(editor_action.Definition{
		ID: "motion.saveAsset", Label: "Save Motion", Category: "Motion FX", Visible: true,
		Description:       "Save the current Motion composition in Content.",
		RequiredWorkspace: mw.ID, UndoPolicy: editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{Action: "motion.saveAsset", Enabled: true, Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true}}},
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		w, ok := ed.currentWorkspace.(*mw.Workspace)
		if !ok {
			return editor_action.Failure("Open Motion FX first")
		}
		if err := w.Save(false); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("Motion saved")
	}, nil)
	mustRegister(editor_action.Definition{
		ID: "stage.animateSelection", Label: "Animate Selection", Category: "Stage", Visible: true,
		Description:       "Open Animation with the selected Stage object as the player.",
		RequiredWorkspace: stage_workspace.ID, UndoPolicy: editor_action.UndoPolicyNone,
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		if len(ed.stageView.Manager().Selection()) == 0 {
			return editor_action.Failure("Select an entity first")
		}
		if err := ed.SelectWorkspace(aw.ID); err != nil {
			return editor_action.Failure(err.Error())
		}
		w, _ := workspaceAs[*aw.Workspace](ed, aw.ID)
		w.AnimateSelection()
		return editor_action.Success("Animation opened")
	}, ed.stageCanRun)
	mustRegister(editor_action.Definition{
		ID: "animation.saveClip", Label: "Save Animation", Category: "Animation", Visible: true,
		Description:       "Save the current animation in Content.",
		RequiredWorkspace: aw.ID, UndoPolicy: editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{Action: "animation.saveClip", Enabled: true, Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true}}},
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		w, ok := ed.currentWorkspace.(*aw.Workspace)
		if !ok {
			return editor_action.Failure("Open Animation first")
		}
		if err := w.Save(false); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("Animation saved")
	}, nil)
	mustRegister(editor_action.Definition{
		ID: ActionMaterialSave, Label: "Save Material", Category: "Materials",
		Description:       "Build and save the current Studio material in Content.",
		RequiredWorkspace: material_workspace.ID, Visible: true,
		UndoPolicy: editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{
			Action: ActionMaterialSave, Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true},
		}},
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		w, ok := ed.currentWorkspace.(*material_workspace.Workspace)
		if !ok {
			return editor_action.Failure("Open Material Studio first")
		}
		if err := w.Save(false); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("material build requested")
	}, nil)
	mustRegister(editor_action.Definition{
		ID:          ActionEditorOpenStage,
		Label:       "Open Stage",
		Description: "Opens a content selector to pick a stage.",
		Category:    "Editor",
		Tags:        []string{"open", "stage", "file"},
		DefaultBindings: []editor_action.ActionBinding{{
			Action:  ActionEditorOpenStage,
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyO)}, CtrlOrMeta: true},
		}},
		UndoPolicy:        editor_action.UndoPolicyNone,
		Visible:           true,
		RequiredWorkspace: stage_workspace.ID,
	}, ed.actionOpenStage, ed.stageCanRun)
	mustRegister(editor_action.Definition{
		ID:          ActionEditorSaveStage,
		Label:       "Save Stage",
		Description: "Saves the currently open stage.",
		Category:    "Editor",
		Tags:        []string{"save", "stage", "file"},
		DefaultBindings: []editor_action.ActionBinding{{
			Action:  ActionEditorSaveStage,
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true},
		}},
		UndoPolicy:        editor_action.UndoPolicyNone,
		Visible:           true,
		RequiredWorkspace: stage_workspace.ID,
	}, ed.actionSaveStage, ed.stageCanRun)
	mustRegister(editor_action.Definition{
		ID: ActionVFXSave, Label: "Save Effect", Category: "VFX",
		Description:       "Save the current effect in Content.",
		RequiredWorkspace: vfx_workspace.ID, Visible: true,
		UndoPolicy: editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{
			Action: ActionVFXSave, Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true},
		}},
	}, ed.actionSaveEffect, nil)
	mustRegister(editor_action.Definition{
		ID:          ActionEditorUndo,
		Label:       "Undo",
		Description: "Undoes the most recent editor action.",
		Category:    "Editor",
		Tags:        []string{"history"},
		DefaultBindings: []editor_action.ActionBinding{{
			Action:  ActionEditorUndo,
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyZ)}, CtrlOrMeta: true},
		}},
		UndoPolicy: editor_action.UndoPolicyNone,
		Visible:    true,
	}, ed.actionUndo, ed.canRunWorkspaceAction)
	mustRegister(editor_action.Definition{
		ID:          ActionEditorRedo,
		Label:       "Redo",
		Description: "Redoes the next editor action.",
		Category:    "Editor",
		Tags:        []string{"history"},
		DefaultBindings: []editor_action.ActionBinding{
			{
				Action:  ActionEditorRedo,
				Enabled: true,
				Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyY)}, CtrlOrMeta: true},
			},
			{
				Action:  ActionEditorRedo,
				Enabled: true,
				Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyZ)}, CtrlOrMeta: true, Shift: true},
			},
		},
		UndoPolicy: editor_action.UndoPolicyNone,
		Visible:    true,
	}, ed.actionRedo, ed.canRunWorkspaceAction)
	mustRegister(editor_action.Definition{
		ID:          ActionEditorSaveAll,
		Label:       "Save All",
		Description: "Save pending changes across all workspaces.",
		Category:    "Editor",
		Visible:     true,
		UndoPolicy:  editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{
			Action: ActionEditorSaveAll, Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true, Shift: true},
		}},
	}, ed.actionSaveAll, ed.canSaveAll)
	mustRegister(editor_action.Definition{
		ID: ActionEditorOpenPalette,
		DefaultBindings: []editor_action.ActionBinding{{
			Action: ActionEditorOpenPalette, Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeySpace)}},
		}},
		Label:       "Open Action Palette",
		Description: "Opens the searchable action palette.",
		Category:    "Editor",
		Tags:        []string{"search", "command", "palette"},
		UndoPolicy:  editor_action.UndoPolicyNone,
		Visible:     true,
	}, ed.actionOpenPalette, nil)
	mustRegister(editor_action.Definition{
		ID: ActionEditorValidate, Label: "Validate Authoring", Category: "Editor", Visible: true,
		Description: "Check project assets, components and Stage references.", UndoPolicy: editor_action.UndoPolicyNone,
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		if err := ed.validateAuthoring(); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("Checking project authoring")
	}, nil)
	mustRegister(editor_action.Definition{
		ID: ActionEditorPlaytestResults, Label: "Open Playtest Results", Category: "Editor", Visible: true,
		Description: "Open the folder containing saved playtest reports.", UndoPolicy: editor_action.UndoPolicyNone,
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		if err := filesystem.OpenFileBrowserToFolder(ed.ProjectFileSystem().FullPath("build/playtests")); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("Opened playtest results")
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		fs := ed.ProjectFileSystem()
		if fs == nil || fs.Root == nil || !fs.Exists("build/playtests") {
			return editor_action.Failure("Run a playtest to create the results folder")
		}
		return editor_action.Success("")
	})
}

func (ed *Editor) actionOpenStage(editor_action.Context, editor_action.Request) editor_action.Result {
	if err := ed.stageView.Manager().CheckStageReady(); err != nil {
		return editor_action.Failure(err.Error())
	}
	ed.BlurInterface()
	if _, err := content_selector.Show(ed, (content_database.Stage{}).TypeName(), func(id string) {
		ed.FocusInterface()
		if id != "" {
			ed.StageWorkspace().OpenStage(id)
		}
	}, ed.FocusInterface); err != nil {
		ed.FocusInterface()
		return editor_action.Failure(err.Error())
	}
	return editor_action.Success("stage selector opened")
}

func (ed *Editor) actionSaveStage(editor_action.Context, editor_action.Request) editor_action.Result {
	if err := ed.stageView.Manager().CheckStageReady(); err != nil {
		return editor_action.Failure(err.Error())
	}
	ed.SaveCurrentStage()
	return editor_action.Success("stage save requested")
}

func (ed *Editor) actionSaveEffect(editor_action.Context, editor_action.Request) editor_action.Result {
	w, ok := ed.currentWorkspace.(*vfx_workspace.Workspace)
	if !ok {
		return editor_action.Failure("Open the VFX workspace to save an effect")
	}
	if err := w.Save(false); err != nil {
		return editor_action.Failure(err.Error())
	}
	return editor_action.Success("effect saved")
}

type workspaceHistory interface {
	Undo()
	Redo()
}

// A local undo can intentionally dismiss a tool trial. MCP history aliases
// and actions.run both reach this check before invoking workspace commands.
func (ed *Editor) canRunWorkspaceAction(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	if req.Source == editor_action.SourceMCP {
		if w, ok := ed.currentWorkspace.(interface{ CheckAutomationAction() error }); ok {
			if err := w.CheckAutomationAction(); err != nil {
				return editor_action.Failure(err.Error())
			}
		}
	}
	return editor_action.Success("")
}

// A workspace with document history owns both directions even when its
// stack is empty. Falling through would undo a workspace switch or Stage edit.
func (ed *Editor) activeHistory() workspaceHistory {
	if w, ok := ed.currentWorkspace.(workspaceHistory); ok {
		return w
	}
	return &ed.history
}

func (ed *Editor) HistoryLabels() (string, string) {
	if h, ok := ed.activeHistory().(interface{ HistoryLabels() (string, string) }); ok {
		return h.HistoryLabels()
	}
	return "", ""
}

func (ed *Editor) actionUndo(editor_action.Context, editor_action.Request) editor_action.Result {
	ed.activeHistory().Undo()
	return editor_action.Success("undo")
}

func (ed *Editor) actionRedo(editor_action.Context, editor_action.Request) editor_action.Result {
	ed.activeHistory().Redo()
	return editor_action.Success("redo")
}

func (ed *Editor) actionOpenPalette(editor_action.Context, editor_action.Request) editor_action.Result {
	ed.showActionPalette()
	return editor_action.Success("action palette opened")
}
