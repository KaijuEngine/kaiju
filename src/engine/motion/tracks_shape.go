package motion

import (
	"fmt"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

func (s *Shape) accepts(t Track) bool {
	if t.Unit != "" {
		return s.kind == iText
	}
	switch t.Property {
	case "size", "tracking", "number":
		return s.kind == iText
	case "width", "height":
		return s.kind == iRect || s.kind == iEllipse || s.kind == iImage
	case "radius":
		return s.kind == iRect || s.kind == iEllipse
	case "trimStart", "trimEnd":
		return s.kind == iMesh && s.path != nil && !s.path.Truncated()
	case "stroke", "strokeWidth", "blur":
		return s.kind == iRect || s.kind == iEllipse || s.kind == iMesh
	case "fill":
		return s.kind != iGroup
	}
	return true
}

// Animate adds parallel tracks. Start is absolute. For the same property,
// the most recently started track wins. Before all starts the earliest
// track holds its first key. Distinct channels apply in insertion order.
func (s *Shape) Animate(tracks ...Track) *Shape {
	for _, t := range tracks {
		if s.trackErr != nil {
			break
		}
		c, err := t.compile()
		if err == nil && !s.accepts(t) {
			err = fmt.Errorf("incompatible shape")
		}
		if err != nil {
			s.trackErr = fmt.Errorf("motion: %s track: %w", t.Property, err)
			break
		}
		i := 0
		for i < len(s.tracks) && (s.tracks[i].property != t.Property || s.tracks[i].unit != t.Unit) {
			i++
		}
		if i == len(s.tracks) {
			s.tracks = append(s.tracks, trackChannel{property: t.Property, unit: t.Unit})
		}
		s.tracks[i].clips = append(s.tracks[i].clips, c)
	}
	return s
}

// ValidateTracks reports the first invalid animation on this shape.
func (s *Shape) ValidateTracks() error { return s.trackErr }

// SampleChannel returns the interpolated document value before glyph/word
// staggering. It shares clip selection and easing with sampleTracks.
func (s *Shape) SampleChannel(property, unit string, t float64) (any, bool) {
	for _, ch := range s.tracks {
		if ch.property != property || ch.unit != unit {
			continue
		}
		_, v := ch.at(t, 0, 0)
		switch property {
		case "position", "pivot", "scale":
			return []any{float64(v[0]), float64(v[1])}, true
		case "fill", "stroke":
			var c matrix.Color
			for i, n := range v {
				c[i] = float32(matrix.Clamp(n, 0, 1))
			}
			return c.Hex(), true
		default:
			return float64(v[0]), true
		}
	}
	return nil, false
}

func (s *Shape) lastUnit(unit string) int {
	n := 0
	switch unit {
	case "word":
		for range strings.FieldsSeq(s.text.value) {
			n++
		}
	case "glyph":
		for _, r := range s.text.value {
			if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
				n++
			}
		}
	}
	return max(0, n-1)
}

func (s *Shape) trackDuration() float64 {
	var end float64
	for _, ch := range s.tracks {
		last := float64(s.lastUnit(ch.unit))
		for _, c := range ch.clips {
			end = max(end, c.start+last*c.stagger+c.keys[len(c.keys)-1].time)
		}
	}
	return end
}

// Sequence treats Start as a delay from the previous track's end. A new
// call starts a fresh sequence at time zero, parallel to existing tracks.
func (s *Shape) Sequence(tracks ...Track) *Shape {
	var end float64
	for _, t := range tracks {
		t.Start += end
		s.Animate(t)
		if s.trackErr != nil {
			break
		}
		duration := t.Duration
		if len(t.Keyframes) > 0 {
			duration = t.Keyframes[len(t.Keyframes)-1].Time
		}
		end = t.Start + duration + float64(s.lastUnit(t.Unit))*t.Stagger
	}
	return s
}

// Stagger shifts a set of parallel tracks for each shape in order.
func Stagger(shapes []*Shape, delay float64, tracks ...Track) {
	for i, s := range shapes {
		for _, t := range tracks {
			t.Start += float64(i) * delay
			s.Animate(t)
		}
	}
}

