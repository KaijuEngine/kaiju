package motion_workspace

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/motion"
	runtime "kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/localization"
)

// The detail panel edits one nested value at a time. Clone only the path to
// that value. Submitting a stop, point or glyph must preserve sibling bindings.
type detailState struct {
	detail, detailID, detailTrack string
	asset                         string
	scroll                        float32
	index                         int
	rows                          []detailRow
	inputs                        []runtime.Control
	guide                         *motion.Path
}
type detailRow struct {
	name, kind string
	value      any
}

func (w *Workspace) detailLabel(key string, v any) string {
	switch key {
	case "fill", "stroke", "background":
		switch paintKind(v) {
		case "linear":
			return w.messages().Label("editor.animUI.linearGradient", "Linear gradient")
		case "radial":
			return w.messages().Label("editor.animUI.radialGradient", "Radial gradient")
		}
	case "commands":
		return w.messages().FormatLabel("editor.animUI.editPath", "Edit path ({count})", localization.Args{"count": len(list(v))})
	case "glyphs":
		return w.messages().FormatLabel("editor.animUI.editLetters", "Edit letters ({count})", localization.Args{"count": len(list(v))})
	case "overrides":
		return w.messages().Label("editor.animUI.instanceInputs", "Instance inputs")
	case "glow", "shadow", "clip", "uv":
		if v == nil {
			return w.messages().FormatLabel("editor.animUI.addField", "+ Add {field}", localization.Args{"field": w.motionLabel(key)})
		}
		return w.messages().FormatLabel("editor.animUI.editField", "Edit {field}", localization.Args{"field": w.motionLabel(key)})
	}
	return ""
}
func paintKind(v any) string {
	m, _ := v.(fields)
	if m["linear"] != nil {
		return "linear"
	}
	if m["radial"] != nil {
		return "radial"
	}
	return "solid"
}
func paintStops(v any) []any {
	if k := paintKind(v); k != "solid" {
		return slices.Clone(list(v.(fields)[k]))
	}
	if v == nil {
		v = "#FFFFFF"
	}
	return []any{v, "#62DFD6"}
}

func (w *Workspace) followTrack(id string) fields {
	if tr := mtFind(w.source, "track", w.track); tr["property"] == "follow" && tr["target"] == id {
		return tr
	}
	return w.trackAt(id, "follow")
}
func (w *Workspace) openDetail(e *element) {
	key := e.Attribute("data-detail")
	if key == "" {
		n := indexOfRow(e)
		if n >= len(w.inspector.keys) {
			return
		}
		key = w.inspector.keys[n]
	}
	if err := w.showDetail(key, 1); err != nil {
		w.message(w.errorText(err))
	}
}

// showDetail uses one-based indexes for command, glyph and override pages.
func (w *Workspace) showDetail(key string, index int) error {
	s, id := w.subject()
	d := detailState{detailID: id, detail: key, index: index - 1, asset: str(s["asset"])}
	count := 1
	switch key {
	case "":
	case "path":
		tr := w.followTrack(id)
		if tr == nil {
			return fmt.Errorf("select an object with a follow track")
		}
		d.detailTrack = str(tr["id"])
		count = len(list(tr["path"]))
	default:
		if !slices.Contains(propertyKeys(s), key) || (w.detailLabel(key, s[key]) == "" && fieldType(key) != "color") {
			return &displayError{fmt.Errorf("no detail editor for %s on this selection", key), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.NoDetailEditorForFieldOnThisSelection", "no detail editor for {field} on this selection", localization.Args{"field": w.motionLabel(key)})
			}}
		}
		if key == "commands" || key == "glyphs" {
			count = max(1, len(list(s[key])))
		}
	}
	if d.detail == "overrides" {
		_, doc, err := w.document().OpenMotionAsset("", d.asset)
		if err == nil {
			d.inputs, err = doc.Controls()
		}
		if err != nil {
			return err
		}
		count = max(1, len(d.inputs))
	}
	if index < 1 || index > count {
		return &displayError{fmt.Errorf("choose an item from 1 to %d", count), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.motionError.ChooseAnItemFrom1ToCount", "choose an item from 1 to {count}", localization.Args{"count": count})
		}}
	}
	if key == "path" {
		w.track = d.detailTrack
	}
	if w.Doc != nil {
		panel := w.el("moProperties").UI.ToPanel()
		if key == "" {
			panel.SetScrollY(w.inspector.scroll)
		} else {
			d.scroll = panel.ScrollY()
			panel.ResetScroll()
		}
	}
	w.pause()
	w.inspector.page = "properties"
	w.inspector.detailState = d
	w.refresh()
	return nil
}

func (w *Workspace) detailSource() any {
	i := &w.inspector
	if i.detail == "path" {
		return mtFind(w.source, "track", i.detailTrack)["path"]
	}
	s, _ := w.subject()
	return s[i.detail]
}

func (w *Workspace) detailEdit(v any) edit {
	i := &w.inspector
	if i.detail == "path" {
		return edit{Op: "track.update", ID: i.detailTrack, Values: fields{"path": v}}
	}
	return w.propertyEdit(i.detail, v)
}

