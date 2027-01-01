package ui_workspace

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"html"
	"path"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/localization"
)

type layerPreset struct{ name, key, markup string }

var layerPresets = []layerPreset{
	{"Panel", "panel", `<div key="$" style="min-height: 80px; padding: 16px; background-color: #25374c; border-radius: 10px"></div>`},
	{"Row", "row", `<div key="$" style="display: flex; gap: 12px; min-height: 44px; align-items: center"></div>`},
	{"Column", "column", `<div key="$" style="display: flex; flex-direction: column; gap: 12px; min-height: 60px"></div>`},
	{"Grid", "grid", `<div key="$" style="display: grid; grid-template-columns: 1fr 1fr; gap: 12px; min-height: 72px"></div>`},
	{"Heading", "heading", `<h2 key="$" style="font-size: 28px; color: #f6f8ff">Heading</h2>`},
	{"Text", "text", `<span key="$" style="color: #dde6ef">Label</span>`},
	{"Button", "button", `<button key="$" style="padding: 10px 20px; color: #192738; background-color: #95e0d2; border: 0; border-radius: 6px">Continue</button>`},
	{"Input", "input", `<input key="$" type="text" placeholder="Enter text"/>`},
	{"Checkbox", "check", `<input key="$" type="checkbox"/>`},
	{"Slider", "slider", `<input key="$" type="range"/>`},
	{"Progress", "progress", `<progress key="$" value="0.65" max="1"></progress>`},
	{"Slot", "slot", `<slot key="$" name="$">Slot</slot>`},
	{"Text area", "textarea", `<textarea key="$" placeholder="Enter text"></textarea>`},
	{"Dialog", "dialog", `<dialog key="$" id="$" style="padding: 24px; background-color: #283445; color: white">Dialog</dialog>`},
	{"Select", "select", `<select key="$"></select>`},
	{"Option", "option", `<option key="$" value="$">Option</option>`},
	{"Link", "link", `<a key="$" href="#" style="color: #93dfd0">Jump to</a>`},
	{"Divider", "divider", `<hr key="$" style="border-top: 1px solid #707a88"/>`},
}

func (p layerPreset) label(m *localization.Messages) string {
	switch p.key {
	case "panel":
		return m.Label("editor.studio.infoPanel", "Panel")
	case "row":
		return m.Label("editor.studio.row", "Row")
	case "column":
		return m.Label("editor.studio.column", "Column")
	case "grid":
		return m.Label("editor.studio.grid", "Grid")
	case "heading":
		return m.Label("editor.studio.infoHeading", "Heading")
	case "text":
		return m.Label("editor.studio.text", "Text")
	case "button":
		return m.Label("editor.studio.infoButton", "Button")
	case "input":
		return m.Label("editor.studio.infoInput", "Input")
	case "check":
		return m.Label("editor.studio.infoCheckbox", "Checkbox")
	case "slider":
		return m.Label("editor.studio.infoSlider", "Slider")
	case "progress":
		return m.Label("editor.studio.infoProgress", "Progress")
	case "slot":
		return m.Label("editor.studio.infoSlot", "Slot")
	case "textarea":
		return m.Label("editor.studio.infoTextArea", "Text area")
	case "dialog":
		return m.Label("editor.studio.dialog", "Dialog")
	case "select":
		return m.Label("editor.studio.infoSelect", "Select")
	case "option":
		return m.Label("editor.studio.infoOption", "Option")
	case "link":
		return m.Label("editor.studio.link", "Link")
	case "divider":
		return m.Label("editor.studio.infoDivider", "Divider")
	}
	return p.name
}

