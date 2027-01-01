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
	"kaijuengine.com/localization"
)

func (w *UIWorkspace) addDeclaration(decl string) bool {
	src := w.source.Text()
	tree, err := kui.Parse(src)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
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

func (r layerPanel) layerValueHelp(n *kui.Element) string {
	switch n.Tag {
	case "progress":
		return r.w.Host.Messages.Label("editor.studio.infoSetTheAmountCompletedTheFilled", "Set the amount completed. The filled fraction is this value divided by max, which defaults to 1.")
	case "select":
		return r.w.Host.Messages.Label("editor.studio.infoSelectTheOptionWhoseValueMatches", "Select the option whose value matches this initial value.")
	case "option":
		return r.w.Host.Messages.Label("editor.studio.infoSetTheValueTheSelectReturns", "Set the value the select returns when this option is chosen. The visible label comes from Text.")
	case "button":
		return r.w.Host.Messages.Label("editor.studio.infoSetTheValueAttributeAHandler", "Set the value attribute a handler can read from this button. Text controls the visible caption.")
	}
	switch n.Attrs["type"] {
	case "checkbox", "radio":
		return r.w.Host.Messages.Label("editor.studio.infoSetTheValueAssociatedWithThis", "Set the value associated with this choice. The checked attribute controls whether it is selected.")
	case "range":
		return r.w.Host.Messages.Label("editor.studio.infoSetTheSliderSInitialPosition", "Set the slider's initial position from 0 at the left end to 1 at the right end.")
	default:
		return r.w.Host.Messages.Label("editor.studio.infoSetTheInitialContentsOfThis", "Set the initial contents of this input. Use {field} to populate it from screen data.")
	}
}

func (field layerBinding) help(m *localization.Messages) string {
	switch field.kind {
	case "list":
		return m.Format("editor.studio.infoRepeatTheTargetLayerForEach", localization.Args{"path": field.path})
	case "bool":
		return m.Format("editor.studio.infoBindPathToACheckboxS", localization.Args{"path": field.path})
	case "object":
		return m.Format("editor.studio.infoChooseANestedFieldOfPath", localization.Args{"path": field.path})
	default:
		return m.Format("editor.studio.infoBindPathToTheTargetS", localization.Args{"path": field.path})
	}
}

func (r layerPanel) data() {
	w := r.w
	n := w.node(w.primary())
	if n != nil {
		r.title(w.Host.Messages.Label("editor.studio.infoBindings", "Bindings") + "   /   " + n.Key)
		if n.Tag == "use" && w.draft != nil {
			if src, err := w.draft.Resolve(n.Attrs["src"]); err == nil {
				if component, err := kui.Parse(src); err == nil {
					for _, p := range component.Props {
						r.attribute(n, p.Name, strings.ToLower(p.Name), w.Host.Messages.FormatLabel("editor.studio.reportSupply", "Supply the {type} value for {name} on this component instance. Use {{field}} to bind screen data.", localization.Args{"type": p.Type, "name": p.Name}))
					}
					for _, slot := range component.Nodes {
						if slot.Tag == "slot" {
							name := slot.Attrs["name"]
							label := name
							if name == "" {
								label = w.Host.Messages.Label("editor.studio.default", "Default")
							}
							r.button(w.Host.Messages.Format("editor.studio.infoFillNameSlot", localization.Args{"name": label}), w.Host.Messages.Format("editor.studio.infoInsertEditableContentIntoTheName", localization.Args{"name": label}), func() {
								key := w.newLayerKey("content")
								w.insertLayer(n.Key, key, `<div key="`+key+`" slot="`+html.EscapeString(name)+`">Slot content</div>`)
							})
						}
					}
				}
			}
		} else if n.Tag == "img" {
			r.attribute(n, r.w.Host.Messages.Label("editor.studio.infoTexture", "Texture"), "src", r.w.Host.Messages.Label("editor.studio.infoChooseTheImageToDisplayBy", "Choose the image to display by texture asset ID or a {textureField} binding."))
		} else if layerHasText(n, w.tree) {
			if src := w.source.Text(); len(src) >= n.Close {
				r.field(r.w.Host.Messages.Label("editor.studio.text", "Text"), r.w.Host.Messages.Label("editor.studio.infoSetTheTextThisLayerDisplays", "Set the text this layer displays. Use {field} to show a value from the screen data."), html.UnescapeString(src[n.Inner:n.Close]), func(v string) { w.edit([]authoring.StudioEdit{{Op: "text", Key: n.Key, Value: v}}) })
			}
		}
		switch n.Tag {
		case "input", "progress", "option", "button", "select":
			r.attribute(n, r.w.Host.Messages.Label("editor.studio.value", "Value"), "value", r.layerValueHelp(n))
		case "slot":
			r.attribute(n, r.w.Host.Messages.Label("editor.studio.name", "Name"), "name", r.w.Host.Messages.Label("editor.studio.infoMatchContentWithThisSlotName", "Match content with this slot name. Leave blank to receive the default content."))
		}
		if n.Parent != "" {
			r.attribute(n, r.w.Host.Messages.Label("editor.studio.infoIf", "If"), "if", r.w.Host.Messages.Label("editor.studio.infoRenderThisLayerAndItsChildren", "Render this layer and its children only when the named boolean field is true. Leave blank to render unconditionally."))
			repeat := r.field(r.w.Host.Messages.Label("editor.studio.repeat", "Repeat"), r.w.Host.Messages.Label("editor.studio.infoNameTheListToRenderThis", "Name the list to render this layer once per item. Inside the layer, use {item.name} to read an item field."), n.Attrs["repeat"], nil)
			id := n.Attrs["by"]
			if id == "" {
				id = "id"
			}
			by := r.field(r.w.Host.Messages.Label("editor.studio.keyBy", "Key by"), r.w.Host.Messages.Label("editor.studio.infoNameTheFieldThatIdentifiesEach", "Name the field that identifies each repeated item. Every item needs a unique, nonempty string or numeric key."), id, nil)
			r.button(r.w.Host.Messages.Label("editor.studio.applyListBinding", "Apply list binding"), r.w.Host.Messages.Label("editor.studio.infoApplyRepeatAndKeyByTogether", "Apply Repeat and Key by together. Clear Repeat and apply to return to a single layer."), func() { w.repeatLayer(n, strings.TrimSpace(repeat.Text()), strings.TrimSpace(by.Text())) })
		}
		r.attribute(n, r.w.Host.Messages.Label("editor.studio.infoVariant", "Variant"), "variant", r.w.Host.Messages.Label("editor.studio.infoSetTheDataVariantAttributeOn", "Set the data-variant attribute on the rendered element so CSS can target this variation."))
	}
	r.title(r.w.Host.Messages.Label("editor.studio.dataFields", "Data fields"))
	r.hint(r.w.Host.Messages.Label("editor.studio.clickOrDragToBindEdit", "Click or drag to bind. Edit sample values in Source."))
	var sample map[string]any
	_ = json.Unmarshal([]byte(w.sample.Text()), &sample)
	for _, field := range layerBindings(w.tree, sample) {
		add := func(key string) { w.bindLayer(key, field) }
		b := r.button(field.path+"   /   "+studioTerm(w.Host.Messages, field.kind), field.help(w.Host.Messages), func() { add(w.primary()) })
		r.drag(b, add)
	}
	r.fieldDeclaration()
}

func (r layerPanel) fieldDeclaration() {
	r.title(r.w.Host.Messages.Label("editor.studio.declareAField", "Declare a field"))
	name := r.field(r.w.Host.Messages.Label("editor.studio.name", "Name"), r.w.Host.Messages.Label("editor.studio.infoNameTheNewDataFieldThat", "Name the new data field that bindings will reference as {name}."), "", nil)
	kind := r.choose(r.w.Host.Messages.Label("editor.studio.type", "Type"), r.w.Host.Messages.Label("editor.studio.infoChooseWhichValuesThisFieldAccepts", "Choose which values this field accepts. Lists drive repeated layers and enums restrict values to named options."), []string{"string", "integer", "number", "bool", "texture", "object", "list", "enum"}, "string")
	valueRow := r.labeledRow("Field", r.w.Host.Messages.Label("editor.studio.default", "Default"), r.w.Host.Messages.Label("editor.studio.infoUseThisValueWhenTheCaller", "Use this value when the caller omits the field. Textures take an asset ID. Objects and lists use sample data instead."))
	optionsRow := r.labeledRow("Field", r.w.Host.Messages.Label("editor.studio.options", "Options"), r.w.Host.Messages.Label("editor.studio.infoListTheAllowedEnumValuesSeparated", "List the allowed enum values, separated by commas. The choices below update as you type."))
	options := optionsRow.Children[1].UI.ToInput()
	defaultRow := r.labeledRow("Select", r.w.Host.Messages.Label("editor.studio.default", "Default"), r.w.Host.Messages.Label("editor.studio.infoChooseTheEnumOptionToUse", "Choose the enum option to use when the caller omits this field."))
	choice := defaultRow.Children[1].UI.ToSelect()
	hint := r.add("Hint").InnerLabel()
	example := r.w.Host.Messages.Label("editor.studio.infoSeparateOptionsWithCommasEG", "Separate options with commas, e.g. Easy, Very Hard")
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
			hint.SetText(r.w.Host.Messages.Label("editor.studio.infoUseAnAssetIdForTextures", "Use an asset ID for textures."))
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
			enumHint = studioDiagnostic(r.w.Host.Messages, err.Error())
		}
		hint.SetText(enumHint)
		choice.SetDisabled(err != nil)
		setLayerOptions(choice, values, preferred, nil)
	})
	r.button(r.w.Host.Messages.Label("editor.studio.addField", "+ Add field"), r.w.Host.Messages.Label("editor.studio.infoDeclareThisFieldInTheDocument", "Declare this field in the document. Adding a list or object also supplies sample data if missing."), func() {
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
			w.status(w.Host.Messages.Label("editor.studio.sampleDataMustBeAJson", "Sample data must be a JSON object"))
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
				w.status(studioDiagnostic(w.Host.Messages, err.Error()))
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
		w.status(w.Host.Messages.Label("editor.studio.chooseATargetLayer", "Choose a target layer"))
		return
	}
	v := "{" + field.path + "}"
	switch {
	case field.kind == "list":
		w.repeatLayer(n, field.path, "id")
	case n.Tag == "use":
		w.status(w.Host.Messages.Format("editor.studio.infoEnterValueInTheComponentField", localization.Args{"value": v}))
	case field.kind == "bool" && n.Attrs["type"] == "checkbox":
		w.setLayerAttr(key, "checked", v)
	case field.kind == "bool":
		w.setLayerAttr(key, "if", field.path)
	case field.kind == "object":
		w.status(w.Host.Messages.Label("editor.studio.chooseANestedField", "Choose a nested field"))
	case n.Tag == "img":
		w.setLayerAttr(key, "src", v)
	case n.Tag == "input" || n.Tag == "progress":
		w.setLayerAttr(key, "value", v)
	case layerHasText(n, w.tree):
		w.edit([]authoring.StudioEdit{{Op: "text", Key: key, Value: v}}, key)
	default:
		w.status(w.Host.Messages.Format("editor.studio.infoSelectATextLayerInputOr", localization.Args{"path": field.path}))
	}
}

