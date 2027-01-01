package editor

import (
	"context"
	"fmt"
	"log/slog"

	"kaijuengine.com/localization"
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
		m := ed.dialogMessages()
		slog.Info("Checking project authoring…")
		go func() {
			r, err := d.ValidateProjectForDisplay(context.Background(), m)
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
			summary := m.FormatLabel("editor.validation.summary", "Authoring check · {issues} issues · {warnings} warnings · {editable}/{total} editable materials · {components} components · {stages} stages", localization.Args{
				"issues": len(r.Issues), "warnings": len(r.Warnings), "editable": r.EditableMaterials, "total": r.Materials, "components": r.Components, "stages": r.Stages,
			})
			if r.Valid {
				slog.Info(summary)
			} else {
				slog.Error(summary + " · " + m.Label("editor.validation.details", "Click for details"))
			}
		}()
		return nil, nil
	})
	return err
}
