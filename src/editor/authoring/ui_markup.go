package authoring

import (
	"errors"
	"fmt"
	"go/token"
	"io"
	"maps"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Edits splice byte ranges from the tokenizer. Re-serializing an entire HTML
// DOM can silently reorder Go template actions or change authored whitespace.
type uiMarkup struct {
	source string
	nodes  []*uiNode
	ids    map[string]*uiNode
	body   *uiNode
}

type uiNode struct {
	tag, id, parent          string
	index, parentIndex       int
	attrs                    map[string]string
	start, inner, close, end int
	children                 int
}

func uiVoid(tag string) bool {
	switch tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

func uiName(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func parseUILayout(source string) (*uiMarkup, error) {
	if err := checkUISize(source); err != nil {
		return nil, err
	}
	p := &uiMarkup{source: source, ids: map[string]*uiNode{}}
	z := html.NewTokenizer(strings.NewReader(source))
	var stack []*uiNode
	var offset int
	for {
		kind := z.Next()
		start := offset
		offset += len(z.Raw())
		switch kind {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return nil, z.Err()
			}
			if offset != start {
				return nil, fmt.Errorf("incomplete tag at byte %d", start)
			}
			if len(stack) > 0 {
				return nil, fmt.Errorf("missing closing tag for <%s>", stack[len(stack)-1].tag)
			}
			if len(p.nodes) == 0 {
				return nil, errors.New("expected a layout with HTML elements")
			}
			return p, nil
		case html.EndTagToken:
			tag := z.Token().Data
			if len(stack) == 0 || stack[len(stack)-1].tag != tag {
				return nil, fmt.Errorf("unmatched </%s> at byte %d", tag, start)
			}
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n.close, n.end = start, offset
		case html.StartTagToken, html.SelfClosingTagToken:
			if len(stack) >= 64 || len(p.nodes) >= 2048 {
				return nil, errors.New("UI layout exceeds 2048 elements or 64 levels")
			}
			t := z.Token()
			if !uiName(t.Data) {
				return nil, fmt.Errorf("invalid element name %q", t.Data)
			}
			n := &uiNode{tag: t.Data, start: start, inner: offset, close: offset, end: offset, attrs: map[string]string{}}
			n.index = len(p.nodes) + 1
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				n.parent = parent.id
				n.parentIndex = parent.index
				parent.children++
			}
			for _, attr := range t.Attr {
				if _, ok := n.attrs[attr.Key]; ok {
					return nil, fmt.Errorf("duplicate attribute %q", attr.Key)
				}
				if !uiName(attr.Key) {
					return nil, fmt.Errorf("invalid attribute %q", attr.Key)
				}
				n.attrs[attr.Key] = attr.Val
			}
			n.id = n.attrs["id"]
			if n.id != "" {
				if _, ok := p.ids[n.id]; ok {
					return nil, fmt.Errorf("duplicate UI ID %q", n.id)
				}
				p.ids[n.id] = n
			}
			p.nodes = append(p.nodes, n)
			if t.Data == "body" {
				if p.body != nil {
					return nil, errors.New("duplicate <body>")
				}
				p.body = n
			}
			if !uiVoid(n.tag) {
				if kind == html.SelfClosingTagToken {
					return nil, fmt.Errorf("provide an explicit closing tag for <%s>", t.Data)
				}
				stack = append(stack, n)
			}
		}
	}
}

func (p *uiMarkup) describe(n *uiNode) args {
	out := args{"tag": n.tag, "id": n.id, "attrs": n.attrs, "parent": n.parent, "children": n.children, "index": n.index, "parentIndex": n.parentIndex}
	if n.children == 0 {
		out["text"] = html.UnescapeString(p.source[n.inner:n.close])
	}
	return out
}

func (p *uiMarkup) inspect(info args, id string) (any, error) {
	if id != "" {
		n := p.ids[id]
		if n == nil {
			return nil, fmt.Errorf("UI element %q not found", id)
		}
		return p.describe(n), nil
	}
	elements := make([]args, len(p.nodes))
	for i, n := range p.nodes {
		elements[i] = p.describe(n)
	}
	info["elements"], info["count"] = elements, len(elements)
	return info, nil
}

func updateUIAttributes(attrs map[string]string, a args) error {
	if raw := a["attrs"]; raw != nil {
		m, ok := raw.(args)
		if !ok {
			return errors.New("attrs must be a table")
		}
		for k, v := range m {
			if !uiName(k) {
				return fmt.Errorf("invalid attribute %q, use lowercase names", k)
			}
			switch x := v.(type) {
			case string:
				attrs[k] = x
			case bool:
				if x {
					attrs[k] = ""
				} else {
					delete(attrs, k)
				}
			default:
				return fmt.Errorf("attribute %s must be a string or boolean", k)
			}
		}
	}
	if raw := a["style"]; raw != nil {
		changes, ok := raw.(args)
		if !ok {
			return errors.New("style must be a table")
		}
		for _, k := range slices.Sorted(maps.Keys(changes)) {
			value, ok := changes[k].(string)
			if !ok || !uiName(k) || strings.TrimSpace(value) == "" {
				return fmt.Errorf("expected a CSS property and string value for %q", k)
			}
			declarations, issues := syntax.ParseDeclarations(k + ":" + value)
			if len(declarations) != 1 || len(issues) != 0 || declarations[0].Name != k {
				return fmt.Errorf("invalid value for CSS property %q", k)
			}
			attrs["style"] = syntax.SetDeclaration(attrs["style"], k, value)
		}
	}
	return nil
}

func (n *uiNode) openingTag() string {
	t := html.Token{Type: html.StartTagToken, Data: n.tag}
	for _, k := range slices.Sorted(maps.Keys(n.attrs)) {
		t.Attr = append(t.Attr, html.Attribute{Key: k, Val: n.attrs[k]})
	}
	return t.String()
}

func (p *uiMarkup) edit(op, id string, a args) (string, error) {
	n := p.ids[id]
	appendChild := op == "ui.append"
	var parent *uiNode
	if appendChild {
		parent = p.body
		if key, ok := a["parent"]; ok {
			parentID, valid := key.(string)
			if !valid {
				return "", errors.New("parent must be an element ID")
			}
			parent = p.ids[parentID]
		}
		if parent == nil || uiVoid(parent.tag) {
			return "", errors.New("append requires an existing container ID or body")
		}
		tag, _ := a["tag"].(string)
		if !uiName(tag) || tag == "html" || tag == "head" || tag == "body" || tag == "style" {
			return "", errors.New("choose a child element tag")
		}
		n = &uiNode{tag: tag, attrs: map[string]string{}}
		if id != "" {
			n.attrs["id"] = id
		}
	} else if n == nil {
		return "", fmt.Errorf("UI element %q not found", id)
	}
	switch op {
	case "ui.remove":
		if n.tag == "html" || n.tag == "head" || n.tag == "body" {
			return "", errors.New("cannot remove document root elements")
		}
		return p.source[:n.start] + p.source[n.end:], nil
	case "ui.set", "ui.append":
	default:
		return "", fmt.Errorf("unknown UI operation %q", op)
	}
	startTag := p.source[n.start:n.inner]
	if appendChild || a["attrs"] != nil || a["style"] != nil {
		if strings.Contains(startTag, "{{") {
			return "", errors.New("use ui.replace to change a templated opening tag")
		}
		if err := updateUIAttributes(n.attrs, a); err != nil {
			return "", err
		}
		startTag = n.openingTag()
	}
	inner := p.source[n.inner:n.close]
	if raw, ok := a["text"]; ok {
		value, ok := raw.(string)
		if !ok || n.children != 0 || uiVoid(n.tag) || n.tag == "style" {
			return "", errors.New("text requires a leaf element and string")
		}
		inner = html.EscapeString(value)
	}
	if appendChild {
		child := startTag + inner
		if !uiVoid(n.tag) {
			child += "</" + n.tag + ">"
		}
		return p.source[:parent.close] + child + p.source[parent.close:], nil
	}
	return p.source[:n.start] + startTag + inner + p.source[n.close:], nil
}

func (n *uiNode) validateAttributes(d *Document) error {
	for key, value := range n.attrs {
		switch {
		case strings.HasPrefix(key, "on"):
			if !token.IsIdentifier(value) {
				return fmt.Errorf("%s must name a single Go callback", key)
			}
		case key == "style":
			if _, err := validateUICSS(value, true); err != nil {
				return err
			}
		case key == "href":
			if n.tag == "a" && strings.HasPrefix(value, "#") && !strings.Contains(value, "{{") {
				continue
			}
			if n.tag != "link" || n.attrs["rel"] != "stylesheet" {
				return errors.New("external links are unavailable for automated layouts")
			}
			if value != "kaiju:theme" {
				cc, err := d.asset(value, "Css")
				if err != nil || value != cc.Id() || !uiName(strings.ToLower(value)) {
					return errors.New("expected a project CSS content ID or kaiju:theme")
				}
				css, err := readUISource(d, cc.Path)
				if err != nil {
					return err
				}
				if _, err = validateUICSS(css, false); err != nil {
					return err
				}
			}
		case key == "src":
			cc, err := d.asset(value, "Texture")
			if n.tag != "img" || err != nil || value != cc.Id() || !uiName(strings.ToLower(value)) {
				return errors.New("expected an image with a project texture content ID")
			}
		case key == "target" || key == "action" || key == "formaction" || key == "srcset" || key == "srcdoc" || key == "download" || key == "formtarget" || key == "ping":
			return fmt.Errorf("attribute %s unavailable in automated UI layouts", key)
		}
	}
	return nil
}
