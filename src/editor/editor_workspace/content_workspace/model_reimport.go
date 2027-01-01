package content_workspace

import (
	"cmp"
	"context"
	"fmt"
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
		Description: "Enter the project-relative GLB or glTF export. Review changes before replacing " + cc.Path + ".",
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
	w.showModelReview(confirm_prompt.Config{Title: w.Host.Messages.Label("editor.content.blenderReimport", "Blender reimport"), Description: err.Error()})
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
	description := modelReviewText(plan, diff, names)
	prompt := confirm_prompt.Config{Title: "Reimport " + cc.Config.Name, Description: description}
	if len(diff.Removed) > 0 {
		old := diff.Removed[0]
		prompt.ConfirmText = w.Host.Messages.Label("editor.content.mapMissingPart", "Map missing part")
		prompt.OnConfirm = func() {
			_, err := input_prompt.Show(w.Host, input_prompt.Config{
				Title:       "Keep part " + old,
				Description: "Choose the incoming key that replaces " + old + ". Available keys — " + strings.Join(diff.Incoming, ", "),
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
				w.modelError(fmt.Errorf("Export or Content changed. Please review again."))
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
				w.modelError(fmt.Errorf("model saved, updating debug assets: %w", err))
			}
		}
	}
	w.showModelReview(prompt)
}

func modelReviewText(p *db.ProjectImport, d db.ModelDiff, names []string) string {
	text := fmt.Sprintf("%s > %s\n%d current Stage instances. Poses, materials and components stay unchanged.", p.Source, p.Path, len(names))
	if d.SourceChanged {
		text += "\nModel bytes changed."
	}
	for _, row := range []struct {
		name string
		keys []string
	}{{"Affected", names}, {"Added", d.Added}, {"Renamed", d.Renamed}, {"New source pose", d.Moved}, {"Removed", d.Removed}} {
		if len(row.keys) > 0 {
			text += "\n" + row.name + " — " + strings.Join(row.keys, ", ")
		}
	}
	if len(d.Removed) > 0 {
		text += "\nRestore the missing objects or map their new keys before reimport."
	} else {
		text += "\nThis replaces the Content model outside Stage undo."
	}
	return text
}
