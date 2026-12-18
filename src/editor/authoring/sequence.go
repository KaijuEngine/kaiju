package authoring

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/sequence"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func sequenceIndex(e *entity) (int, error) {
	idx := -1
	for i, b := range e.DataBinding {
		if b.RegistraionKey == sequence.BindingKey {
			if idx >= 0 {
				return -1, fmt.Errorf("multiple sequences on %q", e.Name)
			}
			idx = i
		}
	}
	return idx, nil
}

func (d *Document) sequenceOperation(name, id string, a args) (any, error) {
	l, err := d.find(id)
	if err != nil {
		return nil, err
	}
	e := l.get()
	idx, err := sequenceIndex(e)
	if err != nil {
		return nil, err
	}
	if idx < 0 && name != "animation.save_sequence" {
		return nil, fmt.Errorf("no sequence on %q", e.Name)
	}
	switch name {
	case "animation.sequence":
		raw, _ := e.DataBinding[idx].Fields["Sequence"].(string)
		return sequence.Decode(raw)
	case "animation.sample_sequence":
		t, err := timelineSeconds(a["time"])
		if err != nil {
			return nil, err
		}
		doc, err := d.checkedSequence(e)
		if err != nil {
			return nil, err
		}
		return doc.Sample(t), nil
	}
	if e.Locked {
		return nil, fmt.Errorf("entity %q is locked", e.Name)
	}
	if name == "animation.remove_sequence" {
		e.DataBinding = slices.Delete(e.DataBinding, idx, idx+1)
		e.RawDataBinding = nil
		return true, nil
	}
	raw, err := json.Marshal(a["document"])
	if err != nil {
		return nil, err
	}
	doc, err := sequence.Decode(string(raw))
	if err != nil {
		return nil, err
	}
	if err = d.checkTracks(e, doc, true); err != nil {
		return nil, err
	}
	b := stages.EntityDataBinding{RegistraionKey: sequence.BindingKey, Fields: args{"Sequence": string(raw)}}
	if idx < 0 {
		e.DataBinding = append(e.DataBinding, b)
	} else {
		e.DataBinding[idx] = b
	}
	e.RawDataBinding = nil
	return doc, nil
}

func (d *Document) checkedSequence(e *entity) (sequence.Document, error) {
	idx, err := sequenceIndex(e)
	if err != nil {
		return sequence.Document{}, err
	}
	if idx < 0 {
		return sequence.Document{}, errors.New("no sequence")
	}
	raw, _ := e.DataBinding[idx].Fields["Sequence"].(string)
	doc, err := sequence.Decode(raw)
	if err != nil {
		return doc, err
	}
	return doc, d.checkTracks(e, doc, false)
}

// Check the resolved targets after substituting child clip bindings. Unbound
// tracks in the library may be intended for a different type of entity.
func (d *Document) checkTracks(owner *entity, doc sequence.Document, editing bool) error {
	for _, t := range doc.Tracks() {
		id := cmp.Or(t.Target, owner.Id)
		l, err := d.find(id)
		if err != nil || l.id() != id {
			return fmt.Errorf("%s needs a Stage entity ID, missing %q", t.Property, id)
		}
		e := l.get()
		if editing && e.Locked {
			return fmt.Errorf("target %q is locked", e.Name)
		}
		if err := d.checkTrack(e, t); err != nil {
			return fmt.Errorf("%s on %q: %w", t.Property, e.Name, err)
		}
	}
	return nil
}

// SequenceField maps a track to its inspector binding. Audio sources share
// the same volume control and must be unambiguous.
func SequenceField(property, key string) (string, bool) {
	kind, field := sequence.Field(property)
	alias := cmp.Or(componentNames[key], key)
	if strings.HasPrefix(property, "audio.") {
		return "Volume", alias == "music" || alias == "sound"
	}
	if strings.HasPrefix(property, "ui.") {
		return "", alias == "ui"
	}
	return field, kind != "" && (kind == alias || kind == key)
}

