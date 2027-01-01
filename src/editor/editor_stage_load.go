package editor

import (
	"context"
	"log/slog"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/rendering"
)

// Only discovery runs off-thread. The buffered result lets the worker exit
// even if the window closes before the first frame or during stage import.
type openingStage struct {
	ctx    context.Context
	cancel context.CancelFunc
	load   *editor_stage_manager.BindingLoad
	result chan discoveryResult
}

type discoveryResult struct {
	data []codegen.GeneratedType
	err  error
}

func (ed *Editor) beginStageDiscovery() *openingStage {
	if ed.opening != nil {
		ed.opening.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &openingStage{ctx: ctx, cancel: cancel, load: ed.stageView.Manager().BeginBindingLoad()}
	ed.opening = job
	ed.host.OnClose.Add(cancel)
	ed.discoverStage(job)
	return job
}

func (ed *Editor) discoverStage(job *openingStage) {
	result := make(chan discoveryResult, 1)
	job.result = result
	go func() {
		data, err := ed.project.DiscoverInspector(job.ctx)
		result <- discoveryResult{data, err}
	}()
}

func (ed *Editor) showStagePreview(job *openingStage, ready func()) {
	if _, ok := ed.initializedWorkspaces[stage_workspace.ID]; !ok {
		job.cancel()
		ed.stageLoadFailure(ed.dialogMessages().Label("editor.dialog.initStage", "The stage workspace could not initialize."), nil)
		return
	}
	// No editable workspace or tool is active yet. Use the full window for
	// the preview. StageWorkspace.Open rebinds its viewport panels later.
	for _, kind := range editor_stage_view.StageViewportKinds() {
		ed.stageView.SetViewportUIForKind(kind, nil)
	}
	ed.stageView.OpenStage()
	// Lights are components too. Use a temporary viewport setting while
	// waiting, without creating or touching any saved light or material.
	view, hasView := ed.host.RenderViews.Default()
	var previous rendering.RenderViewMode
	if hasView {
		previous = view.ViewMode()
		view.SetViewMode(rendering.RenderViewModeUnlit)
	}
	title := ed.project.Name() + " - Kaiju Engine Editor"
	ed.host.Window.SetTitle(ed.dialogMessages().Label("editor.dialog.loading", "Loading components (read-only)") + " - " + title)
	slog.Info("Stage preview ready, loading components")
	ed.advanceStageLoad(job, func() {
		if hasView {
			view.SetViewMode(previous)
		}
		ed.stageView.Close()
		ed.host.Window.SetTitle(title)
		ready()
	})
}

func (ed *Editor) advanceStageLoad(job *openingStage, ready func()) {
	if ed.opening != job || job.ctx.Err() != nil || !job.load.Active() || ed.host.Closing {
		return
	}
	next := func() { ed.advanceStageLoad(job, ready) }
	if job.result != nil {
		select {
		case res := <-job.result:
			if res.err != nil {
				slog.Error("component discovery failed", "error", res.err)
				ed.stageLoadFailure(ed.dialogMessages().Label("editor.dialog.discover", "Component discovery failed. Fix the source errors and retry. The stage is read-only."), func() {
					if ed.opening == job && job.ctx.Err() == nil {
						ed.discoverStage(job)
						next()
					}
				})
				return
			}
			if err := job.load.ImportError(); err != nil {
				slog.Error("stage import failed", "error", err)
				ed.stageLoadFailure(ed.dialogMessages().Label("editor.dialog.restoreStage", "The saved stage could not be loaded. Restore the stage file and retry."), func() {
					if ed.opening == job && job.ctx.Err() == nil {
						ed.StageWorkspace().RetryStageRestore(job.load)
						ed.discoverStage(job)
						next()
					}
				})
				return
			}
			job.result = nil
			ed.project.PublishInspector(res.data)
			if err := job.load.Prepare(ed.project.EntityData()); err != nil {
				slog.Error("stage binding preparation failed", "error", err)
				ed.stageLoadFailure(ed.dialogMessages().Label("editor.dialog.changedStage", "The stage changed during loading."), nil)
				return
			}
		default:
			ed.host.RunNextFrame(next)
			return
		}
	}
	if !job.load.Step(func(e *editor_stage_manager.StageEntity, entry *entity_data_binding.EntityDataEntry) {
		data_binding_renderer.Attached(entry, weak.Make(ed.host), ed.stageView.Manager(), e)
	}) {
		ed.host.RunNextFrame(next)
		return
	}
	job.cancel()
	ed.opening = nil
	slog.Info("Stage components ready", "count", len(ed.project.EntityData()))
	ready()
}

func (ed *Editor) stageLoadFailure(message string, retry func()) {
	label := ed.dialogMessages().Label("editor.dialog.retry", "Retry")
	if retry == nil {
		label = ed.dialogMessages().Label("editor.close", "Close")
		retry = ed.host.Close
	}
	_, err := confirm_prompt.Show(ed.host, confirm_prompt.Config{
		Title: ed.dialogMessages().Label("editor.dialog.loadFailure", "Could not finish loading"), Description: message,
		ConfirmText: label, CancelText: ed.dialogMessages().Label("editor.dialog.closeEditor", "Close editor"), OnConfirm: retry, OnCancel: ed.host.Close,
	})
	if err != nil {
		slog.Error("failed to show load error", "error", err)
	}
}
