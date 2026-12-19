package project_file_system

import (
	"encoding/json"
	"fmt"
	"strings"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
)

func addAnimationImports(imports map[string]string, g codegen.GeneratedType) {
	for _, cue := range g.Cues {
		imports["encoding/json"] = "kaijuJSON"
		for _, arg := range cue.Args {
			if arg.Package == "" || (arg.Package == g.PkgPath && g.MainPackage) {
				continue
			}
			if imports[arg.Package] == "" || imports[arg.Package] == "_" {
				imports[arg.Package] = ""
			}
		}
	}
}

// Bind to Go selectors directly, retaining stable authored keys in clips.
// Numeric setters infer the actual Go type, including project-defined enums.
func writeAnimationBindings(f *strings.Builder, imports map[string]string, name string, g codegen.GeneratedType) error {
	if g.Lua != nil {
		return nil
	}
	for i, slot := range g.Fields {
		if slot.Tag.Get("animate") != "true" {
			continue
		}
		var values map[string]any
		if i < len(g.FieldGens) {
			values = g.FieldGens[i].EnumValues
		}
		field, err := go_binding.DescribeField(slot, values)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(field)
		if err != nil {
			return err
		}
		selector := "p." + slot.Name
		if field.Kind.AnimationAxes() != "" {
			selector += "[i]"
		}
		fmt.Fprintf(f, "kaijuEngine.RegisterAnimationProperty[%s](%q,%q,\n", name, g.RegisterKey, raw)
		fmt.Fprintf(f, "func(p *%s,i int)float64{", name)
		if field.Kind == component_schema.Bool {
			fmt.Fprintf(f, "if %s{return 1};return 0},\nfunc(p *%s,i int,v float64){%s = v!=0})\n", selector, name, selector)
		} else {
			fmt.Fprintf(f, "return float64(%s)},\nfunc(p *%s,i int,v float64){kaijuEngine.SetAnimationNumber(&%s,v)})\n", selector, name, selector)
		}
	}
	if len(g.Cues) == 0 {
		return nil
	}
	schema, err := g.ComponentSchema()
	if err != nil {
		return err
	}
	if len(g.Cues) != len(schema.Cues) {
		return fmt.Errorf("component %q has inconsistent cue metadata", g.RegisterKey)
	}
	for i, cue := range g.Cues {
		raw, err := json.Marshal(schema.Cues[i])
		if err != nil {
			return err
		}
		fmt.Fprintf(f, "kaijuEngine.RegisterAnimationCue[%s](%q,%q,func(args []kaijuJSON.RawMessage)(func(*%s,kaijuEngine.Context),error){\n", name, g.RegisterKey, raw, name)
		for j, arg := range cue.Args {
			t := arg.Name
			if arg.Package != "" && !(arg.Package == g.PkgPath && g.MainPackage) {
				t = imports[arg.Package] + "." + t
			}
			fmt.Fprintf(f, "var arg%d %s\nif err:=kaijuJSON.Unmarshal(args[%d],&arg%d);err!=nil{return nil,err}\n", j, t, j, j)
		}
		fmt.Fprintf(f, "return func(p *%s,ctx kaijuEngine.Context){p.%s(ctx", name, cue.Method)
		for j := range cue.Args {
			fmt.Fprintf(f, ",arg%d", j)
		}
		f.WriteString(")},nil})\n")
	}
	return nil
}
