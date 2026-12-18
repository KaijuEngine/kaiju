package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"kaijuengine.com/editor/authoring"
)

func atlasOperation(b *batch, name string, args Args) (any, error) {
	var req authoring.AtlasRequest
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return nil, err
	}
	if name == "atlas.pack" {
		if req.Revision == "" {
			return nil, errors.New("supply revision from atlas.preview")
		}
		if err := b.independent(); err != nil {
			return nil, err
		}
	}
	preview, err := authoring.PreviewAtlas(b.doc.Files, b.doc.Cache, req)
	if err != nil {
		return nil, err
	}
	if name == "atlas.preview" {
		return preview, nil
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if guard, ok := b.a.(interface{ CheckSpriteWrite(string) error }); ok {
			if err := guard.CheckSpriteWrite(preview.SpritePath); err != nil {
				return nil, err
			}
		}
		if err := preview.ApplyTo(d.Files, d.Cache); err != nil {
			return nil, err
		}
		def := preview.Definition
		result := Args{"id": def.Sprite, "kind": "Sprite", "path": preview.SpritePath, "atlas": def.ContentID, "texture": def.Texture, "ids": preview.Added}
		if len(preview.Added) == 0 && preview.Changed {
			result["updated"] = true
			result["atlasTexture"] = def.Texture
		}
		return result, nil
	}
	return true, nil
}
