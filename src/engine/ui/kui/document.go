// Package kui compiles versioned Kaiju UI documents for the native markup engine.
// The authored tree is never reconstructed from the expanded runtime document.
package kui

import (
	"fmt"
	"go/token"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	Version   = 1
	Blank     = `<kui version="1"><body key="root"></body></kui>`
	maxSource = 256 << 10
	maxNodes  = 2048
	maxDepth  = 64
)

// Element spans are byte offsets in the original source. Start:Inner covers
// the opening tag, Inner:Close the contents and Close:End the closing tag.
type Element struct {
	Key, Parent, Tag         string
	Attrs                    map[string]string
	Start, Inner, Close, End int
	children                 []*Element
	text                     string
	control                  string
}

type Prop struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Default *string  `json:"default,omitempty"`
	Values  []string `json:"values,omitempty"`
}

// ParseEnumValues reads comma-separated options, preserving spaces within a
// label. Declarations without a comma retain the original whitespace syntax.
func ParseEnumValues(raw string) ([]string, error) {
	var values []string
	if strings.Contains(raw, ",") {
		values = strings.Split(raw, ",")
	} else {
		values = strings.Fields(raw)
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("provide at least one enum option")
	}
	seen := make(map[string]bool, len(values))
	for i, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("enum option %d is empty", i+1)
		}
		if seen[value] {
			return nil, fmt.Errorf("duplicate enum option %q", value)
		}
		seen[value] = true
		values[i] = value
	}
	return values, nil
}

type Document struct {
	Nodes, Styles []*Element
	Props         []Prop
	Controls      []Control
	Actions       []string
	Dependencies  map[string]string
	assets        map[string]bool
	slots         map[string]bool
}

var (
	identifier   = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]*$`)
	attribute    = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	authoredAttr = regexp.MustCompile(`^\s+[a-zA-Z][a-zA-Z0-9_-]*(?:\s*=\s*("[^"]*"|'[^']*'|[^\s"'=<>\x60]+))?`)
	assetID      = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}(?:\.[a-zA-Z0-9]{1,12})?$`)
	field        = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]*(\.[a-zA-Z_][a-zA-Z0-9_-]*)*$`)
)

// The HTML tokenizer silently drops duplicate attributes. Require the raw
// source to contain exactly one well-formed attribute for every parsed one
// so editing a key can never uncover a second, previously ignored value.
func checkOpening(raw string, t html.Token) bool {
	raw = raw[1+len(t.Data):]
	for range t.Attr {
		end := authoredAttr.FindStringIndex(raw)
		if end == nil {
			return false
		}
		raw = raw[end[1]:]
	}
	raw = strings.TrimLeft(raw, " \t\n\f\r")
	return raw == ">" || raw == "/>"
}

func isVoid(tag string) bool {
	switch tag {
	case "br", "hr", "img", "input":
		return true
	}
	return false
}

