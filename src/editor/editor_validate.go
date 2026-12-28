package editor

import (
	"context"
	"fmt"
	"log/slog"
)

// ValidateAuthoring runs the same check as File → Validate authoring.
func (ed *Editor) ValidateAuthoring() {
	if err := ed.validateAuthoring(); err != nil {
		slog.Error("Cannot validate authoring", "error", err)
	}
}

// validateAuthoring snapshots on the editor thread. Mesh decoding and graph
// compilation can take seconds, so keep them off the frame loop.
func (ed *Editor) validateAuthoring() error {
	live := liveAdapter{ed: ed}
	_, err := live.withReadyStage(func() (any, error) {
		d := live.document()
		slog.Info("Checking project authoring…")
		go func() {
			r, err := d.ValidateProject(context.Background())
			if err != nil {
				slog.Error("Authoring validation failed", "error", err)
				return
			}
			for i, issue := range append(r.Issues, r.Warnings...) {
				log := slog.Warn
				if i < len(r.Issues) {
					log = slog.Error
				}
				where := issue.Path
				for _, part := range []string{issue.Name, issue.Component, issue.Field} {
					if part != "" {
						where += " / " + part
					}
				}
				log(fmt.Sprintf("%s [%s] %s", where, issue.Code, issue.Message), "asset", issue.Asset, "entity", issue.Entity)
			}
			summary := fmt.Sprintf("Authoring check · %d issues · %d warnings · %d/%d editable materials · %d components · %d stages", len(r.Issues), len(r.Warnings), r.EditableMaterials, r.Materials, r.Components, r.Stages)
			if r.Valid {
				slog.Info(summary)
			} else {
				slog.Error(summary + " · Click for details")
			}
		}()
		return nil, nil
	})
	return err
}
