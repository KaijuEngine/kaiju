package motion_workspace

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

func (w *Workspace) addMotion(_ *element) {
	kind := w.el("moKind").UI.ToSelect().Value()
	if kind == "" {
		kind = "text"
	}
	add := func(asset string) {
		x, y := w.comp.Canvas.Size()
		f := fields{"type": kind, "x": x / 2, "y": y / 2}
		switch kind {
		case "text":
			f["text"] = "Motion"
			f["size"] = y / 9
			f["bold"] = true
		case "circle":
			f["radius"] = y / 8
			f["fill"] = "#62DFD6"
		case "ellipse":
			f["rx"], f["ry"] = x/8, y/9
		case "line":
			f["x"], f["x2"], f["y2"] = x/3, x*2/3, y/2
			f["strokeWidth"] = 4
		case "arc":
			f["radius"], f["start"], f["sweep"], f["strokeWidth"] = y/7, -90, 270, 6
		case "path":
			f["commands"] = []any{[]any{"M", -x / 6, 0}, []any{"C", 0, -y / 3, 0, y / 3, x / 6, 0}}
			f["strokeWidth"] = 5
		case "rect", "image":
			f["width"], f["height"], f["x"], f["y"] = x/4, y/4, x*3/8, y*3/8
			if kind == "image" {
				f["key"] = asset
			} else {
				f["radius"] = 10
				f["fill"] = "#62DFD6"
			}
		case "group":
			f["children"] = []any{}
			f["x"], f["y"] = 0, 0
		case "instance":
			f["asset"] = asset
			f["x"], f["y"] = 0, 0
		}
		id := w.unique(kind)
		if w.apply(edit{Op: "shape.add", ID: id, Parent: w.scope, Values: f}) {
			w.selectShapes(id)
			w.setMode("design")
			if kind == "group" {
				w.scope = id
				w.message(w.messages().FormatLabel("editor.animUI.inside", "Adding inside {object}", localization.Args{"object": id}))
			}
		}
	}
	switch kind {
	case "instance":
		w.pick("Motion", add)
	case "image":
		w.pick("Texture", add)
	default:
		add("")
	}
}
func (w *Workspace) filter(key, id string) {
	if w.proposal != nil {
		w.message(w.messages().Label("editor.motion.finishReviewingBeforeChangingVisibilityOrLocks", "Finish reviewing before changing visibility or locks"))
		return
	}
	w.canvas.owners = nil
	target := w.locked
	switch key {
	case "solo":
		if w.solo == id {
			w.solo = ""
		} else {
			w.solo = id
		}
	case "hide":
		target = w.hidden
	}
	if key != "solo" {
		if id == "" {
			clear(target)
		} else if target[id] {
			delete(target, id)
		} else {
			target[id] = true
		}
	}
	if key == "lock" {
		w.refresh()
		return
	}
	w.visibility()
}
func (w *Workspace) pickObject(e *element) {
	idx, _ := strconv.Atoi(e.Attribute("data-index"))
	if idx >= len(w.inspector.objects) {
		return
	}
	id := w.inspector.objects[idx]
	if action := e.Attribute("data-action"); action != "select" {
		w.filter(action, id)
		return
	}
	ids := []string{id}
	if w.Host.Window.Keyboard.HasShift() {
		ids = slices.Clone(w.selection)
		if i := slices.Index(ids, id); i < 0 {
			ids = append(ids, id)
		} else {
			ids = slices.Delete(ids, i, i+1)
		}
	}
	w.selectShapes(ids...)
	w.inspector.page = "objects"
}
func (w *Workspace) refreshObjects() {
	i := &w.inspector
	search := strings.ToLower(w.el("objectSearch").UI.ToInput().Text())
	var ids []string
	walkShapes(w.source["shapes"], "", func(s fields, _ string) {
		if strings.Contains(strings.ToLower(fmt.Sprint(s["name"], " ", s["id"], " ", s["type"])), search) {
			ids = append(ids, str(s["id"]))
		}
	})
	pages := max(1, (len(ids)+11)/12)
	i.offset = min(max(i.offset, 0), pages-1)
	i.objects = ids[i.offset*12 : min(len(ids), i.offset*12+12)]
	w.label("moPage", fmt.Sprintf("%d / %d", i.offset+1, pages))
	for n := range 12 {
		k := strconv.Itoa(n)
		w.display("objectRow"+k, n < len(i.objects))
		if n >= len(i.objects) {
			continue
		}
		id := i.objects[n]
		name := str(w.shape(id)["name"])
		if name == "" {
			name = id
		}
		if w.shape(id)["type"] == "group" {
			name = "+ " + name
		}
		for p := w.parents[id]; p != ""; p = w.parents[p] {
			name = "· " + name
		}
		w.label("objectName"+k, name)
		w.active("objectName"+k, slices.Contains(w.selection, id))
		w.active("lock"+k, w.locked[id])
		w.active("hide"+k, w.hidden[id])
		w.active("solo"+k, w.solo == id)
	}
}
func (w *Workspace) objectAction(action string) {
	if w.proposal != nil && action != "next" && action != "prev" && action != "root" && action != "out" && action != "into" {
		w.message(w.messages().Label("editor.motion.finishReviewingBeforeEditing", "Finish reviewing before editing"))
		return
	}
	switch action {
	case "inputsNext", "inputsPrev":
		if action == "inputsNext" {
			w.inspector.inputOffset++
		} else {
			w.inspector.inputOffset--
		}
		w.refresh()
		return
	case "next":
		w.inspector.offset++
		w.refresh()
		return
	case "prev":
		w.inspector.offset--
		w.refresh()
		return
	case "root":
		w.scope = ""
		w.selectShapes()
		return
	case "out":
		w.scope = w.parents[w.scope]
		w.refresh()
		return
	}
	if len(w.selection) == 0 {
		return
	}
	id := w.selection[0]
	parent := w.parents[id]
	var edits []edit
	var selectNext []string
	switch action {
	case "into":
		if w.shape(id)["type"] != "group" {
			w.message(w.messages().Label("editor.motion.selectAGroupFirst", "Select a group first"))
			return
		}
		w.scope = id
		w.selectShapes()
		return
	case "reparent", "ungroup":
		var err error
		if action == "ungroup" {
			err = w.ungroup()
		} else {
			err = w.reparent(id, w.el("moParent").UI.ToSelect().Value())
		}
		if err != nil {
			w.message(w.errorText(err))
		}
		return
	case "group", "back", "front":
		siblings := list(w.source["shapes"])
		if parent != "" {
			siblings = list(w.shape(parent)["children"])
		}
		before := ""
		if action == "group" {
			for _, sid := range w.selection {
				if parent != w.parents[sid] {
					w.message(w.messages().Label("editor.motion.groupObjectsWithACommonParent", "Group objects with a common parent"))
					return
				}
			}
			group := w.unique("group")
			for _, raw := range siblings {
				sid := str(raw.(fields)["id"])
				if !slices.Contains(w.selection, sid) {
					continue
				}
				if len(edits) == 0 {
					edits = append(edits, edit{Op: "shape.add", ID: group, Parent: parent, Before: sid, Values: fields{"type": "group", "children": []any{}}})
				}
				edits = append(edits, edit{Op: "shape.move", Parent: group, ID: sid})
			}
			selectNext = []string{group}
		} else {
			// Painter order sorts by order first, then by sibling position.
			current, _ := w.shape(id)["order"].(float64)
			order := current
			for _, raw := range siblings {
				n, _ := raw.(fields)["order"].(float64)
				if action == "back" {
					order = min(order, n)
				} else {
					order = max(order, n)
				}
			}
			if current != order {
				if _, bound := w.shape(id)["order"].(fields); bound {
					w.message(w.messages().Label("editor.motion.changeTheBoundOrderInInputs", "Change the bound order in Inputs"))
					return
				}
				edits = append(edits, edit{Op: "shape.update", ID: id, Values: fields{"order": order}})
			}
			if action == "back" {
				before = str(siblings[0].(fields)["id"])
			}
			if before != id {
				edits = append(edits, edit{Op: "shape.move", ID: id, Parent: parent, Before: before})
			}
			selectNext = []string{id}
		}
	case "duplicate", "delete":
		// Work from a private decoded tree, preserving group links and bindings.
		doc, _ := w.draft.Source()
		remap := map[string]string{}
		prefix := w.unique("copy") + "_"
		n := 0
		next := func() string {
			for {
				n++
				s := prefix + strconv.Itoa(n)
				if w.shape(s) == nil && !slices.ContainsFunc(list(doc["tracks"]), func(v any) bool { return v.(fields)["id"] == s }) {
					return s
				}
			}
		}
		var roots []fields
		walkShapes(doc["shapes"], "", func(s fields, _ string) {
			sid := str(s["id"])
			if !slices.Contains(w.selection, sid) {
				return
			}
			for p := w.parents[sid]; p != ""; p = w.parents[p] {
				if slices.Contains(w.selection, p) {
					return
				}
			}
			roots = append(roots, s)
		})
		for _, s := range roots {
			old := str(s["id"])
			walkShapes([]any{s}, "", func(f fields, _ string) { k := str(f["id"]); remap[k] = next(); f["id"] = remap[k] })
			if action == "delete" {
				edits = append(edits, edit{Op: "shape.remove", ID: old})
				continue
			}
			delete(s, "id")
			edits = append(edits, edit{Op: "shape.add", ID: remap[old], Values: s, Parent: w.parents[old]})
			selectNext = append(selectNext, remap[old])
		}
		for _, raw := range list(doc["tracks"]) {
			t := raw.(fields)
			target := remap[str(t["target"])]
			if target == "" {
				continue
			}
			if action == "delete" {
				edits = append(edits, edit{Op: "track.remove", ID: str(t["id"])})
				continue
			}
			v := maps.Clone(t)
			delete(v, "id")
			v["target"] = target
			edits = append(edits, edit{Op: "track.add", ID: next(), Values: v})
		}
	}
	if len(edits) > 0 && w.apply(edits...) {
		w.selectShapes(selectNext...)
	}
}

