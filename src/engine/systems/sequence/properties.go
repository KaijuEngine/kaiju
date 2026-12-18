package sequence

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	cs "kaijuengine.com/engine/component_schema"
)

type property struct {
	owner, field string
	kind         cs.Kind
}

var properties = map[string]property{
	"transform.position": {"transform", "Position", cs.Vec3},
	"transform.rotation": {"transform", "Rotation", cs.Vec3},
	"transform.scale":    {"transform", "Scale", cs.Vec3},
	"sprite.region":      {"sprite", "Region", cs.String},
	"sprite.tint":        {"sprite", "Tint", cs.Color},
	"sprite.opacity":     {"sprite", "Opacity", cs.Float},
	"sprite.variation":   {"sprite", "Variation", cs.String},
	"sprite.layer":       {"sprite", "Layer", cs.String},
	"sprite.material":    {"sprite", "Material", cs.String},
	"sprite.rigPose":     {"sprite", "RigPose", cs.String},
	"sprite.rigClip":     {"sprite", "RigClip", cs.String},
	"sprite.rigTime":     {"sprite", "RigTime", cs.Float},
	"sprite.rigBlend":    {"sprite", "RigBlend", cs.Float},
	"sprite.rigAdditive": {"sprite", "RigAdditive", cs.Float},
	"camera.fov":         {"camera", "FOV", cs.Float},
	"camera.width":       {"camera", "Width", cs.Float},
	"camera.height":      {"camera", "Height", cs.Float},
	"light.color":        {"light", "Diffuse", cs.Vec3},
	"light.intensity":    {"light", "Intensity", cs.Float},
	"audio.volume":       {"audio", "Volume", cs.Float},
	"audio.play":         {"audio", "Trigger", cs.String},
	"event":              {"", "", cs.String},
}

func split(name, prefix string) (string, string) {
	s, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return "", ""
	}
	i := strings.LastIndexByte(s, '.')
	if i <= 0 || !validID(s[:i]) || !validID(s[i+1:]) {
		return "", ""
	}
	return s[:i], s[i+1:]
}

// Field maps a track to its owning component and stable authored field key.
func Field(name string) (string, string) {
	if p, ok := properties[name]; ok {
		return p.owner, p.field
	}
	if key, ok := strings.CutPrefix(name, "material."); ok && validID(key) {
		return "material", key
	}
	return split(name, "component.")
}

func UI(name string) (string, string) { return split(name, "ui.") }
func IsEvent(property string) bool    { return property == "event" || property == "audio.play" }

func normalize(v any) (any, cs.Kind) {
	x := reflect.ValueOf(v)
	switch x.Kind() {
	case reflect.Bool:
		return x.Bool(), cs.Bool
	case reflect.String:
		return x.String(), cs.String
	case reflect.Array, reflect.Slice:
		if x.Len() < 2 || x.Len() > 4 {
			return nil, ""
		}
		a := make([]any, x.Len())
		for i := range a {
			n, ok := number(x.Index(i).Interface())
			if !ok {
				return nil, ""
			}
			a[i] = n
		}
		return a, []cs.Kind{cs.Vec2, cs.Vec3, cs.Vec4}[len(a)-2]
	}
	if n, ok := number(v); ok {
		return n, cs.Float
	}
	return nil, ""
}

func number(v any) (float64, bool) {
	x := reflect.ValueOf(v)
	if !x.IsValid() || !x.CanConvert(reflect.TypeFor[float64]()) {
		return 0, false
	}
	n := x.Convert(reflect.TypeFor[float64]()).Float()
	return n, math.Abs(n) <= math.MaxFloat32
}

