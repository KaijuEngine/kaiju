package dialogue

import (
	"fmt"
	"strings"
)

// Program is a read-only snapshot. Share it between previews and gameplay
// sessions without storing the project's flags or current node in the asset.
type Program struct {
	doc        Document
	nodes      map[string]*Node
	characters map[string]Character
}

func (d Document) Prepare() (*Program, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	p := &Program{doc: d.Clone(), nodes: make(map[string]*Node, len(d.Nodes)), characters: make(map[string]Character, len(d.Characters))}
	for i, n := range p.doc.Nodes {
		p.nodes[n.ID] = &p.doc.Nodes[i]
	}
	for _, c := range p.doc.Characters {
		p.characters[c.ID] = c
	}
	return p, nil
}

// Translate checks exact locale, parent language tags, default locale, then
// authored text. Empty translation cells are treated as missing.
func (d Document) Translate(locale, key, text string) string {
	for tag := locale; tag != ""; {
		if v := d.Locales[tag][key]; strings.TrimSpace(v) != "" {
			return v
		}
		i := strings.LastIndexByte(tag, '-')
		if i < 0 {
			break
		}
		tag = tag[:i]
	}
	if v := d.Locales[d.Locale][key]; strings.TrimSpace(v) != "" {
		return v
	}
	return text
}

func enabled(flag string, flags map[string]bool) bool {
	if flag == "" {
		return true
	}
	id, negate := strings.CutPrefix(flag, "!")
	return flags[id] != negate
}

// Line evaluates one visible node. Only automatic jumps are followed,
// preventing a story with deliberate loops from running away on its own.
func (p *Program) Line(id, locale string, flags map[string]bool) (Line, error) {
	if id == "" {
		id = p.doc.Start
	}
	return p.follow(id, locale, flags)
}

func (p *Program) follow(id, locale string, flags map[string]bool) (Line, error) {
	seen := map[string]bool{}
	for id != "" {
		n, ok := p.nodes[id]
		if !ok {
			return Line{}, fmt.Errorf("missing dialogue node %q", id)
		}
		if seen[id] {
			return Line{}, fmt.Errorf("automatic dialogue cycle at %q", id)
		}
		seen[id] = true
		if !enabled(n.Condition, flags) {
			id = n.Else
			continue
		}
		if strings.TrimSpace(n.Text) == "" {
			id = n.Next
			continue
		}
		out := Line{ID: n.ID, Text: p.doc.Translate(locale, n.TextKey(), n.Text), Character: n.Character, Portrait: n.Portrait, Voice: n.Voice, Sequence: n.Sequence}
		if c, ok := p.characters[n.Character]; ok {
			out.Name = p.doc.Translate(locale, "@"+c.ID, c.Name)
			if out.Portrait == "" {
				out.Portrait = c.Portrait
			}
		}
		for _, choice := range n.Choices {
			if enabled(choice.Condition, flags) {
				choice.Text = p.doc.Translate(locale, choice.TextKey(n.ID), choice.Text)
				out.Choices = append(out.Choices, choice)
			}
		}
		if len(out.Choices) == 0 {
			out.Next = n.Next
			out.End = n.Next == ""
		}
		return out, nil
	}
	return Line{End: true}, nil
}

// Advance follows an available choice or the default link when there are no
// available choices. The project decides when to call it.
func (p *Program) Advance(id, choice, locale string, flags map[string]bool) (Line, error) {
	line, err := p.Line(id, locale, flags)
	if err != nil {
		return Line{}, err
	}
	if id != "" && line.ID != id {
		return Line{}, fmt.Errorf("line %q no longer active", id)
	}
	if choice == "" {
		if len(line.Choices) != 0 {
			return Line{}, fmt.Errorf("select a choice on %q", line.ID)
		}
		return p.follow(line.Next, locale, flags)
	}
	for _, c := range line.Choices {
		if c.ID == choice {
			return p.follow(c.Next, locale, flags)
		}
	}
	return Line{}, fmt.Errorf("choice %q unavailable on %q", choice, line.ID)
}

func (d Document) Line(id, locale string, flags map[string]bool) (Line, error) {
	p, err := d.Prepare()
	if err != nil {
		return Line{}, err
	}
	return p.Line(id, locale, flags)
}
func (d Document) Advance(id, choice, locale string, flags map[string]bool) (Line, error) {
	p, err := d.Prepare()
	if err != nil {
		return Line{}, err
	}
	return p.Advance(id, choice, locale, flags)
}
