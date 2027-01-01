package ui_workspace

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/localization"
)

func (w *UIWorkspace) initMotion() {
	w.element("dsKeys").UI.ToTextArea().SetReadOnly(true)
	slider := w.element("dsSeek").UI.ToSlider()
	slider.Base().AddEvent(ui.EventTypeChange, func() {
		if !w.playing {
			w.motionSeek(float64(slider.Value()))
		}
	})
	for i, id := range []string{"Beginning", "Middle", "Finish"} {
		w.designClick(id, func() { w.motionSeek(float64(i) / 2) })
	}
	for id, prop := range map[string]string{"Fade": "opacity", "Move": "transform", "Tint": "color"} {
		w.designClick(id, func() {
			if duration, ok := w.motionDuration(); ok {
				w.setDesign("transition", fmt.Sprintf("%s %dms %s", prop, duration, w.input("dsEase")))
			}
		})
	}
	w.element("dsTimeline").UI.AddEvent(ui.EventTypeChange, w.motionKeys)
	w.designClick("PrevKey", func() { w.stepKey(-1) })
	w.designClick("NextKey", func() { w.stepKey(1) })
	w.designClick("Record", func() { w.motionRecord(false) })
	w.designClick("DropKey", func() { w.motionRecord(true) })
	w.designClick("Bind", func() { w.motionBind("") })
	for _, effect := range []string{"Reveal", "Rise", "Pop"} {
		w.designClick(effect, func() { w.motionBind(effect) })
	}
}

func (w *UIWorkspace) motionDuration() (int, bool) {
	d, err := strconv.Atoi(w.input("dsDuration"))
	if err != nil || d < 1 || d > 60000 {
		w.status(w.Host.Messages.Label("editor.studio.useADurationOf1To", "Use a duration of 1 to 60000 milliseconds."))
		return 0, false
	}
	return d, true
}

func (w *UIWorkspace) motionSeek(progress float64) {
	ms, ok := w.motionDuration()
	if !ok {
		return
	}
	seconds := float64(ms) * progress / 1000
	w.setInput("seconds", strconv.FormatFloat(seconds, 'f', 4, 64))
	w.setInput("dsOffset", fmt.Sprintf("%.0f%%", progress*100))
	w.label("dsClock", fmt.Sprintf("%.0f ms   /   %d ms", seconds*1000, ms))
	w.element("dsSeek").UI.ToSlider().SetValueWithoutEvent(float32(progress))
	w.design.seekDelay = .15
}

func (w *UIWorkspace) motionRecord(erase bool) {
	e := authoring.StudioEdit{Op: "rule", Timeline: w.input("dsTimeline"), Selector: w.input("dsOffset"), Name: w.input("dsTrack"), Value: w.input("dsKeyValue")}
	if erase {
		e.Op = "erase"
	}
	w.edit([]authoring.StudioEdit{e})
}

func motionPreset(name, effect string) []authoring.StudioEdit {
	var edits []authoring.StudioEdit
	key := func(offset, property, value string) {
		edits = append(edits, authoring.StudioEdit{Op: "rule", Timeline: name, Selector: offset, Name: property, Value: value})
	}
	key("0%", "opacity", "0")
	key("100%", "opacity", "1")
	switch effect {
	case "Rise":
		key("0%", "transform", "translateY(20px)")
		key("100%", "transform", "translateY(0px)")
	case "Pop":
		key("0%", "transform", "scale(0.86)")
		key("70%", "transform", "scale(1.04)")
		key("100%", "transform", "scale(1)")
	}
	return edits
}

func (w *UIWorkspace) motionBind(effect string) {
	ms, ok := w.motionDuration()
	if !ok {
		return
	}
	name := w.input("dsTimeline")
	found := false
	for _, r := range w.design.rules {
		if r.Timeline != "" && r.Timeline == name {
			found = true
			break
		}
	}
	var edits []authoring.StudioEdit
	if effect != "" {
		if found {
			w.status(w.Host.Messages.Label("editor.studio.chooseANewTimelineNameTo", "Choose a new timeline name to keep existing keyframes."))
			return
		}
		edits = motionPreset(name, effect)
	} else if !found {
		w.status(w.Host.Messages.Label("editor.studio.setKeyframesForThisTimelineBefore", "Set keyframes for this timeline before binding."))
		return
	}
	value := fmt.Sprintf("%s %dms %s both", name, ms, w.input("dsEase"))
	bind := w.styleEdits(w.selected, "animation", value)
	if len(bind) == 0 {
		w.status(w.Host.Messages.Label("editor.studio.selectALayerToAnimate", "Select a layer to animate."))
		return
	}
	w.edit(append(edits, bind...))
}

