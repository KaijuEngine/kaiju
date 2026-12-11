package style

import (
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

type ConditionContext struct {
	Width, Height, DPR float64
	MediaType          string
	WebKit             bool
	Supports           func(property, value string) bool
}
type Conditions []Condition

func (conditions Conditions) Match(ctx ConditionContext) bool {
	for _, condition := range conditions {
		if !condition.Matches(ctx) {
			return false
		}
	}
	return true
}

type Condition struct {
	Kind, Expression string
	test             *conditionTest
}
type conditionTest struct {
	op         string
	children   []conditionTest
	key, value string
	number     float64
	unit       string
	length     *Length
}

func ParseCondition(kind, source string) Condition {
	nodes, _ := syntax.ParseComponentValues(source)
	return newCondition(kind, nodes)
}
func newCondition(kind string, nodes []syntax.Component) Condition {
	t := compileCondition(kind, nodes, 0)
	return Condition{Kind: kind, Expression: syntax.Text(nodes), test: &t}
}
func (c Condition) Matches(ctx ConditionContext) bool {
	if c.Kind != "media" && c.Kind != "supports" {
		return false
	}
	if c.test == nil {
		return false
	}
	return c.test.matches(ctx)
}
func compileCondition(kind string, nodes []syntax.Component, depth int) conditionTest {
	if depth > 64 {
		return conditionTest{}
	}
	v := syntax.Trim(nodes)
	if len(v) == 0 {
		return conditionTest{}
	}
	for _, op := range []string{",", "or", "and"} {
		// A media type modifier negates the whole comma-delimited query.
		if kind == "media" && op == "or" && v[0].Kind == syntax.Ident && (strings.EqualFold(v[0].Text, "not") || strings.EqualFold(v[0].Text, "only")) {
			rest := syntax.Trim(v[1:])
			if len(rest) > 0 && rest[0].Kind == syntax.Ident {
				return conditionTest{op: syntax.ASCIILower(v[0].Text), children: []conditionTest{compileCondition(kind, rest, depth+1)}}
			}
		}
		var parts []conditionTest
		start := 0
		for i, c := range v {
			if op == "," && kind == "media" && c.Kind == syntax.Comma || c.Kind == syntax.Ident && strings.EqualFold(c.Text, op) {
				parts = append(parts, compileCondition(kind, v[start:i], depth+1))
				start = i + 1
			}
		}
		if len(parts) > 0 {
			return conditionTest{op: op, children: append(parts, compileCondition(kind, v[start:], depth+1))}
		}
	}
	if v[0].Kind == syntax.Ident && (strings.EqualFold(v[0].Text, "not") || strings.EqualFold(v[0].Text, "only")) {
		return conditionTest{op: syntax.ASCIILower(v[0].Text), children: []conditionTest{compileCondition(kind, v[1:], depth+1)}}
	}
	if len(v) == 1 && v[0].Kind == syntax.LeftParen {
		return compileCondition(kind, v[0].Children, depth+1)
	}
	if v[0].Kind != syntax.Ident {
		return conditionTest{}
	}
	key := syntax.ASCIILower(v[0].Text)
	rest := syntax.Trim(v[1:])
	if len(rest) == 0 && kind == "media" {
		return conditionTest{op: "type", key: key}
	}
	if len(rest) < 2 || rest[0].Kind != syntax.Colon {
		return conditionTest{}
	}
	arg := syntax.Trim(rest[1:])
	if kind == "supports" {
		return conditionTest{op: "supports", key: key, value: syntax.Text(arg)}
	}
	if len(arg) != 1 {
		return conditionTest{}
	}
	n := arg[0]
	if n.Kind != syntax.Number && n.Kind != syntax.Dimension {
		return conditionTest{}
	}
	t := conditionTest{op: "feature", key: key, number: n.Number, unit: syntax.ASCIILower(n.Text)}
	switch key {
	case "width", "min-width", "max-width", "height", "min-height", "max-height":
		l, err := (Value{Kind: n.Kind, Num: n.Number, Unit: t.unit}).Length()
		if err != nil {
			return conditionTest{}
		}
		// Only viewport-relative thresholds need resolving while matching.
		// em/rem use the UA's initial font, independent of document style.
		if l.coefficients[vw] != 0 || l.coefficients[vh] != 0 || l.coefficients[vmin] != 0 || l.coefficients[vmax] != 0 {
			t.length = &l
		} else {
			px, err := l.Resolve(LengthContext{FontSize: 16, RootFontSize: 16})
			if err != nil {
				return conditionTest{}
			}
			t.number = float64(px)
		}
	}
	return t
}
func (t conditionTest) matches(c ConditionContext) bool {
	switch t.op {
	case "or", ",":
		for _, part := range t.children {
			if part.matches(c) {
				return true
			}
		}
		return false
	case "and":
		for _, part := range t.children {
			if !part.matches(c) {
				return false
			}
		}
		return true
	case "not":
		return !t.children[0].matches(c)
	case "only":
		return t.children[0].matches(c)
	case "supports":
		return c.Supports != nil && c.Supports(t.key, t.value)
	case "type":
		return t.key == "all" || t.key == c.MediaType
	case "feature":
		var actual float64
		key := t.key
		threshold := t.number
		switch key {
		case "width", "min-width", "max-width", "height", "min-height", "max-height":
			if t.length != nil {
				px, err := t.length.Resolve(LengthContext{ViewportWidth: float32(c.Width), ViewportHeight: float32(c.Height)})
				if err != nil {
					return false
				}
				threshold = float64(px)
			}
			actual = c.Width
			if strings.HasSuffix(key, "height") {
				actual = c.Height
			}
		case "-webkit-min-device-pixel-ratio":
			if !c.WebKit || t.unit != "" {
				return false
			}
			key = "min-device-pixel-ratio"
			actual = c.DPR
		case "min-resolution", "max-resolution", "resolution":
			actual = c.DPR
			switch t.unit {
			case "dppx", "x":
			case "dpi":
				actual *= 96
			case "dpcm":
				actual *= 96 / 2.54
			default:
				return false
			}
		default:
			return false
		}
		if strings.HasPrefix(key, "min-") {
			return actual >= threshold
		}
		if strings.HasPrefix(key, "max-") {
			return actual <= threshold
		}
		return actual == threshold
	}
	return false
}
