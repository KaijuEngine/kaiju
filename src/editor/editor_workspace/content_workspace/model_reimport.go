package content_workspace

import (
	"cmp"
	"context"
	"fmt"

	"kaijuengine.com/localization"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func (w *ContentWorkspace) chooseModelExport(cc db.CachedContent) {
	w.UiMan.DisableUpdate()
	_, err := input_prompt.Show(w.Host, input_prompt.Config{
		Title:       w.Host.Messages.Label("editor.content.reviewBlenderReimportPrompt", "Review Blender reimport"),
		Description: w.Host.Messages.FormatLabel("editor.content.model.export", "Enter the project-relative GLB or glTF export. Review changes before replacing {path}.", localization.Args{"path": cc.Path}),
		Value:       cmp.Or(cc.Config.Mesh.ReimportSource, cc.Path), ConfirmText: w.Host.Messages.Label("editor.content.review", "Review"), CancelText: w.Host.Messages.Label("editor.cancel", "Cancel"),
		OnConfirm: func(source string) {
			w.UiMan.EnableUpdate()
			w.reviewExport(cc.Id(), db.ModelOptions{Source: strings.TrimSpace(source)})
		},
		OnCancel: w.UiMan.EnableUpdate,
	})
	if err != nil {
		w.UiMan.EnableUpdate()
		slog.Error("opening reimport", "error", err)
	}
}

func (w *ContentWorkspace) showModelReview(config confirm_prompt.Config) {
	w.UiMan.DisableUpdate()
	config.CancelText = cmp.Or(config.CancelText, w.Host.Messages.Label("editor.close", "Close"))
	config.OnCancel = w.UiMan.EnableUpdate
	_, err := confirm_prompt.Show(w.Host, config)
	if err != nil {
		w.UiMan.EnableUpdate()
		slog.Error("showing reimport", "error", err)
	}
}
func (w *ContentWorkspace) modelError(err error) {
	slog.Error("Blender reimport", "error", err)
	w.modelAlert(modelDiagnostic(w.Host.Messages, err))
}

func (w *ContentWorkspace) modelAlert(text string) {
	w.showModelReview(confirm_prompt.Config{Title: w.Host.Messages.Label("editor.content.blenderReimport", "Blender reimport"), Description: text})
}

func (w *ContentWorkspace) reviewExport(id string, opt db.ModelOptions) {
	cc, err := w.cache.Read(id)
	if err != nil {
		w.modelError(err)
		return
	}
	plan, diff, err := db.PlanModelReimport(w.pfs, cc, opt)
	if err != nil {
		w.modelError(err)
		return
	}
	revision := plan.Revision
	var names []string
	for _, e := range w.editor.StageView().Manager().Entities() {
		if !e.IsDeleted() && kaiju_mesh.ParseMeshRef(e.StageData.Description.Mesh).Asset == id {
			names = append(names, e.Name())
		}
	}
	description := modelReviewText(w.Host.Messages, plan, diff, names)
	prompt := confirm_prompt.Config{Title: w.Host.Messages.FormatLabel("editor.content.model.title", "Reimport {name}", localization.Args{"name": cc.Config.Name}), Description: description}
	if len(diff.Removed) > 0 {
		old := diff.Removed[0]
		prompt.ConfirmText = w.Host.Messages.Label("editor.content.mapMissingPart", "Map missing part")
		prompt.OnConfirm = func() {
			_, err := input_prompt.Show(w.Host, input_prompt.Config{
				Title:       w.Host.Messages.FormatLabel("editor.content.model.keep", "Keep part {name}", localization.Args{"name": old}),
				Description: w.Host.Messages.FormatLabel("editor.content.model.remap", "Choose the incoming key that replaces {name}. Available keys — {keys}", localization.Args{"name": old, "keys": strings.Join(diff.Incoming, ", ")}),
				ConfirmText: w.Host.Messages.Label("editor.content.review", "Review"), CancelText: w.Host.Messages.Label("editor.cancel", "Cancel"), OnCancel: w.UiMan.EnableUpdate,
				OnConfirm: func(key string) {
					w.UiMan.EnableUpdate()
					if opt.Remap == nil {
						opt.Remap = map[string]string{}
					}
					opt.Remap[strings.TrimSpace(key)] = old
					w.reviewExport(id, opt)
				},
			})
			if err != nil {
				w.UiMan.EnableUpdate()
				w.modelError(err)
			}
		}
	}
	if len(diff.Removed) == 0 {
		prompt.CancelText = w.Host.Messages.Label("editor.cancel", "Cancel")
		prompt.ConfirmText = w.Host.Messages.Label("editor.content.reimport", "Reimport")
		prompt.OnConfirm = func() {
			w.UiMan.EnableUpdate()
			current, err := w.cache.Read(id)
			if err != nil {
				w.modelError(err)
				return
			}
			checked, _, err := db.PlanModelReimport(w.pfs, current, opt)
			if err != nil {
				w.modelError(err)
				return
			}
			if checked.Revision != revision {
				w.modelAlert(w.Host.Messages.Label("editor.content.model.refresh", "Export or Content changed. Please review again."))
				return
			}
			entries, err := checked.Commit(context.Background(), w.cache)
			if err != nil {
				w.modelError(err)
				return
			}
			ids := make([]string, len(entries))
			for i, e := range entries {
				ids[i] = e.Id()
			}
			events := w.editor.Events()
			events.OnContentAdded.Execute(ids)
			events.OnContentRefreshed.Execute([]string{id})
			events.OnContentChangesSaved.Execute(id)
			editor_workspace.RefreshParticleMeshes(w.Host, entries[0])
			if err := w.editor.Project().PackageDebug(); err != nil {
				slog.Error("model saved, updating debug assets", "error", err)
				w.modelAlert(w.Host.Messages.Label("editor.content.model.saved", "Model saved. Could not update debug assets. See the editor log."))
			}
		}
	}
	w.showModelReview(prompt)
}

func modelReviewText(messages *localization.Messages, p *db.ProjectImport, d db.ModelDiff, names []string) string {
	instances := fmt.Sprintf("%d current Stage instances. Poses, materials and components stay unchanged.", len(names))
	if messages.Locale() != "" {
		instances = messages.Plural("editor.content.model.instances", len(names), nil)
	}
	lines := []string{p.Source + " > " + p.Path, instances}
	if d.SourceChanged {
		lines = append(lines, messages.Label("editor.content.model.bytes", "Model bytes changed."))
	}
	for _, row := range []struct {
		name string
		keys []string
	}{
		{messages.Label("editor.content.model.affected", "Affected"), names},
		{messages.Label("editor.content.model.added", "Added"), d.Added},
		{messages.Label("editor.content.model.renamed", "Renamed"), d.Renamed},
		{messages.Label("editor.content.model.moved", "New source pose"), d.Moved},
		{messages.Label("editor.content.model.removed", "Removed"), d.Removed},
	} {
		if len(row.keys) > 0 {
			lines = append(lines, row.name+" — "+strings.Join(row.keys, ", "))
		}
	}
	if len(d.Removed) > 0 {
		lines = append(lines, messages.Label("editor.content.model.missing", "Restore the missing objects or map their new keys before reimport."))
	} else {
		lines = append(lines, messages.Label("editor.content.model.replace", "This replaces the Content model outside Stage undo."))
	}
	return strings.Join(lines, "\n")
}

func modelDiagnostic(messages *localization.Messages, err error) string {
	detail := err.Error()
	switch detail {
	case "select an imported GLB or glTF model", "expected an imported GLB or glTF model":
		return messages.Label("editor.content.model.select", "Select an imported GLB or glTF model.")
	case "model identity changed, refresh Content", "model identity changed during conversion":
		return messages.Label("editor.content.model.identity", "The model identity changed. Refresh Content and try again.")
	case "unknown incoming remap key":
		return messages.Label("editor.content.model.unknown", "Choose a key from the incoming model.")
	case "keep the original model first for unqualified mesh references":
		return messages.Label("editor.content.model.original", "Keep the original model first for unqualified mesh references.")
	case "reimport would remove submeshes, remap renamed keys or restore the missing objects":
		return messages.Label("editor.content.model.missing", "Restore the missing objects or map their new keys before reimport.")
	}
	if target, ok := strings.CutPrefix(detail, "invalid or duplicate remap target "); ok {
		return messages.FormatLabel("editor.content.model.invalidTarget", "Invalid or duplicate target {key}. Choose a unique key.", localization.Args{"key": target})
	}
	if target, ok := strings.CutPrefix(detail, "ambiguous remap for "); ok {
		return messages.FormatLabel("editor.content.model.ambiguous", "Ambiguous mapping for {key}. Use unique Blender object names.", localization.Args{"key": strings.TrimSuffix(target, ", use unique Blender object names")})
	}
	return messages.Label("editor.content.model.fail", "Could not reimport the model. Check the source export and the editor log.")
}