type motionKey struct {
	offset                    float64
	selector, property, value string
}

func timelineKeys(rules []authoring.DesignRule, name string) []motionKey {
	var keys []motionKey
	if name == "" {
		return nil
	}
	for _, r := range rules {
		if r.Timeline != name {
			continue
		}
		var offset float64
		switch r.Selector {
		case "from":
		case "to":
			offset = 100
		default:
			s, ok := strings.CutSuffix(r.Selector, "%")
			v, err := strconv.ParseFloat(s, 64)
			if !ok || err != nil || !(v >= 0 && v <= 100) {
				continue
			}
			offset = v
		}
		for _, p := range r.Declarations {
			keys = append(keys, motionKey{offset, r.Selector, p.Name, syntax.Text(p.Value)})
		}
	}
	slices.SortStableFunc(keys, func(a, b motionKey) int { return cmp.Compare(a.offset, b.offset) })
	return keys
}

func (w *UIWorkspace) selectKey(k motionKey) {
	if w.playing {
		return
	}
	w.motionSeek(k.offset / 100)
	// Keep the original selector (including from, to and fractional
	// percentages) when writing back to the authored key.
	w.setInput("dsOffset", k.selector)
	w.setInput("dsTrack", k.property)
	w.setInput("dsKeyValue", k.value)
	w.status(fmt.Sprintf("%s    %s    %s", k.selector, k.property, k.value))
}

func (w *UIWorkspace) stepKey(delta int) {
	keys := w.design.keys
	if len(keys) == 0 {
		w.status(w.Host.Messages.Label("editor.studio.noEditableKeysOnThisTimeline", "No editable keys on this timeline."))
		return
	}
	i := slices.IndexFunc(keys, func(k motionKey) bool {
		return k.selector == w.input("dsOffset") && k.property == w.input("dsTrack")
	})
	if i < 0 && delta < 0 {
		i = 0
	}
	w.selectKey(keys[(i+delta+len(keys))%len(keys)])
}

// Update the marker controls outside the event dispatch that changed the
// timeline. Keys sharing an offset share a marker. Prev/Next reaches all.
func (w *UIWorkspace) rebuildMarkers() {
	d := &w.design
	d.markersDirty = false
	rail := w.element("dsMarkers")
	w.tooltips.Hide()
	for len(rail.Children) > 0 {
		w.Doc.RemoveElementWithoutApplyStyles(rail.Children[len(rail.Children)-1])
	}
	for i := 0; i < len(d.keys) && len(rail.Children) < 128; {
		j := i + 1
		for j < len(d.keys) && d.keys[j].offset == d.keys[i].offset {
			j++
		}
		group := d.keys[i:j]
		button := w.Doc.DuplicateElementToParentWithoutApplyStyles(w.element("dsMarkTemplate"), rail)
		help := w.Host.Messages.FormatLabel("editor.studio.reportSeek", "Seek to {time} and load {property} = {value} for editing.", localization.Args{"time": group[0].selector, "property": group[0].property, "value": group[0].value})
		if len(group) > 1 {
			help = w.Host.Messages.FormatLabel("editor.studio.reportSeekMany", "Seek to {time}. Load the current property if keyed here, otherwise load {property}.", localization.Args{"time": group[0].selector, "property": group[0].property})
		}
		button.SetAttribute("title", help)
		w.tooltips.BindRow(button)
		w.Doc.SetElementStylePropertyWithoutApply(button, "left", fmt.Sprintf("%g%%", group[0].offset))
		button.UI.AddEvent(ui.EventTypeClick, func() {
			track := w.input("dsTrack")
			for _, k := range group {
				if k.property == track {
					w.selectKey(k)
					return
				}
			}
			w.selectKey(group[0])
		})
		i = j
	}
	w.Doc.ApplyStyles()
}

func (w *UIWorkspace) motionKeys() {
	var b strings.Builder
	keys := timelineKeys(w.design.rules, w.input("dsTimeline"))
	if !slices.Equal(keys, w.design.keys) || len(keys) == 0 && len(w.element("dsMarkers").Children) > 0 {
		w.design.keys = keys
		w.design.markersDirty = true
	}
	for _, k := range keys {
		fmt.Fprintf(&b, "%s    %s  %s\n", k.selector, k.property, k.value)
	}
	if b.Len() == 0 {
		b.WriteString(w.Host.Messages.Label("editor.studio.reportTimelineStart", "Set a key or use a preset to start a timeline."))
	}
	w.element("dsKeys").UI.ToTextArea().SetTextWithoutEvent(b.String())
}
