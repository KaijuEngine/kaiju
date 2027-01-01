package ui_workspace

import (
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/platform/hid"
)

type designScrub struct {
	name, original, value, preview string
	start                          float32
	time                           float64
	doc                            *authoring.StudioDocument
}

func canScrub(name string) bool {
	switch name {
	case "width", "height", "min-width", "min-height", "max-width", "max-height", "left", "right", "top", "bottom", "gap", "margin", "padding", "z-index", "opacity", "font-size", "line-height", "letter-spacing", "border-radius":
		return true
	}
	return false
}

func scrubValue(name, raw string, delta int) (string, bool) {
	t, issues := syntax.ParseComponentValues(raw)
	if len(issues) != 0 || len(t) != 1 {
		return "", false
	}
	units := ""
	switch t[0].Kind {
	case syntax.Percentage:
		units = "%"
	case syntax.Dimension:
		units = t[0].Text
	case syntax.Number:
	default:
		return "", false
	}
	v := t[0].Number
	if name == "opacity" && units == "" {
		v = max(0, min(1, v+float64(delta)/100))
		return strconv.FormatFloat(v, 'f', 2, 64), true
	}
	scale := 1.
	if units == "em" || units == "rem" || name == "line-height" && units == "" {
		scale = .05
	}
	v += float64(delta) * scale
	if !strings.Contains(" margin top bottom left right z-index letter-spacing ", " "+name+" ") {
		v = max(0, v)
	}
	if name == "opacity" && units == "%" {
		v = min(100, v)
	}
	if units == "" && name != "z-index" && name != "line-height" {
		units = "px"
	}
	return strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(v, 'f', 3, 64), "0"), ".") + units, true
}

func (w *UIWorkspace) beginScrub(name string) {
	if w.playing || w.brushing() {
		return
	}
	value := w.input("ds-" + name)
	if _, ok := scrubValue(name, value, 0); !ok {
		w.status(w.Host.Messages.Label("editor.studio.setASingleNumberWithUnits", "Set a single number with units before dragging."))
		return
	}
	w.design.scrub = &designScrub{name: name, original: value, value: value, start: float32(w.Host.Window.Mouse.ScreenPosition().X()), doc: w.draft}
}

func (w *UIWorkspace) updateScrub(dt float64) {
	g := w.design.scrub
	m, k := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	if g.doc != w.draft || k.KeyDown(hid.KeyboardKeyEscape) {
		w.design.scrub = nil
		if g.doc == w.draft {
			w.setInput("ds-"+g.name, g.original)
			w.audition(nil)
		}
		return
	}
	delta := int((float32(m.ScreenPosition().X()) - g.start) / w.Host.UIScale())
	if k.HasShift() {
		delta *= 10
	}
	g.value = g.original
	if delta != 0 {
		g.value, _ = scrubValue(g.name, g.original, delta)
	}
	w.setInput("ds-"+g.name, g.value)
	g.time += dt
	if !m.Down(hid.MouseButtonLeft) {
		w.design.scrub = nil
		if g.value != g.original {
			w.setDesign(g.name, g.value)
		} else {
			w.audition(nil)
		}
	} else if g.time > .25 && g.preview != g.value && w.ready == nil {
		g.time, g.preview = 0, g.value
		w.audition(w.styleEdits(w.selected, g.name, g.value))
	}
}