// Parse reads the editable source, including every inactive branch, without
// resolving dependencies, executing templates or requiring example data.
func Parse(source string) (*Document, error) {
	if len(source) > maxSource || !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		return nil, fmt.Errorf("expected UTF-8 KUI source up to %d bytes without NUL", maxSource)
	}
	root := &Element{}
	stack := []*Element{root}
	z := html.NewTokenizer(strings.NewReader(source))
	offset, count := 0, 0
	for {
		kind := z.Next()
		start := offset
		offset += len(z.Raw())
		parent := stack[len(stack)-1]
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return nil, z.Err()
			}
			if len(stack) != 1 || start != offset {
				return nil, fmt.Errorf("incomplete KUI at byte %d, expected </%s>", start, parent.Tag)
			}
			break
		}
		t := z.Token()
		switch kind {
		case html.CommentToken:
			continue
		case html.TextToken:
			if parent == root || parent.Tag == "kui" {
				if strings.TrimSpace(t.Data) != "" {
					return nil, fmt.Errorf("unexpected text at byte %d", start)
				}
			} else {
				parent.children = append(parent.children, &Element{text: t.Data, Start: start, End: offset})
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			count++
			if len(stack) > maxDepth || count > maxNodes {
				return nil, fmt.Errorf("KUI node or depth limit exceeded at byte %d", start)
			}
			if !checkOpening(source[start:offset], t) {
				return nil, fmt.Errorf("invalid or duplicate attribute at byte %d", start)
			}
			n := &Element{Tag: t.Data, Parent: parent.Key, Start: start, Inner: offset, Close: offset, End: offset, Attrs: map[string]string{}}
			for _, a := range t.Attr {
				if _, dup := n.Attrs[a.Key]; dup || !attribute.MatchString(a.Key) {
					return nil, fmt.Errorf("invalid or duplicate attribute %q at byte %d", a.Key, start)
				}
				n.Attrs[a.Key] = a.Val
			}
			n.Key = n.Attrs["key"]
			parent.children = append(parent.children, n)
			if kind == html.StartTagToken && !isVoid(n.Tag) {
				stack = append(stack, n)
			}
		case html.EndTagToken:
			if len(stack) == 1 || t.Data != parent.Tag {
				return nil, fmt.Errorf("unexpected </%s> at byte %d", t.Data, start)
			}
			parent.Close, parent.End = start, offset
			stack = stack[:len(stack)-1]
		default:
			return nil, fmt.Errorf("unexpected token at byte %d", start)
		}
	}
	if len(root.children) != 1 || root.children[0].Tag != "kui" || len(root.children[0].Attrs) != 1 || root.children[0].Attrs["version"] != "1" {
		return nil, fmt.Errorf("expected a single <kui version=\"1\"> document")
	}
	d := &Document{Dependencies: map[string]string{}, assets: map[string]bool{}, slots: map[string]bool{}}
	for _, n := range root.children[0].children {
		if len(d.Nodes) > 0 {
			return nil, fmt.Errorf("<body> must be the last child of <kui>")
		}
		if err := d.declare(source, n); err != nil {
			return nil, fmt.Errorf("<%s> at byte %d: %w", n.Tag, n.Start, err)
		}
	}
	if len(d.Nodes) == 0 {
		return nil, fmt.Errorf("missing <body>")
	}
	if err := d.collectControls(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Document) depend(id, kind string) error {
	if !assetID.MatchString(id) {
		return fmt.Errorf("expected a %s project content ID", kind)
	}
	if other := d.Dependencies[id]; other != "" && other != kind {
		return fmt.Errorf("inconsistent asset type for %q", id)
	}
	d.Dependencies[id] = kind
	return nil
}

func (d *Document) declare(source string, n *Element) error {
	a := n.Attrs
	name := a["name"]
	switch n.Tag {
	case "prop":
		if len(n.children) > 0 || !identifier.MatchString(name) || name == "item" {
			return fmt.Errorf("invalid property %q", name)
		}
		for _, p := range d.Props {
			if strings.EqualFold(p.Name, name) {
				return fmt.Errorf("duplicate property %q", name)
			}
		}
		for k := range a {
			if k != "name" && k != "type" && k != "default" && !(k == "values" && a["type"] == "enum") {
				return fmt.Errorf("unexpected attribute %q", k)
			}
		}
		p := Prop{Name: name, Type: a["type"]}
		switch p.Type {
		case "string", "number", "integer", "bool", "texture", "object", "list":
		case "enum":
			var err error
			p.Values, err = ParseEnumValues(a["values"])
			if err != nil {
				return fmt.Errorf("enum %q: %w", name, err)
			}
		default:
			return fmt.Errorf("unknown type %q", p.Type)
		}
		if v, ok := a["default"]; ok {
			p.Default = &v
			if p.Type == "texture" {
				d.assets[v] = true
			}
			if _, err := p.literal(v); err != nil {
				return err
			}
		}
		d.Props = append(d.Props, p)
	case "action":
		if len(n.children) > 0 || len(a) != 1 || !token.IsIdentifier(name) || slices.Contains(d.Actions, name) {
			return fmt.Errorf("invalid or duplicate Go action %q", name)
		}
		d.Actions = append(d.Actions, name)
	case "style":
		d.Styles = append(d.Styles, n)
		if len(a) == 0 {
			return validateCSS(source[n.Inner:n.Close], false, d.assets)
		}
		if len(a) != 1 || strings.TrimSpace(source[n.Inner:n.Close]) != "" {
			return fmt.Errorf("use either inline CSS or src")
		}
		return d.depend(a["src"], ".css")
	case "body":
		return d.visit(n, map[string]bool{}, true)
	default:
		return fmt.Errorf("unknown declaration")
	}
	return nil
}

