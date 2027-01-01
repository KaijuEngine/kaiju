package material_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Controls are native markup elements. Rebuild only the changing panel and
// apply styles once after the batch. Dragging a slider retains its UI capture.
type controls struct {
	w    *Workspace
	root *element
}

func (w *Workspace) rows(id string) controls {
	w.tooltips.Hide()
	root := w.el(id)
	for len(root.Children) > 0 {
		w.Doc.RemoveElementWithoutApplyStyles(root.Children[len(root.Children)-1])
	}
	return controls{w, root}
}
func (r controls) add(kind string) *element {
	d := r.w.Doc
	return d.DuplicateElementToParentWithoutApplyStyles(r.w.el(kind+"Template"), r.root)
}

// Bind the whole row so its label and widgets share one hover timer.
func (r controls) help(row *element, text string) *element {
	row.SetAttribute("title", text)
	r.w.tooltips.BindRow(row)
	return row
}
func (r controls) row(kind, help string) *element {
	return r.help(r.add(kind), help)
}
func (r controls) label(kind, text string) *element {
	e := r.add(kind)
	e.InnerLabel().SetText(text)
	return e
}
func (r controls) hint(text string)          { r.label("hint", text) }
func (r controls) readout(text, help string) { r.help(r.label("hint", text), help) }
func (r controls) heading(text string)       { r.label("heading", text) }
func click(e *element, fn func())            { e.UI.AddEvent(ui.EventTypeClick, fn) }
func (r controls) button(name, help string, fn func()) *element {
	e := r.help(r.label("entry", name), help)
	click(e, fn)
	return e
}
func (r controls) pair(help, a string, f func(), b string, g func()) {
	e := r.row("pair", help)
	e.Children[0].InnerLabel().SetText(r.w.pairLabel(a))
	click(e.Children[0], f)
	e.Children[1].InnerLabel().SetText(r.w.pairLabel(b))
	click(e.Children[1], g)
}
func submit(e *element, v string, fn func(string)) {
	input := e.UI.ToInput()
	input.SetTextWithoutEvent(v)
	commit := func() {
		text := strings.TrimSpace(input.Text())
		if text != v {
			v = text
			fn(text)
		}
	}
	e.UI.AddEvent(ui.EventTypeSubmit, commit)
	e.UI.AddEvent(ui.EventTypeBlur, commit)
}
func (r controls) field(name, help, v string, fn func(string)) {
	row := r.row("field", help)
	row.Children[0].InnerLabel().SetText(name)
	submit(row.Children[1], v, fn)
}
func (r controls) check(name, help string, b bool, fn func(bool)) {
	row := r.row("check", help)
	row.Children[0].InnerLabel().SetText(name)
	e := row.Children[1].UI
	e.ToCheckbox().SetCheckedWithoutEvent(b)
	e.AddEvent(ui.EventTypeChange, func() { fn(e.ToCheckbox().IsChecked()) })
}
func (r controls) choose(name, help string, opts []string, v string, fn func(string)) {
	r.choice(name, help, opts, v, nil, fn)
}
func (r controls) chooseFixed(name, help string, opts []string, v string, fn func(string)) {
	r.choice(name, help, opts, v, r.w.fixedCaption, fn)
}
func (r controls) choice(name, help string, opts []string, v string, caption func(string) string, fn func(string)) {
	row := r.row("select", help)
	row.Children[0].InnerLabel().SetText(name)
	e := row.Children[1]
	editor_theme.StyleSelect(e.UI.ToSelect())
	fillOptions(e, opts, v, caption)
	e.UI.AddEvent(ui.EventTypeChange, func() { fn(e.UI.ToSelect().Value()) })
}

func numbers(s string, n int) ([]matrix.Float, error) {
	parts := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(parts) != n {
		return nil, fmt.Errorf("Enter %d numbers separated by spaces", n)
	}
	v := make([]matrix.Float, n)
	for i, p := range parts {
		x, err := strconv.ParseFloat(p, matrix.FloatBits)
		if err != nil || matrix.IsNaN(x) || matrix.IsInf(float32(x), 0) {
			return nil, fmt.Errorf("Invalid number %q", p)
		}
		v[i] = matrix.Float(x)
	}
	return v, nil
}
func format(v ...matrix.Float) string {
	ss := make([]string, len(v))
	for i, x := range v {
		ss[i] = strconv.FormatFloat(float64(x), 'g', -1, matrix.FloatBits)
	}
	return strings.Join(ss, " ")
}

