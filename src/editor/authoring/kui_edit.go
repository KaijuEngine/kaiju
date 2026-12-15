package authoring

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"

	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// StudioEdit addresses authored nodes, never a rendered instance of a repeat.
// Insert accepts a KUI fragment. Text and attribute values are unescaped.
type StudioEdit struct {
	Op       string   `json:"op"`
	Key      string   `json:"key,omitempty"`
	Keys     []string `json:"keys,omitempty"`
	Name     string   `json:"name,omitempty"`
	Value    string   `json:"value,omitempty"`
	Parent   string   `json:"parent,omitempty"`
	Before   string   `json:"before,omitempty"`
	Selector string   `json:"selector,omitempty"`
	State    string   `json:"state,omitempty"`
	MaxWidth int      `json:"maxWidth,omitempty"`
	Timeline string   `json:"timeline,omitempty"`
}

func (s *StudioDocument) expect(revision string) error {
	if revision == "" || revision != s.Revision() {
		return errors.New("UI revision changed, inspect the current draft before editing")
	}
	return nil
}

// Patch resolves each target in the result of the preceding edit, then
// publishes one undo step only after the entire dependency graph is valid.
func (s *StudioDocument) Patch(revision string, edits []StudioEdit) error {
	if err := s.expect(revision); err != nil {
		return err
	}
	if len(edits) == 0 || len(edits) > 128 {
		return errors.New("expected 1 to 128 UI edits")
	}
	source := s.Source()
	remaining := 128
	for i, e := range edits {
		batch, err := e.expandLayers(source)
		if err != nil {
			return fmt.Errorf("edit %d (%s): %w", i+1, e.Op, err)
		}
		remaining -= len(batch)
		if remaining < 0 {
			return errors.New("UI transaction exceeds 128 edits after expanding layer operations")
		}
		for _, op := range batch {
			source, err = op.apply(source, s.Path())
			if err != nil {
				return fmt.Errorf("edit %d (%s): %w", i+1, e.Op, err)
			}
		}
	}
	if source == s.Source() {
		return nil
	}
	next, err := s.snapshot(source)
	if err != nil {
		return err
	}
	if len(s.undo) == 64 {
		s.undo[0] = studioSnapshot{}
		s.undo = s.undo[1:]
	}
	s.undo = append(s.undo, s.current)
	s.redo = nil
	s.current = next
	return nil
}

func (s *StudioDocument) travel(revision string, from, to *[]studioSnapshot) error {
	if err := s.expect(revision); err != nil {
		return err
	}
	i := len(*from) - 1
	if i < 0 {
		return errors.New("no more UI history in this direction")
	}
	*to = append(*to, s.current)
	s.current = (*from)[i]
	(*from)[i] = studioSnapshot{}
	*from = (*from)[:i]
	return nil
}

func (s *StudioDocument) Undo(revision string) error { return s.travel(revision, &s.undo, &s.redo) }
func (s *StudioDocument) Redo(revision string) error { return s.travel(revision, &s.redo, &s.undo) }

func (e StudioEdit) apply(source, path string) (string, error) {
	if e.Op == "replace" {
		return e.Value, nil
	}
	doc, err := kui.Parse(source)
	if err != nil {
		return "", err
	}
	if e.Op == "css" {
		return e.sheet(source, doc)
	}
	if e.Op == "rule" || e.Op == "erase" {
		return e.designRule(source, path, doc)
	}
	var node, parent, before *kui.Element
	for _, n := range doc.Nodes {
		if n.Key == e.Key {
			node = n
		}
		if n.Key == e.Parent {
			parent = n
		}
		if n.Key == e.Before {
			before = n
		}
	}
	if e.Op != "insert" && node == nil {
		return "", fmt.Errorf("unknown UI key %q", e.Key)
	}
	switch e.Op {
	case "remove":
		if node.Parent == "" {
			return "", errors.New("cannot remove the root")
		}
		return source[:node.Start] + source[node.End:], nil
	case "text":
		for _, n := range doc.Nodes {
			if n.Parent == node.Key {
				return "", errors.New("text requires a leaf element")
			}
		}
		if strings.Contains(source[node.Inner:node.Close], "<!--") {
			return "", errors.New("use source editing to preserve embedded comments")
		}
		return content(source, node, html.EscapeString(e.Value))
	case "attr", "unset", "style":
		return e.attribute(source, node)
	case "insert", "move":
		if parent == nil || uiVoid(parent.Tag) || parent.Tag == "textarea" {
			return "", fmt.Errorf("invalid UI parent %q", e.Parent)
		}
		if e.Before != "" && (before == nil || before.Parent != parent.Key) {
			return "", fmt.Errorf("%q is not a child of %q", e.Before, e.Parent)
		}
		at := parent.Close
		if before != nil {
			at = before.Start
		}
		value := e.Value
		if e.Op == "move" {
			if node.Parent == "" || parent.Start >= node.Start && parent.Start < node.End {
				return "", errors.New("cannot move a node into itself or a descendant")
			}
			value = source[node.Start:node.End]
			if at >= node.End {
				at -= node.End - node.Start
			}
			source = source[:node.Start] + source[node.End:]
		}
		if parent.End == parent.Inner {
			return source[:at-2] + ">" + value + "</" + parent.Tag + ">" + source[at:], nil
		}
		return source[:at] + value + source[at:], nil
	default:
		return "", fmt.Errorf("unknown UI edit %q", e.Op)
	}
}

