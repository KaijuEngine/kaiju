package ui_workspace

import (
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
)

func (w *UIWorkspace) addDeclaration(decl string) bool {
	src := w.source.Text()
	tree, err := kui.Parse(src)
	if err != nil {
		w.status(err.Error())
		return false
	}
	i := tree.Nodes[0].Start
	return w.edit([]authoring.StudioEdit{{Op: "replace", Value: src[:i] + decl + "\n  " + src[i:]}})
}

type layerBinding struct{ path, kind string }

// Field names after a repeat resolve in the item's scope. Only descend into
// the first example to avoid materializing an inspector per row.
func layerBindings(tree *kui.Document, data map[string]any) []layerBinding {
	var out []layerBinding
	var walk func(string, string, any, int)
	walk = func(path, kind string, value any, depth int) {
		if depth > 8 || len(out) >= 128 {
			return
		}
		out = append(out, layerBinding{path, kind})
		if items, ok := value.([]any); ok && len(items) > 0 {
			value = items[0]
			path = "item"
		}
		if obj, ok := value.(map[string]any); ok {
			for _, name := range slices.Sorted(maps.Keys(obj)) {
				sub := "string"
				switch obj[name].(type) {
				case bool:
					sub = "bool"
				case float64:
					sub = "number"
				case map[string]any:
					sub = "object"
				case []any:
					sub = "list"
				}
				walk(path+"."+name, sub, obj[name], depth+1)
			}
		}
	}
	for _, p := range tree.Props {
		walk(p.Name, p.Type, data[p.Name], 0)
	}
	return out
}

func layerValueHelp(n *kui.Element) string {
	switch n.Tag {
	case "progress":
		return "Set the amount completed. The filled fraction is this value divided by max, which defaults to 1."
	case "select":
		return "Select the option whose value matches this initial value."
	case "option":
		return "Set the value the select returns when this option is chosen. The visible label comes from Text."
	case "button":
		return "Set the value attribute a handler can read from this button. Text controls the visible caption."
	}
	switch n.Attrs["type"] {
	case "checkbox", "radio":
		return "Set the value associated with this choice. The checked attribute controls whether it is selected."
	case "range":
		return "Set the slider's initial position from 0 at the left end to 1 at the right end."
	default:
		return "Set the initial contents of this input. Use {field} to populate it from screen data."
	}
}

func (field layerBinding) help() string {
	switch field.kind {
	case "list":
		return "Repeat the target layer for each item in " + field.path + ", using id as the item key."
	case "bool":
		return "Bind " + field.path + " to a checkbox's checked state or use it to show a layer only when true."
	case "object":
		return "Choose a nested field of " + field.path + " to bind a single value."
	default:
		return "Bind " + field.path + " to the target's text, image source, input value or progress. Click for the selection or drag to a layer."
	}
}

