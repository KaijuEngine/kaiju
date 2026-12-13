package codegen

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
)

// ComponentLifecycle records only methods directly declared by the component.
// A marked data component can be persistent without participating in any phase.
type ComponentLifecycle struct {
	Persistent                      bool
	Start, Destroy                  bool
	Update, FixedUpdate, LateUpdate bool
}

func (l ComponentLifecycle) HasTicks() bool {
	return l.Update || l.FixedUpdate || l.LateUpdate
}

// Use the target SDK's Float alias, including the target build's precision.
// Older SDKs without Context still support Init-only registrations.
type lifecycleTypes struct {
	context, delta types.Type
}

func resolveLifecycleTypes(engine *types.Package) (t lifecycleTypes) {
	if ctx := engine.Scope().Lookup("Context"); ctx != nil {
		t.context = ctx.Type()
	}
	for _, pkg := range engine.Imports() {
		if pkg.Path() == "kaijuengine.com/matrix" {
			if f := pkg.Scope().Lookup("Float"); f != nil {
				t.delta = f.Type()
			}
			break
		}
	}
	return t
}

func (t lifecycleTypes) inspect(named *types.Named, marked bool) (ComponentLifecycle, error) {
	l := ComponentLifecycle{Persistent: marked}
	if t.context == nil {
		if marked {
			return l, fmt.Errorf("component %s requires an SDK with engine.Context", named)
		}
		return l, nil
	}
	for i := range named.NumMethods() {
		method := named.Method(i)
		var enabled *bool
		switch method.Name() {
		case "Start":
			enabled = &l.Start
		case "Destroy":
			enabled = &l.Destroy
		case "Update":
			enabled = &l.Update
		case "FixedUpdate":
			enabled = &l.FixedUpdate
		case "LateUpdate":
			enabled = &l.LateUpdate
		default:
			continue
		}
		sig := method.Signature()
		args := sig.Params()
		// A conventional Update(dt) or Destroy() on another type must
		// remain an ordinary Go method. Context signals lifecycle intent.
		usesContext := args.Len() > 0 && types.Identical(args.At(0).Type(), t.context)
		if !usesContext && !marked && !takesContextPointer(args, t.context) {
			continue
		}
		want := "(engine.Context)"
		valid := args.Len() == 1
		if method.Name() != "Start" && method.Name() != "Destroy" {
			want = "(engine.Context, matrix.Float)"
			valid = args.Len() == 2 && t.delta != nil && types.Identical(args.At(1).Type(), t.delta)
		}
		if !usesContext || !valid || sig.Results().Len() != 0 {
			return l, fmt.Errorf("component %s: expected %s%s", named, method.Name(), want)
		}
		*enabled = true
		l.Persistent = true
	}
	return l, nil
}

func takesContextPointer(args *types.Tuple, context types.Type) bool {
	if args.Len() == 0 {
		return false
	}
	ptr, ok := types.Unalias(args.At(0).Type()).(*types.Pointer)
	return ok && types.Identical(ptr.Elem(), context)
}

type componentMarker struct {
	id       string
	metadata string
	invalid  bool
}

func componentMarkers(pkg *packages.Package) (map[types.Object]componentMarker, error) {
	marked := make(map[types.Object]componentMarker)
	var errs []error
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.TYPE {
				continue
			}
			for _, spec := range group.Specs {
				s := spec.(*ast.TypeSpec)
				marker, ok := parseComponentMarker(group.Doc, s.Doc)
				meta, err := migrationDirectives(group.Doc, s.Doc)
				if !ok && err == nil && meta == nil {
					continue
				}
				obj := pkg.TypesInfo.Defs[s.Name]
				if !ok {
					errs = append(errs, fmt.Errorf("%s: versioned components require //kaiju:component and a stable ID", pkg.Fset.Position(s.Pos())))
					marker.invalid = true
				} else if marker.invalid {
					errs = append(errs, fmt.Errorf("%s: expected one //kaiju:component marker with an optional single ID", pkg.Fset.Position(s.Pos())))
				} else if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", pkg.Fset.Position(s.Pos()), err))
					marker.invalid = true
				} else if componentStruct(obj) == nil || !obj.Exported() {
					errs = append(errs, fmt.Errorf("%s: //kaiju:component requires an exported, non-generic struct declaration", pkg.Fset.Position(s.Pos())))
					continue
				} else if meta != nil {
					raw, err := json.Marshal(meta)
					if err != nil {
						return nil, err
					}
					marker.metadata = string(raw)
				}
				marked[obj] = marker
			}
		}
	}
	return marked, errors.Join(errs...)
}

func migrationDirectives(docs ...*ast.CommentGroup) (*go_binding.Metadata, error) {
	var m go_binding.Metadata
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		for _, c := range doc.List {
			key, value, _ := strings.Cut(strings.ReplaceAll(c.Text, "\t", " "), " ")
			value = strings.TrimSpace(value)
			switch key {
			case "//kaiju:version":
				v, err := strconv.Atoi(value)
				if err != nil || v <= 0 || m.Version != 0 {
					return nil, errors.New("expected a single positive //kaiju:version")
				}
				m.Version = v
			case "//kaiju:migrate":
				var step component_schema.Migration
				if !json.Valid([]byte(value)) {
					return nil, errors.New("expected JSON after //kaiju:migrate")
				}
				dec := json.NewDecoder(strings.NewReader(value))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&step); err != nil {
					return nil, fmt.Errorf("//kaiju:migrate: %w", err)
				}
				m.Migrations = append(m.Migrations, step)
			}
		}
	}
	if m.Version == 0 && len(m.Migrations) == 0 {
		return nil, nil
	}
	if m.Version != len(m.Migrations)+1 {
		return nil, errors.New("expected //kaiju:version and one //kaiju:migrate per upgrade")
	}
	return &m, nil
}

func parseComponentMarker(docs ...*ast.CommentGroup) (marker componentMarker, found bool) {
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		for _, c := range doc.List {
			if !strings.HasPrefix(c.Text, "//kaiju:component") {
				continue
			}
			parts := strings.Fields(c.Text)
			if parts[0] != "//kaiju:component" {
				continue
			}
			if found || len(parts) > 2 {
				return componentMarker{invalid: true}, true
			}
			found = true
			if len(parts) == 2 {
				marker.id = parts[1]
			}
		}
	}
	return marker, found
}
