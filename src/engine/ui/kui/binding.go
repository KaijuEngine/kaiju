package kui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type scope struct {
	values map[string]any
	slots  map[string]fill
	source string
}

type fill struct {
	scope    scope
	children []*Element
}

// Normalization lets games pass structs and typed slices. Retain exact integer
// spelling for data keys rather than coercing a 64-bit ID through a float.
func input(data map[string]any) (map[string]any, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("KUI input: %w", err)
	}
	if len(b) > maxSource {
		return nil, fmt.Errorf("KUI data limit exceeded")
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.UseNumber()
	var out map[string]any
	err = decoder.Decode(&out)
	return out, err
}

func (p Prop) literal(value string) (any, error) {
	var v any = value
	switch p.Type {
	case "bool":
		if value == "true" || value == "false" {
			v = value == "true"
		}
	case "integer", "number":
		if json.Valid([]byte(value)) {
			v = json.Number(value)
		}
	}
	return v, p.check(v)
}

func (p Prop) check(value any) error {
	var ok bool
	switch p.Type {
	case "string":
		_, ok = value.(string)
	case "bool":
		_, ok = value.(bool)
	case "texture":
		s, isString := value.(string)
		ok = isString && assetID.MatchString(s)
	case "enum":
		s, isString := value.(string)
		ok = isString && slices.Contains(p.Values, s)
	case "object":
		_, ok = value.(map[string]any)
	case "list":
		_, ok = value.([]any)
	case "number", "integer":
		if n, isNumber := value.(json.Number); isNumber {
			_, err := n.Float64()
			ok = err == nil
			if p.Type == "integer" {
				_, err = n.Int64()
				ok = err == nil
			}
		}
	}
	if !ok {
		return fmt.Errorf("property %q requires %s", p.Name, p.Type)
	}
	return nil
}

func (d *Document) bind(source string, data map[string]any) (scope, error) {
	ctx := scope{values: map[string]any{}, source: source}
	for _, p := range d.Props {
		v, ok := data[p.Name]
		if !ok {
			if p.Default == nil {
				return scope{}, fmt.Errorf("missing property %q (%s)", p.Name, p.Type)
			}
			v, _ = p.literal(*p.Default)
		}
		if err := p.check(v); err != nil {
			return scope{}, err
		}
		ctx.values[p.Name] = v
	}
	return ctx, nil
}

func lookup(data map[string]any, path string) (any, error) {
	var v any = data
	for key := range strings.SplitSeq(path, ".") {
		m, _ := v.(map[string]any)
		var ok bool
		v, ok = m[key]
		if !ok || v == nil {
			return nil, fmt.Errorf("missing field %q", path)
		}
	}
	return v, nil
}

func scalar(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case bool:
		return strconv.FormatBool(x), nil
	case json.Number:
		return x.String(), nil
	}
	return "", fmt.Errorf("binding expected scalar, got %T", v)
}

func exactBinding(v string) string {
	if len(v) >= 3 && v[0] == '{' && v[len(v)-1] == '}' && field.MatchString(v[1:len(v)-1]) {
		return v[1 : len(v)-1]
	}
	return ""
}

var binding = regexp.MustCompile(`\{([a-zA-Z_][a-zA-Z0-9_-]*(?:\.[a-zA-Z_][a-zA-Z0-9_-]*)*)\}`)

func (s scope) interpolate(text string) (string, error) {
	var out strings.Builder
	pos := 0
	for _, match := range binding.FindAllStringSubmatchIndex(text, -1) {
		path := text[match[2]:match[3]]
		value, err := lookup(s.values, path)
		if err != nil {
			return "", err
		}
		v, err := scalar(value)
		if err != nil {
			return "", err
		}
		if out.Len()+len(v)+match[0]-pos > maxOutput {
			return "", fmt.Errorf("expanded text exceeds KUI size limit")
		}
		out.WriteString(text[pos:match[0]])
		out.WriteString(v)
		pos = match[1]
	}
	if pos == 0 {
		return text, nil
	}
	out.WriteString(text[pos:])
	return out.String(), nil
}

// Check contracts even when a conditional is false or a repeat has no rows.
func (doc *Document) checkUse(n *Element) error {
	unused := maps.Clone(n.Attrs)
	reserved := []string{"key", "src", "variant", "slot", "repeat", "by", "if", "class", "style"}
	for _, k := range reserved {
		delete(unused, k)
	}
	for _, p := range doc.Props {
		name := strings.ToLower(p.Name)
		if slices.Contains(reserved, name) {
			return fmt.Errorf("reserved component property %q", p.Name)
		}
		v, ok := unused[name]
		if !ok && p.Default == nil {
			return fmt.Errorf("missing property %q", p.Name)
		}
		if ok && exactBinding(v) == "" {
			if _, err := p.literal(v); err != nil {
				return err
			}
		}
		delete(unused, name)
	}
	if len(unused) != 0 {
		return fmt.Errorf("unknown component property %q", slices.Sorted(maps.Keys(unused))[0])
	}
	for _, e := range n.children {
		if e.Tag == "" && strings.TrimSpace(e.text) == "" {
			continue
		}
		if name := e.Attrs["slot"]; !doc.slots[name] {
			return fmt.Errorf("unknown slot %q", name)
		}
	}
	return nil
}

// Component properties have an explicit boundary. A slot is authored in
// the caller so its bindings continue to refer to the caller's data.
func (s scope) instantiate(n *Element, doc *Document) (scope, error) {
	args := map[string]any{}
	for _, p := range doc.Props {
		v, ok := n.Attrs[strings.ToLower(p.Name)]
		if !ok {
			continue
		}
		var err error
		if path := exactBinding(v); path != "" {
			args[p.Name], err = lookup(s.values, path)
		} else {
			args[p.Name], err = p.literal(v)
		}
		if err != nil {
			return scope{}, err
		}
	}
	child, err := doc.bind(n.Attrs["src"], args)
	if err != nil {
		return scope{}, err
	}
	child.slots = map[string]fill{}
	for _, e := range n.children {
		if e.Tag == "" && strings.TrimSpace(e.text) == "" {
			continue
		}
		name := e.Attrs["slot"]
		child.slots[name] = fill{scope: s, children: append(child.slots[name].children, e)}
	}
	return child, nil
}