func (r layerPanel) data() {
	w := r.w
	n := w.node(w.primary())
	if n != nil {
		r.title("Bindings   /   " + n.Key)
		if n.Tag == "use" && w.draft != nil {
			if src, err := w.draft.Resolve(n.Attrs["src"]); err == nil {
				if component, err := kui.Parse(src); err == nil {
					for _, p := range component.Props {
						r.attribute(n, p.Name, strings.ToLower(p.Name), fmt.Sprintf("Supply the %s value for %s on this component instance. Use {field} to bind screen data.", p.Type, p.Name))
					}
					for _, slot := range component.Nodes {
						if slot.Tag == "slot" {
							name := slot.Attrs["name"]
							label := name
							if name == "" {
								label = "default"
							}
							r.button("+ Fill "+label+" slot", "Insert editable content into the "+label+" slot of this instance.", func() {
								key := w.newLayerKey("content")
								w.insertLayer(n.Key, key, `<div key="`+key+`" slot="`+html.EscapeString(name)+`">Slot content</div>`)
							})
						}
					}
				}
			}
		} else if n.Tag == "img" {
			r.attribute(n, "Texture", "src", "Choose the image to display by texture asset ID or a {textureField} binding.")
		} else if layerHasText(n, w.tree) {
			if src := w.source.Text(); len(src) >= n.Close {
				r.field("Text", layerTextHelp, html.UnescapeString(src[n.Inner:n.Close]), func(v string) { w.edit([]authoring.StudioEdit{{Op: "text", Key: n.Key, Value: v}}) })
			}
		}
		switch n.Tag {
		case "input", "progress", "option", "button", "select":
			r.attribute(n, "Value", "value", layerValueHelp(n))
		case "slot":
			r.attribute(n, "Name", "name", "Match content with this slot name. Leave blank to receive the default content.")
		}
		if n.Parent != "" {
			r.attribute(n, "If", "if", "Render this layer and its children only when the named boolean field is true. Leave blank to render unconditionally.")
			repeat := r.field("Repeat", "Name the list to render this layer once per item. Inside the layer, use {item.name} to read an item field.", n.Attrs["repeat"], nil)
			id := n.Attrs["by"]
			if id == "" {
				id = "id"
			}
			by := r.field("Key by", "Name the field that identifies each repeated item. Every item needs a unique, nonempty string or numeric key.", id, nil)
			r.button("Apply list binding", "Apply Repeat and Key by together. Clear Repeat and apply to return to a single layer.", func() { w.repeatLayer(n, strings.TrimSpace(repeat.Text()), strings.TrimSpace(by.Text())) })
		}
		r.attribute(n, "Variant", "variant", layerVariantHelp)
	}
	r.title("Data fields")
	r.hint("Click or drag to bind. Edit sample values in Source.")
	var sample map[string]any
	_ = json.Unmarshal([]byte(w.sample.Text()), &sample)
	for _, field := range layerBindings(w.tree, sample) {
		add := func(key string) { w.bindLayer(key, field) }
		b := r.button(field.path+"   /   "+field.kind, field.help(), func() { add(w.primary()) })
		r.drag(b, add)
	}
	r.fieldDeclaration()
}

func (r layerPanel) fieldDeclaration() {
	r.title("Declare a field")
	name := r.field("Name", "Name the new data field that bindings will reference as {name}.", "", nil)
	kind := r.choose("Type", "Choose which values this field accepts. Lists drive repeated layers and enums restrict values to named options.", []string{"string", "integer", "number", "bool", "texture", "object", "list", "enum"}, "string")
	valueRow := r.labeledRow("Field", "Default", "Use this value when the caller omits the field. Textures take an asset ID. Objects and lists use sample data instead.")
	optionsRow := r.labeledRow("Field", "Options", "List the allowed enum values, separated by commas. The choices below update as you type.")
	options := optionsRow.Children[1].UI.ToInput()
	defaultRow := r.labeledRow("Select", "Default", "Choose the enum option to use when the caller omits this field.")
	choice := defaultRow.Children[1].UI.ToSelect()
	hint := r.add("Hint").InnerLabel()
	const example = "Separate options with commas, e.g. Easy, Very Hard"
	enumHint := example
	choice.SetDisabled(true)
	updateType := func() {
		enum := kind.Value() == "enum"
		valueRow.UI.SetVisibility(!enum)
		optionsRow.UI.SetVisibility(enum)
		defaultRow.UI.SetVisibility(enum)
		if enum {
			hint.SetText(enumHint)
		} else {
			hint.SetText("Use an asset ID for textures.")
		}
	}
	kind.Base().AddEvent(ui.EventTypeChange, updateType)
	updateType()

	// Keep an explicit choice through intermediate edits such as a trailing comma.
	var preferred string
	choice.Base().AddEvent(ui.EventTypeChange, func() { preferred = choice.Value() })
	options.Base().AddEvent(ui.EventTypeChange, func() {
		values, err := kui.ParseEnumValues(options.Text())
		enumHint = example
		if err != nil && options.Text() != "" {
			enumHint = err.Error()
		}
		hint.SetText(enumHint)
		choice.SetDisabled(err != nil)
		setLayerOptions(choice, values, preferred)
	})
	r.button("+ Add field", "Declare this field in the document. Adding a list or object also supplies sample data if missing.", func() {
		value := valueRow.Children[1].UI.ToInput().Text()
		if kind.Value() == "enum" {
			value = choice.Value()
		}
		r.w.declareField(strings.TrimSpace(name.Text()), kind.Value(), value, options.Text())
	})
}

