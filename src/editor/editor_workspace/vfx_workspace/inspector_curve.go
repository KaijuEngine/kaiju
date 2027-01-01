package vfx_workspace

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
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

func (s *inspectorState) timing(a *vfx.Appearance) *[]vfx.CurveKey {
	switch s.channel {
	case "color":
		return &a.ColorKeys
	case "opacity":
		return &a.OpacityKeys
	default:
		return &a.SizeKeys
	}
}

func (s *inspectorState) scaleRange(a *vfx.Appearance) *matrix.Vec2 {
	if s.channel == "opacity" {
		return &a.OpacityRange
	}
	return &a.SizeRange
}

func curveKey(keys []vfx.CurveKey, n, i int) vfx.CurveKey {
	if len(keys) == 0 {
		return vfx.CurveKey{Time: matrix.Float(i) / matrix.Float(max(1, n-1))}
	}
	return keys[i]
}

// Keep inherited curve timing implicit until it is edited.
func (s *inspectorState) editableTiming(l *vfx.Layer) []vfx.CurveKey {
	keys := s.timing(&l.Appearance)
	if len(*keys) == 0 {
		n := s.keyCount(l)
		*keys = make([]vfx.CurveKey, n)
		for i := range *keys {
			(*keys)[i] = curveKey(nil, n, i)
		}
	}
	return *keys
}

var handleFields = []string{"CurveX1", "CurveY1", "CurveX2", "CurveY2"}

func (s *inspectorState) setCurveField(l *vfx.Layer, id, value string) error {
	if id == "CurveEase" {
		k := &s.editableTiming(l)[s.key]
		if k.Ease != value {
			k.Ease, k.Handles = value, matrix.Vec4{}
			if value == "bezier" {
				k.Handles = matrix.Vec4{.42, 0, .58, 1}
			}
		}
		return nil
	}
	v, err := inspectorNumber(value)
	if err != nil {
		return err
	}
	switch id {
	case "CurveTime":
		s.editableTiming(l)[s.key].Time = v
	case "CurveMin", "CurveMax":
		r := s.scaleRange(&l.Appearance)
		if *r == (matrix.Vec2{}) {
			*r = matrix.Vec2One()
		}
		if id == "CurveMin" {
			r[0] = v
		} else {
			r[1] = v
		}
	default:
		i := slices.Index(handleFields, id)
		if i < 0 {
			return localization.Errorf("unknown curve field %s", id)
		}
		s.editableTiming(l)[s.key].Handles[i] = v
	}
	return nil
}

func (s *inspectorState) resizeCurve(l *vfx.Layer, add bool) {
	n := s.keyCount(l)
	if !add && n == 1 {
		return
	}
	timing := s.timing(&l.Appearance)
	lo, hi, blend := s.key, min(s.key+1, n-1), matrix.Float(.5)
	index := s.key
	if add {
		index++
		if len(*timing) > 0 {
			// Split the selected segment without shifting unrelated keys.
			// At the right edge split the preceding interval instead.
			if index == n && (*timing)[n-1].Time == 1 {
				index--
			}
			t := matrix.Float(1)
			if index == 0 {
				t = 0
			} else if index < n {
				t = matrix.Lerp((*timing)[index-1].Time, (*timing)[index].Time, .5)
			}
			lo, hi, blend = vfx.CurveSegment(*timing, n, t)
			*timing = slices.Insert(*timing, index, vfx.CurveKey{Time: t})
		}
	} else if len(*timing) > 0 {
		*timing = slices.Delete(*timing, index, index+1)
		last := &(*timing)[n-2]
		last.Ease, last.Handles = "", matrix.Vec4{}
	}
	if s.channel == "color" {
		keys := l.Appearance.Color
		if add {
			a, _ := matrix.ColorFromHexString(keys[lo])
			b, _ := matrix.ColorFromHexString(keys[hi])
			keys = slices.Insert(keys, index, matrix.ColorMix(a, b, float32(blend)).Hex()[:7])
		} else {
			keys = slices.Delete(keys, s.key, s.key+1)
		}
		l.Appearance.Color = keys
	} else {
		keys := s.values(l)
		if add {
			mid := matrix.Lerp(keys[lo], keys[hi], blend)
			keys = slices.Insert(keys, index, mid)
		} else {
			keys = slices.Delete(keys, s.key, s.key+1)
		}
		if s.channel == "opacity" {
			l.Appearance.Opacity = keys
		} else {
			l.Appearance.Size = keys
		}
	}
	s.key = min(index, s.keyCount(l)-1)
}

