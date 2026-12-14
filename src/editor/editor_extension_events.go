package editor

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager"
)

// Each registration owns its subscriptions and lifetime, including queued
// main-thread callbacks. No Lua VM or live entity crosses between invocations.
type extensionRuntime struct {
	ctx         context.Context
	cancel      context.CancelFunc
	unsubscribe []func()
	project     string
	preferences session.Args
}

func (r *extensionRuntime) stop() {
	r.cancel()
	for _, remove := range r.unsubscribe {
		remove()
	}
	r.unsubscribe = nil
}

func (ed *Editor) startExtensionRuntime(info session.ToolInfo, project string) *extensionRuntime {
	ctx, cancel := context.WithCancel(context.Background())
	r := &extensionRuntime{ctx: ctx, cancel: cancel, project: project}
	for _, kind := range info.UI.Events {
		// A single selection operation can emit thousands of entity events.
		// Deliver the latest snapshot next frame and bound the backlog to
		// one pending notification per event kind while a callback runs.
		var pending session.Args
		var busy bool
		var dispatch func()
		dispatch = func() {
			if ctx.Err() != nil {
				return
			}
			data := pending
			pending = nil
			if kind == "selectionChanged" {
				data["ids"] = stageEntityIDs(ed.stageView.Manager().Selection())
			}
			ed.runExtensionEvent(info.ID, kind, data, func(result session.Args, err error) {
				if err != nil {
					slog.Warn("Lua extension event failed", "extension", info.ID, "event", kind, "error", err)
				} else if msg, ok := result["message"].(string); ok {
					ed.setExtensionPanelStatus(info.ID, msg)
					slog.Info("Lua extension", "extension", info.ID, "message", msg)
				}
				busy = pending != nil
				if busy {
					ed.host.RunNextFrame(dispatch)
				}
			})
		}
		queue := func(data session.Args) {
			pending = data
			if !busy {
				busy = true
				ed.host.RunNextFrame(dispatch)
			}
		}
		switch kind {
		case "selectionChanged":
			m := ed.stageView.Manager()
			changed := func(*editor_stage_manager.StageEntity) { queue(session.Args{}) }
			selected := m.OnEntitySelected.Add(changed)
			deselected := m.OnEntityDeselected.Add(changed)
			r.unsubscribe = append(r.unsubscribe, func() {
				m.OnEntitySelected.Remove(selected)
				m.OnEntityDeselected.Remove(deselected)
			})
		case "contentSaved":
			event := &ed.events.OnContentChangesSaved
			key := event.Add(func(id string) { queue(session.Args{"id": id}) })
			r.unsubscribe = append(r.unsubscribe, func() { event.Remove(key) })
		case "actionExecuted":
			event := &ed.Actions().OnExecuted
			key := event.Add(func(e editor_action.Execution) {
				queue(session.Args{"id": string(e.Request.ID), "source": string(e.Request.Source)})
			})
			r.unsubscribe = append(r.unsubscribe, func() { event.Remove(key) })
		}
	}
	return r
}

// Start on the main thread. Lua runs on a worker and all stage access uses
// the live adapter's main-thread snapshot, conflict checks and undo transaction.
func (ed *Editor) runExtensionEvent(id, kind string, data session.Args, done func(session.Args, error)) context.CancelFunc {
	r := ed.extensions.runtimes[id]
	p := ed.extensions.active[id]
	if r == nil || r.ctx.Err() != nil || p == nil {
		done(nil, errors.New("extension unavailable"))
		return func() {}
	}
	ctx, cancel := context.WithTimeout(r.ctx, 5*time.Second)
	event := session.Args{}
	maps.Copy(event, data)
	event["kind"], event["preferences"] = kind, ed.extensionPreferences(id)
	s := ed.automationSession()
	go func() {
		result, err := s.RunExtensionEvent(ctx, p, event)
		ed.host.RunOnMainThread(func() {
			defer cancel()
			if r.ctx.Err() != nil || errors.Is(ctx.Err(), context.Canceled) {
				return
			}
			if prefs, ok := result["preferences"].(session.Args); ok && err == nil {
				if saveErr := saveExtensionPreferences(id, r.project, prefs); saveErr != nil {
					slog.Warn("Could not persist extension preferences", "extension", id, "error", saveErr)
				}
				r.preferences = prefs
			}
			done(result, err)
		})
	}()
	return cancel
}
