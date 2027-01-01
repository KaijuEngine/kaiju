package ui_workspace

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/localization"
)

var brushLabels = []string{"Surface", "Type", "Space", "Time"}

func brushGroup(name string) int {
	switch {
	case strings.HasPrefix(name, "background"), strings.HasPrefix(name, "border"), name == "box-shadow", name == "opacity", name == "outline":
		return 0
	case strings.HasPrefix(name, "font"), strings.HasPrefix(name, "text-"), name == "color", name == "letter-spacing", name == "line-height", name == "white-space":
		return 1
	case strings.HasPrefix(name, "animation"), strings.HasPrefix(name, "transition"), name == "transform":
		return 3
	case strings.HasPrefix(name, "padding"), strings.HasPrefix(name, "margin"), strings.HasPrefix(name, "grid-"), strings.HasPrefix(name, "flex"), strings.HasPrefix(name, "align-"), strings.HasPrefix(name, "justify-"), slices.Contains(designFields, name):
		return 2
	}
	return -1
}

func (w *UIWorkspace) initStyleLibrary() {
	w.element("dsReport").UI.ToTextArea().SetReadOnly(true)
	w.element("dsTrace").UI.ToTextArea().SetReadOnly(true)
	for i, id := range brushLabels {
		w.designClick(id, func() {
			w.design.brushGroups[i] = !w.design.brushGroups[i]
			w.clearBrush()
		})
	}
	w.designClick("Pick", w.pickBrush)
	w.designClick("Stamp", func() {
		if w.brushing() {
			w.edit(w.stampEdits(w.selected))
		}
	})
	w.designClick("Stop", w.clearBrush)
	w.designClick("Edit", func() {
		w.design.selector = w.input("dsSelector")
		w.design.state = ""
		if w.design.selector == w.design.browseSelector {
			w.design.maxWidth = w.design.browseWidth
			if w.design.maxWidth > 0 {
				w.setInput("dsWidth", fmt.Sprint(w.design.maxWidth))
			}
			for _, state := range designStates[1:] {
				if base, ok := strings.CutSuffix(w.design.selector, ":"+state); ok {
					w.design.selector, w.design.state = base, state
					break
				}
			}
		}
		w.designScope()
		w.refreshDesign()
	})
	w.designClick("Attach", func() { w.linkClass(false) })
	w.designClick("TestClass", func() { w.linkClass(true) })
	w.designClick("SaveStyle", w.saveStyle)
	w.designClick("Previous", func() { w.design.filter--; w.reportStyle() })
	w.designClick("Next", func() { w.design.filter++; w.reportStyle() })
	w.element("dsFilter").UI.AddEvent(ui.EventTypeChange, func() { w.design.filter = 0; w.reportStyle() })
	w.designClick("SetToken", func() {
		name := w.input("dsToken")
		if !strings.HasPrefix(name, "--") {
			w.status(w.Host.Messages.Label("editor.studio.tokenNamesStartWith", "Token names start with --"))
			return
		}
		target, ok := w.themeSelector()
		if ok {
			w.edit([]authoring.StudioEdit{{Op: "rule", Selector: target, Name: name, Value: w.input("dsTokenValue")}})
		}
	})
	w.designClick("ActivateTheme", func() {
		if _, ok := w.themeSelector(); !ok || w.tree == nil {
			return
		}
		root := w.tree.Nodes[0]
		e := authoring.StudioEdit{Op: "attr", Key: root.Key, Name: "data-ui-theme", Value: w.input("dsTheme")}
		if e.Value == "" {
			if _, exists := root.Attrs[e.Name]; !exists {
				return
			}
			e.Op = "unset"
		}
		w.edit([]authoring.StudioEdit{e})
	})
	w.designClick("UseToken", func() { w.setInput("dsValue", "var("+w.input("dsToken")+")") })
	w.designClick("SetProperty", func() { w.setDesign(w.input("dsProperty"), w.input("dsValue")) })
	w.designClick("RemoveProperty", func() { w.setDesign(w.input("dsProperty"), "") })
	w.designClick("Why", w.traceDesign)
	w.designClick("Preview", w.previewState)
	w.designClick("Restore", func() { w.audition(nil) })
}

