// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/localization"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func (w *Workspace) response() ms.Response {
	for _, r := range w.state.Responses {
		if r.ID == w.exploration.response {
			return r
		}
	}
	return ms.Response{ID: w.exploration.response, Type: "float"}
}

func (w *Workspace) scrubPosition(r ms.Response) matrix.Float {
	value := w.exploration.value
	if r.Type == "int" || r.Type == "bool" {
		lo, hi := r.Bounds()
		value = (matrix.Round(lo+(hi-lo)*value) - lo) / (hi - lo)
	}
	return value
}

// Scrub the live draw instead of sending a graph rebuild for each frame.
func (w *Workspace) scrub() {
	x := &w.exploration
	if w.preview.pending != nil || w.preview.live == nil {
		return
	}
	r := w.response()
	if len(r.Tracks) == 0 {
		return
	}
	x.sampling = true
	value := w.scrubPosition(r)
	for _, track := range r.Tracks {
		v := track.Sample(value)
		if err := w.preview.live.data.SetProperty(track.Parameter, v[:len(track.Keys[0].Value)]); err != nil {
			w.report(err)
			w.clearAudition()
			w.requestPreview()
			return
		}
	}
}
func (w *Workspace) responsePanel(r controls) {
	x := &w.exploration
	var inputs []string
	for _, response := range w.state.Responses {
		inputs = append(inputs, response.ID)
	}
	if x.response == "" {
		if len(inputs) > 0 {
			x.response = inputs[0]
		} else {
			x.response = "charge"
		}
	}
	choose := func(id string) { w.clearAudition(); x.response = id; x.value = 0; w.requestPreview(); w.refresh() }
	if len(inputs) > 0 {
		r.choose(r.w.messages().Label("editor.panel.editInput", "Edit input"), w.messages().Label("editor.material.help.response", "Choose the material response to preview, edit or bind to a gameplay field."), inputs, x.response, choose)
	}
	r.field(r.w.messages().Label("editor.panel.newInput", "New input"), w.messages().Label("editor.material.help.responseId", "Enter a new response ID. Add a parameter track to define how this input changes the material."), "", func(name string) {
		if name != "" {
			choose(name)
		}
	})
	r.heading(r.w.messages().Label("editor.panel.input", "Input · ") + x.response)
	response := w.response().Clone()
	save := func() { w.edit(func(s *ms.State) error { return ms.SetResponse(s, response) }) }
	if len(response.Tracks) > 0 {
		lo, hi := response.Bounds()
		discrete := response.Type == "int" || response.Type == "bool"
		r.slider(w.messages().FormatLabel("editor.material.more.slider", "Preview {name} at this input value. Moving the slider stops playback and samples all its tracks without changing the saved default.", localization.Args{"name": x.response}), lo+(hi-lo)*x.value, lo, hi, discrete, func(v matrix.Float, _ bool) {
			x.playing = false
			x.value = (v - lo) / (hi - lo)
			w.scrub()
		})
		row := r.root.Children[len(r.root.Children)-1]
		x.updateSlider = func(t matrix.Float) {
			value := lo + (hi-lo)*t
			if discrete {
				value = matrix.Round(value)
			}
			row.Children[0].UI.ToSlider().SetValueWithoutEvent(float32((value - lo) / (hi - lo)))
			row.Children[1].UI.ToInput().SetTextWithoutEvent(format(value))
		}
		r.pair(w.messages().Label("editor.material.help.loopResponse", "Loop through the input range or pause at the current value. Restore clears the preview overrides and shows the working material."), map[bool]string{true: "Pause", false: "Loop"}[x.playing], func() { x.playing = !x.playing; w.refresh() }, "Restore", func() { w.clearAudition(); w.requestPreview(); w.refresh() })
		tracks := make([]string, len(response.Tracks))
		selected := 0
		for i, t := range response.Tracks {
			tracks[i] = t.Parameter
			if x.plotTarget == t.Parameter {
				selected = i
			}
		}
		r.choose(r.w.messages().Label("editor.panel.plot", "Plot"), w.messages().Label("editor.material.help.plot", "Choose the driven parameter to plot against the input. Click the graph to preview that point on every track."), tracks, tracks[selected], func(id string) { x.plotTarget = id; w.refresh() })
		param := ms.Parameter(&w.state.Doc, tracks[selected])
		w.plot(r, response.Tracks[selected], param != nil && param.Type == m.Color, x.value, func(t matrix.Float) {
			x.playing = false
			x.value = t
			w.scrub()
			w.refresh()
		})
		typ := response.Type
		if typ == "" {
			typ = "float"
		}
		r.chooseFixed(r.w.messages().Label("editor.panel.type", "Type"), w.messages().Label("editor.material.help.type", "Sets which values this input accepts. Float allows fractions, int uses whole numbers and bool switches between off and on."), []string{"float", "int", "bool"}, typ, func(v string) { response.Type = v; save() })
		r.field(r.w.messages().Label("editor.material.controls.description", "Description"), w.messages().Label("editor.material.help.description", "Describe what this gameplay input represents and how it changes the material."), response.Description, func(v string) { response.Description = v; save() })
		r.vector(r.w.messages().Label("editor.panel.rangeLimits", "Min / max"), w.messages().Label("editor.material.help.range", "Sets the input values corresponding to positions 0 and 1 on the tracks. Changing these bounds rescales every key together."), []matrix.Float{lo, hi}, func(v []matrix.Float) { bounds := [2]matrix.Float(v); response.Range = &bounds; save() })
		r.vector(r.w.messages().Label("editor.panel.default", "Default"), w.messages().Label("editor.material.help.initial", "Sets the starting value of this response input before it is driven by a runtime value."), []matrix.Float{response.Default}, func(v []matrix.Float) { response.Default = v[0]; save() })
		w.responseBindingPanel(r, response.ID)
	}
	var controls []string
	for _, p := range w.state.Doc.Parameters {
		switch p.Type {
		case m.Bool, m.Int, m.Float, m.Color, m.Vec2, m.Vec3, m.Vec4:
			if len(p.Default) > 0 {
				controls = append(controls, p.ID)
			}
		}
	}
	if len(controls) > 0 {
		if !slices.Contains(controls, x.target) {
			x.target = controls[0]
		}
		r.choose(r.w.messages().Label("editor.panel.target", "Target"), w.messages().Label("editor.material.help.target", "Choose which exposed material parameter the next track will drive."), controls, x.target, func(id string) { x.target = id })
		r.button(r.w.messages().Label("editor.panel.addParameterTrack", "Add parameter track"), w.messages().Label("editor.material.help.addTrack", "Add a track for the target parameter with keys at both ends of the input range. Both start at its current default."), func() {
			p := ms.Parameter(&w.state.Doc, x.target)
			if p == nil {
				return
			}
			v := slices.Clone(p.Default)
			mode := "smooth"
			if p.Type == m.Int || p.Type == m.Bool {
				mode = "step"
			}
			response.Tracks = append(response.Tracks, ms.ResponseTrack{Parameter: p.ID, Keys: []ms.ResponseKey{{Position: 0, Value: p.Default, Mode: mode}, {Position: 1, Value: v, Mode: mode}}})
			save()
		})
	}
	r.chooseFixed(r.w.messages().Label("editor.panel.example", "Example"), w.messages().Label("editor.material.help.example", "Choose a sample response to create using compatible controls in this material."), []string{"charge", "freeze", "wetness", "damage", "corruption"}, x.preset, func(v string) { x.preset = v })
	r.button(r.w.messages().Label("editor.panel.addExampleInput", "Add example input"), w.messages().Label("editor.material.help.createExample", "Create the chosen example input and its parameter tracks in this material."), func() {
		if slices.Contains(inputs, x.preset) {
			w.status(w.messages().Label("editor.panel.thatExampleAlreadyExists", "That example already exists."))
			return
		}
		ex, err := ms.ResponsePreset(w.state, x.preset)
		if err != nil {
			w.report(err)
			return
		}
		x.response = ex.ID
		response = ex
		save()
	})
	for i := range response.Tracks {
		t := &response.Tracks[i]
		r.heading(t.Parameter)
		for j := range t.Keys {
			k := &t.Keys[j]
			r.vector(w.messages().FormatLabel("editor.material.more.key", "Key {index}", localization.Args{"index": j + 1}), w.messages().FormatLabel("editor.material.more.keyPosition", "Sets where this key falls in the input range for {name}. Zero is the minimum and 1 is the maximum.", localization.Args{"name": t.Parameter}), []matrix.Float{k.Position}, func(v []matrix.Float) { k.Position = v[0]; save() })
			if j > 0 {
				r.chooseFixed(r.w.messages().Label("editor.panel.mode", "Mode"), w.messages().Label("editor.material.help.interpolation", "Controls how the previous key reaches this one. Step holds the old value until this key, Linear changes steadily and Smooth eases at both ends."), modes, k.Mode, func(v string) { k.Mode = v; save() })
			}
			if len(k.Value) == 3 && ms.Parameter(&w.state.Doc, t.Parameter).Type == m.Color {
				r.color(w.messages().FormatLabel("editor.material.more.colorKey", "Sets the RGB color of {name} when the input reaches this key. Use the swatch or enter the three components.", localization.Args{"name": t.Parameter}), k.Value, func(v []matrix.Float) { k.Value = v; save() })
			} else {
				r.vector(r.w.messages().Label("editor.material.controls.value", "Value"), w.messages().FormatLabel("editor.material.more.valueKey", "Sets the value sent to {name} when the input reaches this key.", localization.Args{"name": t.Parameter}), k.Value, func(v []matrix.Float) { k.Value = v; save() })
			}
			if len(t.Keys) > 2 {
				r.button(r.w.messages().Label("editor.panel.removeKey", "Remove key"), w.messages().Label("editor.material.help.removeKey", "Delete this key from the track. Each track must keep at least two keys."), func() { t.Keys = slices.Delete(t.Keys, j, j+1); save() })
			}
		}
		r.pair(w.messages().Label("editor.material.help.insertKey", "Insert a key with the sampled value at the current input position, or remove this entire parameter track."), "Key at playhead", func() {
			for j, k := range t.Keys {
				if k.Position == x.value {
					w.status(w.messages().Label("editor.panel.aKeyAlreadyExistsAtThisPoint", "A key already exists at this point."))
					return
				}
				if k.Position > x.value || j == len(t.Keys)-1 {
					v := t.Sample(x.value)
					key := ms.ResponseKey{Position: x.value, Mode: k.Mode, Value: v[:len(k.Value)]}
					if k.Position < x.value {
						j++
					}
					t.Keys = slices.Insert(t.Keys, j, key)
					save()
					return
				}
			}
		}, "Remove track", func() { response.Tracks = slices.Delete(response.Tracks, i, i+1); save() })
	}
}
