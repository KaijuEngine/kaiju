package session

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// ExtensionPanel contains only the markup consumed by the editor panel host.
// Never feed an extension's raw source to the editor's Go template parser.
type ExtensionPanel struct {
	HTML, CSS string
	Actions   []string
}

// ToolFieldValue converts a text control using the tool parameter's type.
func ToolFieldValue(kind any, text string) (any, error) {
	switch kind {
	case "int":
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, errors.New("enter an integer")
		}
		return n, nil
	case "float":
		n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, errors.New("enter a finite number")
		}
		return n, nil
	default:
		return text, nil
	}
}

// PanelValues converts and checks fields shared with the generated form.
// Panel-only inputs keep their native strings and booleans.
func (i ToolInfo) PanelValues(inputs Args) (Args, error) {
	values := Args{}
	for id, value := range inputs {
		if p := i.Parameters[id]; p != nil {
			if text, ok := value.(string); ok {
				converted, err := ToolFieldValue(p["type"], text)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", id, err)
				}
				value = converted
			}
			values[id] = value
		}
	}
	if err := i.validate(values); err != nil {
		return nil, err
	}
	result := maps.Clone(inputs)
	for id := range result {
		if v, ok := values[id]; ok {
			result[id] = v
		}
	}
	return result, nil
}

func ValidateExtensionPanel(source, css string) error {
	_, err := ParseExtensionPanel(source, css)
	return err
}

var panelIdentifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,55}$`)

func ParseExtensionPanel(source, css string) (ExtensionPanel, error) {
	var panel ExtensionPanel
	if source == "" && css == "" {
		return panel, nil
	}
	if len(source) > 16<<10 || len(css) > 8<<10 || !utf8.ValidString(source) || !utf8.ValidString(css) {
		return panel, errors.New("panel requires UTF-8 and at most 16 KiB HTML and 8 KiB CSS")
	}
	var body strings.Builder
	var stack []string
	ids := map[string]bool{}
	nodes := 0
	z := html.NewTokenizer(strings.NewReader(source))
	for z.Next() != html.ErrorToken {
		t := z.Token()
		switch t.Type {
		case html.StartTagToken, html.SelfClosingTagToken:
			nodes++
			if nodes > 128 || len(stack) >= 12 {
				return panel, errors.New("panel exceeds 128 elements or 12 nesting levels")
			}
			switch t.Data {
			case "div", "span", "p", "button", "input":
			default:
				return panel, fmt.Errorf("unsupported panel tag %q", t.Data)
			}
			attrs := map[string]string{}
			for _, a := range t.Attr {
				if _, dup := attrs[a.Key]; dup || len(a.Val) > 1024 {
					return panel, fmt.Errorf("duplicate or oversized panel attribute %q", a.Key)
				}
				attrs[a.Key] = a.Val
				switch {
				case a.Key == "id" && panelIdentifier.MatchString(a.Val) && !ids[a.Val]:
					ids[a.Val] = true
				case a.Key == "class":
					for class := range strings.FieldsSeq(a.Val) {
						if !panelIdentifier.MatchString(class) {
							return panel, fmt.Errorf("invalid panel class %q", class)
						}
					}
				case t.Data == "button" && a.Key == "onclick" && panelIdentifier.MatchString(a.Val):
					panel.Actions = append(panel.Actions, a.Val)
				case t.Data == "input" && (a.Key == "placeholder" || a.Key == "value" || a.Key == "checked"):
				case t.Data == "input" && a.Key == "type" && (a.Val == "text" || a.Val == "checkbox"):
				default:
					return panel, fmt.Errorf("invalid panel attribute %q on %s", a.Key, t.Data)
				}
			}
			if t.Data == "input" {
				if attrs["id"] == "" {
					return panel, errors.New("panel input requires an id")
				}
			} else {
				if t.Type == html.SelfClosingTagToken {
					return panel, fmt.Errorf("panel %s requires a closing tag", t.Data)
				}
				stack = append(stack, t.Data)
			}
		case html.EndTagToken:
			if len(stack) == 0 || stack[len(stack)-1] != t.Data {
				return panel, fmt.Errorf("unmatched panel closing tag %q", t.Data)
			}
			stack = stack[:len(stack)-1]
		case html.TextToken:
		default:
			return panel, errors.New("expected panel HTML fragment")
		}
		body.WriteString(t.String())
	}
	if z.Err() != io.EOF || nodes == 0 || len(stack) > 0 || strings.Contains(body.String(), "{{") {
		return panel, errors.New("expected balanced panel elements without Go templates")
	}
	panel.HTML = body.String()
	var err error
	panel.CSS, err = panelStyles(css)
	return panel, err
}

var panelSelector = regexp.MustCompile(`^(?:[.#][A-Za-z][A-Za-z0-9_-]{0,55}|div|span|p|button|input)(?::hover)?$`)
var panelProperty = regexp.MustCompile(`^(?:color|background-color|font-size|font-weight|text-align|width|height|gap|padding|margin|border-radius|display|flex-direction|align-items|justify-content)$`)
var panelValue = regexp.MustCompile(`^(?:#(?:[a-fA-F0-9]{3,4}|[a-fA-F0-9]{6}|[a-fA-F0-9]{8})|[a-z-]{1,32}|[0-9]{1,4}(?:px|%)?(?: +[0-9]{1,4}(?:px|%)?){0,3})$`)

// Only flat rules with simple values. The host's status and editor chrome
// must be outside the reach of extension selectors and resource references.
func panelStyles(css string) (string, error) {
	var out strings.Builder
	for rules := 0; strings.TrimSpace(css) != ""; rules++ {
		selector, rest, ok := strings.Cut(css, "{")
		selector = strings.TrimSpace(selector)
		if !ok || rules >= 64 || !panelSelector.MatchString(selector) {
			return "", fmt.Errorf("expected up to 64 simple panel selectors, got %q", selector)
		}
		block, next, ok := strings.Cut(rest, "}")
		if !ok {
			return "", errors.New("unclosed panel style")
		}
		css = next
		fmt.Fprintf(&out, "#_panelFields %s {", selector)
		for decl := range strings.SplitSeq(block, ";") {
			if strings.TrimSpace(decl) == "" {
				continue
			}
			property, value, ok := strings.Cut(decl, ":")
			property, value = strings.TrimSpace(property), strings.TrimSpace(value)
			if !ok || !panelProperty.MatchString(property) || !panelValue.MatchString(value) {
				return "", fmt.Errorf("unsupported panel style %q", decl)
			}
			fmt.Fprintf(&out, "%s: %s;", property, value)
		}
		out.WriteString("}\n")
	}
	return out.String(), nil
}
