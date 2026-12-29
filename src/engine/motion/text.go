package motion

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type textStyle struct {
	value          string
	face           rendering.FontFace
	size, tracking matrix.Float
	align          string
	each           func(*Glyph)
}

// Text anchors the center of a block at (0,0). Use At to position it.
// A newline starts a new line at the font's native line height.
func (c *Canvas) Text(text string, size matrix.Float) *Shape {
	s := c.newShape(iText)
	s.text = textStyle{value: text, face: rendering.FontRegular, size: size, align: "center"}
	return s
}

// Font selects a Kaiju font face, for example "JetBrainsMono-Regular".
func (s *Shape) Font(name string) *Shape {
	s.text.face = rendering.FontFace(name)
	return s
}

// Bold selects the bold variant of the current family.
func (s *Shape) Bold() *Shape {
	s.text.face = s.text.face.AsBold()
	return s
}

// Align sets horizontal alignment around the anchor to left, center, or right.
func (s *Shape) Align(align string) *Shape {
	s.text.align = align
	return s
}

// Tracking adds spacing in logical canvas units between adjacent characters.
func (s *Shape) Tracking(spacing matrix.Float) *Shape {
	s.text.tracking = spacing
	return s
}

// Glyph describes one visible glyph in draw order. Index starts at zero and
// excludes spaces, tabs and line breaks. Word indexes whitespace-separated
// words starting at zero. Offset moves the glyph after scale
// and clockwise rotation in degrees about its original Center.
type Glyph struct {
	Index, Word           int
	Rune                  rune
	Center, Offset, Scale matrix.Vec2
	Rotation, Opacity     matrix.Float
}

// EachGlyph adjusts individual glyphs at draw time without changing the
// layout. Modify Offset, Scale, Rotation and Opacity in the callback.
func (s *Shape) EachGlyph(fn func(*Glyph)) *Shape {
	s.text.each = fn
	return s
}

func (m *mediaCache) font(h *engine.Host, t textStyle) (*rendering.FontCache, rendering.FontAtlas, error) {
	var cache *rendering.FontCache
	if h != nil {
		cache = h.FontCache()
	} else {
		if m.db == nil {
			return nil, rendering.FontAtlas{}, errors.New("motion: call SetAssets before laying out text without a host")
		}
		if m.fonts == nil {
			f := rendering.NewFontCache(nil, m.db)
			m.fonts = &f
		}
		cache = m.fonts
	}
	a, ok := cache.Atlas(t.face)
	if !ok {
		return nil, rendering.FontAtlas{}, fmt.Errorf("motion: cannot load font %q", t.face)
	}
	return cache, a, nil
}

func (t textStyle) width(cache *rendering.FontCache, text string) matrix.Float {
	return matrix.Float(cache.MeasureStringWithLetterSpacing(t.face, text, float32(t.size), float32(t.tracking)))
}

func (t textStyle) height(a rendering.FontAtlas) matrix.Float {
	return matrix.Float(1+strings.Count(t.value, "\n")) * a.LineHeight * t.size
}

// MeasureText returns the untransformed line box of a Text shape, including
// tracking. Pass a nil host to use SetAssets without a renderer.
func (c *Canvas) MeasureText(h *engine.Host, s *Shape) (matrix.Vec2, error) {
	if s == nil || s.kind != iText {
		return matrix.Vec2{}, errors.New("motion: MeasureText requires a text shape")
	}
	if s.text.value == "" || s.text.size <= 0 {
		return matrix.Vec2{}, nil
	}
	cache, a, err := c.media.font(h, s.text)
	if err != nil {
		return matrix.Vec2{}, err
	}
	return matrix.Vec2{s.text.width(cache, s.text.value), s.text.height(a)}, nil
}

func (m *mediaCache) layoutText(h *engine.Host, s *Shape) ([]mediaQuad, error) {
	t := s.text
	if t.value == "" || t.size <= 0 {
		return nil, nil
	}
	cache, a, err := m.font(h, t)
	if err != nil {
		return nil, err
	}
	q := mediaQuad{tex: a.Texture, half: a.PxRange}
	if h == nil {
		q.pixels, err = m.loadPixels(a.Key, iText)
		if err != nil {
			return nil, err
		}
	} else if q.tex == nil {
		return nil, fmt.Errorf("motion: font %q requires a loaded atlas", a.Key)
	}
	// Center the font's ascender/descender box within each line.
	base := s.y - t.height(a)/2 + (a.LineHeight+a.Ascender+a.Descender)*t.size/2
	word := -1
	for line := range strings.SplitSeq(t.value, "\n") {
		inWord := false
		x := s.x
		switch t.align {
		case "left":
		case "center":
			x -= t.width(cache, line) / 2
		case "right":
			x -= t.width(cache, line)
		default:
			return nil, fmt.Errorf("motion: unknown text alignment %q", t.align)
		}
		for _, r := range line {
			if unicode.IsSpace(r) {
				inWord = false
			} else if !inWord {
				word++
				inWord = true
			}
			g := a.Glyph(r)
			if r != ' ' && r != '\t' && r != '\r' && g.Plane[2] > g.Plane[0] && g.Plane[3] > g.Plane[1] {
				p := g.Plane.Scale(t.size)
				q.pos = mediaCorners(matrix.Vec4{x + p[0], base + p[1], x + p[2], base + p[3]})
				q.uv = mediaCorners(g.UV)
				q.opacity = 1
				if t.each != nil {
					t.applyGlyph(&q, len(m.quads), max(0, word), r)
				}
				m.quads = append(m.quads, q)
			}
			x += g.Advance*t.size + t.tracking
		}
		base += a.LineHeight * t.size
	}
	return m.quads, nil
}

func (t textStyle) applyGlyph(q *mediaQuad, index, word int, r rune) {
	pivot := q.pos[0].Add(q.pos[2]).Scale(.5)
	g := Glyph{Index: index, Word: word, Rune: r, Center: pivot, Scale: matrix.Vec2{1, 1}, Opacity: 1}
	t.each(&g)
	q.opacity = matrix.Clamp(g.Opacity, 0, 1)
	angle := matrix.Deg2Rad(g.Rotation)
	cos, sin := matrix.Cos(angle), matrix.Sin(angle)
	center := pivot.Add(g.Offset)
	for i, p := range q.pos {
		d := p.Subtract(pivot).Multiply(g.Scale)
		q.pos[i] = center.Add(matrix.Vec2{d[0]*cos - d[1]*sin, d[0]*sin + d[1]*cos})
	}
}