func (r layerPanel) insert() {
	w := r.w
	r.title(w.Host.Messages.Label("editor.studio.infoInsertIn", "Insert in") + "   /   " + w.insertionParent(w.primary()))
	r.hint(r.w.Host.Messages.Label("editor.studio.clickToInsertOrDragA", "Click to insert, or drag a control onto the canvas."))
	for idx := 0; idx < len(layerPresets); idx += 2 {
		a, b := layerPresets[idx], layerPresets[idx+1]
		first, second := a.label(w.Host.Messages), b.label(w.Host.Messages)
		help := w.Host.Messages.Format("editor.studio.infoInsertFirstOrSecondInThe", localization.Args{"first": first, "second": second})
		rows := r.pair(help, first, func() { w.insertPreset(a, w.primary()) }, second, func() { w.insertPreset(b, w.primary()) })
		r.drag(rows[0], func(dest string) { w.insertPreset(a, dest) })
		r.drag(rows[1], func(dest string) { w.insertPreset(b, dest) })
	}
	r.title(r.w.Host.Messages.Label("editor.studio.project", "Project"))
	r.button(r.w.Host.Messages.Label("editor.studio.imagesAndComponents", "Images and components"), r.w.Host.Messages.Label("editor.studio.infoBrowseProjectComponentsStylesheetsAndImages", "Browse project components, stylesheets and images in Assets."), func() { w.showLayers("Assets") })
}

func (w *UIWorkspace) insertPreset(p layerPreset, dest string) {
	n := w.node(w.insertionParent(dest))
	if n != nil && ((p.key == "option" && n.Tag != "select" && n.Tag != "optgroup") || (p.key != "option" && (n.Tag == "select" || n.Tag == "optgroup"))) {
		w.status(w.Host.Messages.Label("editor.studio.useOptionInsideASelectChoose", "Use Option inside a Select. Choose another container for other controls."))
		return
	}
	key := w.newLayerKey(p.key)
	w.insertLayer(dest, key, strings.ReplaceAll(p.markup, "$", key))
}

func (w *UIWorkspace) insertLayer(dest, key, markup string) {
	parent := w.insertionParent(dest)
	if w.edit([]authoring.StudioEdit{{Op: "insert", Parent: parent, Value: markup}}, key) {
		delete(w.layers.folded, parent)
		w.showLayers("Layers")
	}
}

type layerAsset struct{ kind, name, id string }

func (a layerAsset) help(m *localization.Messages) string {
	switch a.kind {
	case "Css":
		return a.name + " - " + m.Label("editor.studio.infoLinkThisStylesheetToTheWhole", "Link this stylesheet to the whole screen.")
	case "Kui":
		return a.name + " - " + m.Label("editor.studio.infoInsertAComponentInstanceAndBind", "Insert a component instance and bind matching screen fields by name and type.")
	default:
		return a.name + " - " + m.Label("editor.studio.infoReplaceAnImageOrInsertA", "Replace an image or insert a new one. Hold Shift for a sliced frame or Alt for a preview backdrop.")
	}
}

