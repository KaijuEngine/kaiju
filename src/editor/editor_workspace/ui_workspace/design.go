package ui_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type designState struct {
	palette              designPalette
	scrub                *designScrub
	tab, selector, state string
	imageSource          string
	browseSelector       string
	browseWidth          int
	maxWidth             int
	rules                []authoring.DesignRule
	properties           map[string]string
	filter               int
	brushGroups          [4]bool
	stamp                []designProperty
	hover, audition      string
	hoverTime, seekDelay float64
	markersDirty         bool
	keys                 []motionKey
}

type designProperty struct{ name, value string }

var designFields = strings.Fields("width height min-width max-width min-height max-height display gap padding margin justify-content align-items flex-wrap grid-template-columns position left top right bottom z-index overflow background-color background-image opacity border border-radius box-shadow border-image-source border-image-slice border-image-width border-image-repeat color font-family font-size font-weight line-height letter-spacing text-align white-space transform transition animation")
var designTabs = []string{"Layout", "Paint", "Styles", "Motion"}
var designStates = []string{"", "hover", "active", "focus", "disabled", "checked", "focus-visible"}

func (w *UIWorkspace) designDocChanged() {
	w.design = designState{tab: w.design.tab, brushGroups: [4]bool{true}}
	w.setInput("dsTheme", "")
	w.designScope()
	w.refreshBrush()
}

func (w *UIWorkspace) designClick(id string, fn func()) {
	w.element("ds"+id).UI.AddEvent(ui.EventTypeClick, func() {
		if w.playing {
			w.status(w.Host.Messages.Label("editor.studio.pausePlaybackToEditTheDesign", "Pause playback to edit the design."))
			return
		}
		fn()
	})
}

func (w *UIWorkspace) initDesign() {
	w.design.tab = "Layout"
	w.design.brushGroups[0] = true
	for _, tab := range designTabs {
		w.designClick("Tab"+tab, func() {
			w.design.tab = tab
			for _, other := range designTabs {
				w.activeTab("dsTab"+other, tab == other)
				if tab == other {
					w.display("ds"+other, "block")
				} else {
					w.display("ds"+other, "none")
				}
			}
			w.element("dsScroll").UIPanel.ResetScroll()
			w.refreshDesign()
		})
	}
	for i, button := range []string{"Base", "Hover", "Press", "Focus", "More"} {
		w.designClick(button, func() {
			index := i
			if i == 4 && slices.Index(designStates, w.design.state) >= 4 {
				index = 4 + (slices.Index(designStates, w.design.state)-3)%3
			}
			w.design.state = designStates[index]
			w.designScope()
			w.refreshDesign()
		})
	}
	w.designClick("Scope", func() { w.design.selector = ""; w.designScope(); w.refreshDesign() })
	width := func() {
		value, err := strconv.Atoi(w.input("dsWidth"))
		if err != nil || value <= 0 || value > 4096 {
			w.status(w.Host.Messages.Label("editor.studio.useAWidthBetween1And", "Use a width between 1 and 4096."))
			return
		}
		w.design.maxWidth = value
		w.designScope()
		w.refreshDesign()
	}
	w.designClick("At", func() {
		if w.design.maxWidth == 0 {
			width()
			return
		}
		w.design.maxWidth = 0
		w.designScope()
		w.refreshDesign()
	})
	w.element("dsWidth").UI.AddEvent(ui.EventTypeSubmit, width)
	for _, name := range designFields {
		id := "ds-" + name
		field := w.element(id).UI
		if canScrub(name) {
			label := w.element(id).Parent.Value().Children[0]
			label.UI.AddEvent(ui.EventTypeDown, func() { w.beginScrub(name) })
			label.SetAttribute("title", w.Host.Messages.FormatLabel("editor.studio.reportDrag", "Drag to adjust {name}", localization.Args{"name": name}))
			w.Doc.SetElementStyleProperty(label, "cursor", "ew-resize")
		}
		var pending []authoring.StudioEdit
		var base *authoring.StudioDocument
		onCommit := func() {
			if len(pending) == 0 {
				return
			}
			edits := pending
			pending = nil
			if w.playing || w.draft != base {
				w.status(w.Host.Messages.Label("editor.studio.documentChangedReEnterYourDesign", "Document changed. Re-enter your design value."))
				return
			}
			w.edit(edits)
		}
		field.AddEvent(ui.EventTypeChange, func() {
			base = w.draft
			pending = w.styleEdits(w.selected, name, w.input(id))
		})
		field.AddEvent(ui.EventTypeSubmit, onCommit)
		field.AddEvent(ui.EventTypeBlur, onCommit)
		w.designClick("Reset-"+name, func() { w.setDesign(name, "") })
	}
	for button, props := range map[string][]string{
		"Row":       {"display", "flex", "flex-direction", "row"},
		"Stack":     {"display", "flex", "flex-direction", "column"},
		"Grid":      {"display", "grid", "grid-template-columns", "1fr 1fr"},
		"Block":     {"display", "block"},
		"Hug":       {"width", "fit-content", "height", "fit-content"},
		"Fill":      {"width", "100%"},
		"Wrap":      {"display", "flex", "flex-wrap", "wrap"},
		"Center":    {"display", "flex", "align-items", "center", "justify-content", "center"},
		"PinLeft":   {"position", "absolute", "left", "0px", "right", "auto", "top", "0px", "bottom", "auto"},
		"PinRight":  {"position", "absolute", "right", "0px", "left", "auto", "top", "0px", "bottom", "auto"},
		"PinBottom": {"position", "absolute", "bottom", "0px", "top", "auto", "left", "0px", "right", "0px"},
	} {
		w.designClick(button, func() { w.setDesign(props...) })
	}
	for button, field := range map[string]string{
		"PickStart": "dsStart", "PickEnd": "dsEnd", "TokenColor": "dsTokenValue",
		"Color-color": "ds-color", "Color-background-color": "ds-background-color",
	} {
		w.designClick(button, func() { w.designPicker("ds"+button, field) })
		w.element(field).UI.AddEvent(ui.EventTypeChange, func() {
			w.designSwatch("ds"+button, "+", w.input(field), "")
		})
	}
	w.designClick("Gradient", func() {
		angle, err := strconv.Atoi(w.input("dsDegrees"))
		if err != nil {
			w.status(w.Host.Messages.Label("editor.studio.enterAnAngleInDegrees", "Enter an angle in degrees."))
			return
		}
		w.setDesign("background-image", w.gradient(angle))
	})
	w.initStyleLibrary()
	w.initDesignPalette()
	w.initMotion()
}

