package editor

import (
	"context"
	"errors"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
)

func TestStageLoadingRejectsSavePaths(t *testing.T) {
	ed := &Editor{activeWorkspaces: map[string]editor_workspace.Workspace{stage_workspace.ID: &stage_workspace.StageWorkspace{}}}
	ed.history.Initialize(8)
	m := ed.stageView.Manager()
	load := m.BeginBindingLoad()
	req := editor_action.Request{ID: ActionEditorSaveStage}
	ctx := editor_action.Context{CurrentWorkspace: stage_workspace.ID}
	assertBlocked := func() {
		t.Helper()
		if ed.stageCanRun(ctx, req).OK || ed.actionSaveStage(ctx, req).OK {
			t.Fatal("save action enabled during load")
		}
		callbacks := 0
		ed.SaveCurrentStageWithCallback(func(saved bool) {
			callbacks++
			if saved {
				t.Fatal("save reported success on clean history during load")
			}
		})
		ed.saveForAction(func(err error) {
			callbacks++
			if !errors.Is(err, editor_stage_manager.ErrStageLoading) {
				t.Fatalf("build save: %v", err)
			}
		})
		if callbacks != 2 {
			t.Fatalf("save callbacks: %d", callbacks)
		}
		if err := ed.writeStage("Do not create"); !errors.Is(err, editor_stage_manager.ErrStageLoading) || !m.IsNew() {
			t.Fatalf("stage identity or file changed: %v", err)
		}
		live := liveAdapter{ed: ed}
		_, err := live.withReadyStage(func() (any, error) { t.Fatal("automation reached the stage"); return nil, nil })
		if !errors.Is(err, editor_stage_manager.ErrStageLoading) {
			t.Fatalf("live operation: %v", err)
		}
	}
	assertBlocked()
	if err := load.Prepare(nil); err != nil {
		t.Fatal(err)
	}
	assertBlocked()
	if !load.Step(nil) || !ed.stageCanRun(ctx, req).OK {
		t.Fatal("stage still blocked after completion")
	}
	ed.saveForAction(func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestStageOpeningDiscardsLateResults(t *testing.T) {
	ed := &Editor{host: engine.NewHost("loading", nil, nil)}
	begin := func() *openingStage {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		job := &openingStage{ctx: ctx, cancel: cancel, load: ed.stageView.Manager().BeginBindingLoad(), result: make(chan discoveryResult, 1)}
		ed.opening = job
		job.result <- discoveryResult{data: []codegen.GeneratedType{codegen.GeneratedTypeFromValue("example.Binding", struct{ X int }{})}}
		return job
	}
	publications, completions := 0, 0
	ed.project.OnEntityDataUpdated.Add(func([]codegen.GeneratedType) {
		publications++
		if ed.stageView.Manager().CheckStageReady() == nil {
			t.Fatal("save permitted while publishing")
		}
	})
	ready := func() { completions++ }
	cancelled := begin()
	cancelled.cancel()
	ed.advanceStageLoad(cancelled, ready)
	stale := begin()
	active := begin()
	ed.advanceStageLoad(stale, ready)
	if ed.project.EntityData() != nil || publications != 0 || completions != 0 || ed.stageView.Manager().CheckStageReady() == nil {
		t.Fatal("cancelled or superseded load published")
	}
	ed.advanceStageLoad(active, ready)
	ed.advanceStageLoad(active, ready)
	if _, ok := ed.project.EntityDataBinding("example.Binding"); !ok || publications != 1 || completions != 1 || ed.stageView.Manager().CheckStageReady() != nil {
		t.Fatal("did not complete exactly once")
	}
}
