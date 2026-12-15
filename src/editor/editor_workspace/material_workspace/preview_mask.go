// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type maskBinding struct {
	key    string
	filter textures.Filter
}

type maskPageSnapshot struct {
	asset, previous string
	bounds, dirty   image.Rectangle
	pixels          []byte
}

type maskWrite struct {
	maskBinding
	bounds image.Rectangle
	rect   image.Rectangle
	pixels []byte
}

// Only the private Studio copy gets mutable texture keys. The two preview
// slots, Stage, published files and undo history must never share writes.
// Reuse slots by ordinal so opening more documents doesn't grow the cache.
func snapshotMasks(doc *materials.Document, slot int, active map[maskBinding]string, updates []ms.MaskUpdate) map[string]maskPageSnapshot {
	var pages map[string]maskPageSnapshot
	for i, param := range doc.Parameters {
		if !ms.IsPaintTexture(param.ID) || param.Type != materials.Texture2D {
			continue
		}
		encoded, ok := strings.CutPrefix(param.Asset, textures.BakedPNG)
		if !ok {
			continue
		}
		cfg, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)))
		if err != nil || cfg.ColorModel != color.GrayModel || max(cfg.Width, cfg.Height) > ms.MaxMaskDimension {
			continue
		}
		if pages == nil {
			doc.Parameters = slices.Clone(doc.Parameters)
			pages = make(map[string]maskPageSnapshot)
		}
		key := fmt.Sprintf("__editor/materials/mask/%d/%d/%dx%d", slot, len(pages), cfg.Width, cfg.Height)
		doc.Parameters[i].Asset = key
		page := maskPageSnapshot{asset: param.Asset, bounds: image.Rect(0, 0, cfg.Width, cfg.Height)}
		for _, u := range updates {
			if u.ID != param.ID || u.Asset != param.Asset || u.Previous == "" || u.Pixels == nil ||
				u.Pixels.Bounds() != page.bounds || u.Dirty.Empty() || !u.Dirty.In(page.bounds) {
				continue
			}
			// The painter reuses its storage for the next gesture. Copy
			// only changed rows before handing the snapshot to the worker.
			for binding, prior := range active {
				if binding.key != key || prior != u.Previous {
					continue
				}
				page.previous, page.dirty = prior, u.Dirty
				page.pixels = make([]byte, 0, u.Dirty.Dx()*u.Dirty.Dy())
				for y := u.Dirty.Min.Y; y < u.Dirty.Max.Y; y++ {
					x := u.Pixels.PixOffset(u.Dirty.Min.X, y)
					page.pixels = append(page.pixels, u.Pixels.Pix[x:x+u.Dirty.Dx()]...)
				}
				break
			}
		}
		pages[key] = page
	}
	return pages
}

// Runs on the build worker. A skipped preview, undo or newly pinned sample
// may have a different base image. In those cases decode the complete page.
func (r *previewResult) prepareMasks(ctx context.Context, pages map[string]maskPageSnapshot, active map[maskBinding]string) error {
	r.masks = make(map[maskBinding]string)
	if r.data.Program == nil {
		for binding := range active {
			r.masks[binding] = pages[binding.key].asset
		}
	} else {
		for _, t := range r.data.Textures {
			if page, ok := pages[t.Texture]; ok {
				r.masks[maskBinding{t.Texture, t.FilterToVK()}] = page.asset
			}
		}
	}
	for binding, asset := range r.masks {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		page := pages[binding.key]
		if prior := active[binding]; prior == asset {
			continue
		} else if prior != "" && prior == page.previous {
			r.writes = append(r.writes, maskWrite{binding, page.bounds, page.dirty, page.pixels})
			continue
		}
		data, err := rendering.TexturePixelsFromAsset(nil, asset)
		if err != nil {
			return err
		}
		if data.Format != textures.TextureColorFormatLuminance {
			return fmt.Errorf("expected grayscale mask")
		}
		r.writes = append(r.writes, maskWrite{binding, page.bounds, page.bounds, data.Mem})
	}
	return nil
}

// Install new textures before resolving program bindings. Delay writes into
// existing images until the replacement material has been accepted, so a
// failed build cannot change the previous preview's mask.
func (p *studioPreview) stageMasks(writes []maskWrite) (func() error, error) {
	if len(writes) == 0 {
		return func() error { return nil }, nil
	}
	host := p.ed.Host()
	cache := host.TextureCache()
	type patch struct {
		texture *rendering.Texture
		write   maskWrite
	}
	var changes []patch
	for _, w := range writes {
		if t, ok := cache.Find(w.key, w.filter); ok {
			changes = append(changes, patch{t, w})
			continue
		}
		if w.rect != w.bounds {
			return nil, fmt.Errorf("missing base image for mask %s", w.key)
		}
		t, err := rendering.NewMaskTexture(w.key, w.rect.Dx(), w.rect.Dy(), w.filter, w.pixels)
		if err != nil {
			return nil, err
		}
		cache.InsertTextureWithPriority(t, rendering.TextureUploadPriorityHigh)
	}
	return func() error {
		if len(changes) == 0 {
			return nil
		}
		err := fmt.Errorf("mask upload needs a render device")
		host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			for _, change := range changes {
				err = change.texture.WriteMask(device, change.write.rect, change.write.pixels)
				if err != nil {
					return
				}
			}
		})
		return err
	}, nil
}
