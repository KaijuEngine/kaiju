package automation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	ms "kaijuengine.com/editor/authoring/materialstudio"
)

func materialSave(b *batch, _ string, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	for key := range a {
		if key != "path" && key != "revision" {
			return nil, fmt.Errorf("unexpected material.save option %q", key)
		}
	}
	draft := b.material
	if draft.State.Doc.Version == 0 {
		return nil, errors.New("create, open or read the current material before saving")
	}
	revision := ms.Revision(draft.State)
	if err := materialRevision(a, draft); err != nil {
		return nil, err
	}
	file, id, base := draft.Path, draft.ID, draft.BaseRevision
	if v, ok := a["path"]; ok {
		file, _ = v.(string)
		id, base = "", ""
	}
	if err := b.doc.CheckStudioPath(file); err != nil {
		return nil, err
	}
	if id != "" && base == "" {
		return nil, errors.New("missing material baseline, reopen the asset or save a copy")
	}
	if id != "" && draft.State.IsAlternative() {
		current, _, _, err := b.doc.OpenStudio(id)
		if err != nil {
			return nil, err
		}
		if !current.IsAlternative() {
			return nil, errors.New("use material.publish to create a separate quality alternative")
		}
	}
	if id == "" && b.doc.Files.FileExists(file) {
		return nil, errors.New("material already exists, use material.open before editing it")
	}
	b.publish = func() (any, error) {
		if !b.p.Save {
			return nil, errors.New("save permission required")
		}
		if err := b.checkMaterialCommit(draft); err != nil {
			return nil, err
		}
		target := id
		if target == "" {
			target = uuid.NewV7().String()
		}
		raw, err := cookStudioAsset(b.ctx, b.doc, draft.State, target)
		if err != nil {
			return nil, err
		}
		write := func(ctx context.Context, d *Document) (Args, error) {
			if d.Files != b.doc.Files {
				return nil, errors.New("material project changed during build")
			}
			if err := d.WriteStudio(ctx, file, target, base, raw); err != nil {
				return nil, err
			}
			result := Args{"id": target, "path": file, "revision": revision}
			if id == "" {
				result["ids"] = []string{target}
			} else {
				result["updated"] = true
			}
			return result, nil
		}
		var result Args
		if live, ok := b.a.(interface {
			SaveMaterial(context.Context, *Document, ms.State, string, string, ContentWrite) (Args, error)
		}); ok {
			result, err = live.SaveMaterial(b.ctx, b.base, draft.State, id, draft.EditorRevision, write)
		} else {
			result, err = b.a.WriteContent(b.ctx, b.base, write)
			if err == nil && draft.fromCurrent {
				b.studio.preview = materialDraft{ID: target, Path: file, BaseRevision: revision, State: draft.State, origin: draft.State}
			}
		}
		if err == nil && draft.fromCurrent && draft.ID != target && len(b.studio.locks[draft.ID]) > 0 {
			b.studio.locks[target] = slices.Clone(b.studio.locks[draft.ID])
			if draft.ID == "" {
				delete(b.studio.locks, "")
			}
		}
		return result, err
	}
	return Args{"path": file, "revision": revision, "new": id == ""}, nil
}
