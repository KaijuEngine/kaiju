package animation_workspace

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"weak"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

type preview struct {
	program *sequence.Program
	apply   []func(any) error
	restore []func()
	refresh func()
	screens screenPreviews
}

func (w *Workspace) begin() error {
	if w.raw == "" {
		return errors.New("add a key before previewing")
	}
	doc := w.doc
	doc.Root = w.current().ID
	p, err := doc.Compile()
	if err != nil {
		return err
	}
	state := &preview{program: p}
	m := w.manager()
	m.EndPreview()
	dirty := map[*entity_data_binding.EntityDataEntry]*editor_stage_manager.StageEntity{}
	state.refresh = func() {
		for b, e := range dirty {
			data_binding_renderer.Updated(b, weak.Make(w.Host), e)
		}
	}
	state.screens = make(screenPreviews)
	state.restore = append(state.restore, state.screens.destroy)
	for _, sample := range p.Sample(0) {
		e, ok := m.EntityById(cmp.Or(sample.Target, w.owner))
		if !ok {
			return fmt.Errorf("missing target %q", sample.Target)
		}
		var apply func(any) error
		prop := sample.Property
		if strings.HasPrefix(prop, "transform.") {
			read, write := e.Transform.Position, e.Transform.SetPosition
			switch prop {
			case "transform.rotation":
				read, write = e.Transform.Rotation, e.Transform.SetRotation
			case "transform.scale":
				read, write = e.Transform.Scale, e.Transform.SetScale
			}
			original := read()
			state.restore = append(state.restore, func() { write(original) })
			apply = func(value any) error {
				var v matrix.Vec3
				if err := sequence.Assign(reflect.ValueOf(&v).Elem(), value); err != nil {
					return err
				}
				write(v)
				return nil
			}
		} else if key, material := strings.CutPrefix(prop, "material."); material {
			draw, ok := e.StageData.ShaderData.(*rendering.PropertyDrawInstance)
			if !ok {
				return errors.New("preview requires a Studio material")
			}
			original, ok := draw.Property(key)
			if !ok {
				return fmt.Errorf("missing property %s", key)
			}
			state.restore = append(state.restore, func() { draw.SetProperty(key, original) })
			apply = func(v any) error { return draw.SetProperty(key, v) }
		} else if strings.HasPrefix(prop, "ui.") {
			apply, err = state.screens.bind(w, e, prop)
			if err != nil {
				return err
			}
		} else {
			for _, b := range e.DataBindings() {
				key, ok := authoring.SequenceField(prop, b.Gen.RegisterKey)
				if !ok || b.BoundData == nil {
					continue
				}
				if apply != nil {
					return fmt.Errorf("ambiguous %s on %s", prop, e.Name())
				}
				v := go_binding.FieldValue(reflect.ValueOf(b.BoundData).Elem(), key)
				if !v.CanSet() {
					return fmt.Errorf("missing field %s", key)
				}
				original := reflect.ValueOf(v.Interface())
				state.restore = append(state.restore, func() { v.Set(original) })
				apply = func(value any) error { return sequence.Assign(v, value) }
				dirty[b] = e
			}
		}
		if apply == nil {
			return fmt.Errorf("missing %s binding on %s", prop, e.Name())
		}
		state.apply = append(state.apply, apply)
	}
	w.preview = state
	m.RestorePreview = func() {
		w.pause()
		for _, restore := range state.restore {
			restore()
		}
		state.refresh()
		w.preview = nil
	}
	return nil
}
func (w *Workspace) readout(t float64) {
	w.cursor = t
	d := w.current().Duration
	w.el("scrub").UI.ToSlider().SetValueWithoutEvent(float32(t / d))
	w.el("readout").InnerLabel().SetText(fmt.Sprintf("%.3f / %.3f s", t, d))
	w.set("time", number(t))
}
func (w *Workspace) pause() { w.playing = false; w.el("play").InnerLabel().SetText("Play") }
func (w *Workspace) stop() {
	if w.preview != nil {
		w.manager().EndPreview()
	}
}
func (w *Workspace) seek(t float64) {
	if w.preview == nil {
		if err := w.begin(); err != nil {
			w.status(err.Error())
			return
		}
	}
	for i, s := range w.preview.program.Sample(t) {
		if w.track >= 0 {
			track := w.current().Tracks[w.track]
			if s.Property == track.Property && s.Target == track.Target {
				w.set("value", displayValue(s.Value))
			}
		}
		if err := w.preview.apply[i](s.Value); err != nil {
			w.stop()
			w.status(err.Error())
			return
		}
	}
	w.preview.screens.seek(t)
	w.preview.refresh()
	w.readout(t)
}
func (w *Workspace) play() {
	if w.playing {
		w.pause()
		return
	}
	if w.cursor >= w.current().Duration {
		w.cursor = 0
	}
	w.seek(w.cursor)
	if w.preview == nil {
		return
	}
	w.elapsed = w.cursor
	w.playing = true
	w.el("play").InnerLabel().SetText("Pause")
}
func (w *Workspace) Update(dt float64) {
	if w.IsBlurred || w.UiMan.IsUpdateDisabled() {
		return
	}
	v := w.ed.StageView()
	if w.releaseCamera == nil {
		v.SyncStageViewport()
	} else {
		size := w.el("view").UI.Layout().PixelSize()
		v.PinCameraPreview(min(4096, max(64, int(size[0]))), min(4096, max(64, int(size[1]))))
	}
	if !w.IsFocusedOnInput() && !w.UiMan.Group.HasRequests() {
		if w.releaseCamera == nil {
			v.Camera().Update(w.Host, dt)
		}
		for _, key := range w.Host.Window.Keyboard.KeyPresses() {
			if key.Key == hid.KeyboardKeyEscape {
				w.stop()
				return
			}
		}
	}
	if w.playing && w.preview != nil {
		p := w.preview.program
		w.elapsed += dt * p.Root.Speed
		w.seek(p.PlaybackTime(w.elapsed))
		if p.Root.Mode == "once" && w.elapsed >= p.Root.Duration {
			w.pause()
		}
	}
}
