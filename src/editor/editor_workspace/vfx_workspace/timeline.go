package vfx_workspace

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func (w *Workspace) timelineFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"resizeTracks": func(*document.Element) {
			active := !w.element("vfxTracks").HasClass("expanded")
			for _, id := range []string{"vfxTracks", "vfxSide"} {
				w.highlight(w.element(id), "vfxPanel", "expanded", active)
			}
			w.highlight(w.element("vfxView"), "preview", "expanded", active)
			w.Doc.ApplyStyles()
		},
		"startShift": func(e *document.Element) {
			if pt, ok := e.UI.CursorPositionInBox(); ok {
				w.shift = e
				w.shiftX = pt.X()
			}
		},
		"endShift":    w.endShift,
		"effectField": w.effectField,
		"addLayer": func(*document.Element) {
			recipe := w.element("vfxRecipe").UI.ToSelect().Value()
			name := uniqueLayer(w.model.Effect(), strings.TrimPrefix(recipe, "builtin/"))
			i := w.model.Plan().Layers()
			w.revealSelection = w.finish(w.model.AddRecipe(recipe, name), i)
		},
		"deleteLayer": func(*document.Element) {
			w.edit(func(e *vfx.Effect) { e.Layers = slices.Delete(e.Layers, w.selected, w.selected+1) })
		},
		"duplicateLayer": func(*document.Element) {
			i := w.selected
			name := uniqueLayer(w.model.Effect(), w.model.Plan().LayerName(i)+" copy")
			w.revealSelection = w.finish(w.model.Duplicate(i, name), i+1)
		},
		"moveUp":       func(*document.Element) { w.moveLayer(-1) },
		"moveDown":     func(*document.Element) { w.moveLayer(1) },
		"pickLayer":    w.trackAction,
		"muteLayer":    w.trackAction,
		"soloLayer":    w.trackAction,
		"seekLayer":    w.trackAction,
		"moveMarker":   w.markerAction,
		"deleteMarker": w.markerAction,
		"jumpMarker":   w.markerAction,
		"placeMarker":  w.markerAction,
		"addMarker":    func(*document.Element) { w.addMarker() },
		"markerEnter":  func(*document.Element) { w.addMarker() },
	}
}

func (w *Workspace) effectField(e *document.Element) {
	text := strings.TrimSpace(e.UI.ToInput().Text())
	switch id := e.Attribute("id"); id {
	case "effectName":
		w.edit(func(f *vfx.Effect) { f.Name = text })
	case "vfxSeed":
		seed, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			w.message(w.Host.Messages.Label("editor.vfx.useAnUnsignedIntegerSeed", "Use an unsigned integer seed"))
			w.refreshPending = true
			return
		}
		w.edit(func(f *vfx.Effect) { f.Seed = seed })
	default:
		axis := strings.Index("XYZ", strings.TrimPrefix(id, "wind"))
		n, err := inspectorNumber(text)
		if err != nil || axis < 0 {
			w.message(w.Host.Messages.Label("editor.vfx.enterAFiniteWindSpeed", "Enter a finite wind speed"))
			w.refreshPending = true
			return
		}
		w.edit(func(f *vfx.Effect) { f.Wind[axis] = n })
	}
}

func uniqueLayer(f *vfx.Effect, base string) string {
	name := base
	for i := 2; ; i++ {
		if _, found := f.Layer(name); !found {
			return name
		}
		name = fmt.Sprintf("%s %d", base, i)
	}
}

func (w *Workspace) moveLayer(delta int) {
	i, j := w.selected, w.selected+delta
	if j < 0 || j >= w.model.Plan().Layers() {
		return
	}
	w.revealSelection = w.finish(w.model.Edit(func(f *vfx.Effect) {
		f.Layers[i], f.Layers[j] = f.Layers[j], f.Layers[i]
	}), j)
}

func (w *Workspace) updatePlayhead() {
	t := matrix.Float(w.player.seconds() / w.player.duration)
	w.element("scrub").UI.ToSlider().SetValueWithoutEvent(float32(t))
	width := w.element("guideBox").UI.Layout().PixelSize().Width()
	w.element("playhead").UIPanel.SetPaintTranslation(matrix.Vec2{t * width, 0})
	if rail := w.shift; rail != nil && rail.UI.IsDown() {
		if delta, ok := w.shiftDelta(rail); ok {
			for _, child := range rail.Children {
				child.UIPanel.SetPaintTranslation(matrix.Vec2{delta * width, 0})
			}
		}
	}
}

func (w *Workspace) shiftDelta(rail *document.Element) (matrix.Float, bool) {
	pt, ok := rail.UI.CursorPositionInBox()
	i := w.element("trackList").IndexOfChild(rail.Parent.Value()) - 1
	if !ok || i < 0 || i >= w.model.Plan().Layers() {
		return 0, false
	}
	minDelta := -w.model.Effect().Layers[i].Emission.Delay / matrix.Float(w.player.duration)
	return max(minDelta, pt.X()-w.shiftX), true
}