func (w *Workspace) canParent(id, parent string) bool {
	if parent != "" && w.shape(parent)["type"] != "group" {
		return false
	}
	for p := parent; p != ""; p = w.parents[p] {
		if p == id {
			return false
		}
	}
	return true
}

func (w *Workspace) showParents(id string) {
	w.display("moParentRow", id != "" && len(w.selection) == 1)
	w.display("moUngroup", w.shape(id)["type"] == "group")
	if id == "" || len(w.selection) != 1 {
		return
	}
	sel := w.el("moParent").UI.ToSelect()
	sel.ClearOptions()
	sel.AddOption(w.messages().Label("editor.motion.root", "Root"), "")
	selected, count := 0, 1
	walkShapes(w.source["shapes"], "", func(s fields, _ string) {
		parent := str(s["id"])
		if s["type"] != "group" || !w.canParent(id, parent) {
			return
		}
		if w.parents[id] == parent {
			selected = count
		}
		sel.AddOption(parent, parent)
		count++
	})
	sel.PickOptionWithoutEvent(selected)
}

func (w *Workspace) commitObjectEdit(edits []edit) error {
	if w.inspector.editSource || w.canvasBusy() || w.timingBusy() {
		return fmt.Errorf("finish the active edit first")
	}
	d, c, err := w.prepare(edits)
	if err != nil {
		return err
	}
	w.install(d, c)
	return nil
}