func (r layerPanel) assets() {
	w := r.w
	field := r.field(r.w.Host.Messages.Label("editor.studio.search", "Search"), r.w.Host.Messages.Label("editor.studio.infoFilterProjectAssetsByAnyPart", "Filter project assets by any part of their path. Press Enter to search."), w.layers.filter, nil)
	search := func() {
		w.layers.filter = strings.TrimSpace(field.Text())
		w.layers.offset = 0
		w.showLayers("Assets")
	}
	field.Base().AddEvent(ui.EventTypeSubmit, search)
	r.button(r.w.Host.Messages.Label("editor.studio.findAssets", "Find assets"), r.w.Host.Messages.Label("editor.studio.infoShowComponentsStylesheetsAndImagesWhose", "Show components, stylesheets and images whose paths contain the search text."), search)
	r.hint(r.w.Host.Messages.Label("editor.studio.clickOrDragToUseA", "Click or drag to use a component, image or stylesheet."))
	r.hint(r.w.Host.Messages.Label("editor.studio.shiftDropAnImageForA", "Shift + drop an image for a frame. Adjust guides with Slices."))
	r.hint(r.w.Host.Messages.Label("editor.studio.altClickAGameplayImageTo", "Alt + click a gameplay image to preview it behind the UI."))
	if w.shell.backdrop != "" {
		r.button(r.w.Host.Messages.Label("editor.studio.clearPreviewBackdrop", "Clear preview backdrop"), r.w.Host.Messages.Label("editor.studio.infoRemoveTheImageBehindThePreview", "Remove the image behind the preview without changing the screen markup."), func() { w.setBackdrop("") })
	}
	var library []layerAsset
	for _, cc := range w.ed.Cache().List() {
		if cc.Virtual || cc.Missing || !strings.Contains(strings.ToLower(cc.Path), strings.ToLower(w.layers.filter)) {
			continue
		}
		kind := cc.Config.Type
		if cc.IsTexture() && cc.ImportError() == nil {
			kind = "Texture"
		}
		switch kind {
		case "Kui", "Css", "Texture":
			if w.draft == nil || cc.Id() != w.draft.ID() {
				library = append(library, layerAsset{kind, cc.Path, cc.Id()})
			}
		}
	}
	if len(library) == 0 {
		r.hint(r.w.Host.Messages.Label("editor.studio.noMatchingProjectAssets", "No matching project assets."))
		return
	}
	slices.SortFunc(library, func(a, b layerAsset) int {
		if a.kind != b.kind {
			return strings.Compare(a.kind, b.kind)
		}
		return strings.Compare(a.name, b.name)
	})
	const page = 40
	offset := min(w.layers.offset, (len(library)-1)/page*page)
	if len(library) > page {
		r.title(w.Host.Messages.Format("editor.studio.infoFirstLastOfTotal", localization.Args{"first": offset + 1, "last": min(offset+page, len(library)), "total": len(library)}))
		r.pair(r.w.Host.Messages.Label("editor.studio.infoPageThroughTheMatchingProjectAssets", "Page through the matching project assets."), r.w.Host.Messages.Label("editor.studio.previous", "Previous"), func() { w.layers.offset = max(0, offset-page); w.showLayers("Assets") }, r.w.Host.Messages.Label("editor.studio.next", "Next"), func() {
			if offset+page < len(library) {
				w.layers.offset = offset + page
				w.showLayers("Assets")
			}
		})
	}
	group := ""
	for _, a := range library[offset:min(offset+page, len(library))] {
		if group != a.kind {
			group = a.kind
			r.title(map[string]string{"Kui": r.w.Host.Messages.Label("editor.studio.components", "Components"), "Css": r.w.Host.Messages.Label("editor.studio.sharedStyles", "Shared styles"), "Texture": r.w.Host.Messages.Label("editor.studio.images", "Images")}[a.kind])
		}
		b := r.button(path.Base(a.name), a.help(w.Host.Messages), func() { w.useLayerAsset(a, w.primary()) })
		r.drag(b, func(dest string) { w.useLayerAsset(a, dest) })
	}
}

func (w *UIWorkspace) setBackdrop(id string) {
	w.shell.backdrop = id
	w.showLayers("Assets")
	w.render()
}

func (w *UIWorkspace) useLayerAsset(a layerAsset, dest string) {
	switch a.kind {
	case "Css":
		if w.tree.Dependencies[a.id] == ".css" {
			w.status(w.Host.Messages.Label("editor.studio.stylesheetAlreadyLinked", "Stylesheet already linked"))
			return
		}
		w.addDeclaration(`<style src="` + html.EscapeString(a.id) + `"></style>`)
	case "Texture":
		if w.Host.Window.Keyboard.HasAlt() {
			w.setBackdrop(a.id)
			return
		}
		if w.Host.Window.Keyboard.HasShift() && w.node(dest) != nil {
			sliceCSS := "25% fill"
			if cc, err := w.ed.Cache().Read(a.id); err == nil && cc.Config.Texture != nil {
				if ns := cc.Config.Texture.EffectiveNineSlice(""); ns.HasBorders() {
					sliceCSS = ns.BorderImageSliceCSS()
				}
			}
			w.edit([]authoring.StudioEdit{
				{Op: "rule", Key: dest, Name: "border-image-source", Value: `url("` + a.id + `")`},
				{Op: "rule", Key: dest, Name: "border-image-width", Value: "auto"},
				{Op: "rule", Key: dest, Name: "border-image-slice", Value: sliceCSS},
			}, dest)
		} else if n := w.node(dest); n != nil && n.Tag == "img" {
			w.setLayerAttr(dest, "src", a.id)
		} else {
			key := w.newLayerKey("image")
			w.insertLayer(dest, key, `<img key="`+key+`" src="`+html.EscapeString(a.id)+`" style="width: 96px; height: 96px"/>`)
		}
	case "Kui":
		component, err := authoring.OpenStudio(w.project(), a.id)
		if err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		tree, err := kui.Parse(component.Source())
		if err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		key := w.newLayerKey("component")
		markup, err := layerInstance(w.tree, tree, key, a.id)
		if err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		w.insertLayer(dest, key, markup)
	}
}

