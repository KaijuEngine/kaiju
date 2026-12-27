package automation

import (
	"context"
	"encoding/json"
	"errors"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/matrix"
)

func rvtCall(b *batch, name string, a Args) (any, error) {
	switch name {
	case "rvt.bake":
		if err := b.independent(); err != nil {
			return nil, err
		}
		var opts struct {
			ID, Revision string
			Levels       *int
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if opts.ID == "" || opts.Revision == "" || opts.Levels == nil || *opts.Levels < 0 || *opts.Levels > 6 {
			return nil, errors.New("provide RVT id, revision and an explicit level count from 0 to 6")
		}
		live, ok := b.a.(interface {
			BakeRVT(context.Context, *authoring.Document, string, string, int) (Args, error)
		})
		if !ok {
			return nil, errors.New("baking low mips requires the live editor")
		}
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			return live.BakeRVT(ctx, d, opts.ID, opts.Revision, *opts.Levels)
		}
		return true, nil
	case "rvt.open":
		var opts struct{ Path, ID string }
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		src, err := b.doc.OpenRVT(opts.Path, opts.ID)
		if err != nil {
			return nil, err
		}
		data, err := json.Marshal(src)
		if err != nil {
			return nil, err
		}
		var out Args
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		// These settings are omitted from legacy and default JSON. Always
		// expose their actual values to scripting and inspector clients.
		settings := out["settings"].(map[string]any)
		settings["writerMode"] = src.Settings.EffectiveWriterMode()
		settings["adaptive"] = src.Settings.Adaptive
		settings["compression"] = src.Settings.Compression
		return out, nil
	case "rvt.save":
		if err := b.independent(); err != nil {
			return nil, err
		}
		var src authoring.RVTSource
		if err := materialDecode(a, &src); err != nil {
			return nil, err
		}
		src.Settings.AlignBorder()
		if err := src.Settings.Validate(); err != nil {
			return nil, err
		}
		b.write = func(ctx context.Context, d *Document) (Args, error) { return d.SaveRVT(ctx, src) }
		return true, nil
	default:
		var opts struct {
			ID, Terrain string
			Selection   []string
			Padding     matrix.Float
		}
		opts.Padding = 1
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		return b.doc.FitRVT(opts.ID, opts.Selection, opts.Terrain, opts.Padding)
	}
}
