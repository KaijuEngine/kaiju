package style

import (
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Variables contains computed token sequences for one element. The bool on a
// lookup distinguishes the guaranteed-invalid value from a valid empty value.
type Variables map[string]Values
type varLookup func(string) (Values, bool)

func variable(v Value) (string, Values, bool, bool) {
	args := v.Children
	if len(args) == 0 || args[0].Kind != syntax.Ident || !strings.HasPrefix(args[0].Str, "--") {
		return "", nil, false, false
	}
	if len(args) == 1 {
		return args[0].Str, nil, false, true
	}
	if args[1].Kind != syntax.Comma {
		return "", nil, false, false
	}
	return args[0].Str, args[2:], true, true
}

func references(values Values, visit func(string)) {
	for _, v := range values {
		if v.IsFunction() && v.Str == "var" {
			if name, _, _, ok := variable(v); ok {
				visit(name)
			}
		}
		references(v.Children, visit)
	}
}

// CascadeVariables takes the winning local declarations in cascade order.
// References, including those in fallbacks, form a graph on this element only.
func CascadeVariables(parent Variables, declarations []Rule) Variables {
	var local map[string]*Rule
	for i := range declarations {
		r := &declarations[i]
		if strings.HasPrefix(r.Property, "--") {
			if local == nil {
				local = make(map[string]*Rule, len(declarations))
			}
			if prior, ok := local[r.Property]; !r.Invalid && (!ok || CompareCascade(*r, *prior) >= 0) {
				local[r.Property] = r
			}
		}
	}
	if len(local) == 0 {
		return parent
	}
	for name, winner := range local {
		for winner.Values.Keyword() == "revert" || winner.Values.Keyword() == "revert-layer" {
			// The supported cascade has one unlayered style per origin. Roll
			// back the whole origin, including its other specificity levels.
			var lower *Rule
			for i := range declarations {
				r := &declarations[i]
				if !r.Invalid && r.Property == name && r.Origin.rank() < winner.Origin.rank() && (lower == nil || CompareCascade(*r, *lower) >= 0) {
					lower = r
				}
			}
			if lower == nil {
				delete(local, name)
				break
			}
			winner = lower
			local[name] = winner
		}
	}
	computed := make(Variables, len(parent)+len(local))
	for k, v := range parent {
		computed[k] = v
	}
	visiting := map[string]int{}
	done := map[string]bool{}
	invalid := map[string]bool{}
	var path []string
	var resolve func(string) (Values, bool)
	resolve = func(name string) (Values, bool) {
		r, defined := local[name]
		if !defined || done[name] {
			v, ok := computed[name]
			return v, ok
		}
		values := r.Values
		if index, ok := visiting[name]; ok {
			for _, k := range path[index:] {
				invalid[k] = true
			}
			return nil, false
		}
		if len(path) >= 512 {
			invalid[name] = true
			return nil, false
		}
		visiting[name] = len(path)
		path = append(path, name)
		references(values, func(k string) { resolve(k) })
		var result Values
		ok := !invalid[name] && values.Valid()
		if ok {
			switch values.Keyword() {
			case "inherit", "unset":
				result, ok = parent[name]
			case "initial":
				ok = false
			default:
				budget := 1 << 20
				result, ok = substitute(values, resolve, &budget)
			}
		}
		if ok {
			computed[name] = result
		} else {
			delete(computed, name)
		}
		path = path[:len(path)-1]
		delete(visiting, name)
		done[name] = true
		return result, ok
	}
	for name := range local {
		resolve(name)
	}
	return computed
}
func substitute(values Values, lookup varLookup, budget *int) (Values, bool) {
	var out Values
	for i, v := range values {
		if v.IsFunction() && v.Str == "var" {
			name, fallback, hasFallback, valid := variable(v)
			if !valid {
				return nil, false
			}
			sub, ok := lookup(name)
			if !ok && hasFallback {
				sub, ok = substitute(fallback, lookup, budget)
			}
			if !ok {
				return nil, false
			}
			if out == nil {
				out = append(make(Values, 0, len(values)), values[:i]...)
			}
			for j, item := range sub {
				*budget -= len(item.CSS()) + 1
				if *budget < 0 {
					return nil, false
				}
				if j == 0 {
					item.gap = v.gap
				}
				out = append(out, item)
			}
			continue
		}
		if len(v.Children) > 0 && v.Children.HasVariables() {
			children, ok := substitute(v.Children, lookup, budget)
			if !ok {
				return nil, false
			}
			v.Children = children
			v.calc = nil
			v.prepareCalc()
			switch v.Kind {
			case syntax.Function:
				v.Raw = v.Str + "(" + children.CSS() + ")"
			case syntax.LeftParen:
				v.Raw = "(" + children.CSS() + ")"
			case syntax.LeftBracket:
				v.Raw = "[" + children.CSS() + "]"
			case syntax.LeftBrace:
				v.Raw = "{" + children.CSS() + "}"
			}
			if out == nil {
				out = append(make(Values, 0, len(values)), values[:i]...)
			}
		}
		if out != nil {
			out = append(out, v)
		}
	}
	if out == nil {
		return values, true
	}
	return out, true
}

// Resolve substitutes a winning declaration. Invalid variables have CSS unset
// semantics at computed-value time; a weaker declaration cannot take its place.
func (r Rule) Resolve(vars Variables) Rule {
	if !r.Variable {
		return r
	}
	budget := 1 << 20
	v, ok := substitute(r.Values, func(k string) (Values, bool) { v, ok := vars[k]; return v, ok }, &budget)
	v = v.forProperty(r.Property)
	if !ok || !validProperty(r.Property, v) {
		v = Values{{Kind: syntax.Ident, Str: "unset", Raw: "unset"}}
	}
	r.Values = v
	r.Variable = false
	return r
}
func validProperty(property string, v Values) bool {
	if !v.Valid() || len(v) == 0 {
		return false
	}
	switch v.Keyword() {
	case "initial", "inherit", "unset", "revert", "revert-layer":
		return true
	}
	if IsMotionControl(property) {
		return validMotion(property, v)
	}
	switch property {
	case "display":
		_, ok := v.Display()
		return ok
	case "position":
		switch v.Keyword() {
		case "static", "fixed", "absolute", "relative", "sticky":
			return true
		}
		return false
	case "color", "background-color", "caret-color", "border-top-color", "border-right-color", "border-bottom-color", "border-left-color", "border-color":
		if property == "caret-color" && v.Keyword() == "auto" {
			return true
		}
		if len(v) > 4 || property != "border-color" && len(v) != 1 {
			return false
		}
		for _, c := range v {
			if _, err := c.Color(); err != nil {
				return false
			}
		}
	case "padding", "margin", "padding-top", "padding-right", "padding-bottom", "padding-left", "margin-top", "margin-right", "margin-bottom", "margin-left":
		if len(v) > 4 || strings.Contains(property, "-") && len(v) != 1 {
			return false
		}
		for _, side := range v {
			if strings.HasPrefix(property, "margin") && strings.EqualFold(side.Str, "auto") {
				continue
			}
			if !side.IsLength() || strings.HasPrefix(property, "padding") && side.Num < 0 {
				return false
			}
		}
	case "width", "height", "min-width", "min-height", "max-width", "max-height":
		if len(v) != 1 {
			return false
		}
		switch v.Keyword() {
		case "auto", "fit-content", "min-content", "max-content", "stretch":
			return true
		case "none":
			return strings.HasPrefix(property, "max-")
		}
		return v[0].IsLength() && v[0].Num >= 0
	case "inset":
		if len(v) > 4 {
			return false
		}
		for _, s := range v {
			if !s.IsLength() && s.Str != "auto" {
				return false
			}
		}
	case "gap", "row-gap", "column-gap":
		if len(v) > 2 || property != "gap" && len(v) != 1 {
			return false
		}
		for _, s := range v {
			if s.Str != "normal" && (!s.IsLength() || s.Num < 0) {
				return false
			}
		}
	case "transform-origin":
		_, err := v.TransformOriginLengths()
		return err == nil
	case "top", "right", "bottom", "left":
		return len(v) == 1 && (v[0].IsLength() || v.Keyword() == "auto")
	case "border", "border-top", "border-right", "border-bottom", "border-left":
		_, err := v.Border()
		return err == nil
	case "transform", "scale", "translate", "rotate":
		if property != "transform" && len(v) == 1 && v[0].Str == "matrix" {
			return false
		}
		_, err := v.TransformFunctions(property).TransformList()
		return err == nil
	case "opacity":
		return len(v) == 1 && (v[0].Kind == syntax.Number || v[0].Kind == syntax.Percentage)
	case "filter":
		_, _, err := v.FilterOpacity()
		return err == nil
	case "z-index", "order":
		if property == "z-index" && v.Keyword() == "auto" {
			return true
		}
		if len(v) != 1 {
			return false
		}
		_, ok := v[0].Integer()
		return ok
	}
	return true
}
