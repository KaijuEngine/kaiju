package motion_workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/color_picker"
	runtime "kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/matrix"
)

type inspectorState struct {
	page          string
	offset        int
	objects, keys []string
	controls      []runtime.Control
	editSource    bool
	choices       [32]string
}

func (w *Workspace) inspectorFuncs() map[string]func(*element) {
	return map[string]func(*element){
		"addMotion":   w.addMotion,
		"motionTab":   func(e *element) { w.inspector.page = e.Attribute("id"); w.refresh() },
		"motionField": w.field,
		"moExpose":    w.expose,
		"moChoice": func(e *element) {
			key := w.inspector.keys[indexOfRow(e)]
			v, err := fieldValue(key, e.UI.ToSelect().Value())
			if err != nil {
				w.message(err.Error())
				return
			}
			w.apply(w.propertyEdit(key, v))
		},
		"moFreeze": func(*element) {
			edits, err := w.draft.FreezeFrame(context.Background(), w.time)
			if err != nil {
				w.message(err.Error())
				return
			}
			if w.apply(edits...) {
				w.message("Frame converted to editable shapes. Undo restores the script.")
			}
		},
		"moColor":      w.color,
		"moParameter":  w.parameter,
		"moNewInput":   w.newInput,
		"moAction":     func(e *element) { w.objectAction(e.Attribute("data-action")) },
		"moSearch":     func(*element) { w.inspector.offset = 0; w.refresh() },
		"moObject":     w.pickObject,
		"motionSource": w.sourceAction,
	}
}
func (w *Workspace) sourceAction(e *element) {
	if w.proposal != nil {
		return
	}
	area := w.el("moCode").UI.ToTextArea()
	switch e.Attribute("id") {
	case "moEdit":
		if w.inspector.editSource {
			return
		}
		w.pause()
		data, _ := json.MarshalIndent(w.source, "", "  ")
		area.SetTextWithoutEvent(string(data))
		w.inspector.editSource = true
	case "moApply":
		d, err := w.draft.Replace(w.draft.Revision(), []byte(area.Text()))
		if err == nil {
			err = w.checkLocks(d)
		}
		if err != nil {
			w.message(err.Error())
			return
		}
		c, err := w.compile(d)
		if err != nil {
			w.message(err.Error())
			return
		}
		w.install(d, c)
		w.inspector.editSource = false
	default:
		w.inspector.editSource = false
	}
	w.refresh()
}
func (w *Workspace) subject() (fields, string) {
	if len(w.selection) > 0 {
		return w.shape(w.selection[0]), w.selection[0]
	}
	return w.source, ""
}
func propertyKeys(subject fields) []string {
	kind := str(subject["type"])
	if kind == "" {
		keys := strings.Fields("name width height duration fps background loop pingPong")
		if subject["script"] != nil {
			keys = append(keys, "seed")
		}
		return keys
	}
	keys := "name "
	if kind == "text" {
		keys += "text size font bold align tracking "
	}
	if kind == "image" {
		keys += "key uv "
	}
	if kind == "instance" {
		keys += "asset overrides "
	}
	keys += "x y rotation scale pivot opacity "
	switch kind {
	case "rect", "image":
		keys += "width height "
	case "circle":
		keys += "radius "
	case "ellipse":
		keys += "rx ry "
	case "line":
		keys += "x2 y2 "
	case "arc":
		keys += "radius start sweep "
	case "path":
		keys += "commands "
	}
	if kind == "rect" {
		keys += "radius "
	}
	if kind != "group" && kind != "instance" {
		keys += "fill blend "
		if kind != "text" && kind != "image" {
			keys += "stroke strokeWidth glow shadow "
		}
		if kind == "line" || kind == "arc" || kind == "path" {
			keys += "trim roundCaps roundJoins "
		}
		if kind == "text" {
			keys += "glyphs "
		}
	}
	return strings.Fields(keys + "clip order")
}
func fieldText(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if m, ok := v.(fields); ok && m["param"] != nil {
		return "$" + str(m["param"])
	}
	b, _ := json.Marshal(v)
	return string(b)
}
func fieldType(key string) string {
	switch key {
	case "text":
		return "text"
	case "stroke", "fill", "background":
		return "color"
	case "font", "align", "key", "asset", "name", "blend":
		return "string"
	case "overrides", "commands", "trim", "uv", "pivot", "scale", "glyphs", "clip", "shadow", "glow", "bold", "loop", "pingPong", "roundCaps", "roundJoins":
		return "json"
	}
	return "number"
}
func fieldValue(key, s string) (any, error) {
	if strings.HasPrefix(s, "$") && len(s) > 1 && fieldType(key) != "string" {
		return fields{"param": s[1:]}, nil
	}
	switch fieldType(key) {
	case "color":
		if strings.HasPrefix(s, "#") {
			return s, nil
		}
	case "text", "string":
		return s, nil
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return nil, fmt.Errorf("invalid %s value • enter a number, true/false, array, or object", key)
	}
	return v, nil
}

