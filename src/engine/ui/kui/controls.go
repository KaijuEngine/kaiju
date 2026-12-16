package kui

import (
	"fmt"
	"reflect"
	"strings"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

// Control describes a stable, live control exposed to Go by a screen.
type Control struct {
	Field string `json:"field"`
	Key   string `json:"key"`
	Type  string `json:"type"` // exported type name in engine/ui
}

func (d *Document) collectControls() error {
	// Only unconditional nodes owned by this screen have exactly one occurrence.
	unstable := map[string]bool{}
	fields := map[string]string{}
	for _, n := range d.Nodes {
		a := n.Attrs
		unstable[n.Key] = unstable[n.Parent] || a["repeat"] != "" || a["if"] != "" || n.Tag == "use" || n.Tag == "slot"
		raw, ok := a["bind"]
		if !ok || n.Tag == "use" {
			continue
		} // use passes component props through unchanged
		if unstable[n.Key] {
			return fmt.Errorf("key %q: bind requires an unconditional control outside repeats, slots and component uses", n.Key)
		}
		if !identifier.MatchString(raw) || strings.Contains(raw, "-") || raw[0] == '_' {
			return fmt.Errorf("key %q: invalid Go binding %q, start with a letter and use only letters, numbers or underscores", n.Key, raw)
		}
		field := strings.ToUpper(raw[:1]) + raw[1:]
		if other, found := fields[field]; found {
			return fmt.Errorf("duplicate binding %q on keys %q and %q", field, other, n.Key)
		}
		fields[field] = n.Key
		n.control = field
		typ, err := controlType(n)
		if err != nil {
			return fmt.Errorf("binding %q on %q: %w", field, n.Key, err)
		}
		d.Controls = append(d.Controls, Control{Field: field, Key: n.Key, Type: typ})
	}
	return nil
}

func controlType(n *Element) (string, error) {
	switch n.Tag {
	case "label":
		for _, child := range n.children {
			if child.Tag != "" {
				return "", fmt.Errorf("a bound label must contain only text")
			}
		}
		return "Label", nil
	case "progress":
		return "ProgressBar", nil
	case "input":
		if strings.Contains(n.Attrs["type"], "{") {
			return "", fmt.Errorf("bound inputs require a static type")
		}
		switch strings.ToLower(strings.TrimSpace(n.Attrs["type"])) {
		case "checkbox", "radio":
			return "Checkbox", nil
		case "slider", "range":
			return "Slider", nil
		}
		return "Input", nil
	case "textarea":
		return "TextArea", nil
	case "img":
		return "Image", nil
	case "select":
		return "Select", nil
	case "div", "section", "button", "header", "footer", "aside", "main", "nav", "article":
		// HTML buttons in Kaiju use a panel and the registered click handler.
		return "Panel", nil
	}
	return "", fmt.Errorf("unsupported bound element <%s>", n.Tag)
}

// Bind resolves the live controls of a loaded KUI screen once. T is a struct
// of exported pointers to native UI controls. Field names match the bind
// attributes with the first letter capitalized. A subset is permitted.
// The document owns the controls, so discard the handles when it closes.
func Bind[T any](doc *document.Document) (T, error) {
	var zero, out T
	typ := reflect.TypeFor[T]()
	if doc == nil || typ.Kind() != reflect.Struct {
		return zero, fmt.Errorf("kui.Bind requires a document and a struct type")
	}
	controls := map[string]*document.Element{}
	for _, e := range doc.Elements {
		name := e.Attribute("data-kui-bind")
		if name == "" {
			continue
		}
		if controls[name] != nil {
			return zero, fmt.Errorf("multiple live controls for %q", name)
		}
		controls[name] = e
	}
	fields := reflect.ValueOf(&out).Elem()
	for i := range typ.NumField() {
		field := typ.Field(i)
		if !field.IsExported() {
			return zero, fmt.Errorf("binding field %q must be exported", field.Name)
		}
		e := controls[field.Name]
		if e == nil || e.UI == nil {
			return zero, fmt.Errorf("missing KUI control %q", field.Name)
		}
		value := reflect.ValueOf(nativeControl(e))
		if !value.IsValid() || value.IsNil() {
			return zero, fmt.Errorf("missing native control for %q at %q", field.Name, e.Attribute("data-kui-path"))
		}
		if value.Type() != field.Type {
			return zero, fmt.Errorf("KUI control %q at %q has type %v, expected %v", field.Name, e.Attribute("data-kui-path"), value.Type(), field.Type)
		}
		fields.Field(i).Set(value)
	}
	return out, nil
}

func nativeControl(e *document.Element) any {
	if e.Data == "label" {
		return e.InnerLabel()
	}
	switch e.UI.Type() {
	case ui.ElementTypeProgressBar:
		return e.UI.ToProgressBar()
	case ui.ElementTypeInput:
		return e.UI.ToInput()
	case ui.ElementTypeCheckbox:
		return e.UI.ToCheckbox()
	case ui.ElementTypeSlider:
		return e.UI.ToSlider()
	case ui.ElementTypeTextArea:
		return e.UI.ToTextArea()
	case ui.ElementTypeImage:
		return e.UI.ToImage()
	case ui.ElementTypeSelect:
		return e.UI.ToSelect()
	case ui.ElementTypePanel:
		return e.UI.ToPanel()
	}
	return nil
}