func (w *UIWorkspace) previewState() {
	d := &w.design
	if d.state == "" {
		w.status(w.Host.Messages.Label("editor.studio.selectAStateFirst", "Select a state first."))
		return
	}
	var edits []authoring.StudioEdit
	for _, key := range w.selected {
		n := w.node(key)
		if n == nil {
			continue
		}
		selectors := []string{n.Tag, "#" + n.Attrs["id"]}
		for _, class := range strings.Fields(n.Attrs["class"]) {
			selectors = append(selectors, "."+class)
		}
		for _, r := range d.rules {
			base, ok := strings.CutSuffix(r.Selector, ":"+d.state)
			if !ok || !slices.Contains(selectors, base) || r.MaxWidth > 0 && w.viewport[0] > r.MaxWidth {
				continue
			}
			for _, p := range r.Declarations {
				edits = append(edits, authoring.StudioEdit{Op: "style", Key: key, Name: p.Name, Value: syntax.Text(p.Value)})
			}
		}
	}
	if len(edits) == 0 {
		w.status(w.Host.Messages.Label("editor.studio.noSimpleLocalStateRulesFor", "No simple local state rules for this selection at this width."))
		return
	}
	w.audition(edits)
}

func (w *UIWorkspace) themeSelector() (string, bool) {
	name := w.input("dsTheme")
	if name == "" {
		return ":root", true
	}
	if !plainIdent(name) {
		w.status(w.Host.Messages.Label("editor.studio.useAThemeNameSuchAs", "Use a theme name such as midnight."))
		return "", false
	}
	return `[data-ui-theme="` + name + `"]`, true
}

func plainIdent(name string) bool {
	parts, issues := syntax.ParseComponentValues(name)
	return len(issues) == 0 && len(parts) == 1 && parts[0].Kind == syntax.Ident && parts[0].Text == name
}

func (w *UIWorkspace) saveStyle() {
	selector := w.input("dsSelector")
	if name, ok := strings.CutPrefix(selector, "."); !ok || !plainIdent(name) || !w.brushing() {
		w.status(w.Host.Messages.Label("editor.studio.pickUpABrushAndType", "Pick up a brush and type a new class such as .card."))
		return
	}
	for _, rule := range w.design.rules {
		if rule.Selector == selector {
			w.status(w.Host.Messages.Label("editor.studio.thatClassAlreadyExistsUseEdit", "That class already exists. Use Edit or choose a new name."))
			return
		}
	}
	var edits []authoring.StudioEdit
	for _, p := range w.design.stamp {
		edits = append(edits, authoring.StudioEdit{Op: "rule", Selector: selector, Name: p.name, Value: p.value})
	}
	if w.edit(edits) {
		w.clearBrush()
		w.setInput("dsFilter", selector)
		w.reportStyle()
	}
}

func (w *UIWorkspace) linkClass(preview bool) {
	name, ok := strings.CutPrefix(w.input("dsSelector"), ".")
	if !ok || !plainIdent(name) {
		w.status(w.Host.Messages.Label("editor.studio.linkAcceptsAClassSuchAs", "Link accepts a class such as .card"))
		return
	}
	var edits []authoring.StudioEdit
	for _, key := range w.selected {
		n := w.node(key)
		if n != nil && !slices.Contains(strings.Fields(n.Attrs["class"]), name) {
			edits = append(edits, authoring.StudioEdit{Op: "attr", Key: key, Name: "class", Value: strings.TrimSpace(n.Attrs["class"] + " " + name)})
		}
	}
	if len(edits) == 0 {
		w.status(w.Host.Messages.Label("editor.studio.selectALayerWithoutThisClass", "Select a layer without this class."))
		return
	}
	if preview {
		w.audition(edits)
	} else {
		w.edit(edits)
	}
}

