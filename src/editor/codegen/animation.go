package codegen

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/packages"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
)

// GeneratedCue mirrors the order of portable Component.Cues. Go method names
// and the imports required to declare payload values are generation-only.
type GeneratedCue struct {
	Method string
	Args   []CueArgType
}

type CueArgType struct {
	Package string
	Name    string
}

type discoveredCue struct {
	GeneratedCue
	schema component_schema.Cue
}

func checkAnimationFields(named *types.Named, marked bool) error {
	s := named.Underlying().(*types.Struct)
	for i := range s.NumFields() {
		tag, ok := reflect.StructTag(s.Tag(i)).Lookup("animate")
		if !ok || tag == "false" {
			continue
		}
		field := s.Field(i)
		if tag != "true" || !field.Exported() || !marked {
			return fmt.Errorf("%s.%s: animate requires true or false on an exported //kaiju:component field", named, field.Name())
		}
		t, err := layout{}.storage(field.Type())
		if err != nil {
			return fmt.Errorf("%s.%s: %w", named, field.Name(), err)
		}
		f := component_schema.Field{Name: field.Name(), Kind: go_binding.KindOf(t), Animate: true}
		if err := f.Validate(); err != nil {
			return fmt.Errorf("%s.%s: %w", named, field.Name(), err)
		}
	}
	return nil
}

func cueMarkers(pkg *packages.Package, marked map[types.Object]componentMarker, contextType types.Type) (map[types.Object][]discoveredCue, error) {
	out := map[types.Object][]discoveredCue{}
	var errs []error
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Doc == nil {
				continue
			}
			found := false
			for _, comment := range fn.Doc.List {
				if !strings.HasPrefix(comment.Text, "//kaiju:cue") {
					continue
				}
				parts := strings.Fields(comment.Text)
				if parts[0] != "//kaiju:cue" {
					continue
				}
				pos := pkg.Fset.Position(comment.Pos())
				if found || len(parts) != 2 {
					errs = append(errs, fmt.Errorf("%s: expected one //kaiju:cue stableName directive", pos))
					continue
				}
				found = true
				method := pkg.TypesInfo.Defs[fn.Name].(*types.Func)
				sig := method.Signature()
				if !method.Exported() || sig.Recv() == nil || sig.Variadic() || sig.Results().Len() != 0 || sig.Params().Len() < 1 || contextType == nil || !types.Identical(sig.Params().At(0).Type(), contextType) {
					errs = append(errs, fmt.Errorf("%s: //kaiju:cue requires an exported method with engine.Context first, fixed arguments and no results", pos))
					continue
				}
				t := types.Unalias(sig.Recv().Type())
				if ptr, ok := t.(*types.Pointer); ok {
					t = types.Unalias(ptr.Elem())
				}
				named, ok := t.(*types.Named)
				if !ok {
					errs = append(errs, fmt.Errorf("%s: unsupported cue receiver", pos))
					continue
				}
				obj := named.Obj()
				if _, ok := marked[obj]; !ok {
					errs = append(errs, fmt.Errorf("%s: //kaiju:cue requires a //kaiju:component receiver", pos))
					continue
				}
				cue, err := describeCue(method, parts[1])
				if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", pos, err))
					continue
				}
				out[obj] = append(out[obj], cue)
			}
		}
	}
	return out, errors.Join(errs...)
}

func describeCue(method *types.Func, name string) (discoveredCue, error) {
	cue := discoveredCue{GeneratedCue: GeneratedCue{Method: method.Name()}, schema: component_schema.Cue{Name: name}}
	params := method.Signature().Params()
	for i := 1; i < params.Len(); i++ {
		arg := params.At(i)
		t := types.Unalias(arg.Type())
		storage, err := layout{}.storage(t)
		if err != nil {
			return cue, fmt.Errorf("cue %q: %w", name, err)
		}
		key := arg.Name()
		if key == "" || key == "_" {
			key = fmt.Sprintf("arg%d", i)
		}
		field, err := go_binding.DescribeField(reflect.StructField{Name: key, Type: storage}, enumValues(t))
		if err != nil {
			return cue, err
		}
		field.Bits = go_binding.AnimationBits(storage)
		var decl CueArgType
		switch field.Kind {
		case component_schema.Bool, component_schema.String, component_schema.Float, component_schema.Int, component_schema.Uint:
			decl.Name = storage.Kind().String()
			if named, ok := t.(*types.Named); ok {
				obj := named.Obj()
				if !obj.Exported() || named.TypeArgs().Len() != 0 {
					return cue, fmt.Errorf("cue %q: cannot generate parameter type %s", name, t)
				}
				decl.Package, decl.Name = obj.Pkg().Path(), obj.Name()
			}
		case component_schema.Vec2, component_schema.Vec3, component_schema.Vec4, component_schema.Color:
			decl.Package = "kaijuengine.com/matrix"
			decl.Name = map[component_schema.Kind]string{
				component_schema.Vec2: "Vec2", component_schema.Vec3: "Vec3", component_schema.Vec4: "Vec4", component_schema.Color: "Color",
			}[field.Kind]
		default:
			return cue, fmt.Errorf("cue %q has unsupported parameter %q of type %s", name, key, t)
		}
		cue.schema.Args = append(cue.schema.Args, field)
		cue.Args = append(cue.Args, decl)
	}
	return cue, nil
}

func (g *GeneratedType) addCues(cues []discoveredCue) error {
	if len(cues) == 0 {
		return nil
	}
	meta := go_binding.Metadata{Version: 1}
	if g.Metadata != "" {
		if err := json.Unmarshal([]byte(g.Metadata), &meta); err != nil {
			return err
		}
	}
	for _, cue := range cues {
		g.Cues = append(g.Cues, cue.GeneratedCue)
		meta.Cues = append(meta.Cues, cue.schema)
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	g.Metadata = string(raw)
	c, err := g.ComponentSchema()
	if err != nil {
		return err
	}
	return c.Validate()
}
