/******************************************************************************/
/* editor_autotest.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/* + Copyright (c) 2025-present Raphaël Côté                                  */
/******************************************************************************/

package editor

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"kaijuengine.com/build"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
)

type autoTestStep struct {
	label string
	call  func()
}

type autoTestStartup struct {
	build <-chan error
}

func autoTestEnabled() bool {
	return build.Debug && engine.LaunchParams.AutoTest
}

func failAutoTestStartup(err error) {
	slog.Error("AutoTest: Startup failed", "error", err)
	os.Exit(1)
}

// Poll on the editor thread so rendering and startup callbacks keep running.
// The test explicitly requests a debug build, including component discovery.
func (s *autoTestStartup) ready(ed *Editor) (bool, error) {
	for _, id := range []string{stage_workspace.ID, content_workspace.ID} {
		if _, ok := ed.initializedWorkspaces[id]; !ok {
			return false, fmt.Errorf("workspace %q did not initialize", id)
		}
	}
	if s.build != nil {
		select {
		case err := <-s.build:
			if err != nil {
				return false, fmt.Errorf("debug build failed: %w", err)
			}
			s.build = nil
		default:
			return false, nil
		}
	}
	if err := ed.stageView.Manager().CheckStageReady(); err != nil {
		if errors.Is(err, editor_stage_manager.ErrStageLoading) {
			return false, nil
		}
		return false, err
	}
	return ed.blurred == 0, nil
}

func (ed *Editor) autoTestUpdate(build <-chan error) func(float64) {
	startup := autoTestStartup{build: build}
	steps := []autoTestStep{
		{"Starting tests", func() { ed.setWorkspaceState(stage_workspace.ID) }},
		{"Creating new entity", ed.CreateNewEntity},
		{"Testing undo operation", ed.history.Undo},
		{"Testing redo operation", ed.history.Redo},
		{"Switching to content workspace", func() { ed.WorkspaceSelected(content_workspace.ID) }},
		{"Switching back to stage workspace", func() { ed.WorkspaceSelected(stage_workspace.ID) }},
	}
	slog.Info("AutoTest: Waiting for the project build and Stage")
	step := 0
	return func(float64) {
		if step == 0 {
			ready, err := startup.ready(ed)
			if err != nil {
				failAutoTestStartup(err)
			}
			if !ready {
				return
			}
		}
		t := steps[step]
		slog.Info(fmt.Sprintf("AutoTest: Step %d - %s", step, t.label))
		t.call()
		slog.Info(fmt.Sprintf("AutoTest: Step %d - Complete", step))
		step++
		if step == len(steps) {
			slog.Info("AutoTest: All tests completed successfully!")
			os.Exit(0)
		}
	}
}