func content(source string, n *kui.Element, value string) (string, error) {
	if uiVoid(n.Tag) {
		return "", fmt.Errorf("<%s> cannot have content", n.Tag)
	}
	if n.Inner == n.End {
		return source[:n.Inner-2] + ">" + value + "</" + n.Tag + ">" + source[n.End:], nil
	}
	return source[:n.Inner] + value + source[n.Close:], nil
}

// Match whole attributes, including quoted values containing spaces or the
// names of other attributes. Replace only the requested source span.
var studioAttr = regexp.MustCompile(`(?i)\s+([a-z][a-z0-9_-]*)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s>]+))?`)

func (e StudioEdit) attribute(source string, n *kui.Element) (string, error) {
	name, value := e.Name, e.Value
	if e.Op == "style" {
		var err error
		value, err = e.declaration(n.Attrs["style"])
		if err != nil {
			return "", err
		}
		name = "style"
	}
	if !uiName(name) || name == "key" {
		return "", errors.New("expected a lowercase, non-key UI attribute")
	}
	tag := source[n.Start:n.Inner]
	value = html.EscapeString(value)
	for _, m := range studioAttr.FindAllStringSubmatchIndex(tag, -1) {
		if !strings.EqualFold(tag[m[2]:m[3]], name) {
			continue
		}
		if e.Op == "unset" {
			return source[:n.Start+m[0]] + source[n.Start+m[1]:], nil
		}
		if m[4] < 0 {
			at := n.Start + m[3]
			return source[:at] + `="` + value + `"` + source[at:], nil
		}
		a, b := n.Start+m[4], n.Start+m[5]
		if source[a] == '"' || source[a] == '\'' {
			a++
			b--
		} else {
			value = `"` + value + `"`
		}
		return source[:a] + value + source[b:], nil
	}
	if e.Op == "unset" {
		return "", fmt.Errorf("attribute %q not found", name)
	}
	at := n.Inner - 1
	if strings.HasSuffix(tag, "/>") {
		at--
	}
	return source[:at] + " " + name + `="` + value + `"` + source[at:], nil
}

// An ordinary selector targets exactly one top-level rule. Never guess which
// condition or duplicate rule the caller intended to edit.
func (e StudioEdit) sheet(source string, doc *kui.Document) (string, error) {
	var start, end int
	for _, style := range doc.Styles {
		if style.Attrs["src"] != "" {
			continue
		}
		sheet, issues := syntax.ParseStylesheet(source[style.Inner:style.Close])
		if len(issues) > 0 {
			return "", errors.New(issues[0].Message)
		}
		for _, r := range sheet.Rules {
			if r.Name != "" || r.Block == nil || syntax.Text(r.Prelude) != e.Selector {
				continue
			}
			if start != 0 {
				return "", fmt.Errorf("ambiguous UI selector %q", e.Selector)
			}
			start = style.Inner + r.Block.Span.Start + 1
			end = style.Inner + r.Block.Span.End - 1
		}
	}
	if start == 0 {
		return "", fmt.Errorf("no local rule matching %q", e.Selector)
	}
	block, err := e.declaration(source[start:end])
	if err != nil {
		return "", err
	}
	return source[:start] + block + source[end:], nil
}

func (e StudioEdit) declaration(block string) (string, error) {
	value := strings.TrimSpace(e.Value)
	parts, issues := syntax.ParseComponentValues(e.Name + ":" + value)
	items, problems := syntax.ParseBlock(parts)
	if value == "" || strings.Contains(strings.ToLower(value), "</style") || len(issues)+len(problems) != 0 || len(items) != 1 || items[0].Declaration == nil ||
		items[0].Declaration.Name != e.Name || len(syntax.Trim(items[0].Declaration.Value)) == 0 || items[0].Span.End != len(e.Name)+1+len(value) {
		return "", fmt.Errorf("expected a single CSS declaration for %q", e.Name)
	}
	decls, issues := syntax.ParseDeclarations(block)
	if len(issues) != 0 {
		return "", errors.New(issues[0].Message)
	}
	// Preserve fallbacks. Edit the last effective declaration of this exact
	// property and retain its priority and surrounding comments.
	var winner *syntax.Declaration
	for i := range decls {
		d := &decls[i]
		if d.Name != e.Name && (strings.HasPrefix(e.Name, "--") || !strings.EqualFold(d.Name, e.Name)) {
			continue
		}
		if winner == nil || !winner.Important || d.Important {
			winner = d
		}
	}
	if winner == nil {
		return syntax.SetDeclaration(block, e.Name, value), nil
	}
	if winner.Important && items[0].Declaration.Important {
		value = syntax.Text(items[0].Declaration.Value)
	}
	span := winner.ValueSpan
	if v := syntax.Trim(winner.Value); len(v) > 0 {
		span.Start, span.End = v[0].Span.Start, v[len(v)-1].Span.End
	}
	return block[:span.Start] + value + block[span.End:], nil
}
