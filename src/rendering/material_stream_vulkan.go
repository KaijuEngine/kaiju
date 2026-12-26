// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"fmt"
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
	s.generation++
	if g.residentImages == nil {
		g.residentImages = make(map[*Texture]*streamedImage)
	}
	g.residentImages[t] = s
	return out, nil
}

// Call only after the graphics fence. A nil set denotes device teardown.
func (g *GPUDevice) releaseRasterImages(keep map[*Texture]bool) {
	for t, s := range g.residentImages {
		if keep != nil && (keep[t] || s.pinned) {
			continue
		}
		id := s.raster.replacePixels(nil).id
		g.LogicalDevice.freeTextureImpl(&id)
		s.raster = nil
		delete(g.residentImages, t)
	}
}
