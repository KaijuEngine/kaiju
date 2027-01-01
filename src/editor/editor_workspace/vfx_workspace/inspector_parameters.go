package vfx_workspace

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

type parameterOption struct{ label, value string }
type parameterInspector struct {
	name, target            string
	names, targets, sources []parameterOption
}

func (w *Workspace) parameterFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"fxParamAdd": func(*document.Element) { w.addParameter() },
		"fxParamRemove": func(*document.Element) {
			if i := w.parameterIndex(); i >= 0 {
				w.edit(func(f *vfx.Effect) { f.Parameters = slices.Delete(f.Parameters, i, i+1) })
			}
		},
		"fxParamPick": func(e *document.Element) {
			w.inspector.parameters.name = e.UI.ToSelect().Value()
			w.refreshParameters(w.inspectedLayer())
		},
		"fxParamColor":  w.pickParameterColor,
		"fxParamSubmit": w.submitParameter,
		"fxParamSlide": func(e *document.Element) {
			if i := w.parameterIndex(); i >= 0 {
				p := w.model.Effect().Parameters[i]
				p.Default = matrix.Clamp(matrix.Lerp(p.Min, p.Max, matrix.Float(e.UI.ToSlider().Value())), p.Min, p.Max)
				w.changeParameter(p, true)
			}
		},
		"fxParamReset": func(*document.Element) { w.resetPreview("") },
		"fxParamResetSelected": func(*document.Element) {
			if name := w.inspector.parameters.name; name != "" {
				w.resetPreview(name)
			}
		},
		"fxBindTarget": func(e *document.Element) {
			w.inspector.parameters.target = e.UI.ToSelect().Value()
			w.refreshBindings(w.inspectedLayer())
		},
		"fxBindSource": func(e *document.Element) {
			name := e.UI.ToSelect().Value()
			target := w.inspector.parameters.target
			w.editLayer(func(l *vfx.Layer) {
				if i := bindingIndex(l, target); i >= 0 {
					if name == "" {
						l.Bindings = slices.Delete(l.Bindings, i, i+1)
					} else {
						l.Bindings[i].Parameter = name
					}
				} else if name != "" {
					l.Bindings = append(l.Bindings, vfx.Binding{Parameter: name, Target: target})
				}
			})
		},
	}
}

func (w *Workspace) resetPreview(name string) {
	w.endComparison()
	var values vfx.ParameterValues
	message := w.Host.Messages.Label("editor.vfx.status.defaults", "Preview restored to parameter defaults")
	if name != "" {
		values = w.player.parameters.Clone()
		delete(values, name)
		message = w.Host.Messages.FormatLabel("editor.vfx.status.default", "Preview restored to default for {name}", localization.Args{"name": name})
	}
	if err := w.player.setParameters(values); err != nil {
		w.fail(err)
		return
	}
	w.refreshParameters(w.inspectedLayer())
	w.message(message)
}

func (w *Workspace) parameterIndex() int {
	return slices.IndexFunc(w.model.Effect().Parameters, func(p vfx.Parameter) bool {
		return p.Name == w.inspector.parameters.name
	})
}

func (w *Workspace) addParameter() {
	p := vfx.Parameter{Type: w.fx("ParamType").UI.ToSelect().Value()}
	switch p.Type {
	case "color":
		p.Name, p.Color = "tint", matrix.ColorWhite()
	case "vector":
		p.Name, p.Vector = "direction", matrix.Vec3Up()
	default:
		p.Type, p.Name, p.Max, p.Default = "float", "amount", 1, 1
	}
	base := p.Name
	for i := 2; slices.ContainsFunc(w.model.Effect().Parameters, func(q vfx.Parameter) bool { return q.Name == p.Name }); i++ {
		p.Name = fmt.Sprintf("%s%d", base, i)
	}
	if w.edit(func(f *vfx.Effect) { f.Parameters = append(f.Parameters, p) }) {
		w.inspector.parameters.name = p.Name
		switch p.Type {
		case "float":
			w.inspector.parameters.target = "size"
		case "color":
			w.inspector.parameters.target = "color"
		case "vector":
			w.inspector.parameters.target = "velocity"
		}
		w.message(w.Host.Messages.FormatLabel("editor.vfx.status.connect", "Choose a property under Parameter bindings to connect {name}", localization.Args{"name": p.Name}))
	}
}