func (w *UIWorkspace) declareField(name, kind, value, options string) {
	decl := `<prop name="` + html.EscapeString(name) + `" type="` + html.EscapeString(kind) + `"`
	before := w.sample.Text()
	switch kind {
	case "object", "list":
		data := map[string]any{}
		if err := json.Unmarshal([]byte(before), &data); err != nil || data == nil {
			w.status("Sample data must be a JSON object")
			return
		}
		if _, ok := data[name]; !ok {
			data[name] = map[string]any{"name": "Sample"}
			if kind == "list" {
				data[name] = []any{map[string]any{"name": "First", "id": "a"}, map[string]any{"name": "Second", "id": "b"}}
			}
			text, _ := json.MarshalIndent(data, "", "  ")
			w.sample.SetTextWithoutEvent(string(text))
		}
	default:
		if kind == "enum" {
			opts, err := kui.ParseEnumValues(options)
			if err != nil {
				w.status(err.Error())
				return
			}
			decl += ` values="` + html.EscapeString(strings.Join(opts, ", ")) + `"`
		}
		if value == "" {
			switch kind {
			case "integer", "number":
				value = "0"
			case "bool":
				value = "true"
			}
		}
		decl += ` default="` + html.EscapeString(value) + `"`
	}
	if !w.addDeclaration(decl + "/>") {
		w.sample.SetTextWithoutEvent(before)
	}
}

func (w *UIWorkspace) repeatLayer(n *kui.Element, path, by string) {
	edits := []authoring.StudioEdit{{Op: "attr", Key: n.Key, Name: "repeat", Value: path}, {Op: "attr", Key: n.Key, Name: "by", Value: by}}
	if path == "" {
		if n.Attrs["repeat"] == "" {
			return
		}
		edits[0].Op = "unset"
		edits[1].Op = "unset"
	}
	w.edit(edits, n.Key)
}

func (w *UIWorkspace) bindLayer(key string, field layerBinding) {
	n := w.node(key)
	if n == nil {
		w.status("Choose a target layer")
		return
	}
	v := "{" + field.path + "}"
	switch {
	case field.kind == "list":
		w.repeatLayer(n, field.path, "id")
	case n.Tag == "use":
		w.status("Enter " + v + " in the component field above")
	case field.kind == "bool" && n.Attrs["type"] == "checkbox":
		w.setLayerAttr(key, "checked", v)
	case field.kind == "bool":
		w.setLayerAttr(key, "if", field.path)
	case field.kind == "object":
		w.status("Choose a nested field")
	case n.Tag == "img":
		w.setLayerAttr(key, "src", v)
	case n.Tag == "input" || n.Tag == "progress":
		w.setLayerAttr(key, "value", v)
	case layerHasText(n, w.tree):
		w.edit([]authoring.StudioEdit{{Op: "text", Key: key, Value: v}}, key)
	default:
		w.status("Select a text layer, input or image to bind " + field.path)
	}
}

var layerEvents = []string{
	"onclick", "onchange", "onsubmit", "onfocus", "onblur", "onrightclick", "ondblclick", "onmouseenter", "onmouseleave", "onmousedown", "onmouseup", "onkeydown", "onkeyup", "ondragstart", "ondragend", "ondrop", "onload", "oncontextmenu", "onmiss", "onmouseover", "onmousemove", "onmouseexit", "onmousewheel", "ondragenter", "ondragleave",
}

