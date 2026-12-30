package codegen

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/lua"
	"kaijuengine.com/matrix"
)

// LuaSource is the exact source snapshot validated for this build. No source
// files or paths outside the project are needed by a deployed game.
type LuaSource struct {
	Path, Text string
	Types      []string
}

func discoverLua(ctx context.Context, dir string) ([]GeneratedType, error) {
	var result []GeneratedType
	var errs []error
	var L *lua.State
	defer func() {
		if L != nil {
			L.Close()
		}
	}()
	err := filepath.WalkDir(filepath.Join(dir, "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".component.lua") {
			return nil
		}
		if L == nil {
			L = lua.LuaL_NewState()
			if L == nil {
				return errors.New("cannot initialize Lua compiler")
			}
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		g, err := luaComponent(L, filepath.ToSlash(rel), src)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", rel, err))
		} else {
			result = append(result, g)
		}
		return nil
	})
	return result, errors.Join(append(errs, err)...)
}

func luaComponent(L *lua.State, path string, source []byte) (GeneratedType, error) {
	var g GeneratedType
	obj, hooks, err := readDeclaration(L, path, source)
	if err != nil {
		return g, err
	}
	var decl struct {
		ID         string                            `json:"id"`
		Name       string                            `json:"name"`
		Version    int                               `json:"version"`
		Fields     map[string]component_schema.Field `json:"fields"`
		Migrations []component_schema.Migration      `json:"migrations"`
	}
	decl.Version = 1
	if fields, ok := obj["fields"].(map[string]any); ok {
		for _, field := range fields {
			if err := normalizeLuaField(field); err != nil {
				return g, err
			}
		}
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return g, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&decl); err != nil {
		return g, err
	}
	if decl.ID == "" || strings.ContainsAny(decl.ID, " \t\r\n") {
		return g, errors.New("expected a stable component id without whitespace")
	}
	if decl.Name == "" {
		decl.Name = decl.ID
	}
	if len(decl.Fields) > 255 {
		return g, errors.New("POD archives support at most 255 editable fields")
	}
	sum := sha256.Sum256([]byte(decl.ID))
	g = GeneratedType{
		Name: fmt.Sprintf("KaijuLua%x", sum[:12]), Pkg: "main", PkgPath: "main", MainPackage: true,
		RegisterKey: decl.ID, AutoRegister: true, Lifecycle: hooks,
		Lua: &LuaSource{Path: path, Text: string(source)},
	}
	meta := go_binding.Metadata{Name: decl.Name, Version: decl.Version, Migrations: decl.Migrations, LuaFields: make([]component_schema.Field, 0, len(decl.Fields))}
	var slots []reflect.StructField
	for i, key := range slices.Sorted(maps.Keys(decl.Fields)) {
		f := decl.Fields[key]
		if key == "entity" || f.Name != "" {
			return g, fmt.Errorf("invalid field %q: use the table key as the field name and reserve entity for the owner", key)
		}
		f.Name = key
		if err := f.Validate(); err != nil {
			return g, fmt.Errorf("field %s: %w", key, err)
		}
		t, goType := luaFieldStorage(f)
		if t == nil {
			return g, fmt.Errorf("field %s: unsupported Lua field type %q (%s)", key, f.Kind, f.ContentType)
		}
		if err := checkLuaDefaults(t, f); err != nil {
			return g, err
		}
		meta.LuaFields = append(meta.LuaFields, f)
		g.Lua.Types = append(g.Lua.Types, goType)
		slots = append(slots, reflect.StructField{Name: fmt.Sprintf("F%d", i), Type: t, Tag: reflect.StructTag(fmt.Sprintf("field:%q", key))})
	}
	// Match the inspector's generated POD type identity, including when
	// two Lua components have identical or empty editable layouts.
	if len(slots) == 0 {
		slots = []reflect.StructField{{Name: "_", PkgPath: "main", Type: reflect.TypeFor[struct{}]()}}
	}
	slots[0].Tag += reflect.StructTag(fmt.Sprintf(" kaijuComponent:%q", "main."+g.Name))
	g.Type = reflect.StructOf(slots)
	for i := range meta.LuaFields {
		g.Fields = append(g.Fields, g.Type.Field(i))
	}
	raw, err = json.Marshal(meta)
	if err != nil {
		return g, err
	}
	g.Metadata = string(raw)
	c, err := g.ComponentSchema()
	if err != nil {
		return g, err
	}
	return g, c.Validate()
}

