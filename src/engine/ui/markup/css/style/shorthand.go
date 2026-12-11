package style

import (
	"fmt"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Border contains the specified width, line style, and color of one side.
type Border struct{ Width, Style, Color Value }

func keyword(name string) Value { return Value{Kind: syntax.Ident, Str: name, Raw: name} }

func (v Values) Border() (Border, error) {
	var b Border
	if k := v.Keyword(); k == "inherit" || k == "initial" || k == "unset" || k == "revert" || k == "revert-layer" {
		return Border{v[0], v[0], v[0]}, nil
	}
	if len(v) == 0 {
		return b, fmt.Errorf("empty border")
	}
	for _, t := range v {
		var slot *Value
		switch t.Str {
		case "none", "hidden", "dotted", "dashed", "solid", "double", "groove", "ridge", "inset", "outset":
			slot = &b.Style
		case "thin", "medium", "thick":
			slot = &b.Width
		default:
			if t.IsLength() && t.Unit != "%" && t.Num >= 0 {
				slot = &b.Width
			} else if _, err := t.Color(); err == nil {
				slot = &b.Color
			} else {
				return b, fmt.Errorf("invalid border value %q", t.CSS())
			}
		}
		if slot.Str != "" {
			return b, fmt.Errorf("duplicate border component %q", t.CSS())
		}
		*slot = t
	}
	if b.Width.Str == "" {
		b.Width = keyword("medium")
	}
	if b.Style.Str == "" {
		b.Style = keyword("none")
	}
	if b.Color.Str == "" {
		b.Color = keyword("currentcolor")
	}
	return b, nil
}

// BorderWidthLength uses Kaiju's native widths for the three CSS keywords.
func (v Value) BorderWidthLength() (Length, error) {
	switch v.Str {
	case "thin":
		return PixelLength(1), nil
	case "medium":
		return PixelLength(2), nil
	case "thick":
		return PixelLength(4), nil
	}
	if v.Kind == syntax.Percentage {
		return Length{}, fmt.Errorf("percentage border width")
	}
	return v.Length()
}

var boxLonghands = map[string][4]string{
	"inset":         {"top", "right", "bottom", "left"},
	"margin":        {"margin-top", "margin-right", "margin-bottom", "margin-left"},
	"padding":       {"padding-top", "padding-right", "padding-bottom", "padding-left"},
	"border-width":  {"border-top-width", "border-right-width", "border-bottom-width", "border-left-width"},
	"border-style":  {"border-top-style", "border-right-style", "border-bottom-style", "border-left-style"},
	"border-color":  {"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"},
	"border-radius": {"border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius"},
}
var borderSides = [4]string{"border-top", "border-right", "border-bottom", "border-left"}

// AppendLonghands expands supported box shorthands after variable substitution.
// Each longhand retains its source declaration, importance and cascade priority.
func (r Rule) AppendLonghands(dst []Rule) []Rule {
	if r.Property == "animation" || r.Property == "transition" {
		longhands, _ := motionLonghands(r)
		return append(dst, longhands...)
	}
	appendValue := func(name string, v Value) {
		part := r
		part.Property = name
		part.Values = Values{v}
		dst = append(dst, part)
	}
	if r.Property == "gap" {
		if len(r.Values) == 0 || len(r.Values) > 2 {
			return dst
		}
		appendValue("row-gap", r.Values[0])
		appendValue("column-gap", r.Values[len(r.Values)-1])
		return dst
	}
	if r.Property == "border-radius" {
		switch r.Values.Keyword() {
		case "inherit", "initial", "unset", "revert", "revert-layer":
			for _, name := range boxLonghands[r.Property] {
				appendValue(name, r.Values[0])
			}
			return dst
		}
		slash := -1
		for i, v := range r.Values {
			switch {
			case v.Str == "/" && slash == -1:
				slash = i
			case !v.IsLength() || v.Num < 0:
				return dst
			}
		}
		if slash >= 0 {
			horizontal, errX := r.Values[:slash].FourSides()
			vertical, errY := r.Values[slash+1:].FourSides()
			if errX != nil || errY != nil {
				return dst
			}
			for i, name := range boxLonghands[r.Property] {
				part := r
				part.Property = name
				part.Values = Values{horizontal[i], vertical[i]}
				dst = append(dst, part)
			}
			return dst
		}
	}
	if names, ok := boxLonghands[r.Property]; ok {
		sides, err := r.Values.FourSides()
		if err != nil {
			return dst
		}
		for i, name := range names {
			appendValue(name, sides[i])
		}
		return dst
	}
	switch r.Property {
	case "border", "border-top", "border-right", "border-bottom", "border-left":
		b, err := r.Values.Border()
		if err != nil {
			return dst
		}
		for i, side := range borderSides {
			if r.Property == "border" || r.Property == side {
				appendValue(boxLonghands["border-width"][i], b.Width)
				appendValue(boxLonghands["border-style"][i], b.Style)
				appendValue(boxLonghands["border-color"][i], b.Color)
			}
		}
		return dst
	}
	return append(dst, r)
}

// ComputeLonghands folds the active, variable-resolved declarations for one
// element. A border side whose line style is none or hidden has zero width.
func ComputeLonghands(rules []Rule) []Rule {
	var longhands []Rule
	for _, r := range rules {
		longhands = r.AppendLonghands(longhands)
	}
	out := Cascade(longhands)
	var hidden [4]bool
	for _, r := range out {
		if !strings.HasSuffix(r.Property, "-style") {
			continue
		}
		switch r.Values.Keyword() {
		case "none", "hidden", "initial", "unset":
			for side, name := range boxLonghands["border-style"] {
				if r.Property == name {
					hidden[side] = true
				}
			}
		}
	}
	if hidden != [4]bool{} {
		for i, r := range out {
			for side, name := range boxLonghands["border-width"] {
				if hidden[side] && r.Property == name {
					out[i].Values = Values{{Kind: syntax.Number, Str: "0", Raw: "0"}}
				}
			}
		}
	}
	return out
}