func (w *Workspace) endShift(rail *document.Element) {
	if rail != w.shift {
		return
	}
	w.shift = nil
	for _, child := range rail.Children {
		child.UIPanel.SetPaintTranslation(matrix.Vec2{})
	}
	delta, ok := w.shiftDelta(rail)
	if !ok || matrix.Abs(delta)*rail.UI.Layout().PixelSize().Width() < 4 {
		return
	}
	i := w.element("trackList").IndexOfChild(rail.Parent.Value()) - 1
	w.finish(w.model.Edit(func(f *vfx.Effect) {
		em := &f.Layers[i].Emission
		em.Delay = max(0, em.Delay+delta*matrix.Float(w.player.duration))
	}), i)
}

func (w *Workspace) trackAction(e *document.Element) {
	w.endComparison()
	i := w.element("trackList").IndexOfChild(e.Parent.Value()) - 1
	if i < 0 || i >= w.model.Plan().Layers() {
		return
	}
	switch e.Attribute("onclick") {
	case "muteLayer":
		w.player.toggleMute(i)
	case "soloLayer":
		w.player.toggleSolo(i)
	default:
		w.selected = i
		if e.HasClass("rail") {
			if point, ok := e.UI.CursorPositionInBox(); ok {
				w.player.seek(float64(point[0]) * w.player.duration)
			}
		}
	}
	w.refreshPending = true
}

func (w *Workspace) addMarker() {
	field := w.element("newMarker").UI.ToInput()
	name := strings.TrimSpace(field.Text())
	if name == "" {
		w.message(w.Host.Messages.Label("editor.vfx.enterAMarkerName", "Enter a marker name"))
		return
	}
	if _, ok := w.model.Effect().Markers[name]; ok {
		w.message(w.Host.Messages.Label("editor.vfx.thatMarkerAlreadyExists", "That marker already exists"))
		return
	}
	if w.edit(func(f *vfx.Effect) { f.Markers[name] = matrix.Float(w.player.seconds()) }) {
		field.SetTextWithoutEvent("")
	}
}

func (w *Workspace) markerAction(e *document.Element) {
	name := e.Parent.Value().Attribute("data-name")
	at, ok := w.model.Effect().Markers[name]
	if !ok {
		return
	}
	switch e.Attribute("onclick") {
	case "jumpMarker":
		w.player.seek(float64(at))
	case "deleteMarker":
		w.edit(func(f *vfx.Effect) { delete(f.Markers, name) })
	case "placeMarker":
		w.edit(func(f *vfx.Effect) { f.Markers[name] = matrix.Float(w.player.seconds()) })
	default:
		next, err := inspectorNumber(e.UI.ToInput().Text())
		if err != nil {
			w.message(w.Host.Messages.Label("editor.vfx.enterTheMarkerTimeInSeconds", "Enter the marker time in seconds"))
			w.refreshPending = true
			return
		}
		w.edit(func(f *vfx.Effect) { f.Markers[name] = next })
	}
}