var layerEvents = []string{
	"onclick", "onchange", "onsubmit", "onfocus", "onblur", "onrightclick", "ondblclick", "onmouseenter", "onmouseleave", "onmousedown", "onmouseup", "onkeydown", "onkeyup", "ondragstart", "ondragend", "ondrop", "onload", "oncontextmenu", "onmiss", "onmouseover", "onmousemove", "onmouseexit", "onmousewheel", "ondragenter", "ondragleave",
}

func (r layerPanel) events() {
	w := r.w
	n := w.node(w.primary())
	if n != nil && n.Tag != "use" {
		r.title(w.Host.Messages.Label("editor.studio.infoInteraction", "Interaction") + "   /   " + n.Key)
		found := false
		for _, event := range layerEvents {
			if v := n.Attrs[event]; v != "" {
				found = true
				r.button(w.Host.Messages.Label("editor.studio.remove", "Remove")+" "+event+" / "+v, w.Host.Messages.Format("editor.studio.infoDisconnectNameFromEventOnThis", localization.Args{"name": v, "event": event}), func() { w.setLayerAttr(n.Key, event, "") })
			}
		}
		if !found {
			r.hint(r.w.Host.Messages.Label("editor.studio.noActionsOnThisLayerYet", "No actions on this layer yet."))
		}
		event := r.choose(r.w.Host.Messages.Label("editor.studio.infoWhen", "When"), r.w.Host.Messages.Label("editor.studio.infoChooseWhichEventOnThisControl", "Choose which event on this control triggers the action, such as a click, value change or focus change."), layerEvents, "onclick")
		action := r.field(r.w.Host.Messages.Label("editor.studio.action", "Action"), r.w.Host.Messages.Label("editor.studio.infoNameTheGoHandlerToCall", "Name the Go handler to call for this event. Type a name or pick a declared action below."), "", nil)
		r.button(r.w.Host.Messages.Label("editor.studio.bindAction", "Bind action"), r.w.Host.Messages.Label("editor.studio.infoAssignTheActionToTheChosen", "Assign the action to the chosen event, replacing any previous binding. Declare the action if needed."), func() {
			name := strings.TrimSpace(action.Text())
			edits := []authoring.StudioEdit{}
			if !slices.Contains(w.tree.Actions, name) {
				src := w.source.Text()
				tree, err := kui.Parse(src)
				if err != nil {
					w.status(studioDiagnostic(w.Host.Messages, err.Error()))
					return
				}
				i := tree.Nodes[0].Start
				edits = append(edits, authoring.StudioEdit{Op: "replace", Value: src[:i] + `<action name="` + html.EscapeString(name) + `"/>` + "\n  " + src[i:]})
			}
			w.edit(append(edits, authoring.StudioEdit{Op: "attr", Key: n.Key, Name: event.Value(), Value: name}))
		})
		r.hint(r.w.Host.Messages.Label("editor.studio.infoTypeAGoHandlerNameOr", "Type a Go handler name or choose a declared action below."))
		for _, name := range w.tree.Actions {
			r.button(name, w.Host.Messages.Format("editor.studio.infoCopyNameIntoActionChooseBind", localization.Args{"name": name}), func() { action.SetTextWithoutEvent(name) })
		}
		r.title(r.w.Host.Messages.Label("editor.studio.payloadAndFocus", "Payload and focus"))
		r.attribute(n, r.w.Host.Messages.Label("editor.studio.infoDataId", "Data ID"), "data-id", r.w.Host.Messages.Label("editor.studio.infoGiveTheHandlerAnIdentifierTo", "Give the handler an identifier to read from data-id. Use {item.id} to identify which repeated item fired the event."))
		r.attribute(n, r.w.Host.Messages.Label("editor.studio.infoTabIndex", "Tab index"), "tabindex", r.w.Host.Messages.Label("editor.studio.infoUse0ToIncludeThisLayer", "Use 0 to include this layer in document-order Tab navigation or -1 to skip it while keeping it focusable."))
		r.attribute(n, "ID", "id", r.w.Host.Messages.Label("editor.studio.infoSetTheRenderedHtmlIdUsed", "Set the rendered HTML ID used by CSS selectors, links and dialog commands. This leaves the layer key unchanged."))
		if n.Tag == "a" {
			r.title(r.w.Host.Messages.Label("editor.studio.navigateToALayer", "Navigate to a layer"))
			r.attribute(n, r.w.Host.Messages.Label("editor.studio.link", "Link"), "href", r.w.Host.Messages.Label("editor.studio.infoEnterFollowedByAnHtmlId", "Enter # followed by an HTML ID to navigate to that element when the link is activated."))
			r.hint(r.w.Host.Messages.Label("editor.studio.infoUseFollowedByATargetHtml", "Use # followed by a target HTML ID."))
		}
		if n.Tag == "button" {
			r.title(r.w.Host.Messages.Label("editor.studio.dialog", "Dialog"))
			command := r.choose(r.w.Host.Messages.Label("editor.studio.action", "Action"), r.w.Host.Messages.Label("editor.studio.infoShowModalOpensTheTargetAs", "Show-modal opens the target as a modal dialog. Both close and request-close dismiss it."), []string{"show-modal", "close", "request-close"}, n.Attrs["command"])
			target := r.field(r.w.Host.Messages.Label("editor.studio.targetId", "Target ID"), r.w.Host.Messages.Label("editor.studio.infoEnterTheHtmlIdOfThe", "Enter the HTML ID of the dialog this button controls, without a leading #."), n.Attrs["commandfor"], nil)
			r.button(r.w.Host.Messages.Label("editor.studio.linkDialog", "Link dialog"), r.w.Host.Messages.Label("editor.studio.infoApplyTheChosenCommandAndTarget", "Apply the chosen command and target dialog ID to this button."), func() {
				id := strings.TrimSpace(target.Text())
				if id == "" {
					w.status(w.Host.Messages.Label("editor.studio.enterTheTargetDialogSHtml", "Enter the target dialog's HTML ID"))
					return
				}
				w.edit([]authoring.StudioEdit{{Op: "attr", Key: n.Key, Name: "command", Value: command.Value()}, {Op: "attr", Key: n.Key, Name: "commandfor", Value: id}})
			})
			if n.Attrs["command"] != "" && n.Attrs["commandfor"] != "" {
				r.button(r.w.Host.Messages.Label("editor.studio.unlinkDialog", "Unlink dialog"), r.w.Host.Messages.Label("editor.studio.infoRemoveTheButtonSDialogCommand", "Remove the button's dialog command and target ID. The dialog stays in the document."), func() {
					w.edit([]authoring.StudioEdit{{Op: "unset", Key: n.Key, Name: "command"}, {Op: "unset", Key: n.Key, Name: "commandfor"}})
				})
			}
		}
	} else {
		r.hint(r.w.Host.Messages.Label("editor.studio.infoSelectAControlOrEnterIts", "Select a control or enter its component definition."))
	}
	r.title(fmt.Sprintf("%s   /   %d", w.Host.Messages.Label("editor.studio.infoScreenActions", "Screen actions"), len(w.tree.Actions)))
	field := r.field(r.w.Host.Messages.Label("editor.studio.name", "Name"), r.w.Host.Messages.Label("editor.studio.infoNameAScreenActionThatControls", "Name a screen action that controls can bind to a Go handler."), "", nil)
	r.button(r.w.Host.Messages.Label("editor.studio.declareAction", "+ Declare action"), r.w.Host.Messages.Label("editor.studio.infoAddThisActionToTheScreen", "Add this action to the screen's declarations. Bind it to an event separately."), func() {
		w.addDeclaration(`<action name="` + html.EscapeString(strings.TrimSpace(field.Text())) + `"/>`)
	})
}
