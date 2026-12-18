/******************************************************************************/
/* editor_actions_editor.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/animation_workspace"
	"kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/editor/editor_workspace/sprite_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/platform/hid"
)

const (
	ActionEditorSaveStage   editor_action.ActionID = "editor.saveStage"
	ActionVFXSave           editor_action.ActionID = "vfx.save"
	ActionSpriteSave        editor_action.ActionID = "sprite.save"
	ActionAnimationSave     editor_action.ActionID = "animation.saveStage"
	ActionMaterialSave      editor_action.ActionID = "material.save"
	ActionEditorUndo        editor_action.ActionID = "editor.undo"
	ActionEditorRedo        editor_action.ActionID = "editor.redo"
	ActionEditorOpenPalette editor_action.ActionID = "editor.openActionPalette"
)

func init() {
	registerEditorActionProvider(registerEditorActions)
}

func registerEditorActions(ed *Editor, mustRegister editorActionRegistrar) {
	mustRegister(editor_action.Definition{
		ID: ActionAnimationSave, Label: "Save Stage", Category: "Animation",
		Description:       "Save the current stage and its sequences.",
		RequiredWorkspace: animation_workspace.ID, Visible: true, UndoPolicy: editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{Action: ActionAnimationSave, Enabled: true, Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true}}},
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		w, ok := ed.currentWorkspace.(*animation_workspace.Workspace)
		if !ok {
			return editor_action.Failure("Open Animation first")
		}
		w.Save()
		return editor_action.Success("Stage save requested")
	}, nil)
	mustRegister(editor_action.Definition{
		ID: ActionSpriteSave, Label: "Save Sprite", Category: "Sprite",
		Description:       "Save the current sprite definition in Content.",
		RequiredWorkspace: sprite_workspace.ID, Visible: true, UndoPolicy: editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{Action: ActionSpriteSave, Enabled: true, Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true}}},
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		w, ok := ed.currentWorkspace.(*sprite_workspace.Workspace)
		if !ok {
			return editor_action.Failure("Open Sprite Studio first")
		}
		if err := w.Save(); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("Sprite saved")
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
	}, ed.actionUndo, nil)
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
	}, ed.actionRedo, nil)
	mustRegister(editor_action.Definition{
		ID:          ActionEditorOpenPalette,
		Label:       "Open Action Palette",
		Description: "Opens the searchable action palette.",
		Category:    "Editor",
		Tags:        []string{"search", "command", "palette"},
		UndoPolicy:  editor_action.UndoPolicyNone,
		Visible:     true,
	}, ed.actionOpenPalette, nil)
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

func (ed *Editor) actionUndo(editor_action.Context, editor_action.Request) editor_action.Result {
	if w, ok := ed.currentWorkspace.(*animation_workspace.Workspace); ok {
		w.Undo()
		return editor_action.Success("Undo Stage edit")
	}
	if w, ok := ed.currentWorkspace.(*sprite_workspace.Workspace); ok {
		w.Undo()
		return editor_action.Success("undo sprite edit")
	}
	if w, ok := ed.currentWorkspace.(*material_workspace.Workspace); ok {
		w.Undo()
		return editor_action.Success("undo material edit")
	}
	if w, ok := ed.currentWorkspace.(*vfx_workspace.Workspace); ok {
		w.Undo()
		return editor_action.Success("undo effect edit")
	}
	ed.history.Undo()
	return editor_action.Success("undo")
}

func (ed *Editor) actionRedo(editor_action.Context, editor_action.Request) editor_action.Result {
	if w, ok := ed.currentWorkspace.(*animation_workspace.Workspace); ok {
		w.Redo()
		return editor_action.Success("Redo Stage edit")
	}
	if w, ok := ed.currentWorkspace.(*sprite_workspace.Workspace); ok {
		w.Redo()
		return editor_action.Success("redo sprite edit")
	}
	if w, ok := ed.currentWorkspace.(*material_workspace.Workspace); ok {
		w.Redo()
		return editor_action.Success("redo material edit")
	}
	if w, ok := ed.currentWorkspace.(*vfx_workspace.Workspace); ok {
		w.Redo()
		return editor_action.Success("redo effect edit")
	}
	ed.history.Redo()
	return editor_action.Success("redo")
}

func (ed *Editor) actionOpenPalette(editor_action.Context, editor_action.Request) editor_action.Result {
	ed.showActionPalette()
	return editor_action.Success("action palette opened")
}
