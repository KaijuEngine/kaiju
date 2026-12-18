package engine_entity_data_sequence

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/systems/sequence"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type address struct{ target, property string }
type binding struct {
	entity *engine.Entity
	check  func() bool
	read   func() any
	write  func(any) error
	last   any
	sprite *sprite.SpriteRendererEntityData
}

func unique[T any](e *engine.Entity, key string) *T {
	data := e.NamedData(key)
	if len(data) != 1 {
		return nil
	}
	v, _ := data[0].(*T)
	return v
}

func (b *binding) field(v reflect.Value) {
	b.read = v.Interface
	b.write = func(value any) error { return sequence.Assign(v, value) }
}

func bind(h *engine.Host, e *engine.Entity, t sequence.Track) (*binding, error) {
	b := &binding{entity: e}
	owner, key := sequence.Field(t.Property)
	if id, prop := sequence.UI(t.Property); id != "" {
		p := unique[presentationLink](e, presentationKey)
		if p == nil || p.Presentation == nil {
			return nil, errors.New("missing UI document")
		}
		b.check = func() bool { return p.Presentation != nil }
		b.write = func(v any) error { return p.ApplyPresentation(id, prop, matrix.Float(v.(float64))) }
		return b, nil
	}
	kind := owner
	if strings.HasPrefix(t.Property, "component.") {
		kind = "component"
	}
	switch kind {
	case "transform":
		b.check = func() bool {
			_, rigid := h.Physics().RigidBody(e)
			return !rigid && tween.TimelineFor(e) == nil && len(e.NamedData(tween.BindingKey())) == 0
		}
		if !b.check() {
			return nil, errors.New("physics or an existing timeline owns this transform")
		}
		tr := &e.Transform
		get, set := tr.Position, tr.SetPosition
		switch key {
		case "Rotation":
			get, set = tr.Rotation, tr.SetRotation
		case "Scale":
			get, set = tr.Scale, tr.SetScale
		}
		b.read = func() any { return get() }
		b.write = func(value any) error {
			var v matrix.Vec3
			if err := sequence.Assign(reflect.ValueOf(&v).Elem(), value); err != nil {
				return err
			}
			set(v)
			return nil
		}
	case "sprite":
		s := sprite.RuntimeFor(e)
		if s == nil {
			return nil, errors.New("missing Sprite Renderer")
		}
		selection := key == "Region" || key == "Variation" || key == "Layer"
		if s.Clip != "" && selection {
			return nil, errors.New("frame animation owns this sprite selection")
		}
		if key == "RigTime" && s.RigSpeed != 0 {
			return nil, errors.New("set RigSpeed to 0 before animating RigTime")
		}
		b.sprite = s
		b.read = reflect.ValueOf(s).Elem().FieldByName(key).Interface
		b.check = func() bool { return sprite.RuntimeFor(e) == s && (!selection || s.Clip == "") }
	case "light":
		l := unique[light.LightModule](e, "LightModule")
		if l == nil {
			return nil, errors.New("missing light")
		}
		b.field(reflect.ValueOf(&l.Data).Elem().FieldByName(key))
	case "camera":
		c := unique[camera.CameraModule](e, "CameraModule")
		if c == nil {
			return nil, errors.New("missing camera")
		}
		b.read = func() any { return reflect.ValueOf(c.Projection()).FieldByName(key).Interface() }
		b.write = func(v any) error {
			a := c.Projection()
			if err := sequence.Assign(reflect.ValueOf(&a).Elem().FieldByName(key), v); err != nil {
				return err
			}
			c.SetProjection(a.FOV, a.Width, a.Height)
			return nil
		}
	case "audio":
		players := append([]any(nil), e.NamedData(audio.SoundBindingKey())...)
		players = append(players, e.NamedData(audio.MusicBindingKey())...)
		if len(players) != 1 {
			return nil, errors.New("audio volume needs one live source")
		}
		player, ok := players[0].(*audio.Player)
		if !ok {
			return nil, errors.New("missing audio player")
		}
		b.read = func() any { return player.Volume() }
		b.write = func(v any) error { player.SetVolume(float32(v.(float64))); return nil }
	case "material":
		draw, ok := e.ShaderData().(*rendering.PropertyDrawInstance)
		if !ok || draw.IsDestroyed() {
			return nil, errors.New("missing Material Studio mesh instance")
		}
		if _, ok := draw.Property(key); !ok {
			return nil, fmt.Errorf("missing material input %q", key)
		}
		for _, f := range draw.Properties() {
			if f.ID != key {
				continue
			}
			if !f.Visible || !f.Active {
				return nil, fmt.Errorf("material input %q is not exposed", key)
			}
			for i, k := range t.Keys {
				if _, err := f.Value(k.Value); err != nil {
					return nil, err
				}
				if (f.Type == "int" || f.Type == "uint") && i+1 < len(t.Keys) && k.Interpolation != "step" && !f.Boolean {
					return nil, errors.New("integer material inputs require stepped keys")
				}
			}
		}
		b.check = func() bool { return !draw.IsDestroyed() && draw == e.ShaderData() }
		b.read = func() any { v, _ := draw.Property(key); return v }
		b.write = func(v any) error { return draw.SetProperty(key, v) }
	default:
		if !strings.HasPrefix(t.Property, "component.") {
			return nil, errors.New("unknown property")
		}
		ref := engine.RefComponentID(e, owner)
		value, ok := ref.Get()
		if !ok {
			return nil, fmt.Errorf("missing or ambiguous component %q", owner)
		}
		obj := reflect.ValueOf(value).Elem()
		schema, err := go_binding.RegisteredSchema(owner, obj.Type())
		if err != nil {
			return nil, err
		}
		f, ok := schema.Field(key)
		if !ok {
			return nil, fmt.Errorf("missing field %q", key)
		}
		if err := sequence.ValidateField(t, f); err != nil {
			return nil, err
		}
		field := go_binding.FieldValue(obj, key)
		if !field.CanSet() {
			return nil, errors.New("missing or read-only component field")
		}
		for _, k := range t.Keys {
			if err := sequence.Assign(reflect.New(field.Type()).Elem(), k.Value); err != nil {
				return nil, err
			}
		}
		b.check = func() bool { _, valid := ref.Get(); return valid }
		b.field(field)
	}
	return b, nil
}

func syncPose(e *engine.Entity) {
	if c := unique[camera.CameraModule](e, "CameraModule"); c != nil {
		c.SyncPose()
	}
	if l := unique[light.LightModule](e, "LightModule"); l != nil {
		l.SyncPose()
	}
}
