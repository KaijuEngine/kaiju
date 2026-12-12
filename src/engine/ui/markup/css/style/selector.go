package style

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// SelectorKind identifies a selector or combinator in the serialized stylesheet audit.
type SelectorKind uint8

const (
	SelectorTag SelectorKind = iota
	SelectorID
	SelectorClass
	CombinatorDescendant
	CombinatorChild
	CombinatorSibling
	CombinatorAdjacent
	SelectorAttribute
	_ // Reserved in serialized audits.
	SelectorPseudoClass
	SelectorPseudoFunction
	_
	_
	_
	SelectorPseudoElement
)

type Specificity struct{ IDs, Classes, Types int }

func (s Specificity) Compare(t Specificity) int {
	if n := cmp.Compare(s.IDs, t.IDs); n != 0 {
		return n
	}
	if n := cmp.Compare(s.Classes, t.Classes); n != 0 {
		return n
	}
	return cmp.Compare(s.Types, t.Types)
}

type Nth struct{ A, B int }

func (n Nth) Matches(index int) bool {
	d := index - n.B
	if n.A == 0 {
		return d == 0
	}
	return d%n.A == 0 && d/n.A >= 0
}

type SelectorPart struct {
	Name                      string
	Args                      []string
	Kind                      SelectorKind `json:"SelectType"`
	Operator, Modifier, Value string       `json:",omitempty"`
	Selectors                 []Selector   `json:"-"`
	Nth                       *Nth         `json:"-"`
}

// MatchesAttribute evaluates the operator and case modifier for a present DOM attribute.
func (p SelectorPart) MatchesAttribute(value string) bool {
	if p.Operator == "" {
		return true
	}
	want := p.Value
	if p.Modifier == "i" {
		value, want = syntax.ASCIILower(value), syntax.ASCIILower(want)
	}
	switch p.Operator {
	case "=":
		return value == want
	case "~=":
		return want != "" && slices.Contains(strings.FieldsFunc(value, func(r rune) bool {
			return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f'
		}), want)
	case "|=":
		return value == want || strings.HasPrefix(value, want+"-")
	case "^=":
		return want != "" && strings.HasPrefix(value, want)
	case "$=":
		return want != "" && strings.HasSuffix(value, want)
	case "*=":
		return want != "" && strings.Contains(value, want)
	}
	return false
}

type SelectorStep struct {
	Parts      []SelectorPart
	Combinator SelectorKind
}
type Selector struct {
	Target  string
	Invalid bool
	Parts   []SelectorPart
	Steps   []SelectorStep `json:"-"`
	weight  Specificity
}

func (s Selector) Specificity() Specificity { return s.weight }

// SelectorList compiles a selector prelude, including nested functional pseudos.
func SelectorList(nodes []syntax.Component) []Selector { return selectors(nodes, 0, false) }
func selectors(nodes []syntax.Component, depth int, forgiving bool) []Selector {
	if depth > 64 {
		return []Selector{{Invalid: true}}
	}
	var out []Selector
	invalid := false
	for _, group := range syntax.Split(nodes, syntax.Comma) {
		s := selector(group, depth)
		if forgiving && s.Invalid {
			continue
		}
		invalid = invalid || s.Invalid
		out = append(out, s)
	}
	if invalid {
		for i := range out {
			out[i].Invalid = true
		}
	}
	return out
}