// Check even the element of an initially empty list. This catches
// malformed defaults before an artist tries adding the first record.
func checkLuaDefaults(t reflect.Type, f component_schema.Field) error {
	if f.Default != nil {
		if err := go_binding.ApplyDefault(reflect.New(t).Elem(), f); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	if f.Element != nil {
		return checkLuaDefaults(t.Elem(), *f.Element)
	}
	for i, c := range f.Fields {
		if err := checkLuaDefaults(t.Field(i).Type, c); err != nil {
			return err
		}
	}
	return nil
}

// Go type spellings are selected only from known runtime types. Lua keys
// and arbitrary script text are never interpolated as Go identifiers.
func luaFieldStorage(f component_schema.Field) (reflect.Type, string) {
	switch f.Kind {
	case component_schema.List, component_schema.Array:
		if f.Element == nil {
			return nil, ""
		}
		elem, spelling := luaFieldStorage(*f.Element)
		if elem == nil {
			return nil, ""
		}
		if f.Kind == component_schema.List {
			return reflect.SliceOf(elem), "[]" + spelling
		}
		if f.Length < 0 || f.Length > 65535 || uintptr(f.Length)*elem.Size() > 16<<20 {
			return nil, ""
		}
		return reflect.ArrayOf(f.Length, elem), fmt.Sprintf("[%d]%s", f.Length, spelling)
	case component_schema.Struct:
		if len(f.Fields) == 0 || len(f.Fields) > 255 {
			return nil, ""
		}
		var slots []reflect.StructField
		var code strings.Builder
		code.WriteString("struct {")
		for i, child := range f.Fields {
			t, name := luaFieldStorage(child)
			if t == nil {
				return nil, ""
			}
			slot := reflect.StructField{Name: fmt.Sprintf("F%d", i), Type: t, Tag: reflect.StructTag(fmt.Sprintf("field:%q", child.Name))}
			slots = append(slots, slot)
			fmt.Fprintf(&code, "%s %s %q;", slot.Name, name, string(slot.Tag))
		}
		code.WriteString("}")
		return reflect.StructOf(slots), code.String()
	case component_schema.Int:
		return reflect.TypeFor[int64](), "int64"
	case component_schema.Uint:
		return reflect.TypeFor[uint64](), "uint64"
	case component_schema.Bool:
		return reflect.TypeFor[bool](), "bool"
	case component_schema.String:
		return reflect.TypeFor[string](), "string"
	case component_schema.Float:
		return reflect.TypeFor[matrix.Float](), "kaijuMatrix.Float"
	case component_schema.Vec2:
		return reflect.TypeFor[matrix.Vec2](), "kaijuMatrix.Vec2"
	case component_schema.Vec3:
		return reflect.TypeFor[matrix.Vec3](), "kaijuMatrix.Vec3"
	case component_schema.Vec4:
		return reflect.TypeFor[matrix.Vec4](), "kaijuMatrix.Vec4"
	case component_schema.Color:
		return reflect.TypeFor[matrix.Color](), "kaijuMatrix.Color"
	case component_schema.Entity:
		return reflect.TypeFor[engine.EntityId](), "kaijuEngine.EntityId"
	case component_schema.Content:
		t := registry["kaijuengine.com/engine_entity_data/content_id."+f.ContentType]
		if t != nil && go_binding.KindOf(t) == component_schema.Content {
			return t, "kaijuContent." + t.Name()
		}
	}
	return nil, ""
}

// Lua declarations use keyed fields at every depth. Normalize them to
// deterministic storage order before strict JSON decoding.
func normalizeLuaField(value any) error {
	field, ok := value.(map[string]any)
	if !ok {
		return errors.New("expected a field declaration")
	}
	if elem, ok := field["element"]; ok {
		if err := normalizeLuaField(elem); err != nil {
			return err
		}
	}
	if raw, ok := field["fields"]; ok {
		children, ok := raw.(map[string]any)
		if !ok {
			return errors.New("expected keyed struct fields")
		}
		ordered := make([]any, 0, len(children))
		for _, k := range slices.Sorted(maps.Keys(children)) {
			child, ok := children[k].(map[string]any)
			if !ok || child["name"] != nil {
				return fmt.Errorf("invalid struct field %q", k)
			}
			if err := normalizeLuaField(child); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
			child["name"] = k
			ordered = append(ordered, child)
		}
		field["fields"] = ordered
	}
	if field["type"] == "array" && field["length"] == nil {
		return errors.New("array requires length")
	}
	if field["type"] == "list" {
		if m, ok := field["default"].(map[string]any); ok && len(m) == 0 {
			field["default"] = []any{}
		}
	}
	return nil
}
