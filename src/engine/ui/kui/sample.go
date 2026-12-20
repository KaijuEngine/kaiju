package kui

import "strings"

// SampleData builds editable examples for required properties of a parsed
// document. Defaults stay in the document, so editing one takes effect on the
// next compile. A texture must be a real asset ID supplied by the editor.
// Compilation and runtime loading never generate missing inputs.
func (d *Document) SampleData(texture func() string) map[string]any {
	data := make(map[string]any)
	compound := false
	for _, p := range d.Props {
		if p.Default != nil {
			continue
		}
		switch p.Type {
		case "string":
			data[p.Name] = p.Name
		case "enum":
			data[p.Name] = p.Values[0]
		case "integer", "number":
			data[p.Name] = 0
		case "bool":
			data[p.Name] = true
		case "texture":
			if texture != nil {
				if id := texture(); id != "" {
					data[p.Name] = id
				}
			}
		case "object":
			data[p.Name] = map[string]any{}
			compound = true
		case "list":
			data[p.Name] = []any{map[string]any{}}
			compound = true
		}
	}
	if compound {
		sampleBindings(d.Nodes[0], data, nil, texture)
	}
	return data
}

// Objects and list entries have no declared schema. Infer fields from the
// same text, conditions and attributes the compiler will evaluate. One row
// per repeat is enough to show the layout even with nested lists.
func sampleBindings(n *Element, data, item map[string]any, texture func() string) {
	field := func(path string, example any) any {
		root, rest, nested := strings.Cut(path, ".")
		if !nested {
			return data[root]
		}
		obj, _ := data[root].(map[string]any)
		if root == "item" && item != nil {
			obj = item
		}
		return sampleField(obj, rest, example)
	}
	if path := n.Attrs["repeat"]; path != "" {
		if rows, ok := field(path, []any{map[string]any{}}).([]any); ok {
			item, _ = rows[0].(map[string]any)
			sampleField(item, n.Attrs["by"], "1")
		}
	}
	if path := n.Attrs["if"]; path != "" {
		field(path, true)
	}
	fill := func(text string) {
		for _, m := range binding.FindAllStringSubmatch(text, -1) {
			field(m[1], nil)
		}
	}
	fill(n.text)
	for k, v := range n.Attrs {
		switch path := exactBinding(v); {
		case path != "" && isBoolean(k):
			field(path, true)
		case path != "" && k == "src" && texture != nil:
			field(path, texture())
		case k != "style":
			fill(v)
		}
	}
	for _, child := range n.children {
		sampleBindings(child, data, item, texture)
	}
}

func sampleField(obj map[string]any, path string, value any) any {
	for depth := 0; obj != nil && depth < maxDepth; depth++ {
		key, rest, nested := strings.Cut(path, ".")
		if !nested {
			if _, list := obj[key].([]any); list {
				return obj[key]
			}
			if value != nil {
				obj[key] = value
			} else if obj[key] == nil {
				obj[key] = key
			}
			return obj[key]
		}
		if obj[key] == nil {
			obj[key] = map[string]any{}
		}
		obj, _ = obj[key].(map[string]any)
		path = rest
	}
	return nil
}