// ParseNth reads an An+B expression from the component values of an nth pseudo.
func ParseNth(nodes []syntax.Component) (Nth, bool) {
	nodes = syntax.Trim(nodes)
	if len(nodes) == 0 {
		return Nth{}, false
	}
	if nodes[0].Kind == syntax.Delim && nodes[0].Text == "+" {
		nodes = nodes[1:]
		for len(nodes) > 0 && nodes[0].Kind == syntax.Comment {
			nodes = nodes[1:]
		}
		// An explicit leading plus must touch the n identifier.
		if len(nodes) == 0 || nodes[0].Kind != syntax.Ident || !strings.HasPrefix(syntax.ASCIILower(nodes[0].Text), "n") {
			return Nth{}, false
		}
	}
	t := nodes[0]
	rest := syntax.Significant(nodes[1:])
	unit := syntax.ASCIILower(t.Text)
	a := 1
	switch t.Kind {
	case syntax.Number:
		b, err := strconv.Atoi(t.Raw)
		return Nth{B: b}, t.Integer && len(rest) == 0 && err == nil
	case syntax.Ident:
		switch unit {
		case "odd":
			return Nth{2, 1}, len(rest) == 0
		case "even":
			return Nth{2, 0}, len(rest) == 0
		}
		if strings.HasPrefix(unit, "-") {
			a, unit = -1, unit[1:]
		}
	case syntax.Dimension:
		if !t.Integer || t.Raw == "" {
			return Nth{}, false
		}
		// The coefficient precedes the authored (possibly escaped) unit.
		end := 0
		if t.Raw[0] == '+' || t.Raw[0] == '-' {
			end++
		}
		for end < len(t.Raw) && t.Raw[end] >= '0' && t.Raw[end] <= '9' {
			end++
		}
		var err error
		if a, err = strconv.Atoi(t.Raw[:end]); err != nil {
			return Nth{}, false
		}
	default:
		return Nth{}, false
	}

	sign := ""
	switch {
	case unit == "n" && len(rest) == 0:
		return Nth{A: a}, true
	case unit == "n":
		if len(rest) == 2 && rest[0].Kind == syntax.Delim {
			sign = rest[0].Text
			if sign != "+" && sign != "-" {
				return Nth{}, false
			}
			rest = rest[1:]
		}
	case unit == "n-":
		sign = "-"
	case strings.HasPrefix(unit, "n-") && len(rest) == 0:
		b, err := strconv.Atoi(unit[1:])
		return Nth{a, b}, err == nil
	default:
		return Nth{}, false
	}
	if len(rest) != 1 || rest[0].Kind != syntax.Number || !rest[0].Integer || rest[0].Raw == "" {
		return Nth{}, false
	}
	raw := rest[0].Raw
	signed := raw[0] == '+' || raw[0] == '-'
	if signed != (sign == "") {
		return Nth{}, false
	}
	b, err := strconv.Atoi(sign + raw)
	return Nth{a, b}, err == nil
}