// Hide unused rows from layout as well as hit testing and tab navigation.
func (w *Workspace) display(id string, on bool) {
	e := w.el(id)
	if e.HasClass("moOff") != on {
		return
	}
	c := slices.Clone(e.ClassList())
	if on {
		c = slices.DeleteFunc(c, func(k string) bool { return k == "moOff" })
	} else {
		c = append(c, "moOff")
	}
	w.Doc.SetElementClassesWithoutApply(e, c...)
}

var choices = map[string]string{
	"align": "center left right", "blend": "normal additive multiply",
	"font": "OpenSans-Regular OpenSans-Bold OpenSans-Italic OpenSans-Light OpenSans-SemiBold OpenSans-ExtraBold JetBrainsMono-Regular MaterialIcons-Regular NotoEmoji-Regular",
	"loop": "false true", "pingPong": "false true", "bold": "false true", "roundCaps": "false true", "roundJoins": "false true",
}
var placeholders = map[string]string{
	"x": "0", "y": "0", "order": "0", "opacity": "1", "scale": "[1,1]", "pivot": "[0,0]", "rotation": "0", "tracking": "0", "name": "Display name", "duration": "Last track end", "fps": "60",
	"trim": "[0,1]", "uv": "[0,0,1,1]", "clip": "[x,y,w,h]", "background": "Transparent", "stroke": "#hex", "fill": "#hex", "radius": "0",
}

func (w *Workspace) showOptions(n int, key string, value any) {
	k := strconv.Itoa(n)
	opts := choices[key]
	options := strings.Fields(opts)
	if key == "font" {
		options = append(options, "Press Start 2P", "OpenSans-Regular.css", "OpenSans-BoldItalic", "OpenSans-LightItalic", "OpenSans-SemiBoldItalic", "OpenSans-ExtraBoldItalic")
	}
	w.display("choice"+k, opts != "")
	w.display("propValue"+k, opts == "")
	if opts == "" {
		w.el("propValue" + k).UI.ToInput().SetPlaceholder(placeholders[key])
		return
	}
	sel := w.el("choice" + k).UI.ToSelect()
	if w.inspector.choices[n] != key {
		sel.ClearOptions()
		for _, s := range options {
			sel.AddOption(s, s)
		}
		w.inspector.choices[n] = key
	}
	sel.PickOptionWithoutEvent(max(0, slices.Index(options, fieldText(value))))
}

