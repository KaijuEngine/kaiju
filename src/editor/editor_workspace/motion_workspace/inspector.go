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
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type inspectorState struct {
	detailState
	poseID        string
	poseTime      float64
	pathDrag      *pathDrag
	page          string
	offset        int
	inputOffset   int
	objects, keys []string
	controls      []runtime.Control
	editSource    bool
	choices       [32]string
}

func (w *Workspace) inspectorFuncs() map[string]func(*element) {
	return map[string]func(*element){
		"moKeyField": w.keyField,
		"moAnimate": func(*element) {
			if err := w.animationPreset(w.el("moPreset").UI.ToSelect().Value()); err != nil {
				w.message(w.errorText(err))
			}
		},
		"moDetail":       w.openDetail,
		"moDetailAction": w.detailAction,
		"moDetailValue":  w.detailValue,
		"addMotion":      w.addMotion,
		"motionTab":      func(e *element) { w.inspector.page = e.Attribute("id"); w.refresh() },
		"motionField":    w.field,
		"moExpose":       w.expose,
		"moChoice": func(e *element) {
			key := w.inspector.keys[indexOfRow(e)]
			v, err := fieldValue(key, e.UI.ToSelect().Value())
			if err != nil {
				w.message(w.errorText(err))
				return
			}
			w.apply(w.propertyEdit(key, v))
		},
		"moFreeze": func(*element) {
			edits, err := w.draft.FreezeFrame(context.Background(), w.time)
			if err != nil {
				w.message(w.errorText(err))
				return
			}
			if w.apply(edits...) {
				w.message(w.messages().Label("editor.motion.frameConvertedToEditableShapesUndoRestores", "Frame converted to editable shapes. Undo restores the script."))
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
			w.message(w.errorText(err))
			return
		}
		c, err := w.compile(d)
		if err != nil {
			w.message(w.errorText(err))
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
			if subject["glow"] != nil || subject["shadow"] != nil {
				keys += "blur "
			}
		}
		if kind == "line" || kind == "arc" || kind == "path" {
			if kind != "line" {
				keys += "trimStart trimEnd "
			}
			keys += "roundCaps roundJoins "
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
		return nil, &displayError{fmt.Errorf("invalid %s value • enter a number, true/false, array, or object", key), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.InvalidFieldValueEnterANumberTrueFalseArray", "invalid {field} value • enter a number, true/false, array, or object", localization.Args{"field": w.motionLabel(key)})
		}}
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

// Keep serialized property and option values independent of the displayed label.
func (w *Workspace) motionLabel(key string) string {
	switch key {
	case "glyph":
		return w.messages().Label("editor.animUI.letter", "Letter")
	case "offset":
		return w.messages().Label("editor.animUI.offset", "Offset")
	case "color":
		return w.messages().Label("editor.animUI.color", "Color")
	case "index":
		return w.messages().Label("editor.animUI.index", "Index")
	case "shape":
		return w.messages().Label("editor.animUI.shape", "Shape")
	case "document":
		return w.messages().Label("editor.animUI.document", "Document")
	case "placement":
		return w.messages().Label("editor.animUI.placement", "Placement")
	case "type":
		return w.messages().Label("editor.animUI.type", "Type")
	case "target":
		return w.messages().Label("editor.animUI.target", "Target")
	case "property":
		return w.messages().Label("editor.animUI.property", "Property")
	case "keys":
		return w.messages().Label("editor.animUI.keysField", "Keys")
	case "ease":
		return w.messages().Label("editor.animUI.ease", "Easing")
	case "unit":
		return w.messages().Label("editor.animUI.unit", "Unit")
	case "orient":
		return w.messages().Label("editor.animUI.orientation", "Orientation")
	case "trim":
		return w.messages().Label("editor.animUI.trim", "Trim")
	case "parameters":
		return w.messages().Label("editor.animUI.inputs", "Inputs")
	case "spread":
		return w.messages().Label("editor.animUI.spread", "Spread")
	case "payload":
		return w.messages().Label("editor.animUI.payload", "Payload")
	case "value":
		return w.messages().Label("editor.animUI.value", "Value")
	case "end":
		return w.messages().Label("editor.timeline.end", "End")
	case "at":
		return w.messages().Label("editor.timeline.at", "At")
	case "startAt":
		return w.messages().Label("editor.motion.start", "Start")
	case "endAt":
		return w.messages().Label("editor.timeline.end", "End")
	case "time":
		return w.messages().Label("editor.motion.time", "Time")

	case "false":
		return w.messages().Label("editor.timeline.false", "Off")
	case "true":
		return w.messages().Label("editor.timeline.true", "On")
	case "pingPong":
		return w.messages().Label("editor.anim.pingPong", "Ping-pong")
	case "seed":
		return w.messages().Label("editor.timeline.seed", "Seed")
	case "background":
		return w.messages().Label("editor.timeline.background", "Background")
	case "center":
		return w.messages().Label("editor.timeline.center", "Center")
	case "left":
		return w.messages().Label("editor.timeline.left", "Left")
	case "right":
		return w.messages().Label("editor.timeline.right", "Right")
	case "normal":
		return w.messages().Label("editor.timeline.normal", "Normal")
	case "additive":
		return w.messages().Label("editor.timeline.additive", "Additive")
	case "multiply":
		return w.messages().Label("editor.timeline.multiply", "Multiply")
	case "text":
		return w.messages().Label("editor.motion.text", "Text")
	case "size":
		return w.messages().Label("editor.timeline.size", "Size")
	case "font":
		return w.messages().Label("editor.timeline.font", "Font")
	case "bold":
		return w.messages().Label("editor.timeline.bold", "Bold")
	case "align":
		return w.messages().Label("editor.timeline.align", "Align")
	case "tracking":
		return w.messages().Label("editor.timeline.tracking", "Tracking")
	case "key":
		return w.messages().Label("editor.timeline.key", "Image key")
	case "asset":
		return w.messages().Label("editor.timeline.asset", "Asset")
	case "overrides":
		return w.messages().Label("editor.timeline.overrides", "Overrides")
	case "pivot":
		return w.messages().Label("editor.timeline.pivot", "Pivot")
	case "opacity":
		return w.messages().Label("editor.timeline.opacity", "Opacity")
	case "radius":
		return w.messages().Label("editor.timeline.radius", "Radius")
	case "sweep":
		return w.messages().Label("editor.timeline.sweep", "Sweep")
	case "commands":
		return w.messages().Label("editor.timeline.commands", "Commands")
	case "fill":
		return w.messages().Label("editor.timeline.fill", "Fill")
	case "blend":
		return w.messages().Label("editor.timeline.blend", "Blend")
	case "stroke":
		return w.messages().Label("editor.timeline.stroke", "Stroke")
	case "strokeWidth":
		return w.messages().Label("editor.timeline.strokeWidth", "Stroke width")
	case "glow":
		return w.messages().Label("editor.timeline.glow", "Glow")
	case "shadow":
		return w.messages().Label("editor.timeline.shadow", "Shadow")
	case "blur":
		return w.messages().Label("editor.timeline.blur", "Blur")
	case "trimStart":
		return w.messages().Label("editor.timeline.trimStart", "Trim start")
	case "trimEnd":
		return w.messages().Label("editor.timeline.trimEnd", "Trim end")
	case "roundCaps":
		return w.messages().Label("editor.timeline.roundCaps", "Round caps")
	case "roundJoins":
		return w.messages().Label("editor.timeline.roundJoins", "Round joins")
	case "glyphs":
		return w.messages().Label("editor.timeline.glyphs", "Glyphs")
	case "clip":
		return w.messages().Label("editor.anim.clip", "Clip")
	case "order":
		return w.messages().Label("editor.timeline.order", "Order")
	case "scaleX":
		return w.messages().Label("editor.timeline.scaleX", "Scale X")
	case "scaleY":
		return w.messages().Label("editor.timeline.scaleY", "Scale Y")
	case "follow":
		return w.messages().Label("editor.timeline.follow", "Follow")
	case "number":
		return w.messages().Label("editor.timeline.number", "Number")
	case "track":
		return w.messages().Label("editor.anim.track", "Track")
	case "moment":
		return w.messages().Label("editor.timeline.moment", "Moment")
	case "event":
		return w.messages().Label("editor.anim.event", "Event")
	case "rect":
		return w.messages().Label("editor.timeline.rect", "Rectangle")
	case "circle":
		return w.messages().Label("editor.motion.circle", "Circle")
	case "ellipse":
		return w.messages().Label("editor.motion.ellipse", "Ellipse")
	case "line":
		return w.messages().Label("editor.motion.line", "Line")
	case "arc":
		return w.messages().Label("editor.motion.arc", "Arc")
	case "path":
		return w.messages().Label("editor.anim.path", "Path")
	case "image":
		return w.messages().Label("editor.motion.image", "Image")
	case "group":
		return w.messages().Label("editor.motion.group", "Group")
	case "instance":
		return w.messages().Label("editor.motion.instance", "Instance")
	case "name":
		return w.messages().Label("editor.anim.name", "Name")
	case "duration":
		return w.messages().Label("editor.anim.duration", "Duration")
	case "width":
		return w.messages().Label("editor.motion.width", "Width")
	case "height":
		return w.messages().Label("editor.motion.height", "Height")
	case "loop":
		return w.messages().Label("editor.anim.loop", "Loop")
	case "position":
		return w.messages().Label("editor.anim.position", "Position")
	case "rotation":
		return w.messages().Label("editor.anim.rotation", "Rotation")
	case "scale":
		return w.messages().Label("editor.anim.scale", "Scale")
	case "start":
		return w.messages().Label("editor.motion.start", "Start")
	case "fps":
		return w.messages().Label("editor.timeline.fps", "FPS")
	}
	return key
}

var choices = map[string]string{
	"align": "center left right", "blend": "normal additive multiply",
	"font": "OpenSans-Regular OpenSans-Bold OpenSans-Italic OpenSans-Light OpenSans-SemiBold OpenSans-ExtraBold JetBrainsMono-Regular MaterialIcons-Regular NotoEmoji-Regular",
	"loop": "false true", "pingPong": "false true", "bold": "false true", "roundCaps": "false true", "roundJoins": "false true",
}
var placeholders = map[string]string{
	"x": "0", "y": "0", "order": "0", "opacity": "1", "scale": "[1,1]", "pivot": "[0,0]", "rotation": "0", "tracking": "0", "fps": "60",
	"trim": "[0,1]", "uv": "[0,0,1,1]", "clip": "[x,y,w,h]", "stroke": "#hex", "fill": "#hex", "radius": "0",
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
		placeholder := placeholders[key]
		switch key {
		case "name":
			placeholder = w.messages().Label("editor.motion.displayName", "Display name")
		case "duration":
			placeholder = w.messages().Label("editor.timeline.last", "Last track end")
		case "background":
			placeholder = w.messages().Label("editor.timeline.transparent", "Transparent")
		}
		w.el("propValue" + k).UI.ToInput().SetPlaceholder(placeholder)
		return
	}
	sel := w.el("choice" + k).UI.ToSelect()
	if w.inspector.choices[n] != key {
		sel.ClearOptions()
		for _, s := range options {
			sel.AddOption(w.motionLabel(s), s)
		}
		w.inspector.choices[n] = key
	}
	sel.PickOptionWithoutEvent(max(0, slices.Index(options, fieldText(value))))
}

func (w *Workspace) refreshInspector() {
	i := &w.inspector
	name := w.messages().Label("editor.anim.saved", "Saved")
	if w.asset.ID == "" {
		name = w.messages().Label("editor.anim.untitled", "Untitled")
	}
	if w.Dirty() {
		name = w.messages().Label("editor.motion.unsavedChanges", "Unsaved changes")
	}
	w.label("motionDirty", name)
	x, y := w.comp.Canvas.Size()
	w.label("moSummary", fmt.Sprintf("%.0f × %.0f    /    %g %s    /    %.2f s", x, y, w.comp.FPS, strings.ToLower(w.motionLabel("fps")), w.duration()))
	scope := w.messages().Label("editor.motion.root", "Root")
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
		_, id := w.subject()
		w.showParents(id)
		w.refreshObjects()
	case "properties":
		s, id := w.subject()
		name := w.messages().Label("editor.motion.composition", "Composition")
		if id != "" {
			name = w.motionLabel(str(s["type"])) + "   /   " + id
		}
		if len(w.selection) > 1 {
			name = fmt.Sprintf("%s   +%d", id, len(w.selection)-1)
		}
		w.label("moTitle", name)
		if i.detail != "" && (i.detailID != id || i.asset != str(s["asset"]) || (i.detail == "path" && i.detailTrack != w.track)) {
			i.detailState = detailState{}
		}
		w.display("moDetailPanel", i.detail != "")
		w.display("moMainFields", i.detail == "")
		if i.detail != "" {
			w.refreshDetail()
			return
		}
		i.poseTime, i.poseID = w.time, id
		w.display("moActions", len(w.selection) == 1)
		w.display("moFollow", id != "" && w.followTrack(id) != nil)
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
			w.label("propKey"+k, w.motionLabel(key))
			w.showPose(n, key, s, id)
			w.showOptions(n, key, s[key])
			w.display("propPair"+k, pairDefault(key) != nil)
			canKey := id != "" && animatedField(s, key)
			w.display("moDiamond"+k, canKey)
			w.active("moDiamond"+k, canKey && w.fieldTrack(id, key) != nil)
			t := fieldType(key)
			gradient := t == "color" && paintKind(s[key]) != "solid"
			w.display("expose"+k, !gradient && (t == "text" || t == "number" || t == "color"))
			w.display("color"+k, t == "color" && !gradient)
			label := w.detailLabel(key, s[key])
			w.display("paint"+k, t == "color" && !gradient)
			w.display("detail"+k, label != "")
			if label != "" {
				w.label("detail"+k, label)
				w.display("propValue"+k, false)
			}
			obj, _ := inspectorValue(s, key).(fields)
			param := str(obj["param"])
			w.active("expose"+k, param != "")
			if param != "" {
				w.el("expose"+k).SetAttribute("title", w.messages().Label("editor.timeline.linked", "Linked to")+" $"+param+" = "+fieldText(w.comp.Parameters[param])+" • "+w.messages().Label("editor.motion.unlink", "Unlink"))
			} else {
				w.el("expose"+k).SetAttribute("title", w.messages().Label("editor.timeline.expose", "Expose as input"))
			}
		}
	case "parameters":
		i.controls, _ = runtime.Document(w.source).Controls()
		pages := max(1, (len(i.controls)+31)/32)
		i.inputOffset = max(0, min(i.inputOffset, pages-1))
		w.display("moInputPages", pages > 1)
		w.label("moInputPage", fmt.Sprintf("%d / %d", i.inputOffset+1, pages))
		i.controls = i.controls[i.inputOffset*32 : min(len(i.controls), i.inputOffset*32+32)]
		for n := range 32 {
			k := strconv.Itoa(n)
			w.display("inputRow"+k, n < len(i.controls))
			w.display("inputRange"+k, n < len(i.controls) && i.controls[n].Type == "number")
			if n >= len(i.controls) {
				continue
			}
			c := i.controls[n]
			w.label("inputKey"+k, c.Name)
			w.setInput("inputValue"+k, fieldText(c.Default))
			if c.Type == "number" {
				spec, _ := w.source["parameters"].(fields)[c.Name].(fields)
				w.setInput("inputMin"+k, fieldText(spec["min"]))
				w.setInput("inputMax"+k, fieldText(spec["max"]))
			}
		}
	}
}
func indexOfRow(e *element) int { n, _ := strconv.Atoi(e.Attribute("data-index")); return n }
func effectField(s fields) string {
	if s["glow"] != nil {
		return "glow"
	}
	return "shadow"
}
func inspectorValue(s fields, key string) any {
	switch key {
	case "trimStart", "trimEnd":
		a := list(s["trim"])
		if len(a) != 2 {
			a = []any{0, 1}
		}
		if key == "trimEnd" {
			return a[1]
		}
		return a[0]
	case "blur":
		obj, _ := s[effectField(s)].(fields)
		return obj["blur"]
	}
	return s[key]
}
func (w *Workspace) propertyEdit(key string, val any) edit {
	s, id := w.subject()
	switch key {
	case "trimStart", "trimEnd":
		pair := []any{inspectorValue(s, "trimStart"), inspectorValue(s, "trimEnd")}
		index := 0
		if key == "trimEnd" {
			index = 1
		}
		if val == nil {
			val = index
		}
		pair[index] = val
		key, val = "trim", pair
	case "blur":
		key = effectField(s)
		obj := maps.Clone(s[key].(fields))
		obj["blur"] = val
		val = obj
	}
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
	if pair := pairDefault(key); pair != nil {
		for j, prefix := range []string{"propValue", "propPair"} {
			v := strings.TrimSpace(w.el(prefix + strconv.Itoa(n)).UI.ToInput().Text())
			if v != "" {
				pair[j], err = fieldValue("number", v)
				if err != nil {
					break
				}
			}
		}
		val = pair
	} else if raw != "" {
		val, err = fieldValue(key, raw)
	}
	if err != nil {
		w.message(w.errorText(err))
		return
	}
	w.writeProperty(key, val)
}
func (w *Workspace) color(e *element) {
	key := w.inspector.keys[indexOfRow(e)]
	s, id := w.subject()
	ink := fieldText(s[key])
	if id != "" && w.fieldTrack(id, key) != nil {
		if value, err := w.sampledValue(id, key); err == nil {
			ink = str(value)
		}
	}
	param := ""
	if binding, bound := s[key].(fields); bound {
		param = str(binding["param"])
		if param == "" {
			w.message(w.messages().Label("editor.motion.editTheGradientStopsInThePaint", "Edit the gradient stops in the paint field"))
			return
		}
		ink = str(w.comp.Parameters[param])
	}
	w.pickInk(ink, func(hex string) {
		if param != "" {
			w.setParameter(param, hex)
			return
		}
		w.writeProperty(key, hex)
	})
}
func (w *Workspace) pickInk(ink string, apply func(string)) {
	c, err := matrix.ColorFromHexString(ink)
	if err != nil {
		c = matrix.ColorWhite()
	}
	w.ed.BlurInterface()
	_, err = color_picker.Show(w.Host, color_picker.Config{Color: c, OnCancel: w.ed.FocusInterface, OnAccept: func(v matrix.Color) {
		w.ed.FocusInterface()
		apply(v.Hex())
	}})
	if err != nil {
		w.ed.FocusInterface()
		w.message(w.errorText(err))
	}
}
func (w *Workspace) expose(e *element) {
	key := w.inspector.keys[indexOfRow(e)]
	s, id := w.subject()
	value := inspectorValue(s, key)
	if current, ok := value.(fields); ok {
		if name := str(current["param"]); name != "" {
			w.apply(w.propertyEdit(key, w.comp.Parameters[name]))
			return
		}
	}
	if value == nil {
		w.message(w.messages().Label("editor.motion.enterAValueBeforeExposingIt", "Enter a value before exposing it"))
		return
	}
	name := key
	if id != "" {
		name = id + "_" + key
	}
	if _, ok := w.comp.Parameters[name]; ok {
		w.message(w.messages().FormatLabel("editor.animUI.existing", "Use ${name} to link the existing input", localization.Args{"name": name}))
		return
	}
	if w.apply(edit{Op: "parameter.set", ID: name, Values: fields{"type": fieldType(key), "default": value}}, w.propertyEdit(key, fields{"param": name})) {
		w.message(w.messages().FormatLabel("editor.animUI.exposed", "Exposed ${name}   •   Edit its default in Inputs", localization.Args{"name": name}))
	}
}
func (w *Workspace) newInput(_ *element) {
	name := strings.TrimSpace(w.el("paramName").UI.ToInput().Text())
	if _, exists := w.comp.Parameters[name]; name == "" || exists {
		w.message(w.messages().Label("editor.motion.chooseAUniqueInputName", "Choose a unique input name"))
		return
	}
	t := w.el("paramType").UI.ToSelect().Value()
	if t == "" {
		t = "number"
	}
	if w.apply(edit{Op: "parameter.set", ID: name, Values: fields{"type": t, "default": fields{"number": 0, "text": "Text", "color": "#FFFFFF"}[t]}}) {
		w.setInput("paramName", "")
		w.message(w.messages().FormatLabel("editor.animUI.link", "Link a field by entering ${name}", localization.Args{"name": name}))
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
	if action := e.Attribute("data-action"); action == "min" || action == "max" {
		params := maps.Clone(w.source["parameters"].(fields))
		spec, _ := params[c.Name].(fields)
		spec = maps.Clone(spec)
		if spec == nil {
			spec = fields{"type": "number", "default": c.Default}
		}
		if val == "" {
			delete(spec, action)
		} else {
			v, err := strconv.ParseFloat(val.(string), 64)
			if err != nil {
				w.message(w.messages().Label("editor.motion.enterANumberOrClearTheRange", "Enter a number or clear the range"))
				return
			}
			spec[action] = v
		}
		params[c.Name] = spec
		w.apply(edit{Op: "document.update", Values: fields{"parameters": params}})
		return
	}
	if c.Type == "number" {
		v, err := strconv.ParseFloat(val.(string), 64)
		if err != nil {
			w.message(w.errorText(err))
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