func selector(nodes []syntax.Component, depth int) Selector {
	s := Selector{}
	step := SelectorStep{}
	flush := func() {
		if len(step.Parts) > 0 {
			s.Steps = append(s.Steps, step)
		}
		step = SelectorStep{}
	}
	add := func(p SelectorPart) {
		s.Parts = append(s.Parts, p)
		if p.Kind != SelectorPseudoElement {
			step.Parts = append(step.Parts, p)
		}
	}
	var filtered []syntax.Component
	for _, v := range nodes {
		if v.Kind != syntax.Comment {
			filtered = append(filtered, v)
		}
	}
	nodes = filtered
	for i := 0; i < len(nodes); i++ {
		v := nodes[i]
		kind := v.Kind
		if kind == syntax.Whitespace || kind == syntax.Delim && (v.Text == ">" || v.Text == "+" || v.Text == "~") {
			if kind == syntax.Whitespace {
				if i+1 == len(nodes) || len(step.Parts) == 0 {
					continue
				}
				next := nodes[i+1]
				if next.Kind == syntax.Delim && (next.Text == ">" || next.Text == "+" || next.Text == "~") {
					continue
				}
			}
			if len(step.Parts) == 0 && (depth == 0 || i != 0) {
				s.Invalid = true
			}
			flush()
			t := CombinatorDescendant
			name := " "
			if kind == syntax.Delim {
				name = v.Text
				t = map[string]SelectorKind{">": CombinatorChild, "+": CombinatorAdjacent, "~": CombinatorSibling}[name]
			}
			step.Combinator = t
			s.Parts = append(s.Parts, SelectorPart{Name: name, Kind: t})
			continue
		}
		switch kind {
		case syntax.Ident:
			if len(step.Parts) != 0 {
				s.Invalid = true
			}
			add(SelectorPart{Name: syntax.ASCIILower(v.Text), Kind: SelectorTag})
			s.weight.Types++
		case syntax.Hash:
			if !v.ID {
				s.Invalid = true
			}
			add(SelectorPart{Name: v.Text, Kind: SelectorID})
			s.weight.IDs++
		case syntax.Delim:
			if v.Text == "*" {
				if len(step.Parts) != 0 {
					s.Invalid = true
				}
				add(SelectorPart{Name: "*", Kind: SelectorTag})
				continue
			}
			if v.Text != "." || i+1 >= len(nodes) || nodes[i+1].Kind != syntax.Ident {
				s.Invalid = true
				continue
			}
			i++
			add(SelectorPart{Name: nodes[i].Text, Kind: SelectorClass})
			s.weight.Classes++
		case syntax.LeftBracket:
			a := syntax.Significant(v.Children)
			if len(a) == 0 || a[0].Kind != syntax.Ident {
				s.Invalid = true
				continue
			}
			p := SelectorPart{Name: syntax.ASCIILower(a[0].Text), Kind: SelectorAttribute}
			s.weight.Classes++
			if len(a) == 1 {
				add(p)
				continue
			}
			pos := 1
			op := a[pos].Text
			pos++
			if op != "=" && pos < len(a) && a[pos].Text == "=" {
				op += "="
				pos++
			}
			switch op {
			case "=", "~=", "|=", "^=", "$=", "*=":
			default:
				s.Invalid = true
			}
			if pos >= len(a) || (a[pos].Kind != syntax.String && a[pos].Kind != syntax.Ident) {
				s.Invalid = true
				continue
			}
			p.Operator, p.Value = op, a[pos].Text
			if pos+1 < len(a) {
				p.Modifier = syntax.ASCIILower(a[pos+1].Text)
				if pos+2 != len(a) || (p.Modifier != "s" && p.Modifier != "i") {
					s.Invalid = true
				}
			}
			add(p)
		case syntax.Colon:
			i++
			element := i < len(nodes) && nodes[i].Kind == syntax.Colon
			if element {
				i++
			}
			if i >= len(nodes) || (nodes[i].Kind != syntax.Function && nodes[i].Kind != syntax.Ident) {
				s.Invalid = true
				continue
			}
			c := nodes[i]
			name := syntax.ASCIILower(c.Text)
			if element || c.Kind == syntax.Ident && (name == "before" || name == "after" || name == "first-letter" || name == "first-line") {
				if s.Target != "" {
					s.Invalid = true
				}
				if len(step.Parts) == 0 {
					step.Parts = append(step.Parts, SelectorPart{Name: "*", Kind: SelectorTag})
				}
				s.Target = name
				switch name {
				case "before", "after", "backdrop":
				case "-webkit-backdrop":
					s.Target = "backdrop"
				case "-webkit-progress-bar":
					s.Target = "progress-track"
				case "-webkit-progress-value":
					s.Target = "progress-value"
				default:
					s.Invalid = true
				}
				add(SelectorPart{Name: name, Kind: SelectorPseudoElement})
				s.weight.Types++
				continue
			}
			p := SelectorPart{Name: name, Kind: SelectorPseudoClass}
			if c.Kind == syntax.Function {
				p.Kind = SelectorPseudoFunction
				for _, a := range c.Children {
					if a.Kind != syntax.Comment {
						p.Args = append(p.Args, a.Raw)
					}
				}
				switch name {
				case "not", "is", "has", "where":
					p.Selectors = selectors(c.Children, depth+1, name == "is" || name == "where")
					var best Specificity
					for _, sub := range p.Selectors {
						if sub.Invalid {
							s.Invalid = true
						}
						if sub.weight.Compare(best) > 0 {
							best = sub.weight
						}
					}
					if name != "where" {
						s.weight.IDs += best.IDs
						s.weight.Classes += best.Classes
						s.weight.Types += best.Types
					}
				default:
					s.weight.Classes++
					if strings.HasPrefix(name, "nth-") {
						n, ok := ParseNth(c.Children)
						if ok {
							p.Nth = &n
						} else {
							s.Invalid = true
						}
					}
				}
			} else {
				s.weight.Classes++
			}
			add(p)
		default:
			s.Invalid = true
		}
	}
	if len(s.Parts) == 0 || len(step.Parts) == 0 && s.Target == "" {
		s.Invalid = true
	}
	flush()
	return s
}

// Equivalent compares selector branches, including attribute operators and
// pseudo arguments. Known vendor aliases match the same generated target.
func (a Selector) Equivalent(b Selector) bool {
	if a.Invalid != b.Invalid || a.Target != b.Target || len(a.Parts) != len(b.Parts) {
		return false
	}
	for i, p := range a.Parts {
		q := b.Parts[i]
		if p.Kind != q.Kind || p.Operator != q.Operator || p.Modifier != q.Modifier || p.Value != q.Value || !slices.Equal(p.Args, q.Args) {
			return false
		}
		if p.Name != q.Name && (p.Kind != SelectorPseudoElement || a.Target == "") {
			return false
		}
	}
	return true
}
