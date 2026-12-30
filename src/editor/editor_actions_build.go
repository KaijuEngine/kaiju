/******************************************************************************/
/* editor_actions_build.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/platform/hid"
)

const (
	ActionEditorOpenBuild          editor_action.ActionID = "editor.openBuild"
	ActionEditorBuild              editor_action.ActionID = "editor.build"
	ActionEditorBuildDebug         editor_action.ActionID = "editor.buildDebug"
	ActionEditorBuildRelease       editor_action.ActionID = "editor.buildRelease"
	ActionEditorBuildWeb           editor_action.ActionID = "editor.buildWeb"
	ActionEditorBuildAndOpen       editor_action.ActionID = "editor.buildAndOpen"
	ActionEditorBuildAndRun        editor_action.ActionID = "editor.buildAndRun"
	ActionEditorBuildAndRunDebug   editor_action.ActionID = "editor.buildAndRunDebug"
	ActionEditorBuildAndRunRelease editor_action.ActionID = "editor.buildAndRunRelease"
	ActionEditorRunCurrentStage    editor_action.ActionID = "editor.runCurrentStage"
	ActionEditorRunPlaytest        editor_action.ActionID = "editor.runPlaytest"
)

type buildActionArgs struct {
	Platform       string `json:"platform,omitempty"`
	Profile        string `json:"profile,omitempty"`
	TimeoutSeconds *int   `json:"timeoutSeconds,omitempty"`
	AIDriver       bool   `json:"aiDriver,omitempty"`
	StartPaused    bool   `json:"startPaused,omitempty"`
	Mode           string `json:"mode"`
	CurrentStage   bool   `json:"currentStage"`
}

func init() {
	registerEditorActionProvider(registerBuildActions)
}

func registerBuildActions(ed *Editor, mustRegister editorActionRegistrar) {
	platform := editor_action.Parameter{Name: "platform", Label: "Platform", Type: "string", Description: "Defaults to the desktop host. Use ios or ios-simulator on macOS, android on Windows."}
	mustRegister(editor_action.Definition{
		ID: ActionEditorOpenBuild, Label: "Build...",
		Description: "Choose a target platform, build configuration and launch option.",
		Category:    "Editor", Tags: []string{"build", "compile", "export", "platform"},
		Visible: true, UndoPolicy: editor_action.UndoPolicyNone,
		DefaultBindings: []editor_action.ActionBinding{{
			Action: ActionEditorOpenBuild, Enabled: true,
			Chord: editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyB)}, CtrlOrMeta: true},
		}},
	}, ed.openBuildDialog, nil)
	mustRegister(editor_action.Definition{
		ID: ActionEditorBuildWeb, Label: "Build for Web",
		Description: "Save pending changes and export a WebAssembly game with WebGPU to build/web.",
		Category:    "Editor", Tags: []string{"build", "web", "wasm", "webgpu"},
		UndoPolicy: editor_action.UndoPolicyNone, Visible: true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID: ActionEditorRunPlaytest, Label: "Run Playtest",
		Description: "Save pending changes, build a private debug game, run a saved Playtest route and collect results.",
		Category:    "Editor", Tags: []string{"test", "build", "play", "automation"},
		NewParams: func() any { return &buildActionArgs{} },
		Parameters: []editor_action.Parameter{
			{Name: "profile", Label: "Playtest name", Type: "string", Description: "Name in Playtest/ without extension. Defaults to default or the only route."},
			{Name: "timeoutSeconds", Label: "Timeout (seconds)", Type: "integer", Description: "Override this run's resize and route deadline (1–600 seconds)."},
		},
		UndoPolicy: editor_action.UndoPolicyNone, Visible: true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID:            ActionEditorBuild,
		Label:         "Build Game",
		Description:   "Saves any pending stage changes first. Builds the game project.",
		Category:      "Editor",
		Tags:          []string{"build", "compile"},
		DefaultParams: editor_action.Params(buildActionArgs{Mode: "debug"}),
		NewParams:     func() any { return &buildActionArgs{} },
		Parameters: []editor_action.Parameter{
			platform,
			{Name: "aiDriver", Label: "Instrument debug game", Type: "bool"},
			{Name: "mode", Label: "Mode", Type: "string", Options: []string{"debug", "release"}},
		},
		UndoPolicy: editor_action.UndoPolicyNone,
		Visible:    false,
		Unbindable: true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID: ActionEditorBuildAndOpen, Label: "Build and Open Output",
		Description: "Save pending stage changes, build the game and open its output folder.",
		Category:    "Editor", Tags: []string{"build", "open"},
		DefaultParams: editor_action.Params(buildActionArgs{Mode: "debug"}),
		NewParams:     func() any { return &buildActionArgs{} },
		Parameters: []editor_action.Parameter{
			platform,
			{Name: "mode", Label: "Mode", Type: "string", Options: []string{"debug", "release"}},
		},
		UndoPolicy: editor_action.UndoPolicyNone, Unbindable: true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID:            ActionEditorBuildDebug,
		Label:         "Build Game",
		Description:   "Saves any pending stage changes first. Builds the game project in debug mode.",
		Category:      "Editor",
		Tags:          []string{"build", "compile", "debug"},
		DefaultParams: editor_action.Params(buildActionArgs{Mode: "debug"}),
		NewParams:     func() any { return &buildActionArgs{} },
		UndoPolicy:    editor_action.UndoPolicyNone,
		Visible:       true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID:            ActionEditorBuildRelease,
		Label:         "Build Game (Release)",
		Description:   "Saves any pending stage changes first. Builds the game project in release mode.",
		Category:      "Editor",
		Tags:          []string{"build", "compile", "release"},
		DefaultParams: editor_action.Params(buildActionArgs{Mode: "release"}),
		NewParams:     func() any { return &buildActionArgs{} },
		UndoPolicy:    editor_action.UndoPolicyNone,
		Visible:       true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID:            ActionEditorBuildAndRun,
		Label:         "Build And Run Game",
		Description:   "Saves any pending stage changes first. Builds and runs the game project.",
		Category:      "Editor",
		Tags:          []string{"build", "run", "play"},
		DefaultParams: editor_action.Params(buildActionArgs{Mode: "debug"}),
		NewParams:     func() any { return &buildActionArgs{} },
		DefaultBindings: []editor_action.ActionBinding{{
			Action:  ActionEditorBuildAndRun,
			Params:  editor_action.Params(buildActionArgs{CurrentStage: true}),
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF5)}},
		}, {
			Action:  ActionEditorBuildAndRun,
			Params:  editor_action.Params(buildActionArgs{Mode: "debug"}),
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF5)}, CtrlOrMeta: true},
		}, {
			Action:  ActionEditorBuildAndRun,
			Params:  editor_action.Params(buildActionArgs{Mode: "release"}),
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF5)}, CtrlOrMeta: true, Shift: true},
		}},
		Parameters: []editor_action.Parameter{
			platform,
			{Name: "aiDriver", Label: "Instrument debug game", Type: "bool"},
			{Name: "startPaused", Label: "Start simulation paused", Type: "bool"},
			{Name: "mode", Label: "Mode", Type: "string", Options: []string{"debug", "release"}},
			{Name: "currentStage", Label: "Current Stage", Type: "bool"},
		},
		UndoPolicy: editor_action.UndoPolicyNone,
		Visible:    false,
		Unbindable: true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID:            ActionEditorRunCurrentStage,
		Label:         "Run Current Stage",
		Description:   "Saves any pending stage changes first. Builds and runs the currently open stage.",
		Category:      "Editor",
		Tags:          []string{"build", "run", "play", "stage", "debug"},
		DefaultParams: editor_action.Params(buildActionArgs{CurrentStage: true}),
		NewParams:     func() any { return &buildActionArgs{} },
		DefaultBindings: []editor_action.ActionBinding{{
			Action:  ActionEditorRunCurrentStage,
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF5)}},
		}},
		UndoPolicy: editor_action.UndoPolicyNone,
		Visible:    true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID:            ActionEditorBuildAndRunDebug,
		Label:         "Build And Run Game",
		Description:   "Saves any pending stage changes first. Builds and runs the game project in debug mode.",
		Category:      "Editor",
		Tags:          []string{"build", "run", "play", "debug"},
		DefaultParams: editor_action.Params(buildActionArgs{Mode: "debug"}),
		NewParams:     func() any { return &buildActionArgs{} },
		DefaultBindings: []editor_action.ActionBinding{{
			Action:  ActionEditorBuildAndRunDebug,
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF5)}, CtrlOrMeta: true},
		}},
		UndoPolicy: editor_action.UndoPolicyNone,
		Visible:    true,
	}, ed.actionBuild, ed.canBuild)
	mustRegister(editor_action.Definition{
		ID:            ActionEditorBuildAndRunRelease,
		Label:         "Build And Run Game (Release)",
		Description:   "Saves any pending stage changes first. Builds and runs the game project in release mode.",
		Category:      "Editor",
		Tags:          []string{"build", "run", "play", "release"},
		DefaultParams: editor_action.Params(buildActionArgs{Mode: "release"}),
		NewParams:     func() any { return &buildActionArgs{} },
		DefaultBindings: []editor_action.ActionBinding{{
			Action:  ActionEditorBuildAndRunRelease,
			Enabled: true,
			Chord:   editor_action.KeyChord{Keys: []int{int(hid.KeyboardKeyF5)}, CtrlOrMeta: true, Shift: true},
		}},
		UndoPolicy: editor_action.UndoPolicyNone,
		Visible:    true,
	}, ed.actionBuild, ed.canBuild)
}