func (w *Workspace) refreshDetail() {
	i := &w.inspector
	v := w.detailSource()
	obj, _ := v.(fields)
	a := list(v)
	path := i.detail == "commands" || i.detail == "path"
	glyph := i.detail == "glyphs"
	instance := i.detail == "overrides"
	paint := fieldType(i.detail) == "color"
	n := len(a)
	if instance {
		n = len(i.inputs)
	}
	i.index = max(0, min(i.index, n-1))
	w.label("moDetailTitle", w.motionLabel(i.detail))
	w.display("moDetailNav", (path || glyph || instance) && n > 0)
	w.display("moDetailDrop", !instance)
	w.label("moDetailPage", fmt.Sprintf("%d / %d", i.index+1, n))
	w.display("moDetailClear", v != nil && !path)
	w.display("moPathMode", path)
	w.display("moOrientRow", i.detail == "path")
	w.display("moPaintMode", paint)
	w.display("moDetailAddRow", glyph || !paint && !path && !instance && v == nil)
	w.label("moDetailAdd", w.messages().FormatLabel("editor.animUI.addField", "+ Add {field}", localization.Args{"field": w.motionLabel(strings.TrimSuffix(i.detail, "s"))}))
	i.rows = i.rows[:0]
	add := func(name, kind string, v any) { i.rows = append(i.rows, detailRow{name, kind, v}) }
	number := func(name string, v any) { add(name, "number", v) }
	help := w.messages().Label("editor.animUI.enterApply", "Enter to apply  ·  $name to link")
	switch i.detail {
	case "fill", "stroke", "background":
		kind := paintKind(v)
		for _, name := range []string{"solid", "linear", "radial"} {
			w.active("mo_"+name, kind == name)
		}
		stops := paintStops(v)
		add("Color", "color", stops[0])
		if kind != "solid" {
			add("End", "color", stops[1])
		}
	case "glow", "shadow":
		if v == nil {
			help = w.messages().Label("editor.animUI.chooseGlow", "Choose glow or shadow")
			break
		}
		add("Color", "color", obj["color"])
		number("Blur", obj["blur"])
		if i.detail == "shadow" {
			number("X", obj["x"])
			number("Y", obj["y"])
		}
	case "clip", "uv":
		for j, val := range a {
			number([]string{"X", "Y", "Width", "Height"}[j], val)
		}
	case "path", "commands":
		i.guide = w.pathGuide(a)
		if path && i.detail == "path" {
			w.active("moOrient", mtFind(w.source, "track", i.detailTrack)["orient"] == true)
		}
		if n == 0 {
			break
		}
		cmd := list(a[i.index])
		w.label("moDetailPage", fmt.Sprintf("%s   %d / %d", cmd[0], i.index+1, n))
		for j, val := range cmd[1:] {
			name := []string{"X", "Y"}[j%2]
			if j < len(cmd)-3 {
				name = w.messages().Label("editor.animUI.ctrl", "Ctrl") + " " + strconv.Itoa(1+j/2) + " " + name
			}
			number(name, val)
		}
		help = w.messages().Label("editor.animUI.dragPoints", "Drag points on the canvas")
	case "glyphs":
		help = w.messages().Label("editor.animUI.indexStarts", "Index starts at 0, skips spaces")
		if n == 0 {
			break
		}
		g := a[i.index].(fields)
		number("Index", g["index"])
		for _, k := range []string{"offset", "scale"} {
			p := list(g[k])
			if len(p) == 0 {
				p = []any{0, 0}
				if k == "scale" {
					p = []any{1, 1}
				}
			}
			number(k+" X", p[0])
			number(k+" Y", p[1])
		}
		number("Rotation", g["rotation"])
		number("Opacity", g["opacity"])
	case "overrides":
		if n == 0 {
			help = w.messages().Label("editor.animUI.noInputs", "This asset has no inputs")
			break
		}
		c := i.inputs[i.index]
		val, overridden := obj[c.Name]
		if !overridden {
			val = c.Default
		}
		w.display("moDetailClear", overridden)
		add(c.Name, c.Type, val)
		help = w.messages().Label("editor.animUI.inherited", "Inherited from child")
		if overridden {
			help = w.messages().Label("editor.animUI.overridden", "Overridden  ·  Reset to inherit")
		}
	}
	w.label("moDetailHelp", help)
	for j := range 7 {
		k := strconv.Itoa(j)
		w.display("moDetailRow"+k, j < len(i.rows))
		if j >= len(i.rows) {
			continue
		}
		row := i.rows[j]
		// Row names also address serialized fields. Only translate the visible caption.
		caption := row.name
		if !instance {
			name, suffix, _ := strings.Cut(caption, " ")
			if label := w.motionLabel(strings.ToLower(name)); label != strings.ToLower(name) {
				caption = label
				if suffix != "" {
					caption += " " + suffix
				}
			}
		}
		w.label("moDetailName"+k, caption)
		w.setInput("moDetailValue"+k, fieldText(row.value))
		w.display("moDetailInk"+k, row.kind == "color")
		if row.kind == "color" {
			w.swatch("moDetailInk"+k, row.value)
		}
	}
}