func (w *Workspace) submitParameter(e *document.Element) {
	i := w.parameterIndex()
	if i < 0 {
		return
	}
	id := strings.TrimPrefix(e.Attribute("id"), "fx")
	text := strings.TrimSpace(e.UI.ToInput().Text())
	p := w.model.Effect().Parameters[i]
	if id == "ParamName" {
		if w.finish(w.model.RenameParameter(p.Name, text), w.selected) {
			w.inspector.parameters.name = text
		}
		return
	}
	preview := strings.HasPrefix(id, "Preview")
	if preview {
		p = w.player.parameters.Value(p)
	}
	var err error
	if strings.HasSuffix(id, "Color") {
		if text == p.Color.Hex() {
			return // Preserve the full precision of a swatch on blur.
		}
		digits := strings.TrimPrefix(text, "#")
		if _, invalid := hex.DecodeString(digits); invalid != nil || len(digits) != 6 && len(digits) != 8 {
			err = localization.Errorf("use #RRGGBB or #RRGGBBAA")
		} else {
			p.Color, err = matrix.ColorFromHexString(digits)
		}
	} else {
		var n matrix.Float
		n, err = inspectorNumber(text)
		switch id {
		case "ParamMin":
			p.Min = n
		case "ParamMax":
			p.Max = n
		case "DefaultFloat", "PreviewFloat":
			p.Default = n
		default:
			if axis := strings.IndexByte("XYZ", id[len(id)-1]); axis >= 0 {
				p.Vector[axis] = n
			}
		}
	}
	if err != nil {
		w.message(w.diagnostic(err))
		w.refreshParameters(w.inspectedLayer())
		return
	}
	w.changeParameter(p, preview)
}

