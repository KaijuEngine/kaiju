package motion

import "kaijuengine.com/matrix"

// FadeIn animates from transparent to the authored opacity.
func (s *Shape) FadeIn(start, duration float64) *Shape {
	return s.Animate(Track{Property: "opacity", From: 0, To: s.opacity, Start: start, Duration: duration})
}

// MoveFrom animates from an offset to the authored position.
func (s *Shape) MoveFrom(dx, dy matrix.Float, start, duration float64, ease string) *Shape {
	return s.Animate(Track{Property: "position", From: matrix.Vec2{s.x + dx, s.y + dy}, To: matrix.Vec2{s.x, s.y}, Start: start, Duration: duration, Ease: ease})
}

// ScaleFrom multiplies the authored scale by factor at the start.
func (s *Shape) ScaleFrom(factor matrix.Float, start, duration float64, ease string) *Shape {
	return s.Animate(Track{Property: "scale", From: s.scale.Scale(factor), To: s.scale, Start: start, Duration: duration, Ease: ease})
}

// Reveal draws a path, line or arc by arc length.
func (s *Shape) Reveal(start, duration float64, ease string) *Shape {
	return s.Animate(Track{Property: "trimEnd", From: 0, To: 1, Start: start, Duration: duration, Ease: ease})
}

// Follow moves the local origin along path, optionally facing the tangent.
func (s *Shape) Follow(path *Path, start, duration float64, ease string, orient bool) *Shape {
	return s.Animate(Track{Property: "follow", From: 0, To: 1, Start: start, Duration: duration, Ease: ease, Path: path, Orient: orient})
}

// Count replaces text with the nearest integer at each sample.
func (s *Shape) Count(from, to matrix.Float, start, duration float64, ease string) *Shape {
	return s.Animate(Track{Property: "number", From: from, To: to, Start: start, Duration: duration, Ease: ease})
}

// TextUnits applies parallel animation to visible glyphs after layout.
type TextUnits struct {
	shape   *Shape
	unit    string
	stagger float64
}

// Letters delays each visible glyph by stagger seconds.
func (s *Shape) Letters(stagger float64) TextUnits { return TextUnits{s, "glyph", stagger} }

// Words gives all glyphs in each whitespace-separated word the same timing.
func (s *Shape) Words(stagger float64) TextUnits { return TextUnits{s, "word", stagger} }

func (u TextUnits) Animate(tracks ...Track) TextUnits {
	for _, t := range tracks {
		t.Unit, t.Stagger = u.unit, u.stagger
		u.shape.Animate(t)
	}
	return u
}
func (u TextUnits) FadeIn(start, duration float64) TextUnits {
	return u.Animate(Track{Property: "opacity", From: 0, To: 1, Start: start, Duration: duration})
}
func (u TextUnits) MoveFrom(dx, dy matrix.Float, start, duration float64, ease string) TextUnits {
	return u.Animate(Track{Property: "position", From: matrix.Vec2{dx, dy}, To: matrix.Vec2{}, Start: start, Duration: duration, Ease: ease})
}
func (u TextUnits) ScaleFrom(factor matrix.Float, start, duration float64, ease string) TextUnits {
	return u.Animate(Track{Property: "scale", From: matrix.Vec2{factor, factor}, To: matrix.Vec2One(), Start: start, Duration: duration, Ease: ease})
}
