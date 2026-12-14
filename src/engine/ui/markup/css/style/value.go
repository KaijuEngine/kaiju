// Package style compiles CSS syntax into values and selectors for style
// matching and computation. Its types are independent of the document and UI.
package style

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Value retains function arguments as a tree, including commas and slashes.
// Num is the specified number in Unit, before font, viewport or box resolution.
type Value struct {
	Kind           syntax.Kind
	Str, Raw, Unit string
	Num            float64
	Children       Values
	gap            string
	calc           *calcResult
}

// Values returned by a stylesheet are shared between selectors and elements.
// Clone before modifying a compiled value or any of its children.
type Values []Value

func ParseValues(source string) Values {
	components, _ := syntax.ParseComponentValues(source)
	return compileValues(components, 0)
}
func compileValues(nodes []syntax.Component, depth int) Values {
	if depth > 256 {
		return Values{{Kind: syntax.BadString}}
	}
	out := make(Values, 0, len(nodes))
	var gap strings.Builder
	for _, c := range nodes {
		if c.Trivia() {
			gap.WriteString(c.Raw)
			continue
		}
		v := Value{Kind: c.Kind, Str: c.Raw, Raw: c.Raw, Num: c.Number, gap: gap.String()}
		gap.Reset()
		switch c.Kind {
		case syntax.Ident, syntax.String, syntax.URL:
			v.Str = c.Text
		case syntax.Function:
			v.Str = syntax.ASCIILower(c.Text)
		case syntax.Hash:
			v.Str = "#" + c.Text
		case syntax.Dimension:
			v.Unit = syntax.ASCIILower(c.Text)
		case syntax.Percentage:
			v.Unit = "%"
		}
		if c.Children != nil {
			v.Children = compileValues(c.Children, depth+1)
		}
		v.prepareCalc()
		out = append(out, v)
	}
	return out
}
func (v Value) IsFunction() bool { return v.Kind == syntax.Function }
func (v Value) CSS() string {
	if v.Raw != "" {
		return v.Raw
	}
	if v.IsFunction() {
		return v.Str + "(" + v.Children.CSS() + ")"
	}
	return v.Str
}
func (v Values) CSS() string {
	if len(v) == 1 {
		return v[0].CSS()
	}
	var b strings.Builder
	for i, t := range v {
		if i != 0 {
			b.WriteString(t.gap)
		}
		b.WriteString(t.CSS())
	}
	return b.String()
}
func (v Values) Keyword() string {
	if len(v) == 1 && (v[0].Kind == syntax.Ident || v[0].Kind == syntax.EOF) {
		return syntax.ASCIILower(v[0].Str)
	}
	return ""
}
func (v Values) Groups() []Values {
	if len(v) == 0 {
		return nil
	}
	var out []Values
	for i := 0; i < len(v); i++ {
		if v[i].Kind == syntax.Comma {
			out = append(out, v[:i:i])
			v = v[i+1:]
			i = -1
		}
	}
	return append(out, v)
}
func (v Values) SplitSlash() (Values, Values, bool) {
	for i, c := range v {
		if c.Kind == syntax.Delim && c.Str == "/" {
			return v[:i:i], v[i+1:], true
		}
	}
	return v, nil, false
}
func (v Value) URL() (string, error) {
	if v.Kind == syntax.URL {
		return v.Str, nil
	}
	if v.IsFunction() && v.Str == "url" && len(v.Children) == 1 && v.Children[0].Kind == syntax.String {
		return v.Children[0].Str, nil
	}
	return "", fmt.Errorf("expected URL, got %q", v.CSS())
}

// Identical reports whether v and o hold the same values down to their source
// text and whitespace. A prepared calc() result is compared only for a value
// with no arguments to compute it from again (see SetComputedLength).
func (v Values) Identical(o Values) bool {
	if len(v) != len(o) {
		return false
	}
	if len(v) == 0 || &v[0] == &o[0] {
		return true
	}
	for i := range v {
		a, b := &v[i], &o[i]
		if a.Kind != b.Kind || a.Str != b.Str || a.Raw != b.Raw || a.Unit != b.Unit || a.gap != b.gap ||
			math.Float64bits(a.Num) != math.Float64bits(b.Num) || !a.Children.Identical(b.Children) {
			return false
		}
		if a.calc != b.calc && len(a.Children) == 0 {
			return false
		}
	}
	return true
}

func (v Value) Clone() Value { v.calc = nil; v.Children = v.Children.Clone(); return v }
func (v Values) Clone() Values {
	out := slices.Clone(v)
	for i := range out {
		out[i].calc = nil
		if len(out[i].Children) > 0 {
			out[i].Children = out[i].Children.Clone()
		}
	}
	return out
}

// CloneComputed snapshots a displayed value when an interruption starts a new transition.
func (v Values) CloneComputed() Values {
	out := slices.Clone(v)
	for i := range out {
		if v[i].calc != nil {
			c := *v[i].calc
			out[i].calc = &c
		}
		if len(v[i].Children) > 0 {
			out[i].Children = v[i].Children.CloneComputed()
		}
	}
	return out
}
func (v Values) HasVariables() bool {
	for _, c := range v {
		if c.IsFunction() && c.Str == "var" || c.Children.HasVariables() {
			return true
		}
	}
	return false
}
func (v Values) Valid() bool {
	for _, c := range v {
		switch c.Kind {
		case syntax.BadString, syntax.BadURL, syntax.RightBrace, syntax.RightParen, syntax.RightBracket:
			return false
		}
		if math.IsInf(c.Num, 0) || math.IsNaN(c.Num) || !c.Children.Valid() {
			return false
		}
	}
	return true
}
func (v Values) FourSides() ([4]Value, error) {
	var out [4]Value
	switch len(v) {
	case 1:
		out = [4]Value{v[0], v[0], v[0], v[0]}
	case 2:
		out = [4]Value{v[0], v[1], v[0], v[1]}
	case 3:
		out = [4]Value{v[0], v[1], v[2], v[1]}
	case 4:
		copy(out[:], v)
	default:
		return out, fmt.Errorf("expected one to four sides")
	}
	return out, nil
}

func (v Value) Number() (float32, bool) {
	return float32(v.Num), v.Kind == syntax.Number && !math.IsInf(float64(float32(v.Num)), 0) && !math.IsNaN(v.Num)
}

// Identifiers used as keywords are ASCII case-insensitive. Author-defined
// names (for example animation names and font families) keep their spelling.
func (v Values) forProperty(name string) Values {
	if strings.HasPrefix(name, "--") {
		return v
	}
	switch name {
	case "color", "background", "background-color", "background-size", "background-position", "display", "position", "visibility", "width", "height", "min-width", "max-width", "min-height", "max-height", "top", "right", "bottom", "left", "padding", "margin", "opacity", "cursor", "order", "z-index", "line-height", "font-size", "font-weight", "font-style", "outline", "transform-origin":
	default:
		if !strings.HasPrefix(name, "border") && !strings.HasPrefix(name, "flex") && !strings.HasPrefix(name, "grid-") && !strings.HasPrefix(name, "margin-") && !strings.HasPrefix(name, "padding-") {
			return v
		}
	}
	out := v
	copied := false
	for i, t := range v {
		if t.Kind != syntax.Ident {
			continue
		}
		lower := syntax.ASCIILower(t.Str)
		if lower != t.Str {
			if !copied {
				out = slices.Clone(v)
				copied = true
			}
			out[i].Str = lower
		}
	}
	return out
}