func (w *Workspace) detailAction(e *element) {
	i := &w.inspector
	v := w.detailSource()
	a := slices.Clone(list(v))
	action := e.Attribute("data-action")
	switch action {
	case "done":
		_ = w.showDetail("", 1)
		return
	case "prev", "next":
		if action == "prev" {
			i.index--
		} else {
			i.index++
		}
		w.refresh()
		return
	case "solid", "linear", "radial":
		stops := paintStops(v)
		v = fields{action: stops}
		if action == "solid" {
			v = stops[0]
		}
	case "clear":
		if i.detail == "overrides" && i.index < len(i.inputs) {
			o := maps.Clone(v.(fields))
			delete(o, i.inputs[i.index].Name)
			v = o
		} else {
			v = nil
		}
	case "orient":
		tr := mtFind(w.source, "track", i.detailTrack)
		w.apply(mtUpdate("track", tr, fields{"orient": tr["orient"] != true}))
		return
	case "remove":
		if i.index >= len(a) {
			return
		}
		v = slices.Delete(a, i.index, i.index+1)
	case "insert":
		cmd := w.el("moCommand").UI.ToSelect().Value()
		at := min(len(a), i.index+1)
		next := w.insertCommand(a, at, cmd)
		if w.apply(w.detailEdit(next)) {
			i.index = at
		}
		return
	case "add":
		switch i.detail {
		case "glyphs":
			used := map[any]bool{}
			for _, raw := range a {
				used[raw.(fields)["index"]] = true
			}
			index := 0.0
			for used[index] {
				index++
			}
			if w.apply(w.detailEdit(append(a, fields{"index": index}))) {
				i.index = len(a)
			}
			return
		case "glow", "shadow":
			s, _ := w.subject()
			if s["glow"] != nil || s["shadow"] != nil {
				w.message(w.messages().Label("editor.motion.resetTheExistingGlowOrShadowFirst", "Reset the existing glow or shadow first"))
				return
			}
			v = fields{"color": "#62DFD6", "blur": 12}
			if i.detail == "shadow" {
				v = fields{"color": "#00000088", "blur": 10, "x": 6, "y": 6}
			}
		case "uv":
			v = []any{0, 0, 1, 1}
		case "clip":
			x, y := w.comp.Canvas.Size()
			v = []any{0, 0, x, y}
		}
	}
	w.apply(w.detailEdit(v))
}

func (w *Workspace) detailValue(e *element) {
	i := &w.inspector
	n := indexOfRow(e)
	if n >= len(i.rows) {
		return
	}
	row := i.rows[n]
	if e.Attribute("data-action") == "picker" {
		if p, ok := row.value.(fields); ok {
			name := str(p["param"])
			w.pickInk(str(w.comp.Parameters[name]), func(hex string) { w.setParameter(name, hex) })
		} else {
			w.pickInk(str(row.value), func(hex string) { w.setDetail(n, hex) })
		}
		return
	}
	key := row.kind
	if key == "color" {
		key = "fill"
	}
	val, err := fieldValue(key, e.UI.ToInput().Text())
	if err != nil {
		w.message(w.errorText(err))
		return
	}
	w.setDetail(n, val)
}

func (w *Workspace) setDetail(n int, val any) {
	i := &w.inspector
	if (i.detail == "glow" || i.detail == "shadow") && n == 1 {
		w.writeProperty("blur", val)
		return
	}
	v := w.detailSource()
	a := slices.Clone(list(v))
	obj, _ := v.(fields)
	switch i.detail {
	case "fill", "stroke", "background":
		if paintKind(v) == "solid" {
			w.writeProperty(i.detail, val)
			return
		}
		stops := paintStops(v)
		stops[n] = val
		val = fields{paintKind(v): stops}
	case "clip", "uv":
		a[n] = val
		val = a
	case "shadow", "glow":
		next := maps.Clone(obj)
		next[strings.ToLower(i.rows[n].name)] = val
		val = next
	case "path", "commands":
		cmd := slices.Clone(list(a[i.index]))
		cmd[n+1] = val
		a[i.index] = cmd
		val = a
	case "glyphs":
		g := maps.Clone(a[i.index].(fields))
		if n >= 1 && n <= 4 {
			key := []string{"offset", "scale"}[(n-1)/2]
			first := 1 + 2*((n-1)/2)
			pair := []any{i.rows[first].value, i.rows[first+1].value}
			pair[n-first] = val
			g[key] = pair
		} else {
			g[strings.ToLower(i.rows[n].name)] = val
		}
		a[i.index] = g
		val = a
	case "overrides":
		next := maps.Clone(obj)
		if next == nil {
			next = fields{}
		}
		next[i.inputs[i.index].Name] = val
		val = next
	}
	w.apply(w.detailEdit(val))
}
