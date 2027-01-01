package ui_workspace

import (
	"fmt"
	"html"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

// A palette item can be clicked to target the selection or dragged onto a
// rendered occurrence. Edits always address the authored key.
type layersState struct {
	tab                       string
	dirty, reset              bool
	folded                    map[string]bool
	drop                      func(string)
	filter                    string
	offset                    int
	document, selected, query string
	page                      int
}

var layerTabs = []string{"Layers", "Insert", "Assets", "Data", "Events"}

func (w *UIWorkspace) initLayers() {
	w.layers.folded = map[string]bool{}
	for _, tab := range layerTabs {
		w.element("layer"+tab).UI.AddEvent(ui.EventTypeClick, func() { w.showLayers(tab) })
	}
	w.showLayers("Layers")
}

func (w *UIWorkspace) showLayers(tab string) {
	w.layers.tab = tab
	w.layers.dirty, w.layers.reset = true, true
}

func (w *UIWorkspace) refreshLayers() {
	if w.draft != nil && w.layers.document != w.draft.Path() {
		w.layers.document = w.draft.Path()
		w.layers.page, w.layers.query, w.layers.selected = 0, "", ""
		clear(w.layers.folded)
		w.layers.reset = true
	}
	w.layers.dirty = true
}

// Rebuild on the update boundary. Removing controls in a click/blur callback
// can invalidate an in-flight dispatch or interrupt another drag.
func (w *UIWorkspace) updateLayers(_ float64) {
	state := &w.layers
	mouse := &w.Host.Window.Mouse
	if drop := state.drop; drop != nil && !mouse.Held(hid.MouseButtonLeft) {
		state.drop = nil
		if !w.playing && mouse.Released(hid.MouseButtonLeft) {
			if key := w.canvasKeyAtPointer(); key != "" {
				drop(key)
			}
		}
	}
	if !state.dirty || state.drop != nil {
		return
	}
	state.dirty = false
	w.tooltips.Hide()
	root := w.element("layerRows")
	if state.reset {
		root.UIPanel.ResetScroll()
		state.reset = false
	}
	for len(root.Children) > 0 {
		w.Doc.RemoveElementWithoutApplyStyles(root.Children[len(root.Children)-1])
	}
	for _, tab := range layerTabs {
		b := w.element("layer" + tab)
		if tab == state.tab {
			w.Doc.SetElementClassesWithoutApply(b, "active")
		} else {
			w.Doc.SetElementClassesWithoutApply(b)
		}
	}
	r := layerPanel{w, root}
	switch {
	case w.tree == nil:
		r.hint(r.w.Host.Messages.Label("editor.studio.renderTheSourceToStartEditing", "Render the source to start editing."))
	case state.tab == "Layers":
		r.hierarchy()
	case state.tab == "Insert":
		r.insert()
	case state.tab == "Assets":
		r.assets()
	case state.tab == "Data":
		r.data()
	case state.tab == "Events":
		r.events()
	}
	w.Doc.ApplyStyles()
}

type layerPanel struct {
	w    *UIWorkspace
	root *document.Element
}

func (r layerPanel) add(kind string) *document.Element {
	return r.w.Doc.DuplicateElementToParentWithoutApplyStyles(r.w.element("layer"+kind), r.root)
}
func (r layerPanel) row(kind, help string) *document.Element {
	row := r.add(kind)
	row.SetAttribute("title", help)
	r.w.tooltips.BindRow(row)
	return row
}
func (r layerPanel) title(text string) { r.add("Title").InnerLabel().SetText(text) }
func (r layerPanel) hint(text string)  { r.add("Hint").InnerLabel().SetText(text) }
func layerButton(e *document.Element, text string, click func()) {
	e.InnerLabel().SetText(text)
	e.UI.AddEvent(ui.EventTypeClick, click)
}
func (r layerPanel) button(text, help string, click func()) *document.Element {
	b := r.row("Action", help)
	layerButton(b, text, click)
	return b
}
func (r layerPanel) pair(help, a string, f func(), b string, g func()) []*document.Element {
	c := r.row("Pair", help).Children
	layerButton(c[0], a, f)
	layerButton(c[1], b, g)
	return c
}
func (r layerPanel) triple(help, a string, f func(), b string, g func(), c string, h func()) {
	row := r.row("Triple", help).Children
	layerButton(row[0], a, f)
	layerButton(row[1], b, g)
	layerButton(row[2], c, h)
}
func (r layerPanel) drag(e *document.Element, drop func(string)) {
	e.UI.AddEvent(ui.EventTypeDragStart, func() {
		r.w.layers.drop = drop
		r.w.status(r.w.Host.Messages.Label("editor.studio.dropOnALayerOrAn", "Drop on a layer or an element on the canvas"))
	})
}
func (r layerPanel) labeledRow(kind, label, help string) *document.Element {
	row := r.row(kind, help)
	row.Children[0].InnerLabel().SetText(label)
	return row
}
func (r layerPanel) field(label, help, value string, apply func(string)) *ui.Input {
	i := r.labeledRow("Field", label, help).Children[1].UI.ToInput()
	i.SetTextWithoutEvent(value)
	if apply != nil {
		commit := func() {
			if i.Text() != value {
				value = i.Text()
				apply(value)
			}
		}
		i.Base().AddEvent(ui.EventTypeSubmit, commit)
		i.Base().AddEvent(ui.EventTypeBlur, commit)
	}
	return i
}
func (r layerPanel) choose(label, help string, opts []string, value string) *ui.Select {
	s := r.labeledRow("Select", label, help).Children[1].UI.ToSelect()
	editor_theme.StyleSelect(s)
	setLayerOptions(s, opts, value, func(opt string) string { return studioTerm(r.w.Host.Messages, opt) })
	return s
}

// Authored enum values are both data and display text. Only the editor's own
// option lists supply a label function, and the stored value never changes.
func setLayerOptions(s *ui.Select, opts []string, value string, label func(string) string) {
	s.ClearOptions()
	for _, opt := range opts {
		display := opt
		if label != nil {
			display = label(opt)
		}
		s.AddOption(display, opt)
	}
	if len(opts) > 0 {
		s.PickOptionWithoutEvent(max(0, slices.Index(opts, value)))
	}
}

func (w *UIWorkspace) newLayerKey(base string) string { return authoring.StudioKey(w.tree, base) }

func (w *UIWorkspace) deleteSelection() {
	if w.tree == nil {
		return
	}
	roots := authoring.StudioSelection(w.tree, w.selected)
	if len(roots) == 0 || roots[0].Parent == "" {
		w.status(w.Host.Messages.Label("editor.studio.selectLayersBelowTheScreenRoot", "Select layers below the screen root"))
		return
	}
	var edits []authoring.StudioEdit
	for _, n := range roots {
		edits = append(edits, authoring.StudioEdit{Op: "remove", Key: n.Key})
	}
	w.edit(edits, roots[0].Parent)
}
func (w *UIWorkspace) duplicateSelection() {
	edits, keys, err := authoring.DuplicateLayers(w.source.Text(), w.selected)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.edit(edits, keys...)
}

type layerRow struct {
	node        *kui.Element
	depth       int
	hasChildren bool
}

// Keep native control count bounded when editing a large authored tree.
// Searching ignores folded ancestors without changing their saved state.
const hierarchyPageSize = 24

func (state *layersState) hierarchyPage(nodes []*kui.Element, selected string) ([]layerRow, int) {
	depth := map[string]int{"": -1}
	hidden := map[string]bool{}
	var rows []layerRow
	for i, n := range nodes {
		depth[n.Key] = depth[n.Parent] + 1
		hidden[n.Key] = hidden[n.Parent] || state.folded[n.Parent]
		if state.query != "" {
			if !strings.Contains(strings.ToLower(n.Key+" "+n.Tag+" "+n.Attrs["class"]), state.query) {
				continue
			}
		} else if hidden[n.Key] {
			continue
		}
		if selected != state.selected && n.Key == selected {
			state.page = len(rows) / hierarchyPageSize
		}
		rows = append(rows, layerRow{n, depth[n.Key], i+1 < len(nodes) && nodes[i+1].Parent == n.Key})
	}
	state.selected = selected
	state.page = max(0, min(state.page, (len(rows)-1)/hierarchyPageSize))
	start := state.page * hierarchyPageSize
	return rows[start:min(len(rows), start+hierarchyPageSize)], len(rows)
}

func (r layerPanel) hierarchy() {
	w := r.w
	rows, total := w.layers.hierarchyPage(w.tree.Nodes, w.primary())
	r.title(fmt.Sprintf("%s   /   %d", w.Host.Messages.Label("editor.studio.infoHierarchy", "Hierarchy"), len(w.tree.Nodes)))
	if len(w.tree.Nodes) > hierarchyPageSize || w.layers.query != "" {
		r.field(r.w.Host.Messages.Label("editor.studio.infoFilter", "Filter"), r.w.Host.Messages.Label("editor.studio.infoSearchLayerKeysTagsAndClasses", "Search layer keys, tags and classes, including layers inside collapsed groups."), w.layers.query, func(text string) {
			w.layers.query = strings.ToLower(strings.TrimSpace(text))
			w.layers.page = 0
			w.showLayers("Layers")
		})
	}
	if total > hierarchyPageSize {
		r.pair(r.w.Host.Messages.Label("editor.studio.infoPageThroughTheMatchingLayersIn", "Page through the matching layers in document order."), r.w.Host.Messages.Label("editor.studio.previous", "Previous"), func() { w.layers.page--; w.showLayers("Layers") }, r.w.Host.Messages.Label("editor.studio.next", "Next"), func() { w.layers.page++; w.showLayers("Layers") })
	} else if total == 0 {
		r.hint(r.w.Host.Messages.Label("editor.studio.noMatchingLayers", "No matching layers."))
	}
	for _, item := range rows {
		n := item.node
		help := r.w.Host.Messages.Label("editor.studio.infoClickTheNameToSelectThis", "Click the name to select this layer. Shift-click to toggle selection.")
		if n.Parent != "" {
			help += " " + r.w.Host.Messages.Label("editor.studio.infoDragTheNameToMoveIt", "Drag the name to move it.")
		}
		if n.Tag == "use" {
			help += " " + r.w.Host.Messages.Label("editor.studio.infoClickTheTagToEditThe", "Click the tag to edit the component.")
		} else {
			help += " " + r.w.Host.Messages.Label("editor.studio.infoClickTheTagToEditData", "Click the tag to edit data bindings.")
		}
		row := r.row("Node", help).Children
		fold := "·"
		if item.hasChildren && w.layers.query == "" {
			fold = "-"
			if w.layers.folded[n.Key] {
				fold = "+"
			}
			row[0].UI.AddEvent(ui.EventTypeClick, func() {
				w.layers.folded[n.Key] = !w.layers.folded[n.Key]
				w.refreshLayers()
			})
		}
		row[0].InnerLabel().SetText(fold)
		text := strings.Repeat("\u00a0\u00a0", min(item.depth, 8)) + n.Key
		if n.Attrs["repeat"] != "" {
			text += " [ ]"
		} else if n.Attrs["if"] != "" {
			text += " ?"
		}
		row[1].SetAttribute("data-layer-key", n.Key)
		if slices.Contains(w.selected, n.Key) {
			w.Doc.SetElementClassesWithoutApply(row[1], "layerName", "active")
		}
		layerButton(row[1], text, func() {
			kb := &w.Host.Window.Keyboard
			w.pick(n.Key, kb.HasCtrlOrMeta() || kb.HasShift())
		})
		layerButton(row[2], n.Tag, func() {
			w.selectKeys(n.Key)
			if n.Tag == "use" {
				w.enterComponent(n.Attrs["src"])
			} else {
				w.showLayers("Data")
			}
		})
		if n.Parent != "" {
			r.drag(row[1], func(dest string) {
				if dest == n.Key {
					return
				}
				w.edit([]authoring.StudioEdit{{Op: "move", Key: n.Key, Parent: w.insertionParent(dest)}}, n.Key)
			})
		}
		row[1].UI.AddEvent(ui.EventTypeUp, func() {
			if drop := w.layers.drop; drop != nil {
				w.layers.drop = nil
				drop(n.Key)
			}
		})
	}
	n := w.node(w.primary())
	if n == nil {
		r.hint(r.w.Host.Messages.Label("editor.studio.pickALayerToEditOr", "Pick a layer to edit or insert a child."))
		return
	}
	r.title(w.Host.Messages.Label("editor.studio.infoSelection", "Selection") + "   /   " + n.Key)
	if n.Tag == "use" {
		r.button(r.w.Host.Messages.Label("editor.studio.editComponent", "Edit component"), r.w.Host.Messages.Label("editor.studio.infoOpenTheSharedComponentDefinitionSaved", "Open the shared component definition. Saved changes affect every instance."), func() { w.enterComponent(n.Attrs["src"]) })
	}
	if src := w.source.Text(); layerHasText(n, w.tree) && len(src) >= n.Close {
		r.field(r.w.Host.Messages.Label("editor.studio.text", "Text"), r.w.Host.Messages.Label("editor.studio.infoSetTheTextThisLayerDisplays", "Set the text this layer displays. Use {field} to show a value from the screen data."), html.UnescapeString(src[n.Inner:n.Close]), func(v string) { w.edit([]authoring.StudioEdit{{Op: "text", Key: n.Key, Value: v}}) })
	}
	r.attribute(n, r.w.Host.Messages.Label("editor.studio.infoVariant", "Variant"), "variant", r.w.Host.Messages.Label("editor.studio.infoSetTheDataVariantAttributeOn", "Set the data-variant attribute on the rendered element so CSS can target this variation."))
	if n.Parent == "" {
		return
	}
	r.triple(r.w.Host.Messages.Label("editor.studio.infoMoveThisLayerOnePlaceAmong", "Move this layer one place among its siblings. Outdent moves it just after its parent."), r.w.Host.Messages.Label("editor.studio.up", "Up"), func() { w.stepLayer(n, -1) }, r.w.Host.Messages.Label("editor.studio.down", "Down"), func() { w.stepLayer(n, 1) }, r.w.Host.Messages.Label("editor.studio.outdent", "Outdent"), func() { w.outdent(n) })
	r.pair(r.w.Host.Messages.Label("editor.studio.infoCopyOrRemoveTheSelectedLayers", "Copy or remove the selected layers together with their children."), r.w.Host.Messages.Label("editor.studio.duplicate", "Duplicate"), w.duplicateSelection, r.w.Host.Messages.Label("editor.studio.delete", "Delete"), w.deleteSelection)
	r.title(r.w.Host.Messages.Label("editor.studio.groupSelection", "Group selection"))
	group := func(layout string) func() {
		return func() {
			edits, key, err := authoring.GroupLayers(w.tree, w.selected, layout)
			if err != nil {
				w.status(studioDiagnostic(w.Host.Messages, err.Error()))
				return
			}
			w.edit(edits, key)
		}
	}
	r.triple(r.w.Host.Messages.Label("editor.studio.infoWrapTheSelectedLayersInA", "Wrap the selected layers in a new container that arranges them horizontally, vertically or in a grid."), r.w.Host.Messages.Label("editor.studio.row", "Row"), group("Row"), r.w.Host.Messages.Label("editor.studio.column", "Column"), group("Column"), r.w.Host.Messages.Label("editor.studio.grid", "Grid"), group("Grid"))
	if n.Tag != "use" {
		r.title(r.w.Host.Messages.Label("editor.studio.reusableComponent", "Reusable component"))
		name := r.field(r.w.Host.Messages.Label("editor.studio.file", "File"), r.w.Host.Messages.Label("editor.studio.infoNameTheNewKuiComponentFile", "Name the new .kui component file in the same folder as this document."), n.Key, nil)
		r.button(r.w.Host.Messages.Label("editor.studio.saveComponentAs", "Save component as…"), r.w.Host.Messages.Label("editor.studio.infoCreateAReusableComponentAndReplace", "Create a reusable component and replace this layer with an instance. Undo keeps the new file."), func() { w.saveComponent(n.Key, name.Text()) })
	}
}

func layerHasText(n *kui.Element, tree *kui.Document) bool {
	switch n.Tag {
	case "use", "img", "br", "hr", "input", "body":
		return false
	}
	return !slices.ContainsFunc(tree.Nodes, func(c *kui.Element) bool { return c.Parent == n.Key })
}
func (w *UIWorkspace) siblings(n *kui.Element) ([]string, int) {
	var siblings []string
	for _, c := range w.tree.Nodes {
		if c.Parent == n.Parent {
			siblings = append(siblings, c.Key)
		}
	}
	return siblings, slices.Index(siblings, n.Key)
}
func (w *UIWorkspace) stepLayer(n *kui.Element, delta int) {
	keys, i := w.siblings(n)
	j := i + delta
	if j < 0 || j >= len(keys) {
		return
	}
	if delta == 1 {
		j++
	}
	before := ""
	if j < len(keys) {
		before = keys[j]
	}
	w.edit([]authoring.StudioEdit{{Op: "move", Key: n.Key, Parent: n.Parent, Before: before}})
}
func (w *UIWorkspace) outdent(n *kui.Element) {
	p := w.node(n.Parent)
	if p == nil || p.Parent == "" {
		w.status(w.Host.Messages.Label("editor.studio.alreadyAtTheScreenRoot", "Already at the screen root"))
		return
	}
	keys, i := w.siblings(p)
	before := ""
	if i+1 < len(keys) {
		before = keys[i+1]
	}
	w.edit([]authoring.StudioEdit{{Op: "move", Key: n.Key, Parent: p.Parent, Before: before}})
}
func (w *UIWorkspace) insertionParent(dest string) string {
	n := w.node(dest)
	if n == nil {
		return w.tree.Nodes[0].Key
	}
	switch n.Tag {
	case "input", "img", "textarea", "br", "hr", "option", "progress", "button", "span", "label", "p", "h1", "h2", "h3", "h4", "h5", "h6", "a":
		return n.Parent
	}
	return n.Key
}

func (r layerPanel) attribute(n *kui.Element, label, name, help string) {
	r.field(label, help, n.Attrs[name], func(v string) { r.w.setLayerAttr(n.Key, name, v) })
}
func (w *UIWorkspace) setLayerAttr(key, name, v string) {
	op := "attr"
	if v == "" {
		if n := w.node(key); n == nil || n.Attrs[name] == "" {
			return
		}
		op = "unset"
	}
	w.edit([]authoring.StudioEdit{{Op: op, Key: key, Name: name, Value: v}}, key)
}
