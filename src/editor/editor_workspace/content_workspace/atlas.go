package content_workspace

import (
	"errors"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
)

func (w *ContentWorkspace) atlasError(err error) {
	w.showModelReview(confirm_prompt.Config{Title: "Sprite atlas", Description: err.Error()})
}

func (w *ContentWorkspace) atlasPrompt(description, value string, next func(string)) {
	w.UiMan.DisableUpdate()
	_, err := input_prompt.Show(w.Host, input_prompt.Config{
		Title: "Sprite atlas", Description: description, Value: value, ConfirmText: "Next", CancelText: "Cancel",
		OnCancel: w.UiMan.EnableUpdate, OnConfirm: func(text string) { w.UiMan.EnableUpdate(); next(strings.TrimSpace(text)) },
	})
	if err != nil {
		w.UiMan.EnableUpdate()
		slog.Error("opening atlas prompt", "error", err)
	}
}

func (w *ContentWorkspace) createAtlas(entry *document.Element, cc db.CachedContent) {
	items := []*document.Element{entry}
	if slices.Contains(w.selectedContent, entry) {
		items = w.selectedContent
	}
	var inputs []string
	for _, item := range items {
		t := w.assetTarget(item)
		asset, err := w.cache.Read(t.Asset)
		if err != nil || asset.Config.Type != "Sprite" {
			w.atlasError(errors.New("select only sprites or sprite regions"))
			return
		}
		ref := t.Asset
		if t.Region != "" {
			ref += "#" + t.Region
		}
		inputs = append(inputs, ref)
	}
	name := strings.TrimSuffix(cc.Path, path.Ext(cc.Path)) + "-packed.atlas"
	w.atlasPrompt("Enter a new Content path or choose an existing atlas to add these regions.", name, func(name string) {
		req := authoring.AtlasRequest{Path: name, Inputs: inputs}
		if w.pfs.FileExists(name) {
			d, err := w.atlasDefinition(name)
			if err != nil {
				w.atlasError(err)
				return
			}
			refs := make([]string, 0, len(d.Inputs))
			for _, in := range d.Inputs {
				refs = append(refs, in.ContentID+"#"+in.ID)
			}
			req.Inputs = append(refs, inputs...)
			w.atlasSettings(req, d)
			return
		}
		w.atlasSettings(req, db.AtlasDocument{PageSize: 1024, Padding: 1, Extrusion: 1})
	})
}

func (w *ContentWorkspace) atlasDefinition(name string) (db.AtlasDocument, error) {
	if err := db.ValidateSourcePath(w.pfs, name); err != nil {
		return db.AtlasDocument{}, err
	}
	cc, err := w.cache.Resolve(name)
	if err != nil || cc.Config.Type != "Atlas" || cc.Path != name {
		return db.AtlasDocument{}, errors.New("expected a Content atlas")
	}
	raw, err := w.pfs.ReadFile(name)
	if err != nil {
		return db.AtlasDocument{}, err
	}
	return db.DecodeAtlas(raw, cc.Id())
}

func (w *ContentWorkspace) editAtlas(cc db.CachedContent) {
	d, err := w.atlasDefinition(cc.Path)
	if err != nil {
		w.atlasError(err)
		return
	}
	w.atlasSettings(authoring.AtlasRequest{Path: cc.Path}, d)
}

func (w *ContentWorkspace) atlasSettings(req authoring.AtlasRequest, d db.AtlasDocument) {
	value := fmt.Sprintf("%d %d %d", d.PageSize, d.Padding, d.Extrusion)
	w.atlasPrompt("Page size, transparent padding and edge extrusion in pixels, separated by spaces.", value, func(text string) {
		fields := strings.Fields(text)
		if len(fields) != 3 {
			w.atlasError(errors.New("expected three integers, e.g. 1024 1 1"))
			return
		}
		for i, dst := range []**int{&req.PageSize, &req.Padding, &req.Extrusion} {
			n, err := strconv.Atoi(fields[i])
			if err != nil {
				w.atlasError(err)
				return
			}
			*dst = &n
		}
		p, err := authoring.PreviewAtlas(w.pfs, w.cache, req)
		if err != nil {
			w.atlasError(err)
			return
		}
		def := p.Definition
		desc := fmt.Sprintf("%s\n%d regions on one %d × %d page. %d unchanged, %d moved.\n%s", req.Path, len(def.Inputs), def.PageSize, def.PageSize, p.Reused, p.Moved, p.SpritePath)
		w.showModelReview(confirm_prompt.Config{Title: "Review sprite atlas", Description: desc, ConfirmText: "Pack", CancelText: "Cancel", OnConfirm: func() {
			w.UiMan.EnableUpdate()
			studio, _ := w.editor.Workspace("sprite")
			if guard, ok := studio.(interface{ EditingSprite(string) bool }); ok && guard.EditingSprite(p.SpritePath) {
				w.atlasError(errors.New("finish unsaved edits in Sprite Studio first"))
				return
			}
			if err := p.ApplyTo(w.pfs, w.cache); err != nil {
				w.atlasError(err)
				return
			}
			events := w.editor.Events()
			if len(p.Added) > 0 {
				events.OnContentAdded.Execute(p.Added)
			} else if p.Changed {
				editor_workspace.RefreshAtlas(w.editor, def.Texture)
				events.OnContentChangesSaved.Execute(def.Sprite)
				events.OnContentChangesSaved.Execute(def.ContentID)
				events.OnContentRefreshed.Execute([]string{def.Sprite, def.ContentID})
			}
			if err := w.editor.Project().PackageDebug(); err != nil {
				w.atlasError(err)
				return
			}
			editor_workspace.VisitAsset(w.editor, editor_workspace.AssetTarget{Asset: def.Sprite})
		}})
	})
}