func (w *UIWorkspace) designScope() {
	d := &w.design
	title := w.Host.Messages.Label("editor.studio.local", "Local")
	if d.selector != "" {
		title = d.selector
	}
	w.label("dsScope", title)
	w.activeTab("dsScope", d.selector != "")
	w.activeTab("dsAt", d.maxWidth > 0)
	for i, id := range []string{"Base", "Hover", "Press", "Focus", "More"} {
		w.activeTab("ds"+id, d.state == designStates[i] || i == 4 && slices.Index(designStates, d.state) > 4)
	}
	more := w.Host.Messages.Label("editor.studio.more", "More")
	if i := slices.Index(designStates, d.state); i >= 4 {
		more = []string{w.Host.Messages.Label("editor.studio.infoOff", "Off"), w.Host.Messages.Label("editor.studio.infoCheck", "Check"), w.Host.Messages.Label("editor.studio.infoKeys", "Keys")}[i-4]
	}
	w.label("dsMore", more)
}

func (w *UIWorkspace) styleEdits(keys []string, name, value string) []authoring.StudioEdit {
	e := authoring.StudioEdit{Op: "rule", Name: name, Value: value, Selector: w.design.selector, State: w.design.state, MaxWidth: w.design.maxWidth}
	if value == "" {
		e.Op = "erase"
	}
	if e.Selector != "" {
		return []authoring.StudioEdit{e}
	}
	var edits []authoring.StudioEdit
	for _, key := range keys {
		e.Key = key
		edits = append(edits, e)
	}
	return edits
}

func (w *UIWorkspace) setDesign(props ...string) {
	var edits []authoring.StudioEdit
	for i := 0; i < len(props); i += 2 {
		edits = append(edits, w.styleEdits(w.selected, props[i], props[i+1])...)
	}
	if len(edits) == 0 {
		w.status(w.Host.Messages.Label("editor.studio.selectALayerToStyle", "Select a layer to style."))
		return
	}
	w.edit(edits)
}

func (w *UIWorkspace) gradient(angle int) string {
	return fmt.Sprintf("linear-gradient(%ddeg, %s, %s)", angle, w.input("dsStart"), w.input("dsEnd"))
}

