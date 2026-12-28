/******************************************************************************/
/* editor_actions_shortcuts_test.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/platform/hid"
)

func TestEditorHistoryFollowsActiveWorkspace(t *testing.T) {
	studio := new(ui_workspace.UIWorkspace)
	ed := &Editor{currentWorkspace: studio}
	if ed.activeHistory() != studio {
		t.Fatal("UI Studio must own undo and redo even before its first edit")
	}
	ed.currentWorkspace = new(stage_workspace.StageWorkspace)
	if ed.activeHistory() != ed.History() {
		t.Fatal("Stage must retain editor history")
	}
}

func TestBindableVariantActionsAreRegistered(t *testing.T) {
	ed := &Editor{}
	ed.history.Initialize(8)
	ed.initializeActions()
	checks := []struct {
		id       string
		visible  bool
		bindable bool
	}{
		{string(ActionStageSpawnPrimitive), false, false},
		{string(ActionStageSpawnCube), true, true},
		{string(ActionStageSpawnSphere), true, true},
		{string(ActionEditorBuild), false, false},
		{string(ActionEditorOpenBuild), true, true},
		{string(ActionEditorBuildDebug), true, true},
		{string(ActionEditorBuildRelease), true, true},
		{string(ActionEditorBuildAndRun), false, false},
		{string(ActionEditorRunCurrentStage), true, true},
	}
	for _, check := range checks {
		def, ok := ed.Actions().Registry().Definition(editor_action.ActionID(check.id))
		if !ok {
			t.Fatalf("action %s was not registered", check.id)
		}
		if def.Visible != check.visible {
			t.Fatalf("action %s visible = %v, want %v", check.id, def.Visible, check.visible)
		}
		if (def.Visible && !def.Unbindable) != check.bindable {
			t.Fatalf("action %s bindable = %v, want %v", check.id, def.Visible && !def.Unbindable, check.bindable)
		}
	}
}

func TestBuildDialogShortcut(t *testing.T) {
	ed := &Editor{}
	ed.history.Initialize(8)
	ed.initializeActions()
	chord := editor_action.KeyChord{CtrlOrMeta: true, Keys: []int{int(hid.KeyboardKeyB)}}
	found := 0
	for _, binding := range ed.actions.ActiveBindings(nil) {
		if editor_action.ChordsEqual(binding.Chord, chord) {
			if binding.Workspace != "" || binding.Action != ActionEditorOpenBuild {
				t.Fatalf("unexpected build shortcut binding: %+v", binding)
			}
			found++
		}
	}
	if found != 1 {
		t.Fatalf("got %d build shortcuts", found)
	}
}

func TestStageTransformActionsWithoutSelection(t *testing.T) {
	stage := &stage_workspace.StageWorkspace{}
	ed := &Editor{
		activeWorkspaces: map[string]editor_workspace.Workspace{stage_workspace.ID: stage},
		currentWorkspace: stage,
	}
	ed.initializeActions()
	for _, id := range []editor_action.ActionID{ActionStageTransformMove, ActionStageTransformRotate, ActionStageTransformScale} {
		if result := ed.Actions().Run(editor_action.Request{ID: id}); !result.OK {
			t.Errorf("%s rejected without a selection: %s", id, result.Error)
		}
	}
	for _, id := range []editor_action.ActionID{ActionStageWireframeMove, ActionStageWireframeRotate, ActionStageWireframeScale} {
		if ed.Actions().CanRun(editor_action.Request{ID: id}).OK {
			t.Errorf("%s requires a selection", id)
		}
	}
}

func TestStageViewActionsDefaultBindings(t *testing.T) {
	ed := &Editor{}
	ed.history.Initialize(8)
	ed.initializeActions()
	checks := []struct {
		action editor_action.ActionID
		chord  editor_action.KeyChord
	}{
		{ActionEditorOpenStage, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyO)}, CtrlOrMeta: true}},
		{ActionEditorSaveStage, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true}},
		{ActionStageToggleViewportLayout, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyP)}}},
		{ActionStageToggleContentPanel, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyC)}}},
		{ActionStageToggleHierarchyPanel, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyH)}}},
		{ActionStageToggleDetailsPanel, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyD)}}},
		{ActionStageRenameActor, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF2)}}},
		{ActionStageFocusSelection, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF)}}},
		{ActionStageTransformMove, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyW)}}},
		{ActionStageTransformRotate, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyE)}}},
		{ActionStageTransformScale, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyR)}}},
		{ActionStageTransformUnified, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyT)}}},
		{ActionStageWireframeMove, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyW)}, Alt: true}},
		{ActionStageWireframeRotate, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyE)}, Alt: true}},
		{ActionStageWireframeScale, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyR)}, Alt: true}},
		{ActionStageCopySelection, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyC)}, CtrlOrMeta: true}},
		{ActionStagePasteSelection, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyV)}, CtrlOrMeta: true}},
		{ActionStageCutSelection, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyX)}, CtrlOrMeta: true}},
		{ActionStageCreateTemplate, editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyT)}, CtrlOrMeta: true}},
	}
	for _, check := range checks {
		bindings := editor_action.BindingsForAction(
			ed.Actions().DefaultBindings(), nil, check.action, stage_workspace.ID)
		if len(bindings) != 1 {
			t.Fatalf("%s bindings = %d, want 1", check.action, len(bindings))
		}
		chord := bindings[0].Chord
		if !editor_action.ChordsEqual(chord, check.chord) {
			t.Fatalf("%s chord = %s, want %s", check.action,
				editor_action.FormatKeyChord(chord), editor_action.FormatKeyChord(check.chord))
		}
	}
}

func TestSaveActionsDefaultBindingsAreWorkspaceScoped(t *testing.T) {
	ed := &Editor{}
	ed.history.Initialize(8)
	ed.initializeActions()
	defaults := ed.Actions().DefaultBindings()
	saveChord := editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyS)}, CtrlOrMeta: true}
	checks := []struct {
		action    editor_action.ActionID
		workspace string
		want      int
	}{
		{ActionEditorSaveStage, "", 0},
		{ActionVFXSave, "", 0},
		{ActionVFXSave, "vfx", 1},
		{ActionVFXSave, stage_workspace.ID, 0},
		{ActionEditorSaveStage, "vfx", 0},
		{ActionEditorSaveStage, stage_workspace.ID, 1},
	}
	for _, check := range checks {
		bindings := editor_action.BindingsForAction(defaults, nil, check.action, check.workspace)
		if len(bindings) != check.want {
			t.Fatalf("%s workspace %q bindings = %d, want %d",
				check.action, check.workspace, len(bindings), check.want)
		}
		if check.want == 1 && !editor_action.ChordsEqual(bindings[0].Chord, saveChord) {
			t.Fatalf("%s workspace %q chord = %s, want %s", check.action, check.workspace,
				editor_action.FormatKeyChord(bindings[0].Chord), editor_action.FormatKeyChord(saveChord))
		}
	}
}

func TestStageClipboardActionsRejectFocusedInput(t *testing.T) {
	stage := &stage_workspace.StageWorkspace{}
	ed := &Editor{
		activeWorkspaces: map[string]editor_workspace.Workspace{stage_workspace.ID: stage},
		currentWorkspace: stage,
	}
	ed.initializeActions()
	ctx := editor_action.Context{InputFocused: true}
	for _, check := range []struct {
		id     editor_action.ActionID
		canRun func(editor_action.Context, editor_action.Request) editor_action.Result
	}{
		{ActionStageCopySelection, ed.stageClipboardSelectionCanRun},
		{ActionStageCutSelection, ed.stageClipboardSelectionCanRun},
		{ActionStagePasteSelection, ed.stagePasteCanRun},
	} {
		if result := check.canRun(ctx, editor_action.Request{ID: check.id}); result.OK {
			t.Errorf("%s ran while a text input was focused", check.id)
		}
		if _, ok := ed.Actions().Registry().Definition(check.id); !ok {
			t.Errorf("action %s was not registered", check.id)
		}
	}
}

func TestPaletteAndSaveAllShortcuts(t *testing.T) {
	ed := &Editor{}
	ed.initializeActions()
	defaults := ed.Actions().DefaultBindings()
	palette := editor_action.BindingsForAction(defaults, nil, ActionEditorOpenPalette, "")
	if len(palette) != 1 || !isPaletteTap(palette[0]) {
		t.Fatal("default palette should defer Space for panning")
	}
	save := editor_action.BindingsForAction(defaults, nil, ActionEditorSaveAll, "")
	if len(save) != 1 || !editor_action.ChordsEqual(save[0].Chord, editor_action.KeyChord{CtrlOrMeta: true, Shift: true, Keys: []int{int(hid.KeyboardKeyS)}}) {
		t.Fatal("Save All shortcut")
	}
	if p, ok := actionAccess(ActionEditorSaveAll); !ok || !p.Save {
		t.Fatal("Save All needs save permission")
	}
	ed.settings.ActionBindings = []editor_action.ActionBinding{{Action: ActionEditorOpenPalette, Enabled: true, Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF9)}}}}
	fired := false
	ed.Actions().Unregister(ActionEditorOpenPalette)
	err := ed.Actions().Register(editor_action.Definition{ID: ActionEditorOpenPalette, Label: "Palette", DefaultBindings: palette}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		fired = true
		return editor_action.Success("")
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var kb hid.Keyboard
	kb.SetKeyDown(hid.KeyboardKeySpace)
	if ed.processActionPaletteShortcut(&kb) || ed.actionPaletteKey.pending {
		t.Fatal("old palette binding remained active")
	}
	kb = hid.Keyboard{}
	kb.SetKeyDownUp(hid.KeyboardKeyF9)
	if !ed.processActionKeyBindings(&kb) || !fired {
		t.Fatal("palette rebind was ignored")
	}
	ed.settings.ActionBindings[0].Enabled = false
	if ed.processActionKeyBindings(&kb) {
		t.Fatal("disabled shortcut ran")
	}
}

func TestActionBindingMatchesTapModifiers(t *testing.T) {
	kb := hid.NewKeyboard()
	kb.SetKeyDown(hid.KeyboardKeyLeftCtrl)
	kb.SetKeyDown(hid.KeyboardKeyS)
	kb.SetKeyUp(hid.KeyboardKeyS)
	kb.SetKeyUp(hid.KeyboardKeyLeftCtrl)
	kb.SetKeyDown(hid.KeyboardKeyB)
	kb.SetKeyUp(hid.KeyboardKeyB)
	kb.SetKeyDown(hid.KeyboardKeyLeftShift)
	for _, test := range []struct {
		key  int
		ctrl bool
		want bool
	}{
		{hid.KeyboardKeyS, true, true}, {hid.KeyboardKeyS, false, false},
		{hid.KeyboardKeyB, false, true}, {hid.KeyboardKeyB, true, false},
	} {
		chord := editor_action.KeyChord{Keys: []int{test.key}, Ctrl: test.ctrl}
		if actionBindingMatches(&kb, chord) != test.want {
			t.Errorf("incorrect shortcut match for %+v", chord)
		}
	}
	kb.EndUpdate()
	if actionBindingMatches(&kb, editor_action.KeyChord{Keys: []int{hid.KeyboardKeyS}, Ctrl: true}) {
		t.Fatal("shortcut repeated after release")
	}
}

func TestActionBindingRequiresOverlappingKeys(t *testing.T) {
	kb := hid.NewKeyboard()
	chord := editor_action.KeyChord{Keys: []int{hid.KeyboardKeyA, hid.KeyboardKeyB}}
	kb.SetKeyDown(hid.KeyboardKeyA)
	kb.SetKeyUp(hid.KeyboardKeyA)
	kb.SetKeyDown(hid.KeyboardKeyB)
	if actionBindingMatches(&kb, chord) {
		t.Fatal("separate taps triggered a chord")
	}
	kb.SetKeyDown(hid.KeyboardKeyA)
	if !actionBindingMatches(&kb, chord) {
		t.Fatal("overlapping keys failed to trigger chord")
	}
}
