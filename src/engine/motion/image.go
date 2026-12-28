package motion

import (
	"errors"
	"fmt"
	"image"
	"image/draw"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type imageStyle struct {
	key string
	uv  matrix.Vec4
}

// Image draws an asset into a top-left anchored rectangle. For generated
// images insert a premultiplied RGBA texture with linear filtering into the
// host texture cache first and use its key. Fill controls the tint.
func (c *Canvas) Image(key string, x, y, w, h matrix.Float) *Shape {
	s := c.newShape(iImage)
	s.x, s.y, s.w, s.h = x, y, w, h
	s.image = imageStyle{key: key, uv: matrix.Vec4{0, 0, 1, 1}}
	return s
}

// UV selects the top-left and bottom-right normalized image coordinates.
// Reversing the endpoints mirrors the image along that axis.
func (s *Shape) UV(u0, v0, u1, v1 matrix.Float) *Shape {
	s.image.uv = matrix.Vec4{u0, v0, u1, v1}
	return s
}

type mediaCache struct {
	db     assets.Database
	fonts  *rendering.FontCache
	pixels map[string]*image.RGBA
	images map[string]*image.RGBA
	quads  []mediaQuad
}

// SetAssets provides the database for CPU drawing and measurement, dropping
// previously decoded images and faces. GPU drawing always uses the host.
func (c *Canvas) SetAssets(db assets.Database) {
	c.media = mediaCache{db: db}
}

func (m *mediaCache) loadPixels(key string, kind int) (*image.RGBA, error) {
	cache := &m.pixels
	if kind == iImage {
		cache = &m.images
	}
	if img := (*cache)[key]; img != nil {
		return img, nil
	}
	if m.db == nil {
		return nil, errors.New("motion: call SetAssets before drawing images or text without a host")
	}
	d, err := rendering.TexturePixelsFromAsset(m.db, key)
	if err != nil {
		return nil, fmt.Errorf("motion: image %q: %w", key, err)
	}
	if d.Width <= 0 || d.Height <= 0 || d.InternalFormat != textures.TextureInputTypeRgba8 ||
		len(d.Mem)/4/d.Width < d.Height {
		return nil, fmt.Errorf("motion: image %q requires valid RGBA8 pixels", key)
	}
	rect := image.Rect(0, 0, d.Width, d.Height)
	img := &image.RGBA{Pix: d.Mem, Stride: d.Width * 4, Rect: rect}
	if kind == iImage && d.InputType != textures.FileFormatRaw {
		// Filter premultiplied colors. The same key can also supply a glyph
		// atlas, whose RGB distances must survive even at zero alpha.
		src := &image.NRGBA{Pix: d.Mem, Stride: d.Width * 4, Rect: rect}
		img = image.NewRGBA(rect)
		draw.Draw(img, rect, src, rect.Min, draw.Src)
	}
	if *cache == nil {
		*cache = make(map[string]*image.RGBA)
	}
	(*cache)[key] = img
	return img, nil
}

func mediaCorners(r matrix.Vec4) [4]matrix.Vec2 {
	return [4]matrix.Vec2{{r[0], r[1]}, {r[2], r[1]}, {r[2], r[3]}, {r[0], r[3]}}
}

// The returned quads are borrowed until the next layout.
func (m *mediaCache) layout(h *engine.Host, s *Shape) ([]mediaQuad, error) {
	clear(m.quads)
	m.quads = m.quads[:0]
	if s.kind == iText {
		return m.layoutText(h, s)
	}
	if s.w <= 0 || s.h <= 0 {
		return nil, nil
	}
	q := mediaQuad{
		pos: mediaCorners(matrix.Vec4{s.x, s.y, s.x + s.w, s.y + s.h}),
		uv:  mediaCorners(s.image.uv), opacity: 1,
	}
	var err error
	if h == nil {
		q.pixels, err = m.loadPixels(s.image.key, iImage)
	} else {
		q.tex, err = h.TextureCache().Texture(s.image.key, textures.TextureFilterLinear)
		if err != nil {
			return nil, fmt.Errorf("motion: image %q: %w", s.image.key, err)
		}
		if q.tex == nil || q.tex.Width <= 0 || q.tex.Height <= 0 {
			return nil, fmt.Errorf("motion: image %q has no pixels", s.image.key)
		}
		if q.tex.UsesRawPixels() {
			q.half[0] = 1 // motion.frag expects premultiplied generated images.
		}
	}
	if err != nil {
		return nil, err
	}
	m.quads = append(m.quads, q)
	return m.quads, nil
}