func validateTrack(t Track, duration float64) error {
	if t.Target != "" && !validID(t.Target) || len(t.Keys) == 0 {
		return errors.New("invalid target or empty key list")
	}
	p, ok := properties[t.Property]
	if !ok {
		if _, name := UI(t.Property); name == "reveal" || name == "opacity" || name == "portrait" {
			p.kind = cs.Float
		} else if id, _ := Field(t.Property); id == "" {
			return errors.New("unknown property")
		}
	}
	if p.kind == cs.Color {
		p.kind = cs.Vec4
	}
	for i, k := range t.Keys {
		if !(k.Time >= 0 && k.Time <= duration) || i > 0 && k.Time <= t.Keys[i-1].Time {
			return errors.New("keys need unique increasing times within clip duration")
		}
		v, kind := normalize(k.Value)
		if p.kind == "" {
			p.kind = kind
		}
		if kind == "" || kind != p.kind {
			return fmt.Errorf("key %d needs %s", i+1, p.kind)
		}
		if IsEvent(t.Property) && !validID(v.(string)) {
			return errors.New("missing event or audio trigger")
		}
		if n, ok := v.(float64); ok {
			switch t.Property {
			case "light.intensity":
				if n < 0 {
					return errors.New("negative intensity")
				}
			case "camera.width", "camera.height":
				if n <= 0 {
					return errors.New("camera extent must be positive")
				}
			case "camera.fov":
				if n <= 0 || n >= 180 {
					return errors.New("camera FOV outside (0,180)")
				}
			default:
				if (t.Property == "sprite.opacity" || t.Property == "audio.volume" || strings.HasPrefix(t.Property, "ui.")) && (n < 0 || n > 1) {
					return errors.New("expected normalized value in [0,1]")
				}
			}
		}
		switch k.Interpolation {
		case "", "step":
		case "linear", "smooth":
			if kind == cs.Bool || kind == cs.String {
				return errors.New("discrete keys require step interpolation")
			}
		case "bezier":
			if t.Property != "transform.position" || i+1 == len(t.Keys) || k.Out == nil || t.Keys[i+1].In == nil {
				return errors.New("bezier position needs an outgoing and following incoming control point")
			}
		default:
			return fmt.Errorf("unknown interpolation %q", k.Interpolation)
		}
		if k.In != nil && (k.In.IsInf(0) || k.In.IsNaN() || i == 0 || t.Keys[i-1].Interpolation != "bezier") || k.Out != nil && (k.Out.IsInf(0) || k.Out.IsNaN() || k.Interpolation != "bezier") {
			return errors.New("invalid or unused bezier control point")
		}
	}
	return nil
}

// ValidateField is shared by Stage authoring and the runtime. Only direct,
// explicitly animatable component fields can be written.
func ValidateField(t Track, f cs.Field) error {
	if !f.Animatable {
		return fmt.Errorf("field %q is not animatable", f.Name)
	}
	for i, k := range t.Keys {
		v, kind := normalize(k.Value)
		if kind != f.Kind && !(f.Kind == cs.Color && kind == cs.Vec4) && !(f.Kind.IsNumber() && kind == cs.Float) {
			return fmt.Errorf("expected %s value for %q", f.Kind, f.Name)
		}
		if f.Kind == cs.Int || f.Kind == cs.Uint || len(f.Enum) > 0 {
			if i+1 < len(t.Keys) && k.Interpolation != "step" {
				return fmt.Errorf("use step keys for %q", f.Name)
			}
		}
		if n, ok := v.(float64); ok {
			if (f.Kind == cs.Int || f.Kind == cs.Uint) && (math.Trunc(n) != n || math.Abs(n) > 1<<53 || f.Kind == cs.Uint && n < 0) {
				return errors.New("expected exact integer")
			}
			var lo, hi float64
			if json.Unmarshal(f.Min, &lo) == nil && n < lo || json.Unmarshal(f.Max, &hi) == nil && n > hi {
				return fmt.Errorf("value outside bounds of %q", f.Name)
			}
		}
		if len(f.Enum) > 0 {
			found := false
			for _, raw := range f.Enum {
				var item any
				if json.Unmarshal(raw, &item) == nil && reflect.DeepEqual(item, v) {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("unknown enum value for %q", f.Name)
			}
		}
		if s, ok := v.(string); ok && len(f.Options) > 0 && !slices.Contains(f.Options, s) {
			return fmt.Errorf("unknown option for %q", f.Name)
		}
	}
	return nil
}

// Assign writes normalized samples with range checks, without relying on
// implicit numeric truncation or JSON serialization in the animation loop.
func Assign(dst reflect.Value, value any) error {
	if !dst.CanSet() {
		return errors.New("missing or read-only field")
	}
	switch v := value.(type) {
	case string:
		if dst.Kind() == reflect.String {
			dst.SetString(v)
			return nil
		}
	case bool:
		if dst.Kind() == reflect.Bool {
			dst.SetBool(v)
			return nil
		}
	case float64:
		switch dst.Kind() {
		case reflect.Float32, reflect.Float64:
			if math.Abs(v) <= math.MaxFloat32 {
				dst.SetFloat(v)
				return nil
			}
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if math.Abs(v) <= 1<<53 && v == math.Trunc(v) && !dst.OverflowInt(int64(v)) {
				dst.SetInt(int64(v))
				return nil
			}
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			if v >= 0 && v <= 1<<53 && v == math.Trunc(v) && !dst.OverflowUint(uint64(v)) {
				dst.SetUint(uint64(v))
				return nil
			}
		}
	case []any:
		if dst.Kind() == reflect.Array && len(v) == dst.Len() {
			for i, n := range v {
				if err := Assign(dst.Index(i), n); err != nil {
					return err
				}
			}
			return nil
		}
	}
	return fmt.Errorf("cannot assign %v to %s", value, dst.Type())
}
