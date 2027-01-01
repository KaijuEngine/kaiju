package content_workspace

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func (w *ContentWorkspace) el(id string) *document.Element {
	e, ok := w.Doc.GetElementById(id)
	if !ok {
		panic("missing Content workspace element: " + id)
	}
	return e
}

func (w *ContentWorkspace) setActive(e *document.Element, base, active string, on bool) {
	if on {
		w.Doc.SetElementClassesWithoutApply(e, base, active)
	} else {
		w.Doc.SetElementClassesWithoutApply(e, base)
	}
}

// Reuse rows when navigating, keeping the first child as the hidden template.
func (w *ContentWorkspace) rows(t *document.Element, count int) []*document.Element {
	return templateRows(w.Doc, t, count)
}

func templateRows(doc *document.Document, t *document.Element, count int) []*document.Element {
	t.UI.Hide()
	parent := t.Parent.Value()
	for len(parent.Children) > count+1 {
		doc.RemoveElementWithoutApplyStyles(parent.Children[len(parent.Children)-1])
	}
	if n := count + 1 - len(parent.Children); n > 0 {
		doc.DuplicateElementRepeatWithoutApplyStyles(t, n)
	}
	rows := parent.Children[1:]
	for _, row := range rows {
		row.UI.Show()
	}
	return rows
}

// TypeIcon returns the Material Icons glyph for an asset type.
func TypeIcon(name string) string { return common_workspace.TypeIcon(name) }

func (w *ContentWorkspace) setEntryType(e *document.Element, name string) {
	icon := TypeIcon(name)
	e.Children[0].Children[1].InnerLabel().SetText(icon)
	e.Children[2].InnerLabel().SetText(icon)
	e.Children[4].InnerLabel().SetText(CategoryCaption(w.Host.Messages, name))
}

func entryPreview(e *document.Element) *document.Element {
	return e.Children[0].Children[0]
}

func (w *ContentWorkspace) setPreview(e *document.Element, tex *rendering.Texture) {
	if tex != nil {
		entryPreview(e).UIPanel.SetBackground(tex)
	}
	w.setActive(e.Children[0], "art", "ready", tex != nil)
	w.Doc.ApplySubtreeStyles(e.Children[0])
	if len(w.selectedContent) == 1 && w.selectedContent[0] == e {
		w.showDetailPreview(e)
	}
}

func (w *ContentWorkspace) showDetailPreview(entry *document.Element) {
	hero := w.el("hero")
	ready := entry.Children[0].HasClass("ready")
	if ready {
		src := entryPreview(entry)
		dst := w.el("detailPreview")
		dst.UIPanel.SetBackground(src.UIPanel.Background())
		if entry.Attribute("data-type") == "svg" {
			dst.UIPanel.SetUseBlending(true)
		}
		dst.UI.ShaderData().BorderLen = matrix.Vec2Zero()
		dst.UI.ShaderData().UVs = src.UI.ShaderData().UVs
	} else {
		w.el("detailIcon").InnerLabel().SetText(entry.Children[2].InnerLabel().Text())
	}
	w.setActive(hero, "hero", "ready", ready)
	w.Doc.ApplySubtreeStyles(hero)
}

func (w *ContentWorkspace) sortEntries(e *document.Element) {
	w.sortBy = e.UI.ToSelect().Value()
	w.orderEntries()
	w.Doc.ApplyStyles()
	w.contentList.UIPanel.ResetScroll()
}

func (w *ContentWorkspace) reverseSort(e *document.Element) {
	w.descending = !w.descending
	arrow := "\ue5d8"
	if w.descending {
		arrow = "\ue5db"
	}
	e.UI.ToButton().Label().SetText(arrow)
	w.sortEntries(w.el("sortBy"))
}

type sortKey struct {
	name, kind     string
	size, modified int64
}

