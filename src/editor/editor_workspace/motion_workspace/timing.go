package motion_workspace

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/localization"
)

type timingState struct {
	scrollFraction float64
	timingChart
	times                map[string]motiondoc.TrackTiming
	draft                *motiondoc.Composition
	drag                 *timingDrag
	showAll              bool
	collapsed            map[string]bool
	reveal               string
	lastPress            time.Time
	lastLane             string
	lastX                int
	kind, mark, previous string
	key                  int
	copied               fields
	options              []string
	scroll               int
	start, span, total   float64
}

func (w *Workspace) timingFuncs() map[string]func(*element) {
	return map[string]func(*element){
		"mtPress":   w.timingPress,
		"mtWheel":   w.timingWheel,
		"mtCommand": w.timingCommand,
		"mtEdit":    w.timingEdit,
	}
}

func (w *Workspace) initTiming() {
	property := w.el("mtProperty").UI.ToSelect()
	for _, name := range strings.Fields("position opacity x y rotation pivot scale scaleX scaleY width height radius fill stroke strokeWidth blur trimStart trimEnd follow size tracking number") {
		property.AddOption(w.motionLabel(name), name)
	}
	property.PickOptionWithoutEvent(0)
	ease := w.el("mtEase").UI.ToSelect()
	ease.AddOption(w.messages().Label("editor.anim.linear", "Linear"), "linear")
	for _, family := range strings.Fields("Sine Quad Cubic Quart Quint Expo Circ Back Elastic Bounce") {
		for _, dir := range []string{"out", "in", "inOut"} {
			ease.AddOption(w.easingLabel(dir, family), dir+family)
		}
	}
}

func (w *Workspace) timingBusy() bool { return w.timing.drag != nil }
func (w *Workspace) closeTiming() {
	if f := w.timing.face; f != nil {
		f.Close()
	}
	w.timing = timingState{}
}
func (w *Workspace) timingItem() (string, fields) {
	t := &w.timing
	if w.track != "" {
		return "track", mtFind(w.source, "track", w.track)
	}
	return t.kind, mtFind(w.source, t.kind, t.mark)
}

func (w *Workspace) timingAt(kind string, f fields) float64 {
	id := str(f["id"])
	switch kind {
	case "track":
		return w.timing.times[id].Start
	case "moment":
		return w.comp.Moments[id]
	case "event":
		for _, e := range w.comp.Events {
			if e.ID == id {
				return e.Time
			}
		}
	}
	return 0
}

