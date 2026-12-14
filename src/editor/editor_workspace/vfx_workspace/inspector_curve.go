package vfx_workspace

import (
	"fmt"
	"slices"

	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// An omitted opacity curve has one implicit key. Don't write this default
// into the source until the artist actually edits it.
func (s *inspectorState) values(l *vfx.Layer) []matrix.Float {
	if s.channel == "opacity" {
		if len(l.Appearance.Opacity) == 0 {
			return []matrix.Float{1}
		}
		return l.Appearance.Opacity
	}
	return l.Appearance.Size
}

func (s *inspectorState) keyCount(l *vfx.Layer) int {
	if s.channel == "color" {
		return len(l.Appearance.Color)
	}
	return len(s.values(l))
}

func (s *inspectorState) curveMax(l *vfx.Layer) matrix.Float {
	if s.channel != "size" {
		return 1
	}
	// Leave headroom to pull a maximum key higher.
	peak := slices.Max(l.Appearance.Size)
	if peak == 0 {
		return 1
	}
	return min(matrix.FloatMax, peak*1.25)
}

func (s *inspectorState) setKey(l *vfx.Layer, value string) error {
	if s.channel == "color" {
		l.Appearance.Color[s.key] = value
		return nil
	}
	n, err := inspectorNumber(value)
	if err != nil {
		return err
	}
	s.setScalar(l, n)
	return nil
}

func (s *inspectorState) setScalar(l *vfx.Layer, n matrix.Float) {
	if s.channel == "opacity" {
		l.Appearance.Opacity = s.values(l)
		l.Appearance.Opacity[s.key] = n
	} else {
		l.Appearance.Size[s.key] = n
	}
}

func (s *inspectorState) resizeCurve(l *vfx.Layer, add bool) {
	if !add && s.keyCount(l) == 1 {
		return
	}
	if s.channel == "color" {
		keys := l.Appearance.Color
		if add {
			a, _ := matrix.ColorFromHexString(keys[s.key])
			b, _ := matrix.ColorFromHexString(keys[min(s.key+1, len(keys)-1)])
			keys = slices.Insert(keys, s.key+1, matrix.ColorMix(a, b, .5).Hex()[:7])
		} else {
			keys = slices.Delete(keys, s.key, s.key+1)
		}
		l.Appearance.Color = keys
	} else {
		keys := s.values(l)
		if add {
			mid := matrix.Lerp(keys[s.key], keys[min(s.key+1, len(keys)-1)], .5)
			keys = slices.Insert(keys, s.key+1, mid)
		} else {
			keys = slices.Delete(keys, s.key, s.key+1)
		}
		if s.channel == "opacity" {
			l.Appearance.Opacity = keys
		} else {
			l.Appearance.Size = keys
		}
	}
	if add {
		s.key++
	}
	s.key = min(s.key, s.keyCount(l)-1)
}

func curveSegment(t matrix.Float, n int) (int, int, matrix.Float) {
	x := matrix.Clamp(t, 0, 1) * matrix.Float(n-1)
	return int(x), min(int(x)+1, n-1), x - matrix.Float(int(x))
}

// Reuse the same columns for every layer, including during a drag. Scale
// their paint, not their layout, so the graph never reallocates textures
// or changes the scrollable area as a key moves.
func (w *Workspace) drawCurve(l *vfx.Layer) {
	s := &w.inspector
	n := s.keyCount(l)
	keys := s.values(l)
	colorChannel := s.channel == "color"
	w.fx("Swatch").UI.SetVisibility(colorChannel)
	var colors []matrix.Color
	if colorChannel {
		colors = make([]matrix.Color, n)
		for i, c := range l.Appearance.Color {
			colors[i], _ = matrix.ColorFromHexString(c)
		}
		w.fx("Swatch").UIPanel.SetColor(colors[s.key])
		w.fx("Value").UI.ToInput().SetTextWithoutEvent(l.Appearance.Color[s.key])
		w.fx("Range").InnerLabel().SetText("Birth to death")
	} else {
		w.fx("Value").UI.ToInput().SetTextWithoutEvent(inspectorText("Value", &keys[s.key]))
		w.fx("Range").InnerLabel().SetText(fmt.Sprintf("0 to %.3g", s.peak))
	}
	bars := w.fx("Graph").Children
	selected := int(matrix.Round(matrix.Float(s.key) * matrix.Float(len(bars)-1) / matrix.Float(max(1, n-1))))
	for i, bar := range bars {
		t := matrix.Float(i) / matrix.Float(len(bars)-1)
		left, right, f := curveSegment(t, n)
		color := matrix.ColorRGBInt(185, 98, 74)
		height := matrix.Float(1)
		if colorChannel {
			color = matrix.ColorMix(colors[left], colors[right], f)
		} else {
			height = max(.025, matrix.Lerp(keys[left], keys[right], f)/s.peak)
			if min(f, 1-f)*matrix.Float(len(bars)-1) < matrix.Float(n-1)*.5 {
				color = matrix.ColorRGBInt(251, 183, 132)
			}
		}
		if i == selected {
			color = matrix.ColorWhite()
			height = max(height, .09)
		}
		bar.UIPanel.SetColor(color)
		bar.UIPanel.SetPaintOrigin(matrix.Vec2{.5, 1})
		bar.UIPanel.SetPaintScale(matrix.Vec2{1, height})
	}
}

func (w *Workspace) graphDown(e *document.Element) {
	l := w.inspectedLayer()
	point, ok := e.UI.CursorPositionInBox()
	if l == nil || !ok {
		return
	}
	s := &w.inspector
	n := s.keyCount(l)
	s.key = int(matrix.Round(matrix.Clamp(point[0], 0, 1) * matrix.Float(n-1)))
	w.showPage("Key", s.key, n)
	w.drawCurve(l)
	s.drag = nil
}

func (w *Workspace) graphMove(e *document.Element) {
	s := &w.inspector
	if s.channel == "color" || !e.UI.IsDown() {
		return
	}
	if p, ok := e.UI.CursorPositionInBox(); ok {
		if s.drag == nil {
			l := w.inspectedLayer()
			if l == nil || l.Name != s.layer || !w.Host.Window.Cursor.Moved() {
				return
			}
			draft := l.Clone(l.Name)
			s.drag = &draft
		}
		s.setScalar(s.drag, matrix.Clamp(1-p[1], 0, 1)*s.peak)
		w.drawCurve(s.drag)
	}
}

// Moving the pointer only redraws the curve. Release commits one edit and
// therefore one undo entry and one playback rebuild.
func (w *Workspace) graphUp(*document.Element) {
	draft := w.inspector.drag
	w.inspector.drag = nil
	if draft != nil && w.inspectedLayer() != nil && w.inspectedLayer().Name == draft.Name {
		w.editLayer(func(l *vfx.Layer) {
			l.Appearance.Size = draft.Appearance.Size
			l.Appearance.Opacity = draft.Appearance.Opacity
		})
	}
}
