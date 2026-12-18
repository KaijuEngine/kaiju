package style

import (
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// FilterOpacity resolves a list of opacity() operations. A nonempty list
// creates a stacking context even when every operation is the identity.
func (v Values) FilterOpacity() (factor float32, active bool, err error) {
	if v.Keyword() == "none" {
		return 1, false, nil
	}
	if len(v) == 0 {
		return 0, false, fmt.Errorf("expected filter function")
	}
	factor = 1
	for _, fn := range v {
		if !fn.IsFunction() || fn.Str != "opacity" || len(fn.Children) > 1 {
			return 0, false, fmt.Errorf("unsupported filter %q", fn.CSS())
		}
		if len(fn.Children) == 0 {
			continue
		}
		amount := fn.Children[0]
		n := amount.Num
		switch amount.Kind {
		case syntax.Percentage:
			n /= 100
		case syntax.Number:
		default:
			return 0, false, fmt.Errorf("expected a number or percentage in %s", fn.CSS())
		}
		if n < 0 {
			return 0, false, fmt.Errorf("negative opacity filter amount")
		}
		factor *= float32(min(1, n))
	}
	return factor, true, nil
}

// Display returns the canonical display keyword for the supported box types.
// Outside/inside pairs can appear in either order.
func (v Values) Display() (string, bool) {
	if len(v) == 2 {
		outer, inner := v[:1].Keyword(), v[1:].Keyword()
		if inner == "block" || inner == "inline" {
			outer, inner = inner, outer
		}
		if outer != "block" && outer != "inline" {
			return "", false
		}
		switch inner {
		case "flow":
			return outer, true
		case "flow-root":
			if outer == "inline" {
				return "inline-block", true
			}
			return inner, true
		case "flex", "grid", "table":
			if outer == "inline" {
				return "inline-" + inner, true
			}
			return inner, true
		}
		return "", false
	}
	k := v.Keyword()
	switch k {
	case "initial", "unset":
		return "inline", true
	case "flow":
		return "block", true
	case "inherit", "revert", "revert-layer", "none", "contents", "block", "inline", "inline-block", "flow-root", "list-item",
		"flex", "inline-flex", "grid", "inline-grid", "table", "inline-table", "table-column", "table-column-group",
		"table-header-group", "table-footer-group", "table-row-group", "table-row", "table-cell", "table-caption":
		return k, true
	}
	return "", false
}

type CursorImage struct {
	URL  string
	X, Y int
}
type Cursor struct {
	Images   []CursorImage
	Fallback string
}

func (v Values) Cursor() (Cursor, error) {
	var c Cursor
	layers := v.Groups()
	if len(layers) == 0 {
		return c, fmt.Errorf("empty cursor")
	}
	last := layers[len(layers)-1]
	c.Fallback = last.Keyword()
	if c.Fallback == "" {
		return c, fmt.Errorf("cursor requires a fallback keyword")
	}
	for _, m := range layers[:len(layers)-1] {
		if len(m) != 1 && len(m) != 3 {
			return c, fmt.Errorf("cursor image requires zero or two coordinates")
		}
		url, err := m[0].URL()
		if err != nil {
			return c, err
		}
		img := CursorImage{URL: url}
		if len(m) == 3 {
			if m[1].Kind != syntax.Number || m[2].Kind != syntax.Number {
				return c, fmt.Errorf("invalid cursor hotspot")
			}
			img.X = int(math.Round(m[1].Num))
			img.Y = int(math.Round(m[2].Num))
		}
		c.Images = append(c.Images, img)
	}
	return c, nil
}

type Animation struct {
	Name    string
	Seconds float64
}

func (v Values) DiscreteAnimation() (Animation, error) {
	var a Animation
	if len(v) == 0 || v.Keyword() == "none" || v.Keyword() == "initial" || v.Keyword() == "unset" {
		return a, nil
	}
	stepped, infinite := false, false
	for _, t := range v {
		switch {
		case t.Kind == syntax.Dimension && (t.Unit == "s" || t.Unit == "ms"):
			a.Seconds = t.Num
			if t.Unit == "ms" {
				a.Seconds /= 1000
			}
		case t.Str == "infinite":
			infinite = true
		case t.Str == "step-end" || t.IsFunction() && t.Str == "steps" && len(t.Children) == 1 && t.Children[0].Kind == syntax.Number && t.Children[0].Num == 1:
			stepped = true
		case t.Kind == syntax.Ident || t.Kind == syntax.String:
			if a.Name != "" {
				return a, fmt.Errorf("multiple animation names")
			}
			a.Name = t.Str
		default:
			return a, fmt.Errorf("unsupported animation component %q", t.CSS())
		}
	}
	if !stepped || !infinite || a.Seconds <= 0 || a.Name == "" {
		return a, fmt.Errorf("unsupported discrete animation %q", v.CSS())
	}
	return a, nil
}

type BorderImage struct {
	URL    string
	Repeat [2]string
	Sides  [4]Value
	Fill   bool
}

func (v Values) BorderImage(property string) (BorderImage, error) {
	var b BorderImage
	switch property {
	case "border-image-source":
		switch v.Keyword() {
		case "none", "initial", "unset":
			return b, nil
		}
		if len(v) != 1 {
			return b, fmt.Errorf("expected one border image source")
		}
		url, err := v[0].URL()
		b.URL = url
		return b, err
	case "border-image-repeat":
		if len(v) < 1 || len(v) > 2 {
			return b, fmt.Errorf("expected one or two repeat keywords")
		}
		for i, t := range v {
			switch t.Str {
			case "stretch", "space", "repeat", "round", "mirror":
			default:
				return b, fmt.Errorf("invalid repeat keyword %q", t.Str)
			}
			b.Repeat[i] = t.Str
		}
		if len(v) == 1 {
			b.Repeat[1] = b.Repeat[0]
		}
		return b, nil
	}
	var metrics Values
	for _, t := range v {
		if t.Str == "fill" && property == "border-image-slice" && !b.Fill {
			b.Fill = true
			continue
		}
		if t.Str == "auto" && property == "border-image-width" {
			metrics = append(metrics, t)
			continue
		}
		if t.Kind != syntax.Number && !(t.Kind == syntax.Percentage && property != "border-image-outset") && !(t.IsLength() && t.Kind == syntax.Dimension && property != "border-image-slice") {
			return b, fmt.Errorf("invalid %s metric %q", property, t.CSS())
		}
		if t.Num < 0 || t.Num > 1e6 {
			return b, fmt.Errorf("border image metric out of range")
		}
		metrics = append(metrics, t)
	}
	var err error
	b.Sides, err = metrics.FourSides()
	return b, err
}

type Flex struct {
	Grow, Shrink float32
	Basis        Value
}

func (v Values) Flex() (Flex, error) {
	f := Flex{Shrink: 1, Basis: Value{Str: "auto", Kind: syntax.Ident}}
	switch v.Keyword() {
	case "none":
		f.Shrink = 0
		return f, nil
	case "auto":
		f.Grow = 1
		return f, nil
	case "initial", "unset", "inherit":
		return f, nil
	}
	if len(v) == 0 || len(v) > 3 {
		return f, fmt.Errorf("invalid flex shorthand")
	}
	f.Grow = 1
	f.Basis = Value{Kind: syntax.Percentage, Unit: "%", Str: "0%"}
	n := 0
	basis := false
	for _, t := range v {
		if t.Kind == syntax.Number && n < 2 {
			if t.Num < 0 {
				return f, fmt.Errorf("negative flex factor")
			}
			if n == 0 {
				f.Grow = float32(t.Num)
			} else {
				f.Shrink = float32(t.Num)
			}
			n++
		} else if !basis && (t.IsLength() || t.Str == "auto") {
			f.Basis = t
			basis = true
		} else {
			return f, fmt.Errorf("invalid flex component %q", t.CSS())
		}
	}
	return f, nil
}

type GridTracks struct {
	Tracks Values
	Count  int
	// A single repeat(auto-fill, minmax(<length>, 1fr)) is resolved
	// against the content box at layout time, including the column gap.
	AutoFillMin Values
}

func (v Values) GridTracks() (GridTracks, error) {
	var g GridTracks
	for _, t := range v {
		if t.IsFunction() && t.Str == "repeat" {
			m := t.Children.Groups()
			if len(m) != 2 || len(m[0]) != 1 || len(m[1]) == 0 {
				return g, fmt.Errorf("invalid grid repeat")
			}
			if m[0].Keyword() == "auto-fill" && len(v) == 1 && len(m[1]) == 1 {
				track := m[1][0]
				args := track.Children.Groups()
				if track.IsFunction() && track.Str == "minmax" && len(args) == 2 &&
					len(args[0]) == 1 && len(args[1]) == 1 && args[1][0].Unit == "fr" && args[1][0].Num == 1 {
					g.AutoFillMin = args[0]
					return g, nil
				}
			}
			n, ok := m[0][0].PositiveInt()
			if !ok || n > 4096/len(m[1]) || len(g.Tracks)+n*len(m[1]) > 4096 {
				return g, fmt.Errorf("invalid grid repeat count")
			}
			for range n {
				g.Tracks = append(g.Tracks, m[1]...)
			}
		} else if n, ok := t.PositiveInt(); len(v) == 1 && ok {
			g.Count = n
			return g, nil
		} else {
			g.Tracks = append(g.Tracks, t)
		}
	}
	g.Count = len(g.Tracks)
	return g, nil
}
func (v Value) Integer() (int, bool) {
	if v.Kind != syntax.Number || v.Num < float64(math.MinInt) || v.Num >= float64(math.MaxInt) || math.Trunc(v.Num) != v.Num {
		return 0, false
	}
	return int(v.Num), true
}
func (v Value) PositiveInt() (int, bool) { n, ok := v.Integer(); return n, ok && n > 0 }

func (v Values) FontFamilies() []string {
	var names []string
	for _, group := range v.Groups() {
		var words []string
		for _, t := range group {
			if t.Kind != syntax.Ident && t.Kind != syntax.String {
				words = nil
				break
			}
			words = append(words, t.Str)
		}
		if len(words) > 0 {
			names = append(names, strings.Join(words, " "))
		}
	}
	return names
}

// FontFamilyCSS serializes the computed list, independent of the author's
// quote style or whitespace around commas. Preserve quoted keywords so a
// named face cannot turn into a generic family.
func (v Values) FontFamilyCSS() string {
	var names []string
	for _, group := range v.Groups() {
		var words []string
		for _, t := range group {
			words = append(words, t.Str)
		}
		name := strings.Join(words, " ")
		tokens := ParseValues(name)
		quote := len(tokens) != 1 || tokens[0].Kind != syntax.Ident || tokens[0].Str != name
		if len(group) == 1 && group[0].Kind == syntax.String {
			switch strings.ToLower(name) {
			case "serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "initial", "inherit", "unset", "revert", "revert-layer", "default":
				quote = true
			}
		}
		if quote {
			name = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}