func (r layerPanel) events() {
	w := r.w
	n := w.node(w.primary())
	if n != nil && n.Tag != "use" {
		r.title("Interaction   /   " + n.Key)
		found := false
		for _, event := range layerEvents {
			if v := n.Attrs[event]; v != "" {
				found = true
				r.button("Remove "+event+" / "+v, "Disconnect "+v+" from "+event+" on this layer. Keep the action declaration.", func() { w.setLayerAttr(n.Key, event, "") })
			}
		}
		if !found {
			r.hint("No actions on this layer yet.")
		}
		event := r.choose("When", "Choose which event on this control triggers the action, such as a click, value change or focus change.", layerEvents, "onclick")
		action := r.field("Action", "Name the Go handler to call for this event. Type a name or pick a declared action below.", "", nil)
		r.button("Bind action", "Assign the action to the chosen event, replacing any previous binding. Declare the action if needed.", func() {
			name := strings.TrimSpace(action.Text())
			edits := []authoring.StudioEdit{}
			if !slices.Contains(w.tree.Actions, name) {
				src := w.source.Text()
				tree, err := kui.Parse(src)
				if err != nil {
					w.status(err.Error())
					return
				}
				i := tree.Nodes[0].Start
				edits = append(edits, authoring.StudioEdit{Op: "replace", Value: src[:i] + `<action name="` + html.EscapeString(name) + `"/>` + "\n  " + src[i:]})
			}
			w.edit(append(edits, authoring.StudioEdit{Op: "attr", Key: n.Key, Name: event.Value(), Value: name}))
		})
		r.hint("Type a Go handler name or choose a declared action below.")
		for _, name := range w.tree.Actions {
			r.button(name, "Copy "+name+" into Action. Choose Bind action to connect it to the event.", func() { action.SetTextWithoutEvent(name) })
		}
		r.title("Payload and focus")
		r.attribute(n, "Data ID", "data-id", "Give the handler an identifier to read from data-id. Use {item.id} to identify which repeated item fired the event.")
		r.attribute(n, "Tab index", "tabindex", "Use 0 to include this layer in document-order Tab navigation or -1 to skip it while keeping it focusable.")
		r.attribute(n, "ID", "id", "Set the rendered HTML ID used by CSS selectors, links and dialog commands. This leaves the layer key unchanged.")
		if n.Tag == "a" {
			r.title("Navigate to a layer")
			r.attribute(n, "Link", "href", "Enter # followed by an HTML ID to navigate to that element when the link is activated.")
			r.hint("Use # followed by a target HTML ID.")
		}
		if n.Tag == "button" {
			r.title("Dialog")
			command := r.choose("Action", "Show-modal opens the target as a modal dialog. Both close and request-close dismiss it.", []string{"show-modal", "close", "request-close"}, n.Attrs["command"])
			target := r.field("Target ID", "Enter the HTML ID of the dialog this button controls, without a leading #.", n.Attrs["commandfor"], nil)
			r.button("Link dialog", "Apply the chosen command and target dialog ID to this button.", func() {
				id := strings.TrimSpace(target.Text())
				if id == "" {
					w.status("Enter the target dialog's HTML ID")
					return
				}
				w.edit([]authoring.StudioEdit{{Op: "attr", Key: n.Key, Name: "command", Value: command.Value()}, {Op: "attr", Key: n.Key, Name: "commandfor", Value: id}})
			})
			if n.Attrs["command"] != "" && n.Attrs["commandfor"] != "" {
				r.button("Unlink dialog", "Remove the button's dialog command and target ID. The dialog stays in the document.", func() {
					w.edit([]authoring.StudioEdit{{Op: "unset", Key: n.Key, Name: "command"}, {Op: "unset", Key: n.Key, Name: "commandfor"}})
				})
			}
		}
	} else {
		r.hint("Select a control or enter its component definition.")
	}
	r.title(fmt.Sprintf("Screen actions   /   %d", len(w.tree.Actions)))
	field := r.field("Name", "Name a screen action that controls can bind to a Go handler.", "", nil)
	r.button("+ Declare action", "Add this action to the screen's declarations. Bind it to an event separately.", func() {
		w.addDeclaration(`<action name="` + html.EscapeString(strings.TrimSpace(field.Text())) + `"/>`)
	})
}