func mtSeconds(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func (w *Workspace) syncTiming() error {
	t := &w.timing
	if t.drag != nil || w.comp == nil || w.original != nil && w.proposal == nil {
		return fmt.Errorf("timeline not available during a live edit")
	}
	if t.draft != w.comp {
		times, err := motiondoc.Document(w.source).TrackTimings(w.comp.Parameters)
		if err != nil {
			return err
		}
		if t.draft == nil || t.start == 0 && t.span == t.total {
			t.span = 0
		}
		t.total = max(.001, w.duration())
		t.draft, t.times = w.comp, times
		t.dirty = true
		t.thumbs = nil
	}
	if t.span <= 0 || t.start+t.span > w.duration() {
		t.start = 0
		t.span = max(.001, w.duration())
	}
	return nil
}

func (w *Workspace) refreshTiming() {
	t := &w.timing
	if t.drag != nil || w.comp == nil || w.original != nil && w.proposal == nil {
		return
	}
	t.dirty = true
	if err := w.syncTiming(); err != nil {
		w.message(w.errorText(err))
		return
	}
	if w.track != "" {
		t.kind, t.mark = "", ""
	}
	if w.track != t.previous {
		t.previous, t.key = w.track, 0
	}
	kind, f := w.timingItem()
	track := kind == "track" && f != nil
	var keys []any
	var key fields
	if track {
		keys = mtKeys(f)
		t.key = min(max(t.key, 0), len(keys)-1)
		key = keys[t.key].(fields)
	}
	multi := len(w.selection) > 1
	spread := multi || track && w.shape(str(f["target"]))["type"] == "text"
	w.label("mtView", map[bool]string{true: w.messages().Label("editor.motion.allTracks", "All tracks"), false: w.messages().Label("editor.motion.selection", "Selection")}[t.showAll])
	for _, id := range strings.Fields("mtDuration mtUnit mtAt mtValue mtEase mtInsert mtPrev mtNext mtDrop mtCopy") {
		w.el(id).UI.SetDisabled(!track)
	}
	w.el("mtLink").UI.SetDisabled(f == nil || kind == "moment" || mtBoundStart(f))
	pair := list(key["value"])
	w.display("mtUnlink", keyBound(key["value"]) || keyBound(key["time"]))
	w.display("mtValue", len(pair) != 2)
	w.display("mtValueLabel", len(pair) != 2)
	for _, id := range []string{"mtX", "mtY", "mtXLabel", "mtYLabel"} {
		w.display(id, len(pair) == 2)
	}
	for _, id := range strings.Fields("mtDelete mtName mtStart") {
		w.el(id).UI.SetDisabled(f == nil)
	}
	for _, id := range []string{"mtSpread", "mtSpreadHandle"} {
		w.el(id).UI.SetDisabled(!spread)
	}
	w.el("mtAdd").UI.SetDisabled(len(w.selection) == 0)
	w.el("mtPaste").UI.SetDisabled(len(w.selection) == 0 || t.copied == nil)
	links := []string{"Free"}
	link := "Free"
	for _, raw := range list(w.source["moments"]) {
		id := str(raw.(fields)["id"])
		keys := []string{"at"}
		if track {
			keys = []string{"startAt", "endAt"}
		}
		for _, k := range keys {
			option := k + "/" + id
			links = append(links, option)
			if f[k] == id {
				link = option
			}
		}
	}
	sel := w.el("mtLink").UI.ToSelect()
	if !slices.Equal(t.options, links) {
		t.options = links
		sel.ClearOptions()
		for _, v := range links {
			key, id, _ := strings.Cut(v, "/")
			label := map[string]string{"Free": w.messages().Label("editor.timeline.free", "Free"), "startAt": w.messages().Label("editor.motion.start", "Start") + " · ", "endAt": w.messages().Label("editor.timeline.end", "End") + " · ", "at": w.messages().Label("editor.timeline.at", "At") + " · "}[key]
			sel.AddOption(label+id, v)
		}
	}
	sel.PickOptionByLabelWithoutEvent(link)
	w.label("mtKey", w.messages().Label("editor.anim.key", "Key"))
	w.label("mtStartLabel", map[bool]string{true: w.messages().Label("editor.motion.start", "Start"), false: w.messages().Label("editor.motion.time", "Time")}[track])
	for _, id := range []string{"mtName", "mtStart", "mtValue", "mtAt", "mtDuration", "mtSpread"} {
		w.setInput(id, "")
	}
	w.el("mtEase").UI.ToSelect().PickOptionWithoutEvent(-1)
	w.el("mtUnit").UI.ToSelect().PickOptionWithoutEvent(0)
	if multi {
		w.setInput("mtSpread", mtSeconds(w.selectionSpread()))
	}
	if f == nil {
		w.label("mtLabel", w.messages().Label("editor.motion.selectATrackOrAddAMoment", "Select a track or add a moment"))
		return
	}
	id := str(f["id"])
	w.label("mtLabel", w.motionLabel(kind)+"   /   "+id)
	w.setInput("mtName", str(f["name"]))
	w.setInput("mtStart", mtSeconds(w.timingAt(kind, f)))
	if !track {
		return
	}
	span := t.times[id]
	if len(span.Keys) == 0 {
		return
	}
	w.label("mtKey", fmt.Sprintf("%d / %d", t.key+1, len(keys)))
	if len(pair) == 2 {
		for i, id := range []string{"mtX", "mtY"} {
			w.setInput(id, mtValue(pair[i]))
			w.el(id).UI.SetDisabled(keyBound(pair[i]))
		}
	} else {
		w.setInput("mtValue", mtValue(key["value"]))
		w.el("mtValue").UI.SetDisabled(keyBound(key["value"]))
	}
	w.setInput("mtAt", mtSeconds(span.Keys[t.key]))
	w.setInput("mtDuration", mtSeconds(span.Duration))
	if !multi {
		w.setInput("mtSpread", mtSeconds(span.Spread))
	}
	if f["unit"] != nil {
		w.el("mtUnit").UI.ToSelect().PickOptionByLabelWithoutEvent(mtUnitOption(f))
	}
	ease := str(key["ease"])
	if ease == "" {
		ease = str(f["ease"])
	}
	if ease == "" {
		ease = "linear"
	}
	w.el("mtEase").UI.ToSelect().PickOptionByLabelWithoutEvent(ease)
	w.el("mtAt").UI.SetDisabled(t.key == 0 || keyBound(key["time"]))
	w.el("mtDuration").UI.SetDisabled(len(keys) < 2)
	w.el("mtDrop").UI.SetDisabled(t.key == 0 || keyBound(key["value"]) || keyBound(key["time"]))
	w.el("mtEase").UI.SetDisabled(t.key == len(keys)-1)
}

func (w *Workspace) selectionSpread() float64 {
	starts := map[string]float64{}
	for _, raw := range list(w.source["tracks"]) {
		tr := raw.(fields)
		target := str(tr["target"])
		at := w.timing.times[str(tr["id"])].Start
		if n, ok := starts[target]; !ok || at < n {
			starts[target] = at
		}
	}
	lo, hi := math.Inf(1), 0.0
	for _, id := range w.selection {
		lo = min(lo, starts[id])
		hi = max(hi, starts[id])
	}
	return max(0, hi-lo)
}

func mtUnitOption(tr fields) string {
	unit := str(tr["unit"])
	if tr["reverse"] == true {
		unit += "-reverse"
	}
	return unit
}

func (w *Workspace) spreadEdits(n float64) ([]edit, error) {
	if len(w.selection) > 1 {
		return mtDistribute(list(w.source["tracks"]), w.selection, w.timing.times, w.comp.Moments, n)
	}
	tr := mtFind(w.source, "track", w.track)
	if tr == nil {
		return nil, fmt.Errorf("select a text track or several animated objects")
	}
	unit := mtUnitOption(tr)
	if unit == "" {
		unit = "glyph"
	}
	e, err := mtUnit(tr, w.shape(str(tr["target"])), unit, n)
	return []edit{e}, err
}

func (w *Workspace) timingEdit(e *element) {
	defer w.refresh()
	if w.proposal != nil || w.comp != w.timing.draft || w.timingBusy() {
		return
	}
	id := e.Attribute("id")
	t := &w.timing
	kind, f := w.timingItem()
	if id == "mtSpread" {
		n, err := mtNumber(e.UI.ToInput().Text())
		if err != nil {
			w.message(w.errorText(err))
			return
		}
		edits, err := w.spreadEdits(n)
		if err != nil {
			w.message(w.errorText(err))
			return
		}
		w.apply(edits...)
		return
	}
	if f == nil {
		return
	}
	span := t.times[w.track]
	var op edit
	var err error
	switch id {
	case "mtName":
		name := strings.TrimSpace(e.UI.ToInput().Text())
		if name == "" {
			op = mtUpdate(kind, f, nil, "name")
		} else {
			op = mtUpdate(kind, f, fields{"name": name})
		}
	case "mtLink":
		if mtBoundStart(f) {
			w.message(w.messages().Label("editor.motion.startIsParameterDriven", "Start is parameter driven"))
			return
		}
		op = mtLink(kind, f, e.UI.ToSelect().Value(), w.timingAt(kind, f))
	case "mtUnit":
		op, err = mtUnit(f, w.shape(str(f["target"])), e.UI.ToSelect().Value(), span.Spread)
	case "mtEase":
		op = mtKeyEdit(f, t.key, "ease", e.UI.ToSelect().Value())
	case "mtValue", "mtX", "mtY":
		old := mtKeys(f)[t.key].(fields)["value"]
		var v any
		v, err = mtParse(e.UI.ToInput().Text())
		if err == nil {
			if id != "mtValue" {
				pair := slices.Clone(list(old))
				if len(pair) != 2 {
					return
				}
				idx := 0
				if id == "mtY" {
					idx = 1
				}
				old, pair[idx] = pair[idx], v
				v = pair
			}
			if keyBound(old) {
				w.message(w.messages().Label("editor.motion.editInputsOrUnlinkThisKeyFirst", "Edit Inputs or Unlink this key first"))
				return
			}
			op = mtKeyEdit(f, t.key, "value", v)
		}
	default:
		n, parseErr := mtNumber(e.UI.ToInput().Text())
		if parseErr != nil {
			w.message(w.errorText(parseErr))
			return
		}
		switch id {
		case "mtDuration":
			op, err = mtStretch(f, span, n)
		case "mtStart":
			op, err = mtMove(kind, f, n, span.Spread+span.Duration, w.comp.Moments)
		case "mtAt":
			if t.key == 0 || keyBound(mtKeys(f)[t.key].(fields)["time"]) {
				return
			}
			op = mtKeyEdit(f, t.key, "time", n)
		}
	}
	if err != nil {
		w.message(w.errorText(err))
		return
	}
	if w.apply(op) && (id == "mtX" || id == "mtY" || id == "mtValue") {
		w.seek(span.Start + span.Keys[t.key])
	}
}

func (w *Workspace) timingCommand(e *element) {
	defer w.refresh()
	if w.proposal != nil || w.comp != w.timing.draft || w.timingBusy() {
		return
	}
	id := e.Attribute("id")
	t := &w.timing
	kind, f := w.timingItem()
	switch id {
	case "mtView":
		t.showAll = !t.showAll
		t.scroll = 0
	case "mtMinus", "mtPlus", "mtFit":
		w.zoomTiming(map[string]float64{"mtPlus": .5, "mtMinus": 2}[id], w.time)
	case "mtMoment", "mtEvent":
		typ := map[string]string{"mtMoment": "moment", "mtEvent": "event"}[id]
		name := strings.TrimSpace(w.el("mtNewName").UI.ToInput().Text())
		if name == "" {
			name = w.unique(typ)
		}
		v := fields{"time": w.time}
		if typ == "event" && kind == "moment" && f != nil {
			v = fields{"at": f["id"]}
		}
		if w.apply(edit{Op: typ + ".add", ID: name, Values: v}) {
			t.kind, t.mark, w.track = typ, name, ""
			w.setInput("mtNewName", "")
		}
	case "mtDelete":
		if f != nil && w.apply(edit{Op: kind + ".remove", ID: str(f["id"])}) {
			w.track, t.kind, t.mark = "", "", ""
		}
	case "mtAdd", "mtPaste":
		var edits []edit
		prop := w.el("mtProperty").UI.ToSelect().Value()
		for i, target := range w.selection {
			shape := w.shape(target)
			if shape == nil {
				return
			}
			var tr fields
			if id == "mtPaste" {
				if t.copied == nil {
					return
				}
				tr = maps.Clone(t.copied)
				tr["target"] = target
				delete(tr, "id")
			} else {
				tr = mtNewTrack(shape, prop, w.time)
			}
			if err := channelSourceError(shape, str(tr["property"])); err != nil {
				w.message(w.errorText(err))
				return
			}
			edits = append(edits, edit{Op: "track.add", ID: w.unique(fmt.Sprintf("track%d_", i+1)), Values: tr})
		}
		if len(edits) > 0 && w.apply(edits...) {
			w.track = edits[0].ID
			w.revealTrack()
		}
	case "mtCopy":
		if kind == "track" && f != nil {
			t.copied = f
			w.message(w.messages().Label("editor.motion.motionCopiedWithItsTimingKeysAnd", "Motion copied with its timing, keys and bindings"))
		}
	default:
		if kind != "track" || f == nil {
			return
		}
		span := t.times[w.track]
		keys := mtKeys(f)
		switch id {
		case "mtPrev", "mtNext":
			delta := map[string]int{"mtPrev": -1, "mtNext": 1}[id]
			t.key = (t.key + delta + len(keys)) % len(keys)
			w.seek(span.Start + span.Keys[t.key])
		case "mtInsert":
			if err := w.keyTrackAt(w.track, nil); err != nil {
				w.message(w.errorText(err))
			}
		case "mtUnlink":
			if err := w.unlinkKey(w.track, t.key); err != nil {
				w.message(w.errorText(err))
			}
		case "mtDrop":
			k := keys[t.key].(fields)
			if t.key > 0 && !keyBound(k["value"]) && !keyBound(k["time"]) && w.apply(mtReplaceKeys(f, slices.Delete(keys, t.key, t.key+1))) {
				t.key--
			}
		}
	}
}

func (w *Workspace) easingLabel(direction, family string) string {
	switch family {
	case "Sine":
		family = w.messages().Label("editor.animUI.sine", "Sine")
	case "Quad":
		family = w.messages().Label("editor.animUI.quad", "Quadratic")
	case "Cubic":
		family = w.messages().Label("editor.animUI.cubic", "Cubic")
	case "Quart":
		family = w.messages().Label("editor.animUI.quart", "Quartic")
	case "Quint":
		family = w.messages().Label("editor.animUI.quint", "Quintic")
	case "Expo":
		family = w.messages().Label("editor.animUI.expo", "Exponential")
	case "Circ":
		family = w.messages().Label("editor.animUI.circ", "Circular")
	case "Back":
		family = w.messages().Label("editor.animUI.back", "Back")
	case "Elastic":
		family = w.messages().Label("editor.animUI.elastic", "Elastic")
	case "Bounce":
		family = w.messages().Label("editor.animUI.bounce", "Bounce")
	}
	switch direction {
	case "in":
		return w.messages().FormatLabel("editor.animUI.easeIn", "In · {curve}", localization.Args{"curve": family})
	case "out":
		return w.messages().FormatLabel("editor.animUI.easeOut", "Out · {curve}", localization.Args{"curve": family})
	case "inOut":
		return w.messages().FormatLabel("editor.animUI.easeInOut", "In/out · {curve}", localization.Args{"curve": family})
	}
	return family
}
