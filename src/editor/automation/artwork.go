package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/visual2d"
)

func removedSpriteChoice(old, next visual2d.SpriteDocument) bool {
	layers, variations := map[string]bool{}, map[string]bool{}
	for _, l := range next.Layers {
		layers[l.ID] = true
	}
	for _, v := range next.Variations {
		variations[v.ID] = true
	}
	return slices.ContainsFunc(old.Layers, func(l visual2d.SpriteLayer) bool { return !layers[l.ID] }) || slices.ContainsFunc(old.Variations, func(v visual2d.Variation) bool { return !variations[v.ID] })
}

func artworkOperation(b *batch, name string, a Args) (any, error) {
	var opts authoring.ArtworkRequest
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&opts); err != nil {
		return nil, err
	}
	if name == "sprite.apply_import" {
		if opts.Revision == "" {
			return nil, errors.New("supply revision from sprite.preview_import")
		}
		if err := b.independent(); err != nil {
			return nil, err
		}
	}
	preview, err := authoring.PreviewArtwork(b.doc.Files, b.doc.Cache, opts)
	if err != nil {
		return nil, err
	}
	if name == "sprite.preview_import" {
		return preview, nil
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if guard, ok := b.a.(interface{ CheckSpriteWrite(string) error }); ok {
			if err := guard.CheckSpriteWrite(opts.Path); err != nil {
				return nil, err
			}
		}
		model, err := preview.ApplyTo(d.Files, d.Cache)
		if err != nil {
			return nil, err
		}
		doc := model.Document()
		return Args{"id": doc.ContentID, "path": model.Path(), "document": doc, "kind": "Sprite", "ids": preview.Added, "updated": !slices.Contains(preview.Added, doc.ContentID), "revision": model.Revision(), "warnings": preview.Warnings}, nil
	}
	return true, nil
}