func (d *Document) visit(n *Element, seen map[string]bool, root bool) error {
	if n.Tag == "" {
		return nil
	}
	if !identifier.MatchString(n.Key) || seen[n.Key] {
		return fmt.Errorf("invalid or duplicate key %q at byte %d", n.Key, n.Start)
	}
	seen[n.Key] = true
	d.Nodes = append(d.Nodes, n)
	a := n.Attrs
	switch n.Tag {
	case "body":
		if !root {
			return fmt.Errorf("nested body")
		}
		for _, k := range []string{"repeat", "if", "by", "slot"} {
			if _, ok := a[k]; ok {
				return fmt.Errorf("body cannot have %s", k)
			}
		}
	case "use":
		if err := d.depend(a["src"], ".kui"); err != nil {
			return err
		}
	case "slot":
		name := a["name"]
		if (name != "" && !identifier.MatchString(name)) || d.slots[name] {
			return fmt.Errorf("invalid or duplicate slot %q", name)
		}
		d.slots[name] = true
	case "div", "span", "section", "main", "article", "nav", "header", "footer", "aside", "h1", "h2", "h3", "h4", "h5", "h6", "p", "b", "i", "strong", "em", "small", "br", "hr", "a",
		"label", "input", "textarea", "button", "select", "option", "optgroup", "progress", "form", "fieldset", "legend", "details", "summary", "dialog", "ul", "ol", "li", "dl", "dt", "dd", "pre", "code", "table", "tr", "th", "td", "thead", "tbody", "tfoot", "caption":
	case "img":
		if a["src"] == "" {
			return fmt.Errorf("missing image source on %q", n.Key)
		}
	default:
		return fmt.Errorf("unsupported tag <%s> at byte %d", n.Tag, n.Start)
	}
	_, repeat := a["repeat"]
	_, by := a["by"]
	if repeat != by || repeat && (!field.MatchString(a["repeat"]) || !field.MatchString(a["by"])) {
		return fmt.Errorf("expected repeat and by fields on %q", n.Key)
	}
	for k, v := range a {
		switch {
		case k == "if":
			if !field.MatchString(v) {
				return fmt.Errorf("invalid if field %q", v)
			}
		case k == "data-kui-bind":
			return fmt.Errorf("reserved attribute %q", k)
		case k == "style":
			if err := validateCSS(v, true, d.assets); err != nil {
				return fmt.Errorf("key %q: %w", n.Key, err)
			}
		case k == "src":
			if n.Tag == "use" {
				continue
			}
			if n.Tag != "img" || (!assetID.MatchString(v) && exactBinding(v) == "") {
				return fmt.Errorf("expected image content ID on %q", n.Key)
			}
			if exactBinding(v) == "" {
				d.assets[v] = true
			}
		case k == "href":
			if n.Tag != "a" || !strings.HasPrefix(v, "#") {
				return fmt.Errorf("only fragment links are supported")
			}
		case strings.HasPrefix(k, "on") && n.Tag != "use":
			if !supportedEvent(k) || !slices.Contains(d.Actions, v) {
				return fmt.Errorf("invalid event or undeclared action %s=%q", k, v)
			}
		case k == "target" || k == "action" || k == "formaction" || k == "srcset" || k == "srcdoc" || k == "download" || k == "formtarget" || k == "ping" || k == "data-kui-path" || k == "data-variant":
			return fmt.Errorf("reserved attribute %q", k)
		}
	}
	for _, child := range n.children {
		if _, ok := child.Attrs["slot"]; ok && n.Tag != "use" {
			return fmt.Errorf("slot assignment must be a direct child of use")
		}
		if err := d.visit(child, seen, false); err != nil {
			return err
		}
	}
	return nil
}

func supportedEvent(name string) bool {
	switch name {
	case "onfocus", "onblur", "onclick", "onrightclick", "oncontextmenu", "onmiss", "onsubmit", "onkeydown", "onkeyup", "ondblclick", "onmouseover", "onmouseenter", "onmouseleave", "onmousemove", "onmouseexit", "onmousedown", "onmouseup", "onmousewheel", "onchange", "ondragenter", "ondragleave", "ondragstart", "ondrop", "ondragend", "onload":
		return true
	}
	return false
}