func (w *Workspace) refreshInspector() {
	i := &w.inspector
	name := "Saved"
	if w.asset.ID == "" {
		name = "Untitled"
	}
	if w.Dirty() {
		name = "Unsaved changes"
	}
	w.label("motionDirty", name)
	x, y := w.comp.Canvas.Size()
	w.label("moSummary", fmt.Sprintf("%.0f × %.0f    /    %g fps    /    %.2f s", x, y, w.comp.FPS, w.duration()))
	scope := "Root"
	if w.scope != "" {
		scope += " / " + w.scope
	}
	w.label("moScope", scope)
	w.el("moSource").UI.SetVisibility(i.editSource)
	for key, id := range map[string]string{"properties": "moProperties", "objects": "moObjects", "parameters": "moParameters"} {
		w.active(key, i.page == key)
		w.el(id).UI.SetVisibility(i.page == key)
	}
	switch i.page {
	case "objects":
		w.refreshObjects()
	case "properties":
		s, id := w.subject()
		name := "Composition"
		if id != "" {
			name = str(s["type"]) + "   /   " + id
		}
		if len(w.selection) > 1 {
			name = fmt.Sprintf("%s   +%d", id, len(w.selection)-1)
		}
		w.label("moTitle", name)
		w.display("moFreeze", id == "" && s["script"] != nil)
		w.display("moSelection", id != "")
		i.keys = propertyKeys(s)
		for n := range 32 {
			k := strconv.Itoa(n)
			w.display("propRow"+k, n < len(i.keys))
			if n >= len(i.keys) {
				continue
			}
			key := i.keys[n]
			w.label("propKey"+k, key)
			w.setInput("propValue"+k, fieldText(s[key]))
			w.showOptions(n, key, s[key])
			t := fieldType(key)
			w.display("expose"+k, t == "text" || t == "number" || t == "color")
			w.display("color"+k, t == "color")
			obj, _ := s[key].(fields)
			param := str(obj["param"])
			w.active("expose"+k, param != "")
			if t == "color" {
				ink := fieldText(s[key])
				if param != "" {
					ink = str(w.comp.Parameters[param])
				}
				c, err := matrix.ColorFromHexString(ink)
				if err != nil || c.A() == 0 {
					c = matrix.ColorWhite()
				}
				w.el("color" + k).UI.ToPanel().SetColor(c)
			}
		}
	case "parameters":
		i.controls, _ = runtime.Document(w.source).Controls()
		for n := range 32 {
			k := strconv.Itoa(n)
			w.display("inputRow"+k, n < len(i.controls))
			if n >= len(i.controls) {
				continue
			}
			c := i.controls[n]
			w.label("inputKey"+k, c.Name)
			w.setInput("inputValue"+k, fieldText(c.Default))
		}
	}
}
func indexOfRow(e *element) int { n, _ := strconv.Atoi(e.Attribute("data-index")); return n }
func (w *Workspace) propertyEdit(key string, val any) edit {
	_, id := w.subject()
	op := "shape.update"
	if id == "" {
		op = "document.update"
	}
	change := edit{Op: op, ID: id}
	if val == nil {
		change.Unset = []string{key}
	} else {
		change.Values = fields{key: val}
	}
	return change
}
func (w *Workspace) field(e *element) {
	n := indexOfRow(e)
	if n >= len(w.inspector.keys) {
		return
	}
	key := w.inspector.keys[n]
	raw := e.UI.ToInput().Text()
	var val any
	var err error
	if raw != "" {
		val, err = fieldValue(key, raw)
	}
	if err != nil {
		w.message(err.Error())
		return
	}
	if w.apply(w.propertyEdit(key, val)) {
		w.message("Updated " + key)
	}
}
func (w *Workspace) color(e *element) {
	key := w.inspector.keys[indexOfRow(e)]
	s, _ := w.subject()
	ink := fieldText(s[key])
	param := ""
	if binding, bound := s[key].(fields); bound {
		param = str(binding["param"])
		if param == "" {
			w.message("Edit the gradient stops in the paint field")
			return
		}
		ink = str(w.comp.Parameters[param])
	}
	c, err := matrix.ColorFromHexString(ink)
	if err != nil {
		c = matrix.ColorWhite()
	}
	w.ed.BlurInterface()
	_, err = color_picker.Show(w.Host, color_picker.Config{Color: c, OnCancel: w.ed.FocusInterface, OnAccept: func(v matrix.Color) {
		w.ed.FocusInterface()
		if param != "" {
			w.setParameter(param, v.Hex())
			return
		}
		w.apply(w.propertyEdit(key, v.Hex()))
	}})
	if err != nil {
		w.ed.FocusInterface()
		w.message(err.Error())
	}
}
func (w *Workspace) expose(e *element) {
	key := w.inspector.keys[indexOfRow(e)]
	s, id := w.subject()
	if current, ok := s[key].(fields); ok {
		if name := str(current["param"]); name != "" {
			w.apply(w.propertyEdit(key, w.comp.Parameters[name]))
			return
		}
	}
	if s[key] == nil {
		w.message("Enter a value before exposing it")
		return
	}
	name := key
	if id != "" {
		name = id + "_" + key
	}
	if _, ok := w.comp.Parameters[name]; ok {
		w.message("Use $" + name + " to link the existing input")
		return
	}
	if w.apply(edit{Op: "parameter.set", ID: name, Values: fields{"type": fieldType(key), "default": s[key]}}, w.propertyEdit(key, fields{"param": name})) {
		w.message("Exposed $" + name + "   •   Edit its default in Inputs")
	}
}
func (w *Workspace) newInput(_ *element) {
	name := strings.TrimSpace(w.el("paramName").UI.ToInput().Text())
	if _, exists := w.comp.Parameters[name]; name == "" || exists {
		w.message("Choose a unique input name")
		return
	}
	t := w.el("paramType").UI.ToSelect().Value()
	if t == "" {
		t = "number"
	}
	if w.apply(edit{Op: "parameter.set", ID: name, Values: fields{"type": t, "default": fields{"number": 0, "text": "Text", "color": "#FFFFFF"}[t]}}) {
		w.setInput("paramName", "")
		w.message("Link a field by entering $" + name)
	}
}
func (w *Workspace) parameter(e *element) {
	n := indexOfRow(e)
	if n >= len(w.inspector.controls) {
		return
	}
	c := w.inspector.controls[n]
	if e.Attribute("data-action") == "remove" {
		w.apply(edit{Op: "parameter.remove", ID: c.Name})
		return
	}
	var val any = e.UI.ToInput().Text()
	if c.Type == "number" {
		v, err := strconv.ParseFloat(val.(string), 64)
		if err != nil {
			w.message(err.Error())
			return
		}
		val = v
	}
	w.setParameter(c.Name, val)
}
func (w *Workspace) setParameter(name string, val any) {
	params := maps.Clone(w.source["parameters"].(fields))
	if spec, ok := params[name].(fields); ok {
		next := maps.Clone(spec)
		next["default"] = val
		params[name] = next
	} else {
		params[name] = val
	}
	w.apply(edit{Op: "document.update", Values: fields{"parameters": params}})
}