// Match parent fields by name and type. Required scalar properties get
// editable values. Compound data and textures must come from real inputs.
func layerInstance(parent, component *kui.Document, key, id string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, `<use key="%s" src="%s"`, key, html.EscapeString(id))
	for _, p := range component.Props {
		var v string
		if slices.ContainsFunc(parent.Props, func(q kui.Prop) bool { return q.Name == p.Name && q.Type == p.Type }) {
			v = "{" + p.Name + "}"
		} else if p.Default != nil {
			continue
		} else {
			switch p.Type {
			case "string":
				v = p.Name
			case "enum":
				v = p.Values[0]
			case "number", "integer":
				v = "0"
			case "bool":
				v = "false"
			default:
				return "", fmt.Errorf("add a %s field named %s in Data first", p.Type, p.Name)
			}
		}
		fmt.Fprintf(&b, ` %s="%s"`, strings.ToLower(p.Name), html.EscapeString(v))
	}
	b.WriteString("></use>")
	return b.String(), nil
}

// Embedded styles join the caller's cascade after extraction. Copy only
// class defaults from this subtree, with zero specificity inside its wrapper.
// Keep shared stylesheet references intact. The caller owns theme tokens,
// keyframes and ancestor-dependent layout.
func extractedStyles(css, scope string, classes map[string]bool) string {
	tree, _ := syntax.ParseStylesheet(css)
	var out bytes.Buffer
	var emit func(syntax.Rule)
	emit = func(r syntax.Rule) {
		if r.Block == nil {
			return
		}
		if strings.EqualFold(r.Name, "media") {
			items, _ := syntax.ParseBlock(r.Block.Children)
			start := out.Len()
			out.WriteString(css[r.Span.Start : r.Block.Span.Start+1])
			body := out.Len()
			for _, item := range items {
				if item.Rule != nil {
					emit(*item.Rule)
				}
			}
			if out.Len() == body {
				out.Truncate(start)
			} else {
				out.WriteString("}\n")
			}
			return
		}
		if r.Name != "" {
			return
		}
		var selectors []string
		for _, sel := range syntax.Split(r.Prelude, syntax.Comma) {
			if len(sel) < 2 || sel[0].Raw != "." || sel[1].Kind != syntax.Ident || !classes[sel[1].Text] {
				continue
			}
			if len(sel) != 2 && (len(sel) != 4 || sel[2].Kind != syntax.Colon || sel[3].Kind != syntax.Ident) {
				continue
			}
			selectors = append(selectors, ":where(."+scope+" "+syntax.Text(sel[:2])+")"+syntax.Text(sel[2:]))
		}
		if len(selectors) > 0 {
			out.WriteString(strings.Join(selectors, ", "))
			out.WriteString(" " + r.Block.Raw + "\n")
		}
	}
	for _, rule := range tree.Rules {
		emit(rule)
	}
	return out.String()
}

// A component gets its own source file, including its data contract.
// The saved asset outlives undo on the separate instance replacement.
func extractedLayer(source, key string) (string, *kui.Element, error) {
	tree, err := kui.Parse(source)
	if err != nil {
		return "", nil, err
	}
	for _, n := range tree.Nodes {
		if n.Key != key || n.Parent == "" {
			continue
		}
		if _, slot := n.Attrs["slot"]; slot {
			return "", nil, fmt.Errorf("extract the slot's content instead of its assignment")
		}
		root := authoring.StudioKey(tree, "componentRoot")
		digest := sha256.Sum256([]byte(key + "\x00" + source))
		scope := fmt.Sprintf("component-%x", digest[:6])
		classes := map[string]bool{}
		for _, child := range tree.Nodes {
			if child.Start >= n.Start && child.End <= n.End {
				for _, name := range strings.Fields(child.Attrs["class"]) {
					classes[name] = true
				}
			}
		}
		var header strings.Builder
		at := 0
		for _, sheet := range tree.Styles {
			if sheet.Attrs["src"] != "" {
				continue
			}
			header.WriteString(source[at:sheet.Start])
			if css := extractedStyles(source[sheet.Inner:sheet.Close], scope, classes); css != "" {
				header.WriteString("<style>\n" + css + "</style>")
			}
			at = sheet.End
		}
		header.WriteString(source[at:tree.Nodes[0].Start])
		out := header.String() + `<body key="` + root + `" class="` + scope + `">` + source[n.Start:n.End] + "</body>\n</kui>"
		return out, n, nil
	}
	return "", nil, fmt.Errorf("choose a child of the screen")
}

