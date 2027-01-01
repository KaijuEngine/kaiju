package stage_workspace

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/bits"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/engine_entity_data/content_id"
	materialData "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/localization"
)

// Right-click the meshes to fit. Only offer volumes that can be edited.
func (w *StageWorkspace) rvtFitOptions(options []context_menu.ContextMenuOption) []context_menu.ContextMenuOption {
	if w.stageView.Manager() == nil {
		return options
	}
	m := w.stageView.Manager()
	if sel := m.Selection(); len(sel) == 1 && !sel[0].IsLocked() {
		if entries := sel[0].DataBindingsByKey(materialData.RVTVolumeKey()); len(entries) == 1 {
			if asset, ok := entries[0].FieldValueByName("Asset").(content_id.RVT); ok && asset != "" {
				options = append(options, context_menu.ContextMenuOption{
					Label: w.messages().Label("editor.stage.bakeRVT", "Bake RVT low mips") + "…", Call: func() { w.promptRVTBake(string(asset)) },
				})
			}
		}
	}
	var selected []string
	for _, e := range m.Selection() {
		if len(e.DataBindingsByKey(materialData.RVTVolumeKey())) == 0 {
			selected = append(selected, e.StageData.Description.Id)
		}
	}
	if len(selected) == 0 {
		return options
	}
	terrain := ""
	if len(selected) == 1 && strings.HasPrefix(selected[0], "terrain-") {
		terrain, _, _ = strings.Cut(selected[0], "/")
	}
	for _, entity := range m.List() {
		if entity.IsLocked() || len(entity.DataBindingsByKey(materialData.RVTVolumeKey())) == 0 {
			continue
		}
		e := entity.StageData.Description
		add := func(label string, ids []string, root string) {
			options = append(options, context_menu.ContextMenuOption{Label: label, Call: func() {
				if err := w.fitRVT(e.Id, ids, root); err != nil {
					slog.Warn("Fitting RVT volume", "error", err)
				}
			}})
		}
		selectionLabel, terrainLabel := "Fit "+e.Name+" RVT to selection", "Fit "+e.Name+" RVT to terrain"
		if msg := w.messages(); msg.Locale() != "" {
			args := localization.Args{"name": e.Name}
			selectionLabel = msg.Format("editor.stage.rvtSelection", args)
			terrainLabel = msg.Format("editor.stage.rvtTerrain", args)
		}
		add(selectionLabel, selected, "")
		if terrain != "" {
			add(terrainLabel, nil, terrain)
		}
	}
	return options
}

func (w *StageWorkspace) fitRVT(id string, selection []string, terrain string) error {
	history := w.ed.History()
	if history.IsInTransaction() {
		return errors.New("finish the current edit before fitting bounds")
	}
	m, p := w.stageView.Manager(), w.ed.Project()
	doc := authoring.Document{Files: p.FileSystem(), Cache: p.CacheDatabase(), Stage: m.Snapshot()}
	if _, err := doc.FitRVT(id, selection, terrain, 1); err != nil {
		return err
	}
	history.BeginTransaction()
	if err := m.ApplyStage(p, doc.Stage); err != nil {
		history.RollbackTransaction()
		return err
	}
	history.CommitTransaction()
	return nil
}

func (w *StageWorkspace) promptRVTBake(id string) {
	p := w.ed.Project()
	doc := authoring.Document{Files: p.FileSystem(), Cache: p.CacheDatabase()}
	src, err := doc.OpenRVT("", id)
	if err != nil {
		slog.Error("Opening RVT for baking", "error", err)
		return
	}
	limit := min(6, bits.Len(uint(src.Settings.VirtualSide))-1)
	description := w.messages().Format("editor.stage.rvtSaved", localization.Args{"levels": src.BakedLevels, "bytes": src.BakedBytes, "limit": limit})
	if src.BakeIssue != "" {
		description = w.messages().Format("editor.stage.rvtInvalid", localization.Args{"limit": limit})
	}
	w.ed.BlurInterface()
	_, err = input_prompt.Show(w.Host, input_prompt.Config{
		Title: w.messages().Label("editor.stage.bakeRVT", "Bake RVT low mips"), Description: description, Value: strconv.Itoa(min(limit, defaultBakeLevels(src.BakedLevels))),
		ConfirmText: w.messages().Label("editor.save", "Save"), CancelText: w.messages().Label("editor.cancel", "Cancel"), OnCancel: w.ed.FocusInterface,
		OnConfirm: func(value string) {
			w.ed.FocusInterface()
			levels, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || levels < 0 || levels > limit {
				slog.Error("Enter a whole number of RVT levels", "minimum", 0, "maximum", limit)
				return
			}
			if err := w.bakeRVT(src, levels); err != nil {
				slog.Error("Baking RVT low mips", "error", err)
			}
		},
	})
	if err != nil {
		w.ed.FocusInterface()
		slog.Error("Opening RVT bake settings", "error", err)
	}
}

func defaultBakeLevels(saved int) int {
	if saved > 0 {
		return saved
	}
	return 2
}

func (w *StageWorkspace) bakeRVT(src authoring.RVTSource, levels int) error {
	if w.ed.History().IsInTransaction() {
		return errors.New("finish the current edit before baking")
	}
	p := w.ed.Project()
	doc := authoring.Document{Files: p.FileSystem(), Cache: p.CacheDatabase()}
	out, err := doc.BakeRVT(context.Background(), w.Host, src.ID, src.Revision, levels)
	if err != nil {
		return err
	}
	if err = p.PackageDebug(); err != nil {
		return fmt.Errorf("RVT low mips saved, refreshing debug assets: %w", err)
	}
	slog.Info("Saved RVT low mips", "asset", src.Path, "levels", levels, "bytes", out["bakedBytes"])
	return nil
}