func (w *UIWorkspace) reportStyle() {
	d := &w.design
	var items []authoring.DesignRule
	filter := strings.ToLower(w.input("dsFilter"))
	for _, r := range d.rules {
		if r.Timeline != "" {
			continue
		}
		if strings.Contains(strings.ToLower(r.Selector), filter) || slices.ContainsFunc(r.Declarations, func(p syntax.Declaration) bool {
			return strings.Contains(strings.ToLower(p.Name+" "+syntax.Text(p.Value)), filter)
		}) {
			items = append(items, r)
		}
	}
	report := w.element("dsReport").UI.ToTextArea()
	if len(items) == 0 {
		report.SetTextWithoutEvent(w.Host.Messages.Label("editor.studio.noMatchingLocalStyleRules", "No matching local style rules."))
		w.designSwatch("dsSwatch", "No preview", "", "")
		return
	}
	d.filter = (d.filter%len(items) + len(items)) % len(items)
	r := items[d.filter]
	props := map[string]string{}
	readProperties(r.Declarations, props)
	if _, first, _, ok := gradientFields(props["background-image"]); ok && props["background-color"] == "" {
		props["background-color"] = first
	}
	w.designSwatch("dsSwatch", r.Selector, props["background-color"], props["color"])
	var b strings.Builder
	fmt.Fprintf(&b, "%d / %d    %s", d.filter+1, len(items), r.Selector)
	if r.MaxWidth > 0 {
		fmt.Fprintf(&b, "    <= %dpx", r.MaxWidth)
	}
	if class, ok := strings.CutPrefix(r.Selector, "."); ok {
		uses := 0
		for _, n := range w.tree.Nodes {
			if slices.Contains(strings.Fields(n.Attrs["class"]), class) {
				uses++
			}
		}
		b.WriteString("\n" + w.Host.Messages.FormatLabel("editor.studio.reportReferences", "{count} direct class references", localization.Args{"count": uses}))
	}
	for _, p := range r.Declarations {
		fmt.Fprintf(&b, "\n%s   %s", p.Name, syntax.Text(p.Value))
	}
	report.SetTextWithoutEvent(b.String())
	if !w.element("dsSelector").UI.ToInput().IsFocused() && (r.Selector != d.browseSelector || r.MaxWidth != d.browseWidth) {
		d.browseSelector, d.browseWidth = r.Selector, r.MaxWidth
		w.setInput("dsSelector", r.Selector)
	}
}

func (w *UIWorkspace) traceDesign() {
	name := w.input("dsProperty")
	m := w.designMetrics()
	declarations, _ := m["declarations"].(map[string]any)
	item, _ := declarations[name].(map[string]any)
	used, _ := m["styles"].(map[string]any)
	lines := []string{name}
	for _, field := range []string{"selector", "value", "resolved", "path", "source", "origin", "important"} {
		if value, ok := item[field]; ok && value != "" {
			lines = append(lines, fmt.Sprint(studioTerm(w.Host.Messages, field), "   ", value))
		}
	}
	if v, ok := used[name]; ok {
		lines = append(lines, fmt.Sprint(w.Host.Messages.Label("editor.studio.reportUsed", "Used"), "   ", v))
	}
	if len(lines) == 1 {
		lines = append(lines, w.Host.Messages.Label("editor.studio.reportNoMeasured", "No measured value for this property."))
	}
	w.element("dsTrace").UI.ToTextArea().SetTextWithoutEvent(strings.Join(lines, "\n"))
}

func (w *UIWorkspace) brushing() bool { return len(w.design.stamp) > 0 }

func (w *UIWorkspace) refreshBrush() {
	d := &w.design
	for i, id := range brushLabels {
		w.activeTab("ds"+id, d.brushGroups[i])
	}
	w.activeTab("dsPick", w.brushing())
	hint := w.Host.Messages.Label("editor.studio.pickAStyleToPaintOther", "Pick a style to paint other layers")
	if w.brushing() {
		hint = w.Host.Messages.Format("editor.studio.infoTotalPropertiesEscToCancel", localization.Args{"total": len(d.stamp)})
	}
	w.label("dsBrushInfo", hint)
}

func (w *UIWorkspace) clearBrush() {
	d := &w.design
	d.stamp, d.hover, d.audition = nil, "", ""
	w.refreshBrush()
	w.audition(nil)
}

func (w *UIWorkspace) pickBrush() {
	d := &w.design
	d.stamp = nil
	records, _ := w.designMetrics()["declarations"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(d.properties)) {
		if record, ok := records[name].(map[string]any); ok && d.selector == "" && record["origin"] == "default" && record["value"] == d.properties[name] {
			continue
		}
		group := brushGroup(name)
		if group >= 0 && d.brushGroups[group] && d.properties[name] != "" {
			d.stamp = append(d.stamp, designProperty{name, d.properties[name]})
		}
	}
	if !w.brushing() {
		w.status(w.Host.Messages.Label("editor.studio.noPropertiesInThoseGroupsSelect", "No properties in those groups. Select a styled layer or edit a rule."))
	}
	w.refreshBrush()
}

func (w *UIWorkspace) stampEdits(keys []string) []authoring.StudioEdit {
	var edits []authoring.StudioEdit
	for _, key := range keys {
		for _, p := range w.design.stamp {
			edits = append(edits, authoring.StudioEdit{Op: "rule", Key: key, State: w.design.state, MaxWidth: w.design.maxWidth, Name: p.name, Value: p.value})
		}
	}
	return edits
}

func (w *UIWorkspace) brush(key string) bool {
	if !w.brushing() {
		return false
	}
	if w.edit(w.stampEdits([]string{key}), key) {
		w.design.audition = ""
	}
	return true
}
