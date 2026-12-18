package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func spriteOperation(b *batch, name string, a Args) (any, error) {
	if b.doc.Files == nil || b.doc.Cache == nil {
		return nil, errors.New("sprites require an open project")
	}
	var opts struct {
		ID, Texture, Path, Revision, Duplicate, Prefix string
		Start                                          int
		Slice                                          *authoring.SliceOptions
		Regions                                        []visual2d.Region
		Layers                                         []visual2d.SpriteLayer
		Variations                                     []visual2d.Variation
		PixelsPerUnit                                  *matrix.Float
		ConfirmRemoved                                 bool
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&opts); err != nil {
		return nil, err
	}
	creating := opts.ID == ""
	var e *authoring.SpriteEditor
	if creating {
		if name == "sprite.open" || opts.Texture == "" || opts.Path == "" {
			return nil, errors.New("provide a sprite id or create with texture and path")
		}
		e, err = authoring.NewSprite(b.doc.Files, b.doc.Cache, opts.Texture, opts.Path)
	} else {
		if opts.Texture != "" || opts.Path != "" {
			return nil, errors.New("cannot replace texture or path when editing a sprite")
		}
		e, err = authoring.OpenSprite(b.doc.Files, b.doc.Cache, opts.ID)
	}
	if err != nil {
		return nil, err
	}
	doc := e.Document()
	result := Args{"id": doc.ContentID, "path": e.Path(), "document": doc, "revision": e.Revision(), "size": e.Size()}
	if name == "sprite.open" {
		return result, nil
	}
	if opts.Slice != nil && opts.Regions != nil {
		return nil, errors.New("supply slice or regions separately")
	}
	if name == "sprite.preview" {
		if opts.Slice == nil {
			return nil, errors.New("preview requires slice options")
		}
		p, err := e.Preview(*opts.Slice)
		if err != nil {
			return nil, err
		}
		result["preview"] = p
		return result, nil
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	if !creating && opts.Revision != e.Revision() {
		return nil, errors.New("provide the current revision from sprite.open")
	}
	if opts.Slice != nil {
		p, err := e.Preview(*opts.Slice)
		if err != nil {
			return nil, err
		}
		if err := e.Apply(p); err != nil {
			return nil, err
		}
	}
	next := e.Document()
	if opts.Regions != nil {
		next.Regions = opts.Regions
	}
	if opts.Layers != nil {
		next.Layers = opts.Layers
	}
	if opts.Variations != nil {
		next.Variations = opts.Variations
	}
	if opts.PixelsPerUnit != nil {
		next.PixelsPerUnit = *opts.PixelsPerUnit
	}
	if !creating && !opts.ConfirmRemoved {
		if removedSpriteChoice(doc, next) {
			return nil, errors.New("review removed layers and variations and set confirmRemoved=true to continue")
		}
		ids := make(map[string]bool, len(next.Regions))
		for _, r := range next.Regions {
			ids[r.ID] = true
		}
		for _, r := range doc.Regions {
			if !ids[r.ID] {
				return nil, errors.New("review removed regions and set confirmRemoved=true to continue")
			}
		}
	}
	if err := e.Edit(next); err != nil {
		return nil, err
	}
	if opts.Duplicate != "" {
		id, err := e.Duplicate(opts.Duplicate)
		if err != nil {
			return nil, err
		}
		result["duplicate"] = id
	}
	if opts.Prefix != "" {
		if err := e.Rename(opts.Prefix, opts.Start); err != nil {
			return nil, err
		}
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if guard, ok := b.a.(interface{ CheckSpriteWrite(string) error }); ok {
			if err := guard.CheckSpriteWrite(e.Path()); err != nil {
				return nil, err
			}
		}
		if err := e.SaveTo(d.Files, d.Cache); err != nil {
			return nil, err
		}
		result["kind"] = "Sprite"
		result["document"] = e.Document()
		result["revision"] = e.Revision()
		if creating {
			result["ids"] = []string{doc.ContentID}
		} else {
			result["updated"] = true
		}
		return result, nil
	}
	return true, nil
}