// Resize only at the tail. Retain the scroll position and all unaffected
// controls when a timeline edit changes a single layer.
func (w *Workspace) rows(list *document.Element, n int) []*document.Element {
	for len(list.Children) > n+1 {
		w.tooltips.Hide()
		w.Doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	for len(list.Children) < n+1 {
		row := w.Doc.DuplicateElementWithoutApplyStyles(list.Children[0])
		if row.Attribute("title") != "" {
			w.tooltips.BindRow(row)
		}
	}
	return list.Children[1:]
}

func (w *Workspace) refreshTimeline() {
	w.refreshSource()
	w.refreshProduction()
	f := w.model.Effect()
	names := make(map[string]bool)
	for i := range f.Layers {
		for _, event := range f.Layers[i].Events {
			if event.On == "trigger" {
				names[event.Name] = true
			}
		}
	}
	w.element("previewTriggerRow").UI.SetVisibility(len(names) != 0)
	triggers := slices.Sorted(maps.Keys(names))
	trigger := w.element("previewTrigger").UI.ToSelect()
	if !slices.Equal(triggers, w.triggers) {
		w.triggers = triggers
		trigger.ClearOptions()
		trigger.AddOption(w.Host.Messages.Label("editor.vfx.noTrigger", "No trigger"), "")
		for _, name := range triggers {
			trigger.AddOption(name, name)
		}
	}
	if len(triggers) > 0 {
		trigger.PickOptionWithoutEvent(1 + slices.Index(triggers, w.player.trigger))
	}
	w.element("effectName").UI.ToInput().SetTextWithoutEvent(f.Name)
	w.element("vfxSeed").UI.ToInput().SetTextWithoutEvent(strconv.FormatUint(f.Seed, 10))
	for i, axis := range "XYZ" {
		w.element("wind" + string(axis)).UI.ToInput().SetTextWithoutEvent(fmt.Sprint(f.Wind[i]))
	}
	sel := w.element("vfxRecipe").UI.ToSelect()
	if recipes := w.model.Recipes(); !slices.Equal(recipes, w.recipes) {
		prev := sel.Value()
		w.recipes = recipes
		sel.ClearOptions()
		for _, recipe := range recipes {
			sel.AddOption(w.recipeLabel(recipe), recipe)
		}
		sel.PickOptionWithoutEvent(max(0, slices.Index(recipes, prev)))
	}
	w.element("deleteLayer").UI.SetDisabled(len(f.Layers) == 1)
	markers := slices.Sorted(maps.Keys(f.Markers))
	for i, line := range w.rows(w.element("guides"), len(markers)) {
		w.Doc.SetElementStylePropertyWithoutApply(line, "left", fmt.Sprintf("%.4f%%", float64(f.Markers[markers[i]])*100/w.player.duration))
	}
	for i, row := range w.rows(w.element("markers"), len(markers)) {
		name := markers[i]
		row.SetAttribute("data-name", name)
		row.Children[0].InnerLabel().SetText(name)
		row.Children[1].UI.ToInput().SetTextWithoutEvent(fmt.Sprint(f.Markers[name]))
	}
	for i, row := range w.rows(w.element("trackList"), len(f.Layers)) {
		l := &f.Layers[i]
		w.highlight(row, "vfxTrack", "selected", i == w.selected)
		row.UI.SetVisibility(inFolder(l.Group, w.production.filter))
		label := l.Name
		if l.Group != "" {
			label = strings.TrimPrefix(l.Name, l.Group+"/") + "  · " + l.Group
		}
		if l.Locked {
			label = w.Host.Messages.FormatLabel("editor.vfx.status.locked", "[L] {layer}", localization.Args{"layer": label})
		}
		row.Children[0].InnerLabel().SetText(label)
		row.Children[0].SetAttribute("title", label)
		w.highlight(row.Children[1], "toggle", "active", w.player.muted(i))
		w.highlight(row.Children[2], "toggle", "active", w.player.soloed(i))
		w.placeClip(row.Children[3], l, f.Markers)
	}
	w.Doc.ApplyStyles()
	w.Doc.SetupInputTabIndexs()
}

func (w *Workspace) highlight(e *document.Element, base, extra string, active bool) {
	if active {
		w.Doc.SetElementClassesWithoutApply(e, base, extra)
	} else {
		w.Doc.SetElementClassesWithoutApply(e, base)
	}
}

// The bar spans the interval from first emission through the last possible
// survivor. Bright ticks mark scheduled bursts in the first authored cycle.
func clipSpan(l *vfx.Layer, markers map[string]matrix.Float, duration matrix.Float) (start, end matrix.Float) {
	if len(l.Events) != 0 {
		return 0, duration // Events are independent of the scheduled emission window.
	}
	em := &l.Emission
	begin := markers[em.At] + em.Delay
	start, end = begin, begin
	if l.Rate > 0 || l.RatePerUnit > 0 {
		if em.Duration == 0 || em.Loop {
			end = duration
		} else {
			end = begin + em.Duration + l.Lifetime[1]
		}
	} else {
		start = duration
	}
	for _, b := range em.Bursts {
		t := begin + markers[b.At] + b.Time
		start = min(start, t)
		end = max(end, t+l.Lifetime[1])
	}
	if em.Loop && begin+em.Duration < duration {
		// A shorter loop repeats while other layers are still active.
		end = duration
	}
	return min(start, duration), min(end, duration)
}

func (w *Workspace) placeClip(rail *document.Element, l *vfx.Layer, markers map[string]matrix.Float) {
	duration := matrix.Float(w.player.duration)
	start, end := clipSpan(l, markers, duration)
	pct := func(n matrix.Float) string { return fmt.Sprintf("%.4f%%", n*100/duration) }
	set := w.Doc.SetElementStylePropertyWithoutApply
	clip := rail.Children[0]
	set(clip, "left", pct(start))
	set(clip, "width", pct(end-start))
	w.highlight(clip, "clip", "additive", l.Appearance.Blend == "additive")
	// Bound the number of UI elements even for a 4,096-burst layer.
	em := &l.Emission
	n := min(32, len(em.Bursts))
	for len(rail.Children) > max(2, n+1) {
		w.Doc.RemoveElementWithoutApplyStyles(rail.Children[len(rail.Children)-1])
	}
	for len(rail.Children) < n+1 {
		w.Doc.DuplicateElementWithoutApplyStyles(rail.Children[1])
	}
	for i, tick := range rail.Children[1:] {
		if i >= n {
			set(tick, "display", "none")
			continue
		}
		b := em.Bursts[i]
		t := markers[em.At] + em.Delay + markers[b.At] + b.Time
		set(tick, "display", "block")
		set(tick, "left", pct(t))
	}
}
