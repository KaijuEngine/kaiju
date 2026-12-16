package codegen

import (
	"encoding/json"
	"errors"
	"reflect"
)

// Only cache the output of discovery, never a live registration. Component
// layouts are anonymous structs, but engine types inside them must retain
// their exact Go identities. StructOf also needs the private marker on
// components with no editable fields.
type cachedComponent struct {
	Header GeneratedType
	Layout cachedLayout
}

type cachedLayout struct {
	Type      string
	Length    int           `json:",omitempty"`
	Key, Elem *cachedLayout `json:",omitempty"`
	Fields    []cachedField `json:",omitempty"`
}

type cachedField struct {
	Name, PkgPath string
	Tag           reflect.StructTag
	Layout        *cachedLayout
	Enum          map[string]json.RawMessage `json:",omitempty"`
}

func cacheLayout(t reflect.Type) *cachedLayout {
	if t.Name() != "" {
		name := t.Name()
		if t.PkgPath() != "" {
			name = t.PkgPath() + "." + name
		}
		return &cachedLayout{Type: name}
	}
	l := &cachedLayout{Type: t.Kind().String()}
	switch t.Kind() {
	case reflect.Struct:
		for f := range t.Fields() {
			l.Fields = append(l.Fields, cachedField{Name: f.Name, PkgPath: f.PkgPath, Tag: f.Tag, Layout: cacheLayout(f.Type)})
		}
	case reflect.Map:
		l.Key, l.Elem = cacheLayout(t.Key()), cacheLayout(t.Elem())
	case reflect.Array:
		l.Length = t.Len()
		fallthrough
	case reflect.Pointer, reflect.Slice:
		l.Elem = cacheLayout(t.Elem())
	}
	return l
}

func (l *cachedLayout) restore() reflect.Type {
	switch l.Type {
	case "struct":
		fields := make([]reflect.StructField, len(l.Fields))
		for i, f := range l.Fields {
			fields[i] = reflect.StructField{Name: f.Name, PkgPath: f.PkgPath, Tag: f.Tag, Type: f.Layout.restore()}
		}
		return reflect.StructOf(fields)
	case "map":
		return reflect.MapOf(l.Key.restore(), l.Elem.restore())
	case "array":
		return reflect.ArrayOf(l.Length, l.Elem.restore())
	case "slice":
		return reflect.SliceOf(l.Elem.restore())
	case "ptr":
		return reflect.PointerTo(l.Elem.restore())
	}
	for _, t := range primitives {
		if t.Name() == l.Type {
			return t
		}
	}
	return registry[l.Type]
}

// MarshalDiscovery snapshots a successful Discover result for the inspector.
func MarshalDiscovery(data []GeneratedType) ([]byte, error) {
	components := make([]cachedComponent, len(data))
	for i, g := range data {
		if g.Type == nil || g.Type.Name() != "" || g.Type.Kind() != reflect.Struct {
			return nil, errors.New("expected a generated component layout")
		}
		layout := cacheLayout(g.Type)
		for j, field := range g.FieldGens {
			if field.EnumValues == nil {
				continue
			}
			values := make(map[string]json.RawMessage, len(field.EnumValues))
			for name, v := range field.EnumValues {
				raw, err := json.Marshal(v)
				if err != nil {
					return nil, err
				}
				values[name] = raw
			}
			layout.Fields[j].Enum = values
		}
		g.Type, g.Fields, g.FieldGens = nil, nil, nil
		components[i] = cachedComponent{Header: g, Layout: *layout}
	}
	return json.Marshal(components)
}

// Keep the primitive types returned by enumValues. Unmarshalling into any
// would turn integers into float64, losing precision for 64-bit values.
func (f cachedField) enumValues(t reflect.Type) (map[string]any, error) {
	if len(f.Enum) == 0 {
		return nil, nil
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		t = reflect.TypeFor[int64]()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		t = reflect.TypeFor[uint64]()
	case reflect.String:
		t = reflect.TypeFor[string]()
	case reflect.Bool:
		t = reflect.TypeFor[bool]()
	case reflect.Float32:
		t = reflect.TypeFor[float32]()
	case reflect.Float64:
		t = reflect.TypeFor[float64]()
	default:
		return nil, errors.New("invalid cached enum type")
	}
	values := make(map[string]any, len(f.Enum))
	for key, raw := range f.Enum {
		value := reflect.New(t)
		if err := json.Unmarshal(raw, value.Interface()); err != nil {
			return nil, err
		}
		values[key] = value.Elem().Interface()
	}
	return values, nil
}

// UnmarshalDiscovery recreates exactly the storage used by componentLayout
// and luaComponent. A malformed layout or missing registry entry is a miss.
func UnmarshalDiscovery(raw []byte) (data []GeneratedType, err error) {
	defer func() {
		if recover() != nil {
			data, err = nil, errors.New("invalid cached component layout")
		}
	}()
	var components []cachedComponent
	if err = json.Unmarshal(raw, &components); err != nil {
		return nil, err
	}
	for _, c := range components {
		g := c.Header
		if c.Layout.Type != "struct" || g.RegisterKey == "" || g.Name == "" || len(c.Layout.Fields) == 0 {
			return nil, errors.New("invalid cached component")
		}
		g.Type = c.Layout.restore()
		for i, f := range c.Layout.Fields {
			field := g.Type.Field(i)
			if !field.IsExported() {
				continue
			}
			g.Fields = append(g.Fields, field)
			if g.Lua != nil {
				continue
			}
			values, err := f.enumValues(field.Type)
			if err != nil {
				return nil, err
			}
			g.FieldGens = append(g.FieldGens, GeneratedType{EnumValues: values})
		}
		data = append(data, g)
	}
	return data, nil
}