// Reparent retains local coordinates, key values and links even when the
// destination animates. Ungroup bakes a static translation to retain placement.
func (w *Workspace) reparent(id, parent string) error {
	if w.shape(id) == nil || !w.canParent(id, parent) {
		return fmt.Errorf("choose a valid object and destination group")
	}
	if w.parents[id] == parent {
		return nil
	}
	if err := w.commitObjectEdit([]edit{{Op: "shape.move", ID: id, Parent: parent}}); err != nil {
		return err
	}
	w.scope = parent
	w.selectShapes(id)
	return nil
}

func (w *Workspace) ungroup() error {
	s, id := w.subject()
	if len(w.selection) != 1 || s["type"] != "group" {
		return fmt.Errorf("select a single group to ungroup")
	}
	for _, raw := range list(w.source["tracks"]) {
		if raw.(fields)["target"] == id {
			return fmt.Errorf("remove group tracks before ungrouping")
		}
	}
	for k, neutral := range map[string]string{"rotation": "0", "scale": "[1,1]", "opacity": "1", "clip": "", "order": "0"} {
		if s[k] != nil && fieldText(s[k]) != neutral {
			return &displayError{fmt.Errorf("reset group %s before ungrouping or move children individually", k), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.ResetGroupFieldBeforeUngroupingOrMoveChildrenIndividually", "reset group {field} before ungrouping or move children individually", localization.Args{"field": w.motionLabel(k)})
			}}
		}
	}
	x, err := canvasShiftNumber(s["x"], 0)
	if err != nil {
		return err
	}
	y, err := canvasShiftNumber(s["y"], 0)
	if err != nil {
		return err
	}
	delta := matrix.Vec2{matrix.Float(x.(float64)), matrix.Float(y.(float64))}
	parent := w.parents[id]
	var edits []edit
	var children []string
	for _, raw := range list(s["children"]) {
		child := raw.(fields)
		cid := str(child["id"])
		if delta != (matrix.Vec2{}) {
			changes, err := canvasTranslate(child, list(w.source["tracks"]), delta)
			if err != nil {
				return err
			}
			edits = append(edits, changes...)
		}
		edits = append(edits, edit{Op: "shape.move", ID: cid, Parent: parent, Before: id})
		children = append(children, cid)
	}
	if err := w.commitObjectEdit(append(edits, edit{Op: "shape.remove", ID: id})); err != nil {
		return err
	}
	w.scope = parent
	w.selectShapes(children...)
	return nil
}