func (w *Workspace) pickParameterColor(e *document.Element) {
	i := w.parameterIndex()
	if i < 0 {
		return
	}
	p := w.model.Effect().Parameters[i]
	preview := e.Attribute("id") == "fxPreviewSwatch"
	if preview {
		p = w.player.parameters.Value(p)
	}
	w.ed.BlurInterface()
	_, err := color_picker.Show(w.Host, color_picker.Config{
		Color: p.Color,
		OnAccept: func(c matrix.Color) {
			w.ed.FocusInterface()
			p.Color = c
			w.changeParameter(p, preview)
		},
		OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.fail(err)
	}
}

func (w *Workspace) changeParameter(p vfx.Parameter, preview bool) {
	i := w.parameterIndex()
	if i < 0 || w.model.Effect().Parameters[i].Name != p.Name {
		return
	}
	if !preview {
		w.edit(func(f *vfx.Effect) { f.Parameters[i] = p })
		return
	}
	w.endComparison()
	values := w.player.parameters.Clone()
	switch p.Type {
	case "float":
		values[p.Name] = p.Default
	case "color":
		values[p.Name] = p.Color
	case "vector":
		values[p.Name] = p.Vector
	}
	if err := w.player.applyParameters(values, false); err != nil {
		w.fail(err)
	} else {
		w.message(w.Host.Messages.Label("editor.vfx.previewOnlyEditDefaultToSave", "Preview only. Edit Default to save this value."))
	}
	w.showParameter("Preview", w.player.parameters.Value(w.model.Effect().Parameters[i]))
}

func selectParameter(picker *ui.Select, cache *[]parameterOption, options []parameterOption, selected string) {
	if !slices.Equal(*cache, options) {
		picker.ClearOptions()
		for _, opt := range options {
			picker.AddOption(opt.label, opt.value)
		}
		*cache = options
	}
	picker.PickOptionWithoutEvent(max(0, slices.IndexFunc(options, func(o parameterOption) bool { return o.value == selected })))
}

func (w *Workspace) refreshParameters(l *vfx.Layer) {
	params := w.model.Effect().Parameters
	w.fx("ParamAdd").UI.SetDisabled(len(params) >= vfx.MaxParameters)
	w.fx("ParamPanel").UI.SetVisibility(len(params) != 0)
	w.fx("Bindings").UI.SetVisibility(len(params) != 0)
	if len(params) == 0 {
		return
	}
	s := &w.inspector.parameters
	names := make([]parameterOption, len(params))
	for i, p := range params {
		names[i] = parameterOption{p.Name + " (" + p.Type + ")", p.Name}
	}
	picker := w.fx("ParamPick").UI.ToSelect()
	selectParameter(picker, &s.names, names, s.name)
	s.name = picker.Value()
	p := params[w.parameterIndex()]
	w.fx("ParamName").UI.ToInput().SetTextWithoutEvent(p.Name)
	w.fx("ParamRange").UI.SetVisibility(p.Type == "float")
	w.fx("ParamSliderRow").UI.SetVisibility(p.Type == "float")
	if p.Type == "float" {
		w.fx("ParamMin").UI.ToInput().SetTextWithoutEvent(fmt.Sprint(p.Min))
		w.fx("ParamMax").UI.ToInput().SetTextWithoutEvent(fmt.Sprint(p.Max))
	}
	w.showParameter("Default", p)
	w.showParameter("Preview", w.player.parameters.Value(p))
	w.refreshBindings(l)
}

func (w *Workspace) showParameter(id string, p vfx.Parameter) {
	w.fx(id + "FloatRow").UI.SetVisibility(p.Type == "float")
	w.fx(id + "VectorRow").UI.SetVisibility(p.Type == "vector")
	w.fx(id + "ColorRow").UI.SetVisibility(p.Type == "color")
	switch p.Type {
	case "float":
		w.fx(id + "Float").UI.ToInput().SetTextWithoutEvent(fmt.Sprint(p.Default))
		if id == "Preview" {
			w.fx("ParamSlider").UI.ToSlider().SetValueWithoutEvent(float32((p.Default - p.Min) / (p.Max - p.Min)))
		}
	case "color":
		w.fx(id + "Color").UI.ToInput().SetTextWithoutEvent(p.Color.Hex())
		w.fx(id + "Swatch").UIPanel.SetColor(p.Color)
	case "vector":
		for i, axis := range "XYZ" {
			w.fx(id + string(axis)).UI.ToInput().SetTextWithoutEvent(fmt.Sprint(p.Vector[i]))
		}
	}
	_, overridden := w.player.parameters[p.Name]
	w.fx("ParamResetSelected").UI.SetDisabled(!overridden)
	w.fx("ParamReset").UI.SetDisabled(len(w.player.parameters) == 0)
}

func bindingIndex(l *vfx.Layer, target string) int {
	return slices.IndexFunc(l.Bindings, func(b vfx.Binding) bool { return b.Target == target })
}

func motionTarget(i int) string { return fmt.Sprintf("motion.%d.strength", i) }

// Keep the binding on its original motion when the stack is reordered or
// shortened. The index in the authored path is zero-based.
func (s *parameterInspector) remapMotionBindings(l *vfx.Layer, i, j int) {
	if j < 0 {
		if k := bindingIndex(l, motionTarget(i)); k >= 0 {
			l.Bindings = slices.Delete(l.Bindings, k, k+1)
		}
		for n := i; n < len(l.Motion); n++ {
			from := motionTarget(n + 1)
			if s.target == from {
				s.target = motionTarget(n)
			}
			if k := bindingIndex(l, from); k >= 0 {
				l.Bindings[k].Target = motionTarget(n)
			}
		}
		return
	}
	a, b := motionTarget(i), motionTarget(j)
	swap := func(target string) string {
		switch target {
		case a:
			return b
		case b:
			return a
		}
		return target
	}
	s.target = swap(s.target)
	for k := range l.Bindings {
		l.Bindings[k].Target = swap(l.Bindings[k].Target)
	}
}

func (w *Workspace) refreshBindings(l *vfx.Layer) {
	s := &w.inspector.parameters
	var targets []parameterOption
	kind := ""
	add := func(id, label, typ string) {
		if !slices.ContainsFunc(w.model.Effect().Parameters, func(p vfx.Parameter) bool { return p.Type == typ }) {
			return
		}
		if i := bindingIndex(l, id); i >= 0 {
			label += " (" + l.Bindings[i].Parameter + ")"
		}
		targets = append(targets, parameterOption{label, id})
		if s.target == id || kind == "" {
			kind = typ
		}
	}
	if l.Rate > 0 {
		add("rate", w.Host.Messages.Label("editor.vfx.rateS", "Rate / s"), "float")
	}
	add("size", w.Host.Messages.Label("editor.vfx.size", "Size"), "float")
	add("emission", w.Host.Messages.Label("editor.vfx.intensity", "Intensity"), "float")
	add("opacity", w.Host.Messages.Label("editor.vfx.opacity", "Opacity"), "float")
	add("speed", w.Host.Messages.Label("editor.vfx.speed", "Speed"), "float")
	for i, m := range l.Motion {
		add(motionTarget(i), fmt.Sprintf("%d. %s · %s", i+1, w.motionLabel(m.Type), w.Host.Messages.Label("editor.vfx.strength", "Strength")), "float")
	}
	add("color", w.Host.Messages.Label("editor.vfx.color", "Color"), "color")
	add("offset", w.Host.Messages.Label("editor.vfx.offset", "Offset"), "vector")
	add("velocity", w.Host.Messages.Label("editor.vfx.velocity", "Velocity"), "vector")
	add("acceleration", w.Host.Messages.Label("editor.vfx.acceleration", "Acceleration"), "vector")
	if l.Appearance.Shape == "beam" && l.Aim == "" {
		add("target", w.Host.Messages.Label("editor.vfx.target", "Target"), "vector")
	}
	picker := w.fx("BindTarget").UI.ToSelect()
	selectParameter(picker, &s.targets, targets, s.target)
	s.target = picker.Value()
	chosen := ""
	if i := bindingIndex(l, s.target); i >= 0 {
		chosen = l.Bindings[i].Parameter
	}
	sources := []parameterOption{{w.Host.Messages.Label("editor.vfx.unbound", "Unbound"), ""}}
	for _, p := range w.model.Effect().Parameters {
		if p.Type == kind {
			sources = append(sources, parameterOption{p.Name, p.Name})
		}
	}
	label := w.Host.Messages.Label("editor.vfx.multiplyBy", "Multiply by")
	help := w.Host.Messages.Label("editor.vfx.inspector.multiplyTheAuthoredPropertyByThis", "Multiply the authored property by this parameter. Choose Unbound to use the authored value alone.")
	switch {
	case kind == "vector":
		label = w.Host.Messages.Label("editor.vfx.inspector.replaceWith", "Replace with")
		help = w.Host.Messages.Label("editor.vfx.inspector.replaceTheAuthoredXYAnd", "Replace the authored X, Y and Z values with this vector parameter. Choose Unbound to restore the authored vector.")
	case kind == "color":
		help = w.Host.Messages.Label("editor.vfx.inspector.multiplyParticleColorByTheParameter", "Multiply particle color by the parameter's RGB values and opacity by its alpha. Choose Unbound to remove the tint.")
	case s.target == "speed":
		help = w.Host.Messages.Label("editor.vfx.inspector.multiplyLaunchVelocitySpreadAndNormal", "Multiply launch velocity, spread and normal speed by this parameter. Choose Unbound to restore the original speeds.")
	}
	w.fx("BindLabel").InnerLabel().SetText(label)
	w.fx("BindLabel").Parent.Value().SetAttribute("title", help)
	selectParameter(w.fx("BindSource").UI.ToSelect(), &s.sources, sources, chosen)
}
