package stage_workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/navpreview"
	"kaijuengine.com/engine/navdebug"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/localization"
)

// Send only changes to the presentation of this editor's own live game.
// The game evaluates the probe against its own (possibly different) planner.
type liveNavigation struct {
	enabled bool
	last    liveNavigationPatch
	send    chan liveNavigationPatch
}

type liveNavigationPatch struct {
	options     navdebug.Options
	probe       bool
	start, goal nav.Position
}

type liveNavigationStats struct {
	Visible    bool               `json:"visible"`
	Primitives int                `json:"primitives"`
	Truncated  bool               `json:"truncated"`
	Metrics    nav.PlannerMetrics `json:"metrics"`
	Probe      *struct {
		Status string `json:"status"`
	} `json:"probe,omitempty"`
	Error string `json:"error,omitempty"`
}

func inspectLiveNavigation(ctx context.Context, call mcp.Handler) (*liveNavigationStats, string) {
	req, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	reply, err := call(req, "inspect", json.RawMessage(`{"query":"game.nav_overlay_status"}`))
	if err != nil {
		return nil, err.Error()
	}
	var data struct{ Result *liveNavigationStats }
	raw, err := json.Marshal(reply.Data)
	if err != nil || json.Unmarshal(raw, &data) != nil || data.Result == nil {
		return nil, "No Play diagnostics"
	}
	s := data.Result
	if s.Error != "" {
		return s, s.Error
	}
	if !s.Visible {
		return s, "Play overlay off"
	}
	if s.Truncated {
		return s, "Play overlay truncated"
	}
	status := "live"
	if s.Probe != nil {
		status = s.Probe.Status
	}
	return s, fmt.Sprintf("%s · %d/%d · %d dirty", status, s.Metrics.Charged, s.Metrics.Budget, s.Metrics.PendingLayers)
}

func (w *StageWorkspace) LiveNavigationEnabled() bool { return w.live.navigation.enabled }
func (w *StageWorkspace) LiveNavigationLabel() string { return w.liveNavigationLabel(w.messages()) }

// Automation requests the original diagnostic while the panel uses the editor locale.
func (w *StageWorkspace) liveNavigationLabel(m *localization.Messages) string {
	if w.live.navigation.send == nil {
		return m.Label("editor.stage.liveFirst", "Run with live preview first")
	}
	if !w.LiveNavigationEnabled() {
		return m.Label("editor.stage.playOff", "Play overlay off")
	}
	if label := w.live.last.navigation; label != "" {
		if m.Locale() == "" {
			return label
		}
		if s := w.live.last.liveStats; s != nil && s.Error == "" && s.Visible && !s.Truncated {
			status := "live"
			if s.Probe != nil {
				status = s.Probe.Status
			}
			return m.FormatLabel("editor.stage.ui.liveStats", "{status} · {charged}/{budget} · {dirty} dirty", localization.Args{"status": navStatusLabel(m, status), "charged": s.Metrics.Charged, "budget": s.Metrics.Budget, "dirty": s.Metrics.PendingLayers})
		}
		return navStatusLabel(m, label)
	}
	return m.Label("editor.stage.waitingPlay", "Waiting for Play...")
}

func (w *StageWorkspace) ToggleLiveNavigation() {
	n := &w.live.navigation
	if n.send == nil {
		return
	}
	n.enabled = !n.enabled
	n.sync(w.stageView.Navigation.State())
}

func (n *liveNavigation) sync(state navpreview.State) {
	var p liveNavigationPatch
	if n.enabled && state.Options.Visible {
		p.options = state.Options
		if state.Start != nil && state.Goal != nil {
			p.probe, p.start, p.goal = true, *state.Start, *state.Goal
		}
	}
	if p == n.last {
		return
	}
	n.last = p
	// A slider drag can produce many changes between preview frames.
	select {
	case <-n.send:
	default:
	}
	n.send <- p
}

func sendLiveNavigation(ctx context.Context, call mcp.Handler, p liveNavigationPatch) (string, error) {
	req, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	params := map[string]any{"visible": false}
	if p.options.Visible {
		raw, err := json.Marshal(p.options)
		if err != nil {
			return "", err
		}
		if err = json.Unmarshal(raw, &params); err != nil {
			return "", err
		}
		delete(params, "heightfield")
		delete(params, "compact")
		if p.probe {
			params["start"], params["goal"] = p.start, p.goal
		} else {
			params["clearProbe"] = true
		}
	}
	raw, err := json.Marshal(map[string]any{"script": "return kaiju.game.nav_overlay(kaiju.params())", "params": params})
	if err != nil {
		return "", err
	}
	_, err = call(req, "execute", raw)
	if err != nil {
		return "", fmt.Errorf("Play overlay: %w", err)
	}
	if !p.options.Visible {
		return "Play overlay off", nil
	}
	return "Play overlay active", nil
}

func navStatusLabel(m *localization.Messages, status string) string {
	switch status {
	case "arrived":
		return m.Label("editor.stage.ui.arrived", "arrived")
	case "add NavigationSettings and a NavigationSurface":
		return m.Label("editor.stage.ui.needNav", "Add Navigation Settings and a Navigation Surface.")
	case "expected minY < maxY within ±1000000, or both zero":
		return m.Label("editor.stage.ui.invalidHeight", "Set Min Y below Max Y within ±1000000, or both to zero.")
	case "navigation unavailable":
		return m.Label("editor.stage.ui.navUnavailable", "Navigation unavailable.")
	case "live":
		return m.Label("editor.stage.ui.live", "live")
	case "queued":
		return m.Label("editor.stage.ui.queued", "queued")
	case "off":
		return m.Label("editor.stage.ui.off", "off")
	case "baking":
		return m.Label("editor.stage.ui.baking", "baking")
	case "ready":
		return m.Label("editor.stage.ui.ready", "ready")
	case "failed":
		return m.Label("editor.stage.ui.failed", "failed")
	case "pending":
		return m.Label("editor.stage.ui.pending", "pending")
	case "complete":
		return m.Label("editor.stage.ui.complete", "complete")
	case "blocked":
		return m.Label("editor.stage.ui.blocked", "blocked")
	case "unreachable":
		return m.Label("editor.stage.ui.unreachable", "unreachable")
	case "partial":
		return m.Label("editor.stage.ui.partial", "partial")
	case "No Play diagnostics":
		return m.Label("editor.stage.ui.noPlay", "No Play diagnostics")
	case "Play overlay truncated":
		return m.Label("editor.stage.ui.truncated", "Play overlay truncated")
	case "Play overlay active":
		return m.Label("editor.stage.ui.overlayActive", "Play overlay active")
	case "Play overlay off":
		return m.Label("editor.stage.playOff", "Play overlay off")
	}
	return status
}