func (w *Workspace) drawKeyControls(l *vfx.Layer, k vfx.CurveKey, n int) {
	s := &w.inspector
	show := func(id string, v matrix.Float) {
		w.fx(id).UI.ToInput().SetTextWithoutEvent(inspectorText(id, &v))
	}
	w.fx("CurveTiming").UI.SetVisibility(n > 1)
	w.fx("CurveSegment").UI.SetVisibility(s.key < n-1)
	w.fx("CurveHandles").UI.SetVisibility(k.Ease == "bezier")
	show("CurveTime", k.Time)
	w.fx("CurveEase").UI.ToSelect().PickOptionByLabelWithoutEvent(cmp.Or(k.Ease, "linear"))
	if k.Ease == "bezier" {
		for i, id := range handleFields {
			show(id, k.Handles[i])
		}
	}
	w.fx("CurveVariation").UI.SetVisibility(s.channel != "color")
	if s.channel != "color" {
		r := *s.scaleRange(&l.Appearance)
		if r == (matrix.Vec2{}) {
			r = matrix.Vec2One()
		}
		show("CurveMin", r[0])
		show("CurveMax", r[1])
	}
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
		w.fx("Range").InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.birthToDeath", "Birth to death"))
	} else {
		w.fx("Value").UI.ToInput().SetTextWithoutEvent(inspectorText("Value", &keys[s.key]))
		w.fx("Range").InnerLabel().SetText(fmt.Sprintf("0 – %.3g", s.peak))
	}
	bars := w.fx("Graph").Children
	timing := *s.timing(&l.Appearance)
	k := curveKey(timing, n, s.key)
	w.drawKeyControls(l, k, n)
	selected := int(matrix.Round(k.Time * matrix.Float(len(bars)-1)))
	next := 0
	for i, bar := range bars {
		t := matrix.Float(i) / matrix.Float(len(bars)-1)
		left, right, f := vfx.CurveSegment(timing, n, t)
		color := editor_theme.Red
		height := matrix.Float(1)
		if colorChannel {
			color = matrix.ColorMix(colors[left], colors[right], float32(f))
		} else {
			height = max(.025, matrix.Lerp(keys[left], keys[right], f)/s.peak)
		}
		for next < n && int(matrix.Round(curveKey(timing, n, next).Time*matrix.Float(len(bars)-1))) <= i {
			if colorChannel {
				height = .82
			} else {
				color = editor_theme.Hot
			}
			next++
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
	timing := *s.timing(&l.Appearance)
	dist := matrix.FloatMax
	for i := range n {
		if d := matrix.Abs(curveKey(timing, n, i).Time - point[0]); d < dist {
			dist, s.key = d, i
		}
	}
	w.showPage("Key", s.key, n)
	w.drawCurve(l)
	s.drag = nil
}

func (w *Workspace) graphMove(e *document.Element) {
	s := &w.inspector
	if !e.UI.IsDown() {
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
		if s.channel != "color" {
			s.setScalar(s.drag, matrix.Clamp(1-p[1], 0, 1)*s.peak)
		}
		if n := s.keyCount(s.drag); s.key > 0 && s.key < n-1 {
			keys := s.editableTiming(s.drag)
			lo := math.Nextafter32(float32(keys[s.key-1].Time), 1)
			hi := math.Nextafter32(float32(keys[s.key+1].Time), 0)
			keys[s.key].Time = matrix.Clamp(p[0], matrix.Float(lo), matrix.Float(hi))
		}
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
			l.Appearance = draft.Appearance
		})
	}
}
