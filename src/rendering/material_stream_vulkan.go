// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"cmp"
	"fmt"
	"slices"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/textures"
)

// An immutable material keeps a stable identity on the capture thread.
// The render thread exclusively owns the replaceable raster allocation.
type streamedImage struct {
	source     assets.Database
	format     textures.ColorFormat
	raster     *Texture
	pinned     bool
	generation uint64
	lastUsed   uint64
	bytes      uint64
}

func (g *GPUDevice) rasterImage(t *Texture, pin bool) (*Texture, error) {
	s := t.stream
	s.pinned = s.pinned || pin
	if s.raster != nil {
		return s.raster, nil
	}
	d, err := TexturePixelsFromAsset(s.source, t.Key)
	if err != nil {
		return nil, err
	}
	if d.Width != t.Width || d.Height != t.Height || d.InternalFormat != textures.TextureInputTypeRgba8 {
		return nil, fmt.Errorf("immutable image changed")
	}
	d.Format = s.format
	out := &Texture{Key: t.Key, Filter: t.Filter}
	out.Width, out.Height = t.Width, t.Height
	if err := g.SetupTexture(out, &d); err != nil {
		return nil, err
	}
	s.raster = out
	s.lastUsed = g.rasterEpoch
	s.bytes = 0
	s.generation++
	if g.residentImages == nil {
		g.residentImages = make(map[*Texture]*streamedImage)
	}
	g.residentImages[t] = s
	return out, nil
}

// Select a most-recently-used subset of hidden images. A stable tie
// break keeps eviction independent of Go map traversal. A large image
// need not displace every smaller one if it cannot fit.
func rasterEvictions(idle []*Texture, budget uint64) []*Texture {
	slices.SortFunc(idle, func(a, b *Texture) int {
		if c := cmp.Compare(b.stream.lastUsed, a.stream.lastUsed); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Key, b.Key); c != 0 {
			return c
		}
		return cmp.Compare(a.Filter, b.Filter)
	})
	evict := idle[:0]
	for _, t := range idle {
		size := t.stream.bytes
		if size == 0 || size > budget {
			evict = append(evict, t)
			continue
		}
		budget -= size
	}
	return evict
}

func (g *GPUDevice) evictRasterImage(t *Texture, s *streamedImage) {
	id := s.raster.replacePixels(nil).id
	g.LogicalDevice.freeTextureImpl(&id)
	s.raster = nil
	delete(g.residentImages, t)
}

// Call only after the graphics fence. A nil set denotes device teardown.
func (g *GPUDevice) releaseRasterImages(keep map[*Texture]bool) {
	g.rasterEpoch++
	budget := g.rasterReserve.Load()
	var idle []*Texture
	for t, s := range g.residentImages {
		if keep != nil && (keep[t] || s.pinned) {
			s.lastUsed = g.rasterEpoch
			continue
		}
		if keep == nil || budget == 0 {
			g.evictRasterImage(t, s)
			continue
		}
		if s.bytes == 0 {
			s.bytes = uint64(g.LogicalDevice.ImageMemoryRequirements(s.raster.Image).Size)
		}
		idle = append(idle, t)
	}
	for _, t := range rasterEvictions(idle, budget) {
		g.evictRasterImage(t, t.stream)
	}
}
