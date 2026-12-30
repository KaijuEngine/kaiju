/******************************************************************************/
/* layout.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package codegen

import (
	"encoding/json"
	"fmt"
	"go/constant"
	"go/types"
	"reflect"
	"strconv"
	"strings"
)

// The inspector and POD packer still need addressable Go storage. Project
// checked types onto only their exported data, preserving native engine types
// where identity matters (vectors, colors, asset references and entity IDs).
func componentLayout(named *types.Named) (g GeneratedType, err error) {
	// reflect's constructed types may reject otherwise valid Go layouts,
	// e.g. an array larger than the host can represent.
	defer func() {
		if r := recover(); r != nil {
			g, err = GeneratedType{}, fmt.Errorf("unsupported editor layout: %v", r)
		}
	}()
	obj := named.Obj()
	g.Pkg, g.PkgPath, g.Name = wirePackage(obj.Pkg()), obj.Pkg().Path(), obj.Name()
	g.RegisterKey = g.Pkg + "." + g.Name
	s := named.Underlying().(*types.Struct)
	g.Type, err = layout{}.structure(s, g.RegisterKey)
	if err != nil {
		return GeneratedType{}, err
	}
	for i := range s.NumFields() {
		f := s.Field(i)
		if !f.Exported() {
			continue
		}
		g.Fields = append(g.Fields, g.Type.Field(len(g.Fields)))
		g.collectNestedEnums(f.Type(), strconv.Itoa(len(g.Fields)-1), false)
		g.FieldGens = append(g.FieldGens, GeneratedType{EnumValues: enumValues(f.Type())})
	}
	return g, nil
}

// Go reflection cannot construct recursive anonymous types. Guard the current
// path, allowing repeated use of the same type in sibling fields.
type layout map[types.Type]bool

func (l layout) structure(s *types.Struct, id string) (reflect.Type, error) {
	var fields []reflect.StructField
	for i := range s.NumFields() {
		f := s.Field(i)
		if !f.Exported() {
			continue
		}
		t, err := l.storage(f.Type())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		// Keep embedded fields as direct fields. Inspector bindings do not
		// promote the embedded value's fields or methods.
		fields = append(fields, reflect.StructField{Name: f.Name(), Type: t, Tag: reflect.StructTag(s.Tag(i))})
	}
	if id != "" {
		// POD looks up generated types by reflect.Type. Without this identity,
		// StructOf interns two components with the same fields as one type.
		// Empty layouts use a private zero-size marker skipped by POD.
		if len(fields) == 0 {
			fields = []reflect.StructField{{Name: "_", PkgPath: "kaijuengine.com/editor/codegen", Type: reflect.TypeFor[struct{}]()}}
		}
		fields[0].Tag += reflect.StructTag(fmt.Sprintf(" kaijuComponent:%q", id))
	}
	return reflect.StructOf(fields), nil
}

func (l layout) storage(t types.Type) (reflect.Type, error) {
	t = types.Unalias(t)
	if l[t] {
		return nil, fmt.Errorf("recursive type %s cannot be represented as POD", t)
	}
	l[t] = true
	defer delete(l, t)
	switch v := t.(type) {
	case *types.Named:
		if v.Obj().Pkg() != nil {
			if rt := registry[reflectedName(v)]; rt != nil {
				return rt, nil
			}
		}
		return l.storage(v.Underlying())
	case *types.Basic:
		if rt := primitives[v.Kind()]; rt != nil {
			return rt, nil
		}
	case *types.Struct:
		return l.structure(v, "")
	case *types.Map:
		key, err := l.storage(v.Key())
		if err != nil {
			return nil, err
		}
		value, err := l.storage(v.Elem())
		if err != nil {
			return nil, err
		}
		return reflect.MapOf(key, value), nil
	case *types.Slice:
		elem, err := l.storage(v.Elem())
		if err != nil {
			return nil, err
		}
		return reflect.SliceOf(elem), nil
	case *types.Array:
		elem, err := l.storage(v.Elem())
		if err != nil {
			return nil, err
		}
		return reflect.ArrayOf(int(v.Len()), elem), nil
	case *types.Pointer:
		elem, err := l.storage(v.Elem())
		if err != nil {
			return nil, err
		}
		return reflect.PointerTo(elem), nil
	}
	return nil, fmt.Errorf("unsupported POD type %s", t)
}

// Reflection expands aliases in instantiated type names. In particular
// matrix.Vec3 is Vec3T[Float], whose reflected name is Vec3T[float32].
func reflectedName(t *types.Named) string {
	name := t.Obj().Pkg().Path() + "." + t.Obj().Name()
	if args := t.TypeArgs(); args.Len() > 0 {
		names := make([]string, args.Len())
		for i := range names {
			names[i] = types.TypeString(types.Unalias(args.At(i)), nil)
		}
		name += "[" + strings.Join(names, ",") + "]"
	}
	return name
}

var primitives = map[types.BasicKind]reflect.Type{
	types.Bool: reflect.TypeFor[bool](), types.String: reflect.TypeFor[string](),
	types.Int: reflect.TypeFor[int](), types.Uint: reflect.TypeFor[uint](),
	types.Int8: reflect.TypeFor[int8](), types.Uint8: reflect.TypeFor[uint8](),
	types.Int16: reflect.TypeFor[int16](), types.Uint16: reflect.TypeFor[uint16](),
	types.Int32: reflect.TypeFor[int32](), types.Uint32: reflect.TypeFor[uint32](),
	types.Int64: reflect.TypeFor[int64](), types.Uint64: reflect.TypeFor[uint64](),
	types.Float32: reflect.TypeFor[float32](), types.Float64: reflect.TypeFor[float64](),
	types.Complex64: reflect.TypeFor[complex64](), types.Complex128: reflect.TypeFor[complex128](),
	types.Uintptr: reflect.TypeFor[uintptr](),
}

// Read typed package constants after Go has evaluated iota, conversions,
// imports and expressions. Preserve signedness and precision through JSON.
func enumValues(t types.Type) map[string]any {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return nil
	}
	basic, ok := named.Underlying().(*types.Basic)
	if !ok || basic.Info()&types.IsComplex != 0 {
		return nil
	}
	scope := named.Obj().Pkg().Scope()
	var result map[string]any
	for _, name := range scope.Names() {
		c, ok := scope.Lookup(name).(*types.Const)
		if !ok || !types.Identical(c.Type(), named) || strings.HasPrefix(name, "_") {
			continue
		}
		v := c.Val()
		var value any
		switch v.Kind() {
		case constant.Int:
			if basic.Info()&types.IsUnsigned != 0 {
				value, _ = constant.Uint64Val(v)
			} else {
				value, _ = constant.Int64Val(v)
			}
		case constant.Float:
			if basic.Kind() == types.Float32 {
				value, _ = constant.Float32Val(v)
			} else {
				value, _ = constant.Float64Val(v)
			}
		case constant.String:
			value = constant.StringVal(v)
		case constant.Bool:
			value = constant.BoolVal(v)
		default:
			continue
		}
		if result == nil {
			result = make(map[string]any)
		}
		result[name] = value
	}
	return result
}

// Numeric paths follow exported declaration order, never user-provided
// names. Preserve constants through discovery even for lists of named scalars.
func (g *GeneratedType) collectNestedEnums(t types.Type, path string, nested bool) {
	t = types.Unalias(t)
	switch u := t.Underlying().(type) {
	case *types.Struct:
		slot := 0
		for i := range u.NumFields() {
			if f := u.Field(i); f.Exported() {
				g.collectNestedEnums(f.Type(), path+"/"+strconv.Itoa(slot), true)
				slot++
			}
		}
	case *types.Slice:
		g.collectNestedEnums(u.Elem(), path+"/e", true)
	case *types.Array:
		g.collectNestedEnums(u.Elem(), path+"/e", true)
	case *types.Basic:
		if nested {
			for name, v := range enumValues(t) {
				if g.NestedEnums == nil {
					g.NestedEnums = make(map[string]map[string]json.RawMessage)
				}
				if g.NestedEnums[path] == nil {
					g.NestedEnums[path] = make(map[string]json.RawMessage)
				}
				g.NestedEnums[path][name], _ = json.Marshal(v)
			}
		}
	}
}
