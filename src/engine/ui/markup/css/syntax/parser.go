package syntax

import "strings"

// Component is a token, a function or a balanced block. Raw and Span cover
// the entire component. Children exclude its opening and closing delimiters.
type Component struct {
	Token
	Children []Component
}

func (c Component) Trivia() bool { return c.Kind == Whitespace || c.Kind == Comment }
func Trim(v []Component) []Component {
	for len(v) > 0 && v[0].Trivia() {
		v = v[1:]
	}
	for len(v) > 0 && v[len(v)-1].Trivia() {
		v = v[:len(v)-1]
	}
	return v
}
func Significant(v []Component) []Component {
	out := make([]Component, 0, len(v))
	for _, c := range v {
		if !c.Trivia() {
			out = append(out, c)
		}
	}
	return out
}
func Text(v []Component) string {
	if len(v) == 1 {
		return v[0].Raw
	}
	var b strings.Builder
	for _, c := range v {
		b.WriteString(c.Raw)
	}
	return b.String()
}

// Split partitions siblings only. Separators inside strings, functions and
// blocks have already been consumed as part of their respective component.
func Split(v []Component, sep Kind) [][]Component {
	var groups [][]Component
	for i := 0; i < len(v); i++ {
		if v[i].Kind == sep {
			groups = append(groups, Trim(v[:i]))
			v = v[i+1:]
			i = -1
		}
	}
	return append(groups, Trim(v))
}

func closing(k Kind) Kind {
	switch k {
	case Function, LeftParen:
		return RightParen
	case LeftBracket:
		return RightBracket
	case LeftBrace:
		return RightBrace
	}
	return EOF
}

func ParseComponentValues(source string) ([]Component, []Diagnostic) {
	return readComponents(NewTokenizer(source))
}

func readComponents(l *Tokenizer) ([]Component, []Diagnostic) {
	type frame struct {
		open     Token
		children []Component
	}
	stack := []frame{{}}
	for {
		t := l.Next()
		top := &stack[len(stack)-1]
		if len(stack) > 1 && (t.Kind == closing(top.open.Kind) || t.Kind == EOF) {
			v := Component{Token: top.open, Children: top.children}
			v.Span.End = t.Span.End
			v.Raw = l.source[v.Span.Start-l.base : v.Span.End-l.base]
			if t.Kind == EOF {
				l.problem(v.Span.Start-l.base, "unclosed block or function")
			}
			stack = stack[:len(stack)-1]
			parent := &stack[len(stack)-1]
			parent.children = append(parent.children, v)
			continue
		}
		if t.Kind == EOF {
			return top.children, l.Diagnostics
		}
		if closing(t.Kind) != EOF {
			stack = append(stack, frame{open: t})
			continue
		}
		switch t.Kind {
		case RightBrace, RightBracket, RightParen:
			l.problem(t.Span.Start, "unmatched closing delimiter")
		}
		top.children = append(top.children, Component{Token: t})
	}
}

type Stylesheet struct {
	Source string
	Rules  []Rule
}
type Rule struct {
	Span Span
	// Name is empty for qualified rules and decoded for at-rules.
	Name    string
	Prelude []Component
	Block   *Component
}
type Declaration struct {
	Name            string
	Span, ValueSpan Span
	Value           []Component
	Important       bool
}

type BlockItem struct {
	Span        Span
	Declaration *Declaration
	Rule        *Rule
}

func ParseStylesheet(source string) (Stylesheet, []Diagnostic) {
	l := NewTokenizer(source)
	if strings.HasPrefix(source, "\ufeff") {
		l.at = len("\ufeff")
	}
	components, problems := readComponents(l)
	s := Stylesheet{Source: source}
	for len(components) > 0 {
		c := components[0]
		if c.Trivia() || c.Kind == CDO || c.Kind == CDC {
			components = components[1:]
			continue
		}
		r, n := consumeRule(components, false)
		if r == nil {
			problems = append(problems, Diagnostic{c.Span, "expected rule block"})
		} else {
			s.Rules = append(s.Rules, *r)
		}
		components = components[n:]
	}
	return s, problems
}

func consumeRule(v []Component, nested bool) (*Rule, int) {
	r := Rule{Span: Span{Start: v[0].Span.Start}}
	start := 0
	if v[0].Kind == AtKeyword {
		r.Name = v[0].Text
		start = 1
	}
	for i := start; i < len(v); i++ {
		c := &v[i]
		if c.Kind == LeftBrace {
			r.Prelude = Trim(v[start:i])
			r.Block = c
			r.Span.End = c.Span.End
			return &r, i + 1
		}
		if c.Kind == Semicolon && (start == 1 || nested) {
			if start == 0 {
				return nil, i + 1
			}
			r.Prelude = Trim(v[start:i])
			r.Span.End = c.Span.End
			return &r, i + 1
		}
	}
	if start == 1 {
		r.Prelude = Trim(v[start:])
		r.Span.End = v[len(v)-1].Span.End
		return &r, len(v)
	}
	return nil, len(v)
}