// sampleTracks operates on a frame-local shallow copy of the authored shape.
func (s *Shape) sampleTracks(t float64) {
	from, to := matrix.Float(0), matrix.Float(1)
	glyphs := false
	for _, ch := range s.tracks {
		if ch.unit != "" {
			glyphs = true
			continue
		}
		c, v := ch.at(t, 0, 0)
		n := v[0]
		switch ch.property {
		case "trimStart":
			from = matrix.Clamp(n, 0, 1)
		case "trimEnd":
			to = matrix.Clamp(n, 0, 1)
		case "follow":
			p, dir := c.path.sample(n)
			s.At(p.XY())
			if c.orient {
				s.Rotate(matrix.Rad2Deg(matrix.Atan2(dir[1], dir[0])))
			}
		default:
			s.applyValue(ch.property, v)
		}
	}
	if from > 0 || to < 1 {
		s.path = s.path.Trim(from, to)
	}
	if glyphs {
		s.sampleGlyphs(t)
	}
}

func (s *Shape) applyValue(property string, v matrix.Vec4) {
	n := v[0]
	switch property {
	case "x":
		s.x = n
	case "y":
		s.y = n
	case "position":
		s.At(n, v[1])
	case "pivot":
		s.Pivot(n, v[1])
	case "scaleX":
		s.scale[0] = n
	case "scaleY":
		s.scale[1] = n
	case "scale":
		s.Scale(n, v[1])
	case "opacity":
		s.Opacity(n)
	case "rotation":
		s.Rotate(n)
	case "fill", "stroke":
		var color matrix.Color
		for i, val := range v {
			color[i] = float32(matrix.Clamp(val, 0, 1))
		}
		if property == "fill" {
			s.fill = Solid(color)
		} else {
			s.stroke = Solid(color)
		}
	case "strokeWidth":
		s.width = max(0, n)
	case "blur":
		s.blur = max(0, n)
	case "width":
		s.w = max(0, n)
	case "height":
		s.h = max(0, n)
	case "radius":
		if s.kind == iRect {
			s.Radius(n)
		} else {
			s.w = max(0, 2*n)
			s.h = s.w
		}
	case "size":
		s.text.size = max(0, n)
	case "tracking":
		s.Tracking(n)
	case "number":
		s.text.value = strconv.Itoa(int(matrix.Round(n)))
	}
}

func (s *Shape) sampleGlyphs(t float64) {
	each, channels := s.text.each, s.tracks
	// Count only the units needed by a reversed clip, once per layout.
	lastGlyph, lastWord := -1, -1
	for _, ch := range channels {
		if ch.unit == "" {
			continue
		}
		for _, clip := range ch.clips {
			if !clip.reverse {
				continue
			}
			if ch.unit == "glyph" && lastGlyph < 0 {
				lastGlyph = s.lastUnit("glyph")
			}
			if ch.unit == "word" && lastWord < 0 {
				lastWord = s.lastUnit("word")
			}
			break
		}
	}
	s.text.each = func(g *Glyph) {
		if each != nil {
			each(g)
		}
		for _, ch := range channels {
			if ch.unit == "" {
				continue
			}
			index, last := g.Index, lastGlyph
			if ch.unit == "word" {
				index, last = g.Word, lastWord
			}
			_, v := ch.at(t, index, last)
			switch ch.property {
			case "position":
				g.Offset = matrix.Vec2{v[0], v[1]}
			case "x":
				g.Offset[0] = v[0]
			case "y":
				g.Offset[1] = v[0]
			case "scale":
				g.Scale = matrix.Vec2{v[0], v[1]}
			case "scaleX":
				g.Scale[0] = v[0]
			case "scaleY":
				g.Scale[1] = v[0]
			case "opacity":
				g.Opacity = matrix.Clamp(v[0], 0, 1)
			case "rotation":
				g.Rotation = v[0]
			}
		}
	}
}