func (d *Document) checkTrack(e *entity, t sequence.Track) error {
	if t.Property == "event" {
		return nil
	}
	if strings.HasPrefix(t.Property, "transform.") {
		for _, b := range e.DataBinding {
			if b.RegistraionKey == tween.TimelineBindingKey() || componentNames[b.RegistraionKey] == "tween" || componentNames[b.RegistraionKey] == "rigidbody" {
				return errors.New("transform already controlled by a timeline, tween or physics")
			}
		}
		return nil
	}
	if field, ok := strings.CutPrefix(t.Property, "material."); ok {
		instance, err := d.propertyInstance(e)
		if err != nil {
			return err
		}
		draw, ok := instance.(*rendering.PropertyDrawInstance)
		if !ok {
			return errors.New("choose a mesh with a Studio material")
		}
		for _, p := range draw.Properties() {
			if p.ID != field || !p.Visible || !p.Active {
				continue
			}
			for i, k := range t.Keys {
				if _, err := p.Value(k.Value); err != nil {
					return err
				}
				if (p.Type == "int" || p.Type == "uint") && i+1 < len(t.Keys) && !p.Boolean && k.Interpolation != "step" {
					return errors.New("integer material inputs require step")
				}
			}
			return nil
		}
		return fmt.Errorf("missing material input %q", field)
	}
	var bindings []stages.EntityDataBinding
	for _, b := range e.DataBinding {
		if _, ok := SequenceField(t.Property, b.RegistraionKey); ok {
			bindings = append(bindings, b)
		}
	}
	if t.Property == "audio.play" {
		for _, k := range t.Keys {
			if !slices.ContainsFunc(bindings, func(b stages.EntityDataBinding) bool { return b.Fields["Trigger"] == k.Value }) {
				return fmt.Errorf("missing audio trigger %q", k.Value)
			}
		}
		return nil
	}
	if len(bindings) != 1 {
		return fmt.Errorf("expected one matching component, found %d", len(bindings))
	}
	b := bindings[0]
	if strings.HasPrefix(t.Property, "ui.") {
		return d.checkUITrack(b, t.Property)
	}
	field, _ := SequenceField(t.Property, b.RegistraionKey)
	if strings.HasPrefix(t.Property, "component.") {
		if d.Bindings == nil {
			bindings, err := d.ComponentBindings(context.Background())
			if err != nil {
				return err
			}
			d.Bindings = bindings
		}
		schema, _, err := d.componentLayout(b.RegistraionKey)
		if err != nil {
			return err
		}
		f, ok := schema.Field(field)
		if !ok {
			return fmt.Errorf("missing field %s", field)
		}
		return sequence.ValidateField(t, f)
	}
	if strings.HasPrefix(t.Property, "sprite.rig") {
		s, err := d.SpriteSettings(b)
		if err != nil {
			return err
		}
		doc, err := s.Source(d.spriteBytes)
		if err != nil {
			return err
		}
		if doc.Rig == nil {
			return errors.New("sprite track requires a rig")
		}
		if field == "RigTime" && s.RigSpeed != 0 {
			return errors.New("set RigSpeed to 0 before animating RigTime")
		}
	}
	if t.Property == "sprite.region" || t.Property == "sprite.variation" || t.Property == "sprite.layer" || strings.HasPrefix(t.Property, "sprite.rig") {
		b.Fields = maps.Clone(b.Fields)
		for _, key := range t.Keys {
			b.Fields[field] = key.Value
			if _, _, _, err := d.spriteParts(b); err != nil {
				return err
			}
		}
	}
	if t.Property == "sprite.material" {
		for _, k := range t.Keys {
			if id, _ := k.Value.(string); id != "" {
				if _, err := d.asset(id, "Material"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// SampleSequence writes only into a detached description. Preview, headless
// rendering and the workspace all sample silently, including backwards seeks.
func (d *Document) SampleSequence(id string, seconds float64) error {
	l, err := d.find(id)
	if err != nil {
		return err
	}
	doc, err := d.checkedSequence(l.get())
	if err != nil {
		return err
	}
	for _, s := range doc.Sample(seconds) {
		target, err := d.find(cmp.Or(s.Target, l.id()))
		if err != nil {
			return err
		}
		e := target.get()
		if field, ok := strings.CutPrefix(s.Property, "material."); ok {
			if err := d.editProperties(e, args{field: s.Value}); err != nil {
				return err
			}
			continue
		}
		var dst *matrix.Vec3
		switch s.Property {
		case "transform.position":
			dst = &e.Position
		case "transform.rotation":
			dst = &e.Rotation
		case "transform.scale":
			dst = &e.Scale
		}
		if dst != nil {
			if err := sequence.Assign(reflect.ValueOf(dst).Elem(), s.Value); err != nil {
				return err
			}
			continue
		}
		for i, b := range e.DataBinding {
			field, ok := SequenceField(s.Property, b.RegistraionKey)
			if !ok || field == "" {
				continue
			}
			_, typ, err := d.componentLayout(cmp.Or(componentNames[b.RegistraionKey], b.RegistraionKey))
			if err != nil {
				return err
			}
			val := go_binding.FieldValue(reflect.New(typ).Elem(), field)
			if err = sequence.Assign(val, s.Value); err != nil {
				return err
			}
			if b.Fields == nil {
				e.DataBinding[i].Fields = args{}
			}
			e.DataBinding[i].Fields[field] = val.Interface()
		}
	}
	return nil
}