func declaration(v []Component, name Token, colon int) Declaration {
	d := Declaration{Name: name.Text, Span: Span{name.Span.Start, v[len(v)-1].Span.End}}
	value := v[colon+1:]
	// Ignore comments for recognizing importance, while retaining the spelling
	// and interior trivia of the value itself.
	end := len(value)
	for end > 0 && value[end-1].Trivia() {
		end--
	}
	if end > 0 && value[end-1].Kind == Ident && strings.EqualFold(value[end-1].Text, "important") {
		i := end - 1
		for i > 0 && value[i-1].Trivia() {
			i--
		}
		if i > 0 && value[i-1].Kind == Delim && value[i-1].Text == "!" {
			value = value[:i-1]
			d.Important = true
		}
	}
	// Trim only surrounding whitespace. Comments belong to the authored value.
	for len(value) > 0 && value[0].Kind == Whitespace {
		value = value[1:]
	}
	for len(value) > 0 && value[len(value)-1].Kind == Whitespace {
		value = value[:len(value)-1]
	}
	d.Value = value
	d.ValueSpan = Span{v[colon].Span.End, v[colon].Span.End}
	if len(value) > 0 {
		d.ValueSpan = Span{value[0].Span.Start, value[len(value)-1].Span.End}
		if strings.EqualFold(d.Name, "unicode-range") {
			// This descriptor enables an additional token in its own value only.
			l := NewTokenizer(Text(value))
			l.base = d.ValueSpan.Start
			l.unicodeRanges = true
			d.Value, _ = readComponents(l)
		}
	}
	return d
}

// ParseBlock consumes mixed declarations and nested rules in authored order.
func ParseBlock(v []Component) ([]BlockItem, []Diagnostic) {
	var out []BlockItem
	var problems []Diagnostic
	for len(v) > 0 {
		if v[0].Trivia() || v[0].Kind == Semicolon {
			v = v[1:]
			continue
		}
		if v[0].Kind == Ident {
			colon := 1
			for colon < len(v) && v[colon].Trivia() {
				colon++
			}
			if colon < len(v) && v[colon].Kind == Colon {
				custom := strings.HasPrefix(v[0].Text, "--")
				i := colon + 1
				first := i
				for first < len(v) && v[first].Trivia() {
					first++
				}
				for i < len(v) && v[i].Kind != Semicolon {
					if !custom && v[i].Kind == LeftBrace && i != first {
						break
					}
					i++
				}
				if i == len(v) || v[i].Kind == Semicolon {
					d := declaration(v[:i], v[0].Token, colon)
					args := Trim(d.Value)
					if custom || len(args) < 2 || args[0].Kind != LeftBrace {
						out = append(out, BlockItem{Span: d.Span, Declaration: &d})
						v = v[i:]
						continue
					}
				}
			}
		}
		r, n := consumeRule(v, true)
		span := Span{v[0].Span.Start, v[n-1].Span.End}
		if r == nil {
			problems = append(problems, Diagnostic{span, "expected declaration or nested rule"})
		}
		out = append(out, BlockItem{Span: span, Rule: r})
		v = v[n:]
	}
	return out, problems
}

func ParseDeclarations(source string) ([]Declaration, []Diagnostic) {
	v, problems := ParseComponentValues(source)
	items, more := ParseBlock(v)
	problems = append(problems, more...)
	var out []Declaration
	for _, item := range items {
		if item.Declaration != nil {
			out = append(out, *item.Declaration)
		}
	}
	return out, problems
}

// SetDeclaration edits an inline declaration list using source spans. It
// replaces the first occurrence and removes later duplicates of the same name.
func SetDeclaration(source, name, value string) string {
	nodes, _ := ParseComponentValues(source)
	items, _ := ParseBlock(nodes)
	replacement := name + ": " + value
	var out strings.Builder
	last := 0
	found := false
	for _, item := range items {
		d := item.Declaration
		if d == nil || d.Name != name && (strings.HasPrefix(name, "--") || !strings.EqualFold(d.Name, name)) {
			continue
		}
		start, end := d.Span.Start, d.Span.End
		if found {
			// Drop horizontal separation belonging to a duplicate, while
			// retaining comments, line breaks, and unrelated declarations.
			for start > last && (source[start-1] == ' ' || source[start-1] == '\t') {
				start--
			}
			if end < len(source) && source[end] == ';' {
				end++
			}
		}
		out.WriteString(source[last:start])
		if !found {
			out.WriteString(replacement)
			if end == len(source) {
				out.WriteByte(';')
			}
			found = true
		}
		last = end
	}
	if found {
		out.WriteString(source[last:])
		return out.String()
	}
	if len(source) > 0 {
		out.WriteString(source)
		last := len(nodes) - 1
		for last >= 0 && nodes[last].Trivia() {
			last--
		}
		if last >= 0 && nodes[last].Kind != Semicolon {
			out.WriteByte(';')
		}
		if c := source[len(source)-1]; c != ' ' && c != '\n' && c != '\r' && c != '\f' && c != '\t' {
			out.WriteByte(' ')
		}
	}
	out.WriteString(replacement)
	out.WriteByte(';')
	return out.String()
}
