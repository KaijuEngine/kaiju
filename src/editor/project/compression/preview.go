// Copyright (c) 2015-present Brent Farris. MIT License.

package compression

import (
	"context"
	"errors"
	"image"
	"slices"

	"golang.org/x/image/draw"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/textures"
)

// Preview contains references and settings only. The isolated renderer
// resolves them against its own rooted project and disposable cache.
type Preview struct {
	ID      string   `json:"id"`
	Target  string   `json:"target"`
	Changes []Change `json:"changes,omitempty"`
	Format  string   `json:"format,omitempty"`
}

func (p Preview) Candidate(ctx context.Context, root *pfs.FileSystem, cache *db.Cache) (Report, []byte, []byte, error) {
	var r Report
	if !slices.Contains(Targets, p.Target) {
		return r, nil, nil, errors.New("unsupported texture target")
	}
	a, err := cache.Read(p.ID)
	if err != nil || !a.IsTexture() || a.Missing {
		return r, nil, nil, errors.New("select a texture ID")
	}
	policy, err := Load(root)
	if err != nil {
		return r, nil, nil, err
	}
	assets := cache.List()
	policy, err = policy.With(p.Changes, assets)
	if err != nil {
		return r, nil, nil, err
	}
	raw, err := root.ReadFile(a.ContentPath())
	if err != nil {
		return r, nil, nil, err
	}
	r = Inspect(a, policy, p.Target, Uses(root, assets)[a.Id()], raw)
	_, sdkErr := root.ReadEngineFile("rendering/textures/blocks.go")
	r, result, err := Cached(ctx, root, r, raw, sdkErr == nil)
	if err == nil && r.Encoding == "portable" && p.Format != "" {
		c, e := textures.ParseBlocks(result)
		if e != nil {
			return r, nil, nil, e
		}
		switch p.Format {
		case "bc7":
			result = c.Encode(textures.BC7)
		case "astc":
			result = c.Encode(textures.ASTC)
		default:
			return r, nil, nil, errors.New("expected bc7 or astc")
		}
	}
	return r, raw, result, err
}

func Raster(raw []byte, mip int) (*image.NRGBA, error) {
	d, err := textures.ReadImage(raw, textures.InferFileFormat("", raw))
	if err != nil {
		return nil, err
	}
	if mip < 0 || mip > 14 {
		return nil, errors.New("invalid mip")
	}
	if mip > 0 && d.BaseOnly {
		return nil, errors.New("candidate contains only the base level")
	}
	if mip > 0 && d.Blocks != nil {
		d.Mem = d.Blocks.Pixels(mip)
		d.Width = max(1, d.Width>>mip)
		d.Height = max(1, d.Height>>mip)
	}
	if d.Width < 1 || d.Height < 1 || len(d.Mem) != d.Width*d.Height*4 || d.InternalFormat != textures.TextureInputTypeRgba8 {
		return nil, errors.New("preview needs RGBA8 pixels at the selected level")
	}
	img := &image.NRGBA{Pix: d.Mem, Stride: d.Width * 4, Rect: image.Rect(0, 0, d.Width, d.Height)}
	if mip != 0 && d.Blocks == nil {
		img = resample(img, max(1, d.Width>>mip), max(1, d.Height>>mip), "color")
	}
	return img, nil
}

// Composite works on texture previews and on two matched scene captures.
func Composite(a, b image.Image, width, height, split int, view string) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.BiLinear.Scale(out, out.Bounds(), a, a.Bounds(), draw.Src, nil)
	if view == "original" {
		return out
	}
	other := image.NewNRGBA(out.Bounds())
	draw.BiLinear.Scale(other, out.Bounds(), b, b.Bounds(), draw.Src, nil)
	if view == "candidate" {
		return other
	}
	if view == "difference" {
		for i := range out.Pix {
			v := int(out.Pix[i]) - int(other.Pix[i])
			out.Pix[i] = byte(min(255, 8*max(v, -v)))
			if i%4 == 3 {
				out.Pix[i] = 255
			}
		}
	} else {
		x := min(100, max(0, split)) * width / 100
		draw.Draw(out, image.Rect(x, 0, width, height), other, image.Pt(x, 0), draw.Src)
	}
	return out
}