func (w *UIWorkspace) designPicker(button, id string) {
	color := designColor(w.input(id), w.design.palette.tokens, matrix.ColorWhite())
	w.ed.BlurInterface()
	_, err := color_picker.Show(w.Host, color_picker.Config{Color: color, OnCancel: w.ed.FocusInterface, OnAccept: func(c matrix.Color) {
		w.ed.FocusInterface()
		w.setInput(id, c.Hex())
		w.designSwatch(button, "+", c.Hex(), "")
		if prop, ok := strings.CutPrefix(id, "ds-"); ok {
			w.setDesign(prop, c.Hex())
		}
	}})
	if err != nil {
		w.ed.FocusInterface()
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
	}
}

func (w *UIWorkspace) designMetrics() map[string]any {
	info, _ := w.metrics[w.canvasPath()].(map[string]any)
	return info
}

func readProperties(d []syntax.Declaration, out map[string]string) {
	for _, decl := range d {
		out[decl.Name] = syntax.Text(syntax.Trim(decl.Value))
	}
}

func (w *UIWorkspace) designValues() map[string]string {
	out := map[string]string{}
	n := w.node(w.primary())
	d := &w.design
	selector := d.selector
	if selector == "" && n != nil {
		record, _ := w.designMetrics()["declarations"].(map[string]any)
		for name, value := range record {
			row, _ := value.(map[string]any)
			if raw, ok := row["value"].(string); ok {
				out[name] = raw
			}
		}
		if local := authoring.LocalClass(n); local != "" {
			selector = "." + local
		}
	}
	if selector != "" && d.state != "" {
		selector += ":" + d.state
	}
	for _, r := range d.rules {
		if r.Selector == selector && r.MaxWidth == d.maxWidth && r.Timeline == "" {
			readProperties(r.Declarations, out)
		}
	}
	if d.selector == "" && n != nil && d.state == "" && d.maxWidth == 0 {
		ds, _ := syntax.ParseDeclarations(n.Attrs["style"])
		readProperties(ds, out)
	}
	return out
}

// Refresh only on changes to selection, document or rendered metrics. Do not
// replace text being typed if the previous preview arrives in the meantime.
func (w *UIWorkspace) refreshDesign() {
	if w.tree == nil || w.shell.code || w.playing || w.shell.audition {
		return
	}
	source := w.source.Text()
	if w.draft != nil {
		source = w.draft.Source()
	}
	d := &w.design
	d.rules = authoring.DesignRules(source, w.tree)
	if d.tab == "Styles" || d.tab == "Paint" {
		w.refreshPalette()
	}
	d.properties = w.designValues()
	if image := d.properties["background-image"]; d.tab == "Paint" && d.imageSource != image {
		if angle, first, last, ok := gradientFields(image); ok {
			w.setInput("dsStart", first)
			w.setInput("dsEnd", last)
			w.setInput("dsDegrees", angle)
		}
		d.imageSource = image
	}
	for _, name := range designFields {
		id := "ds-" + name
		if !w.element(id).UI.ToInput().IsFocused() {
			w.setInput(id, d.properties[name])
		}
	}
	if d.tab == "Paint" {
		w.designSwatch("dsColor-background-color", "+", d.properties["background-color"], "")
		w.designSwatch("dsColor-color", "+", d.properties["color"], "")
		w.designSwatch("dsPickStart", "+", w.input("dsStart"), "")
		w.designSwatch("dsPickEnd", "+", w.input("dsEnd"), "")
	}
	if d.tab == "Styles" {
		w.reportStyle()
		w.traceDesign()
	}
	if d.tab == "Motion" {
		w.motionKeys()
	}
}

func (w *UIWorkspace) updateDesign(dt float64) {
	d := &w.design
	if d.markersDirty && d.tab == "Motion" {
		w.rebuildMarkers()
	}
	if d.scrub != nil {
		w.updateScrub(dt)
		return
	}
	if d.seekDelay > 0 {
		d.seekDelay -= dt
		if d.seekDelay <= 0 {
			w.render()
		}
	}
	if !w.brushing() {
		return
	}
	if w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
		w.clearBrush()
		return
	}
	if w.ready != nil {
		return
	}
	key := w.canvasHoverKey()
	if key != d.hover {
		d.hoverTime, d.hover = 0, key
		if key == "" && d.audition != "" {
			d.audition = ""
			w.audition(nil)
		}
	}
	if key != "" && key != d.audition {
		d.hoverTime += dt
		if d.hoverTime > .25 && !w.busy() {
			d.audition = key
			w.audition(w.stampEdits([]string{key}))
		}
	}
}