// Stat each source at most once per sort and only for disk-based columns.
// Submeshes follow their parent in source order in both directions.
func (w *ContentWorkspace) orderEntries() {
	keys := make(map[string]sortKey)
	for _, e := range w.contentList.Children {
		if e == w.entryTemplate || e.Attribute("data-parent-id") != "" {
			continue
		}
		id := w.contentEntryId(e)
		cc, err := w.cache.Read(id)
		if err != nil {
			continue
		}
		key := sortKey{name: strings.ToLower(cc.Config.Name), kind: cc.Config.Type}
		if w.sortBy == "size" || w.sortBy == "modified" {
			if st, err := w.pfs.Stat(cc.Path); err == nil {
				key.size = st.Size()
				key.modified = st.ModTime().UnixNano()
			}
		}
		keys[id] = key
	}
	w.Doc.SortChildrenWithoutApply(w.contentList, func(a, b *document.Element) int {
		if a == b {
			return 0
		}
		if a == w.entryTemplate {
			return -1
		}
		if b == w.entryTemplate {
			return 1
		}
		x, y := w.contentEntryId(a), w.contentEntryId(b)
		if x == y {
			return cmp.Compare(a.Attribute("data-parent-id"), b.Attribute("data-parent-id"))
		}
		l, r := keys[x], keys[y]
		order := 0
		switch w.sortBy {
		case "type":
			order = cmp.Compare(l.kind, r.kind)
		case "size":
			order = cmp.Compare(l.size, r.size)
		case "modified":
			order = cmp.Compare(l.modified, r.modified)
		}
		order = cmp.Or(order, cmp.Compare(l.name, r.name), cmp.Compare(x, y))
		if w.descending {
			return -order
		}
		return order
	})
}

func (w *ContentWorkspace) showTagInput(*document.Element) {
	w.el("addTag").UI.Hide()
	w.info.newTagInput.UI.Show()
	w.info.newTagInput.UI.ToInput().Focus()
	w.revealTagControl(w.info.newTagInput)
}

// The input and the chip can have different heights. Measure the replacement
// before asking the independently scrolling inspector to reveal it.
func (w *ContentWorkspace) revealTagControl(target *document.Element) {
	if target.UI.IsActive() {
		w.Doc.Clean()
		w.info.tagList.Parent.Value().UIPanel.ScrollToChild(target.UI)
	}
}

func (w *ContentWorkspace) showRightPanel() {
	if len(w.selectedContent) == 0 {
		w.hideRightPanel()
		return
	}
	first := w.selectedContent[0]
	cc, err := w.cache.Read(w.contentEntryId(first))
	if err != nil {
		w.clearSelection()
		return
	}
	w.rightBody.UI.Show()
	multi := len(w.selectedContent) > 1
	w.info.multiSelectNote.UI.SetVisibility(multi)
	w.el("identity").UI.SetVisibility(!multi)
	w.info.newTagHint.UI.Hide()
	w.el("tagError").UI.Hide()
	w.info.newTagInput.UI.ToInput().SetTextWithoutEvent("")
	w.info.newTagInput.UI.Hide()
	w.el("addTag").UI.Show()
	tags := cc.Config.Tags.ToSlice()
	if multi {
		note := fmt.Sprintf("%d assets selected", len(w.selectedContent))
		if m := w.Host.Messages; m != nil {
			note = m.Format("editor.content.assetsSelected", localization.Args{"count": len(w.selectedContent)})
		}
		w.info.multiSelectNote.InnerLabel().SetText(note)
		w.el("tagTitle").InnerLabel().SetText(w.Host.Messages.Label("editor.content.sharedTags", "Shared tags"))
		for _, id := range w.selectedIds()[1:] {
			other, err := w.cache.Read(id)
			if err != nil {
				w.clearSelection()
				return
			}
			tags = slices.DeleteFunc(tags, func(tag string) bool { return !other.Config.Tags.Contains(tag) })
		}
		w.audio.audioPlayer.UI.Hide()
	} else {
		w.el("tagTitle").InnerLabel().SetText(w.Host.Messages.Label("editor.content.tags", "Tags"))
		w.info.nameInput.UI.ToInput().SetTextWithoutEvent(cc.Config.Name)
		w.el("sourcePath").InnerLabel().SetText(cc.Path)
		w.el("entryType").InnerLabel().SetText(CategoryCaption(w.Host.Messages, cc.Config.Type))
		size, date := "—", "—"
		if st, err := w.pfs.Stat(cc.Path); err == nil {
			size = sourceSize(st.Size())
			date = st.ModTime().Format("Jan 2, 2006")
			switch w.Host.Messages.Locale() {
			case "pt-BR", "es", "it", "fr":
				date = st.ModTime().Format("02/01/2006")
			case "de":
				date = st.ModTime().Format("02.01.2006")
			}
		}
		if cc.Missing {
			size = w.Host.Messages.Label("editor.content.missing", "Missing")
		}
		w.el("entrySize").InnerLabel().SetText(size)
		w.el("entryModified").InnerLabel().SetText(date)
		w.showDetailPreview(first)
		w.showSVGDetails(cc)
		w.showTextureFilter(cc)
		w.showTextureSpriteSettings(cc)
		w.showVirtualizedGeometry(cc)
		w.audio.setAudioPanelVisibility(first)
	}
	showTagChips(w.Doc, w.info.entryTagTemplate, tags)
}