func (w *UIWorkspace) saveComponent(key, name string) {
	if w.playing {
		w.status(w.Host.Messages.Label("editor.studio.pausePlaybackBeforeCreatingAComponent", "Pause playback before creating a component."))
		return
	}
	name = strings.TrimSuffix(strings.TrimSpace(name), ".kui")
	if name == "" || strings.ContainsAny(name, "/\\") {
		w.status(w.Host.Messages.Label("editor.studio.enterAComponentFilename", "Enter a component filename"))
		return
	}
	snapshot, err := w.StudioSnapshot()
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	s := snapshot.Document
	file := path.Join(path.Dir(s.Path()), name+".kui")
	if w.EditingUI(file) || strings.EqualFold(file, s.Path()) {
		w.status(w.Host.Messages.Label("editor.studio.useANewComponentFilename", "Use a new component filename"))
		return
	}
	src, n, err := extractedLayer(s.Source(), key)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	c, err := authoring.NewStudio(w.project(), file, src)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	if _, err = c.Compile(w.project(), snapshot.Data); err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	component, err := kui.Parse(src)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	// Preflight the full replacement (including slot, property and action
	// contracts) before a new asset can reach disk.
	previewID := "previewComponent"
	for w.tree.Dependencies[previewID] != "" || slices.Contains(s.Dependencies(), previewID) {
		previewID += "2"
	}
	pending, err := layerInstance(w.tree, component, key, previewID)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	replace := func(instance string) string { return s.Source()[:n.Start] + instance + s.Source()[n.End:] }
	if _, err = kui.Compile(replace(pending), snapshot.Data, func(id string) (string, error) {
		if id == previewID {
			return src, nil
		}
		return s.Resolve(id)
	}); err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.ed.BlurInterface()
	_, err = confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: w.Host.Messages.Label("editor.studio.saveComponentAsTitle", "Save component as"), Description: w.Host.Messages.Format("editor.studio.createFileWithTheCurrentStyles", localization.Args{"file": file, "key": key}),
		ConfirmText: w.Host.Messages.Label("editor.studio.saveComponent", "Save component"), CancelText: w.Host.Messages.Label("editor.studio.cancel", "Cancel"), OnCancel: w.ed.FocusInterface, OnConfirm: func() {
			w.ed.FocusInterface()
			now, e := w.StudioSnapshot()
			if e != nil || w.playing || w.EditingUI(file) || now.Document.Revision() != s.Revision() || now.Document.Path() != s.Path() || !reflect.DeepEqual(snapshot.Data, now.Data) {
				w.status(w.Host.Messages.Label("editor.studio.documentChangedSelectTheComponentAgain", "Document changed. Select the component again."))
				return
			}
			if e = s.Check(w.project()); e != nil {
				w.status(studioDiagnostic(w.Host.Messages, e.Error()))
				return
			}
			id, e := c.Save(w.project(), c.Revision())
			if e != nil {
				w.status(studioDiagnostic(w.Host.Messages, e.Error()))
				return
			}
			w.ed.Events().OnContentAdded.Execute([]string{id})
			instance, e := layerInstance(w.tree, component, key, id)
			if e != nil {
				w.status(w.Host.Messages.Label("editor.studio.infoSaved", "Saved") + " " + file + ". " + studioDiagnostic(w.Host.Messages, e.Error()))
				return
			}
			if !w.edit([]authoring.StudioEdit{{Op: "replace", Value: replace(instance)}}, key) {
				w.status(w.Host.Messages.Label("editor.studio.infoSaved", "Saved") + " " + file + ". " + w.Host.Messages.Label("editor.studio.reportRetained", "Original layer retained. Insert the component from Assets."))
			}
		},
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
	}
}