// A component accepts either one number or a paste of the entire vector.
// Keep the old slice intact because it can belong to a history entry.
func editedVector(v []matrix.Float, component int, text string) ([]matrix.Float, error) {
	if len(strings.Fields(strings.ReplaceAll(text, ",", " "))) > 1 {
		return numbers(text, len(v))
	}
	value, err := numbers(text, 1)
	if err != nil {
		return nil, err
	}
	next := slices.Clone(v)
	next[component] = value[0]
	return next, nil
}

func (r controls) components(group *element, v []matrix.Float, fn func([]matrix.Float)) {
	for i := 1; i < len(v); i++ {
		r.w.Doc.DuplicateElementWithoutApplyStyles(group.Children[0])
	}
	syncFields := func() {
		for i, field := range group.Children {
			field.UI.ToInput().SetTextWithoutEvent(format(v[i]))
		}
	}
	syncFields()
	for i, field := range group.Children {
		commit := func() {
			text := strings.TrimSpace(field.UI.ToInput().Text())
			if text == format(v[i]) {
				return
			}
			next, err := editedVector(v, i, text)
			if err != nil {
				r.w.report(err)
				syncFields()
				return
			}
			v = next
			syncFields()
			fn(next)
		}
		field.UI.AddEvent(ui.EventTypeSubmit, commit)
		field.UI.AddEvent(ui.EventTypeBlur, commit)
	}
}

func (r controls) vector(name, help string, v []matrix.Float, fn func([]matrix.Float)) {
	if len(v) >= 2 && len(v) <= 4 {
		row := r.row("vector", help)
		row.Children[0].InnerLabel().SetText(name)
		group := row.Children[1]
		switch m.Type(name) {
		case m.Vec2, m.Vec3, m.Vec4:
			r.w.Doc.SetElementClassesWithoutApply(group, "edVector", "axes")
		}
		r.components(group, v, fn)
		return
	}
	r.field(name, help, format(v...), func(text string) {
		vals, err := numbers(text, len(v))
		if err != nil {
			r.w.report(err)
			r.w.refresh()
			return
		}
		fn(vals)
	})
}
func (r controls) labeledSlider(label, help string, v, lo, hi matrix.Float, whole bool, fn func(matrix.Float, bool)) {
	r.help(r.label("heading", label), help)
	r.slider(help, v, lo, hi, whole, fn)
}
func (r controls) slider(help string, v, lo, hi matrix.Float, whole bool, fn func(matrix.Float, bool)) {
	row := r.row("slider", help)
	track, input := row.Children[0], row.Children[1]
	s := track.UI.ToSlider()
	editor_theme.StyleSlider(s)
	if hi > lo {
		s.SetValueWithoutEvent(float32((v - lo) / (hi - lo)))
	}
	submit(input, format(v), func(text string) {
		vals, err := numbers(text, 1)
		if err != nil {
			r.w.report(err)
			r.w.refresh()
			return
		}
		x := vals[0]
		if whole {
			x = matrix.Round(x)
		}
		fn(matrix.Clamp(x, lo, hi), false)
	})
	track.UI.AddEvent(ui.EventTypeChange, func() {
		x := lo + (hi-lo)*matrix.Float(s.Value())
		if whole {
			x = matrix.Round(x)
		}
		input.UI.ToInput().SetTextWithoutEvent(format(x))
		fn(x, true)
	})
	track.UI.AddEvent(ui.EventTypeSubmit, func() { r.w.history.EndGesture(); r.w.refresh() })
}
func (r controls) color(help string, vals []matrix.Float, fn func([]matrix.Float)) {
	if len(vals) != 3 {
		return
	}
	row := r.row("color", help)
	chip := row.Children[0]
	c := matrix.NewColor(float32(vals[0]), float32(vals[1]), float32(vals[2]), 1)
	chip.EnforceColor(c)
	click(chip, func() {
		w := r.w
		w.ed.BlurInterface()
		_, err := color_picker.Show(w.Host, color_picker.Config{Color: c, OnAccept: func(col matrix.Color) {
			w.ed.FocusInterface()
			fn([]matrix.Float{matrix.Float(col[0]), matrix.Float(col[1]), matrix.Float(col[2])})
		}, OnCancel: w.ed.FocusInterface})
		if err != nil {
			w.ed.FocusInterface()
			w.report(err)
		}
	})
	r.components(row.Children[1], vals, func(v []matrix.Float) {
		c = matrix.NewColor(float32(v[0]), float32(v[1]), float32(v[2]), 1)
		chip.EnforceColor(c)
		fn(v)
	})
}