func (w *ContentWorkspace) showSVGDetails(cc db.CachedContent) {
	meta, ok := cc.SVGMetadata()
	err := cc.ImportError()
	invalid := cc.Config.Type == (db.SVG{}).TypeName() && err != nil
	w.el("svgError").UI.SetVisibility(invalid)
	w.el("svgMetadata").UI.SetVisibility(ok && !cc.Missing && !invalid)
	if invalid {
		// XML errors may quote very long author-supplied names.
		w.el("svgError").InnerLabel().SetText(w.Host.Messages.FormatLabel("editor.content.invalidSvgDetail", "Invalid SVG · {reason}", localization.Args{"reason": fmt.Sprintf("%.320s", svgDiagnostic(w.Host.Messages, err))}))
	}
	if !ok || cc.Missing || invalid {
		return
	}
	length := func(value matrix.Float, unit string, specified bool) string {
		if !specified {
			return "auto"
		}
		return fmt.Sprintf("%g%s", value, unit)
	}
	width := length(meta.Width, meta.WidthUnit, meta.HasWidth)
	height := length(meta.Height, meta.HeightUnit, meta.HasHeight)
	w.el("svgDimensions").InnerLabel().SetText(width + " × " + height)
	viewBox := w.Host.Messages.Label("editor.content.unspecified", "Unspecified")
	if meta.HasViewBox {
		v := meta.ViewBox
		viewBox = fmt.Sprintf("%g %g %g %g", v[0], v[1], v[2], v[3])
	}
	w.el("svgViewBox").InnerLabel().SetText(viewBox)
}

func showTagChips(doc *document.Document, template *document.Element, tags []string) {
	slices.Sort(tags)
	for idx, row := range templateRows(doc, template, len(tags)) {
		row.Children[0].InnerLabel().SetText(tags[idx])
		row.Children[1].SetAttribute("data-tag", tags[idx])
	}
	doc.ApplySubtreeStyles(template.Parent.Value())
}

func sourceSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

func (w *ContentWorkspace) moreActions(*document.Element) {
	if len(w.selectedContent) == 0 {
		return
	}
	var options []context_menu.ContextMenuOption
	if len(w.selectedContent) == 1 {
		options = w.referenceActions(w.selectedContent[0])
	}
	options = append(options, context_menu.ContextMenuOption{
		Label:       w.Host.Messages.Label("editor.content.deletePrompt", "Delete…"),
		Destructive: true,
		Call:        func() { w.clickDelete(nil) },
	})
	w.editor.BlurInterface()
	if _, err := context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.editor.FocusInterface); err != nil {
		w.editor.FocusInterface()
	}
}
