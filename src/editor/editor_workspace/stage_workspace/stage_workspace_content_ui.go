/******************************************************************************/
/* stage_workspace_content_ui.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"weak"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

type WorkspaceContentUI struct {
	workspace          weak.Pointer[StageWorkspace]
	doc                *document.Document
	typeFilters        klib.Set[string]
	typeFiltersDisable klib.Set[string]
	tagFilters         klib.Set[string]
	tagFiltersDisable  klib.Set[string]
	query              string
	contentArea        *document.Element
	contentPreviewArea *document.Element
	filterArea         *document.Element
	collapsed          bool
	dragPreview        *document.Element
	entryTemplate      *document.Element
	contentLoader      content_workspace.BatchedContentLoader
	tooltip            content_workspace.EntryTooltip
}

type StageDragContent struct {
	cui        *WorkspaceContentUI
	id         string
	key        string
	spriteKey  string
	spriteClip string
	terrain    bool
}

func (d StageDragContent) MeshRef() string {
	if d.key == "" {
		return d.id
	}
	return kaiju_mesh.MeshRefString(d.id, d.key)
}

func (d StageDragContent) DragUpdate() {
	defer tracing.NewRegion("HierarchyEntityDragData.DragUpdate").End()
	w := d.cui.workspace.Value()
	mp := w.Host.Window.NavigationPosition()
	ps := d.cui.dragPreview.UI.Layout().PixelSize()
	d.cui.dragPreview.UI.Layout().SetOffset(float32(mp.X()-ps.X()*0.5), float32(mp.Y()-ps.Y()*0.5))
}

func (cui *WorkspaceContentUI) setupFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"toggleShelf":       func(*document.Element) { cui.workspace.Value().ToggleContentPanel() },
		"toggleFilters":     cui.toggleFilters,
		"closeFilters":      func(*document.Element) { cui.filterArea.UI.Hide() },
		"setShelfView":      cui.setShelfView,
		"inputFilter":       cui.inputFilter,
		"clearFilters":      cui.clearFilters,
		"searchFilters":     cui.searchFilters,
		"clickFilter":       cui.clickFilter,
		"dblClickEntry":     cui.dblClickEntry,
		"entryDragStart":    cui.entryDragStart,
		"entryMouseEnter":   cui.tooltip.Enter,
		"entryMouseMove":    cui.tooltip.Move,
		"entryMouseLeave":   cui.tooltip.Leave,
		"rightClickContent": cui.rightClickContent,
		"toggleMeshEntry":   cui.toggleMeshEntry,
	}
}

func (cui *WorkspaceContentUI) setup(w *StageWorkspace, edEvts *editor_events.EditorEvents) {
	defer tracing.NewRegion("WorkspaceContentUI.setup").End()
	cui.workspace = weak.Make(w)
	cui.typeFilters = klib.NewSet[string]()
	cui.typeFiltersDisable = klib.NewSet[string]()
	cui.tagFilters = klib.NewSet[string]()
	cui.tagFiltersDisable = klib.NewSet[string]()
	cui.doc = w.contentDoc
	for _, row := range cui.doc.GetElementsByClass("filterBtn") {
		if typ := row.Attribute("data-type"); typ != "" {
			row.InnerLabel().SetText(content_workspace.CategoryCaption(w.messages(), typ))
		}
	}
	cui.contentLoader.Configure(w.Host, content_workspace.DefaultContentLoadBatchSize, cui.addContentBatch)
	cui.contentArea, _ = cui.doc.GetElementById("contentArea")
	cui.contentPreviewArea, _ = cui.doc.GetElementById("contentPreviewArea")
	cui.filterArea, _ = cui.doc.GetElementById("filterArea")
	cui.dragPreview, _ = cui.doc.GetElementById("dragPreview")
	cui.entryTemplate, _ = cui.doc.GetElementById("entryTemplate")
	cui.tooltip.Init(&w.UiMan, w.ed.Cache())
	edEvts.OnContentAdded.Add(cui.addContent)
	edEvts.OnContentRemoved.Add(cui.removeContent)
	edEvts.OnContentRefreshed.Add(func(ids []string) {
		if len(ids) > 0 {
			cui.removeContent(ids)
			cui.addContentBatch(ids)
		}
	})
	edEvts.OnContentRenamed.Add(cui.renameContent)
	edEvts.OnContentPreviewGenerated.Add(cui.contentPreviewGenerated)
	edEvts.OnNewTagAdded.Add(cui.handleNewFilterTag)
	edEvts.OnTagNoLongerInUse.Add(cui.handleTagNoLongerInUse)
}

func (cui *WorkspaceContentUI) element(id string) *document.Element {
	el, _ := cui.doc.GetElementById(id)
	return el
}

func (cui *WorkspaceContentUI) setShelfView(e *document.Element) {
	cui.contentLoader.InvalidateTiles()
	if cui.collapsed {
		cui.workspace.Value().ToggleContentPanel()
	}
	for _, id := range []string{"gridView", "listView"} {
		button := cui.element(id)
		classes := []string{"icon"}
		if button == e {
			classes = append(classes, "active")
		}
		cui.doc.SetElementClassesWithoutApply(button, classes...)
	}
	if e.Attribute("id") == "listView" {
		cui.doc.SetElementClasses(cui.contentPreviewArea, "list")
	} else {
		cui.doc.SetElementClasses(cui.contentPreviewArea)
	}
	cui.contentPreviewArea.UIPanel.ResetScroll()
}

func (cui *WorkspaceContentUI) layout(full bool) {
	classes := []string{}
	if full {
		classes = append(classes, "full")
	}
	cui.doc.SetElementClassesWithoutApply(cui.filterArea, classes...)
	if cui.collapsed {
		classes = append(classes, "closed")
	}
	cui.doc.SetElementClasses(cui.contentArea, classes...)
	cui.filterArea.UI.Hide()
	cui.contentPreviewArea.UI.SetVisibility(!cui.collapsed)
	if cui.collapsed {
		cui.element("shelfArrow").InnerLabel().SetText("\ue5ce")
	} else {
		cui.element("shelfArrow").InnerLabel().SetText("\ue5cf")
	}
	cui.runFilter()
}

func (cui *WorkspaceContentUI) open() {
	defer tracing.NewRegion("WorkspaceContentUI.open").End()
	cui.element("tagTemplate").UI.Hide()
	cui.filterArea.UI.Hide()
	cui.entryTemplate.UI.Hide()
	cui.dragPreview.UI.Hide()
	cui.tooltip.Hide()
	cui.runFilter()
}

func (cui *WorkspaceContentUI) deactivateDocumentWhenWorkspaceClosed() {
	w := cui.workspace.Value()
	if w == nil || w.isOpen || cui.doc == nil {
		return
	}
	cui.doc.Deactivate()
}

func (cui *WorkspaceContentUI) addContent(ids []string) {
	defer tracing.NewRegion("WorkspaceContentUI.addContent").End()
	cui.contentLoader.Enqueue(ids)
}

func (cui *WorkspaceContentUI) addContentBatch(ids []string) {
	defer tracing.NewRegion("WorkspaceContentUI.addContentBatch").End()
	if len(ids) == 0 {
		return
	}
	w := cui.workspace.Value()
	w.removeFtde()
	ccAll := make([]content_database.CachedContent, 0, len(ids))
	for i := range ids {
		if _, ok := cui.doc.GetElementById(ids[i]); !ok {
			cc, err := w.ed.Cache().Read(ids[i])
			if err != nil {
				slog.Error("failed to read the cached content", "id", ids[i], "error", err)
				continue
			}
			if !cc.Missing && cc.ImportError() == nil {
				ccAll = append(ccAll, cc)
				if !cc.IsTexture() {
					cui.contentLoader.DeferPreview(cc.Id())
				}
			}
		}
	}
	cpys := cui.doc.DuplicateElementRepeatWithoutApplyStyles(cui.entryTemplate, len(ccAll))
	for i := range cpys {
		cc := &ccAll[i]
		cui.doc.SetElementIdWithoutApplyStyles(cpys[i], cc.Id())
		cpys[i].SetAttribute("data-content-id", cc.Id())
		cpys[i].SetAttribute("data-mesh-key", "")
		cpys[i].SetAttribute("data-type", strings.ToLower(cc.Config.Type))
		cpys[i].SetAttribute("data-expanded", "false")
		lbl := cpys[i].Children[1].Children[0].UI.ToLabel()
		lbl.SetText(cc.Config.Name)
		cpys[i].Children[4].InnerLabel().SetText(content_workspace.CategoryCaption(cpys[i].UI.Host().Messages, cc.Config.Type))
		cui.loadEntryImage(cpys[i], cc)
		cpys[i].Children[2].InnerLabel().SetText(content_workspace.TypeIcon(cc.Config.Type))
		submeshes := meshSubmeshes(cc.Config.Mesh)
		hasExpandable := len(submeshes) > 1 || content_workspace.HasExpandableSprites(cc)
		cpys[i].SetAttribute("data-has-submeshes", fmt.Sprintf("%t", hasExpandable))
		cui.setMeshExpandVisible(cpys[i], hasExpandable)
	}
	cui.doc.ApplyStyles()
	cui.runFilter()
	cui.deactivateDocumentWhenWorkspaceClosed()
}

func (cui *WorkspaceContentUI) setupSubmeshEntry(e *document.Element, cc *content_database.CachedContent, submesh content_database.MeshSubmeshConfig) {
	cui.doc.SetElementIdWithoutApplyStyles(e, stageSubmeshElementId(cc.Id(), submesh.Key))
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-mesh-key", submesh.Key)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	cui.doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].Children[0].UI.ToLabel().SetText(meshStageName(submesh.Name, submesh.Key))
	cui.setMeshExpandVisible(e, false)
	cui.setSubmeshEntryIcon(e)
}

func (cui *WorkspaceContentUI) setupSpriteChildEntry(e *document.Element, cc *content_database.CachedContent, tex *rendering.Texture, isTransparent bool, sp textures.SpriteRect) {
	cui.doc.SetElementIdWithoutApplyStyles(e, cc.Id()+"#sprite:"+sp.Key)
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-sprite-key", sp.Key)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	cui.doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].Children[0].UI.ToLabel().SetText(sp.Name)
	e.Children[4].InnerLabel().SetText("Sprite")
	cui.setMeshExpandVisible(e, false)
	content_workspace.ApplySpriteUVPreview(e.Children[0].UIPanel, tex, isTransparent, sp)
}

func (cui *WorkspaceContentUI) setupAnimChildEntry(e *document.Element, cc *content_database.CachedContent, tex *rendering.Texture, isTransparent bool, anim textures.SpriteAnimation) {
	cui.doc.SetElementIdWithoutApplyStyles(e, cc.Id()+"#clip:"+anim.Name)
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-sprite-clip", anim.Name)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	cui.doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].Children[0].UI.ToLabel().SetText(fmt.Sprintf("%s (%df)", anim.Name, len(anim.Frames)))
	e.Children[4].InnerLabel().SetText(e.UI.Host().Messages.Label("editor.stage.ui.clip", "Clip"))
	cui.setMeshExpandVisible(e, false)
	if len(anim.Frames) > 0 && cc.Config.Texture != nil {
		if sp, ok := cc.Config.Texture.SpriteByKey(anim.Frames[0].SpriteKey); ok {
			content_workspace.ApplySpriteUVPreview(e.Children[0].UIPanel, tex, isTransparent, sp)
		}
	}
}

func (cui *WorkspaceContentUI) setSubmeshEntryIcon(e *document.Element) {
	tex, err := cui.workspace.Value().Host.TextureCache().TextureWithPriority(
		fmt.Sprintf("editor/textures/icons/%s.png", (content_database.Mesh{}).TypeName()),
		textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
	if err != nil {
		return
	}
	e.Children[0].UI.ToPanel().SetBackground(tex)
	e.Children[2].InnerLabel().SetText(content_workspace.TypeIcon("Mesh"))
}

func (cui *WorkspaceContentUI) setMeshExpandVisible(e *document.Element, visible bool) {
	if len(e.Children) <= 3 {
		return
	}
	if visible {
		e.Children[3].UI.Show()
	} else {
		e.Children[3].UI.Hide()
	}
}

func (cui *WorkspaceContentUI) removeContent(ids []string) {
	defer tracing.NewRegion("WorkspaceContentUI.removeContent").End()
	w := cui.workspace.Value()
	if w == nil {
		slog.Warn("WorkspaceContentUI.removeContent called but workspace is nil")
		return
	}
	content_workspace.RemoveContentEntries(cui.doc.GetElementsByGroup("entry"), ids, cui.doc.RemoveElementWithoutApplyStyles)
	cui.doc.ApplyStyles()
	cui.runFilter()
}

func (cui *WorkspaceContentUI) renameContent(id string) {
	w := cui.workspace.Value()
	if w == nil {
		slog.Warn("WorkspaceContentUI.removeContent called but workspace is nil")
		return
	}
	cc, err := w.ed.Cache().Read(id)
	if err != nil {
		slog.Warn("failed to find the matching stage content", "id", id, "error", err)
		return
	}
	if e, ok := cui.doc.GetElementById(id); ok {
		e.Children[1].Children[0].UI.ToLabel().SetText(cc.Config.Name)
	}
}

func (cui *WorkspaceContentUI) contentPreviewGenerated(id string) {
	defer tracing.NewRegion("WorkspaceContentUI.contentPreviewGenerated").End()
	w := cui.workspace.Value()
	ref := kaiju_mesh.ParseMeshRef(id)
	elementId := ref.Asset
	if ref.Key != "" {
		elementId = stageSubmeshElementId(ref.Asset, ref.Key)
	}
	elm, ok := cui.doc.GetElementById(elementId)
	if !ok {
		return
	}
	tex, err := w.ed.ContentPreviewer().LoadPreviewImage(id)
	if err != nil {
		switch elm.Attribute("data-type") {
		case "stage":
			tex, err = w.Host.TextureCache().Texture("editor/textures/icons/Stage.png", textures.TextureFilterLinear)
		case "terrain":
			tex, err = w.Host.TextureCache().Texture("editor/textures/icons/file.png", textures.TextureFilterLinear)
		}
	}
	if err != nil {
		return
	}
	img := elm.Children[0].UI.ToPanel()
	img.SetBackground(tex)
	cui.deactivateDocumentWhenWorkspaceClosed()
}

func (cui *WorkspaceContentUI) loadEntryImage(e *document.Element, cc *content_database.CachedContent) {
	defer tracing.NewRegion("WorkspaceContentUI.loadEntryImage").End()
	img := e.Children[0].UI.ToPanel()
	w := cui.workspace.Value()
	if cc.IsTexture() && cc.ImportError() == nil {
		// goroutine
		go func() {
			tex, err := content_workspace.LoadTileTexture(w.Host.TextureCache(), cc)
			if err != nil {
				slog.Error("failed to load the texture", "id", cc.Id(), "error", err)
				return
			}
			// This has to happen before delayed create to have access to the texture data
			isTransparent := cc.Config.Type == "SVG" || tex.ReadPendingDataForTransparency()
			w.Host.RunOnMainThread(func() {
				// A source refresh can replace the tile during rasterization.
				if current, ok := cui.doc.GetElementById(cc.Id()); !ok || current != e {
					return
				}
				img.SetBackground(tex)
				if isTransparent {
					img.SetUseBlending(true)
				}
			})
		}()
	}
}

func (cui *WorkspaceContentUI) inputFilter(e *document.Element) {
	defer tracing.NewRegion("WorkspaceContentUI.inputFilter").End()
	cui.query = strings.ToLower(e.UI.ToInput().Text())
	cui.runFilter()
}

func (cui *WorkspaceContentUI) clearFilters(*document.Element) {
	cui.query = ""
	cui.element("shelfSearch").UI.ToInput().SetTextWithoutEvent("")
	clear(cui.typeFilters)
	clear(cui.typeFiltersDisable)
	clear(cui.tagFilters)
	clear(cui.tagFiltersDisable)
	for _, id := range []string{"typeFilterList", "tagFilterList"} {
		for _, row := range cui.element(id).Children {
			if row.HasClass("selected") || row.HasClass("inverted") {
				cui.doc.SetElementClassesWithoutApply(row, "filterBtn")
				cui.doc.ApplySubtreeStyles(row)
			}
		}
	}
	search := cui.element("filterSearch")
	search.UI.ToInput().SetTextWithoutEvent("")
	cui.searchFilters(search)
	cui.runFilter()
}

func (cui *WorkspaceContentUI) toggleFilters(*document.Element) {
	if cui.filterArea.UI.IsActive() {
		cui.filterArea.UI.Hide()
		return
	}
	w := cui.workspace.Value()
	if cui.collapsed {
		w.ToggleContentPanel()
	}
	cui.filterArea.UI.Show()
	search := cui.element("filterSearch")
	search.UI.ToInput().SetTextWithoutEvent("")
	cui.searchFilters(search)
	// The filter button takes focus after its click handler returns.
	w.Host.RunNextFrame(func() {
		if elementIsActive(search) {
			search.UI.ToInput().Focus()
		}
	})
}

func (cui *WorkspaceContentUI) searchFilters(e *document.Element) {
	defer tracing.NewRegion("WorkspaceContentUI.searchFilters").End()
	q := strings.ToLower(strings.TrimSpace(e.UI.ToInput().Text()))
	matchList := func(list *document.Element, attr string) bool {
		found := false
		for _, row := range list.Children {
			name := row.Attribute(attr)
			match := name != "" && (strings.Contains(strings.ToLower(name), q) || (attr == "data-type" && strings.Contains(strings.ToLower(row.InnerLabel().Text()), q)))
			row.UI.SetVisibility(match)
			found = found || match
		}
		list.UIPanel.ResetScroll()
		return found
	}
	types, tags := cui.element("typeFilterList"), cui.element("tagFilterList")
	hasTypes := matchList(types, "data-type")
	hasTags := matchList(tags, "data-tag")
	types.UI.SetVisibility(hasTypes || !hasTags)
	tags.UI.SetVisibility(hasTags)
	cui.element("tagHeading").UI.SetVisibility(hasTypes && hasTags)
	m := types.UI.Host().Messages
	heading := m.Label("editor.stage.assetType", "Asset type")
	if !hasTypes && hasTags {
		heading = m.Label("editor.stage.tags", "Tags")
	} else if !hasTypes {
		heading = m.Label("editor.stage.noFilters", "No matching filters")
	}
	cui.element("filterHeading").InnerLabel().SetText(heading)
}

func (cui *WorkspaceContentUI) runFilter() {
	cui.contentLoader.InvalidateTiles()
	defer tracing.NewRegion("WorkspaceContentUI.runFilter").End()
	w := cui.workspace.Value()
	button := cui.element("filterToggle")
	filtered := len(cui.typeFilters)+len(cui.tagFilters)+len(cui.typeFiltersDisable)+len(cui.tagFiltersDisable) > 0
	cui.element("clearShelfFilters").UI.SetVisibility(filtered || cui.query != "")
	if button.HasClass("active") != filtered {
		if filtered {
			cui.doc.SetElementClassesWithoutApply(button, "icon", "active")
		} else {
			cui.doc.SetElementClassesWithoutApply(button, "icon")
		}
		cui.doc.ApplySubtreeStyles(button)
	}
	entries := cui.doc.GetElementsByGroup("entry")
	count := 0
	for i := range entries {
		e := entries[i]
		id, _ := stageContentEntryRef(e)
		if id == "entryTemplate" {
			continue
		}
		hide := content_workspace.ShouldHideContent(id, cui.typeFiltersDisable, cui.tagFiltersDisable, w.ed.Cache())
		visible := false
		if !hide && content_workspace.ShouldShowContent(cui.query, id, cui.typeFilters, cui.tagFilters, w.ed.Cache()) {
			if parentId := e.Attribute("data-parent-id"); parentId != "" {
				parent, ok := cui.doc.GetElementById(parentId)
				if ok && parent.Attribute("data-expanded") == "true" {
					visible = true
				}
			} else {
				visible = true
			}
		}
		if visible && e.Attribute("data-parent-id") == "" {
			count++
		}
		e.UI.SetVisibility(visible)
		cui.setMeshExpandVisible(e, visible && e.Attribute("data-parent-id") == "" && e.Attribute("data-has-submeshes") == "true")
	}
	caption := fmt.Sprintf("%d assets", count)
	if count == 1 {
		caption = "1 asset"
	}
	if w.Host.Messages != nil {
		caption = w.Host.Messages.Plural("editor.assets", count, nil)
	}
	cui.element("assetCount").InnerLabel().SetText(caption)
	empty := cui.element("shelfEmpty")
	empty.UI.SetVisibility(count == 0 && !cui.collapsed)
	if count == 0 {
		msg := w.Host.Messages.Label("editor.noMatch", "No matching assets")
		if len(entries) <= 1 {
			msg = w.Host.Messages.Label("editor.shelfEmpty", "Add files in the Content workspace to get started.")
		}
		empty.InnerLabel().SetText(msg)
	}
	w.contentUI.contentPreviewArea.UIPanel.ResetScroll()
	w.Host.RunOnMainThread(cui.doc.Clean)
	cui.deactivateDocumentWhenWorkspaceClosed()
}

func (cui *WorkspaceContentUI) clickFilter(e *document.Element) {
	defer tracing.NewRegion("WorkspaceContentUI.clickFilter").End()
	inverted := cui.workspace.Value().Host.Window.Keyboard.HasAlt()
	isSelected := false
	if inverted {
		isSelected = slices.Contains(e.ClassList(), "inverted")
	} else {
		isSelected = slices.Contains(e.ClassList(), "selected")
	}
	isSelected = !isSelected
	typeName := e.Attribute("data-type")
	tagName := e.Attribute("data-tag")
	var targetList klib.Set[string]
	var invTargetList klib.Set[string]
	var name string
	if typeName != "" {
		targetList = cui.typeFilters
		invTargetList = cui.typeFiltersDisable
		name = typeName
	}
	if tagName != "" {
		targetList = cui.tagFilters
		invTargetList = cui.tagFiltersDisable
		name = tagName
	}
	if inverted {
		targetList, invTargetList = invTargetList, targetList
	}
	if isSelected {
		className := "selected"
		if inverted {
			className = "inverted"
		}
		cui.doc.SetElementClassesWithoutApply(e, "filterBtn", className)
		targetList.Add(name)
	} else {
		cui.doc.SetElementClassesWithoutApply(e, "filterBtn")
		targetList.Remove(name)
	}
	// Remove it from inverse list in both cases intentionally
	invTargetList.Remove(name)
	cui.doc.ApplySubtreeStyles(e)
	cui.runFilter()
}

func (cui *WorkspaceContentUI) dblClickEntry(e *document.Element) {
	defer tracing.NewRegion("WorkspaceContentUI.dblClickEntry").End()
	id, key := stageContentEntryRef(e)
	spriteKey := e.Attribute("data-sprite-key")
	spriteClip := e.Attribute("data-sprite-clip")
	w := cui.workspace.Value()
	cc, err := w.ed.Cache().Read(id)
	if err != nil {
		slog.Error("failed to read the content to spawn from cache", "id", id)
		return
	}
	if (spriteKey != "" || spriteClip != "") && cc.IsTexture() {
		w.spawnSprite(&cc, spriteKey, spriteClip, w.Host.PrimaryCamera().LookAt())
	} else if key != "" && cc.Config.Type == (content_database.Mesh{}).TypeName() {
		w.spawnSubmesh(&cc, key, w.Host.PrimaryCamera().LookAt())
	} else {
		w.spawnContentAtPosition(&cc, w.Host.PrimaryCamera().LookAt())
	}
	cui.dragPreview.UI.Hide()
}

func (cui *WorkspaceContentUI) entryDragStart(e *document.Element) {
	defer tracing.NewRegion("WorkspaceContentUI.entryDragStart").End()
	id, key := stageContentEntryRef(e)
	d := StageDragContent{cui: cui, id: id, key: key, spriteKey: e.Attribute("data-sprite-key"),
		spriteClip: e.Attribute("data-sprite-clip"), terrain: e.Attribute("data-type") == "terrain"}
	d.start(e.Children[0].UIPanel.Background(), e.Children[0].UI.ShaderData().UVs)
}

// BeginTerrainDrop transfers a drag from the Content tab to the same drop
// handler as the Stage shelf, even when the shelf is filtered or collapsed.
func (w *StageWorkspace) BeginTerrainDrop(id string, preview *rendering.Texture) {
	d := StageDragContent{cui: &w.contentUI, id: id, terrain: true}
	d.start(preview, matrix.Vec4{0, 0, 1, 1})
}

func (d StageDragContent) start(tex *rendering.Texture, uvs matrix.Vec4) {
	windowing.SetDragData(d)
	windowing.OnDragStop.Add(d.dropContent)
	if tex == nil {
		w := d.cui.workspace.Value()
		tex, _ = w.Host.TextureCache().Texture("editor/textures/icons/file.png", textures.TextureFilterLinear)
	}
	preview := d.cui.dragPreview
	preview.UI.SetVisibility(tex != nil)
	if tex != nil {
		preview.UIPanel.SetBackground(tex)
		preview.UI.ShaderData().BorderLen = matrix.Vec2Zero()
		preview.UI.ShaderData().UVs = uvs
		d.DragUpdate()
	}
}

func (d StageDragContent) dropContent() {
	defer tracing.NewRegion("WorkspaceContentUI.dropContent").End()
	d.cui.dragPreview.UI.Hide()
	w := d.cui.workspace.Value()
	if !w.isOpen || w.IsBlurred || w.UiMan.IsUpdateDisabled() || w.live.state != "" || w.stageView.IsManipulatingGizmo() {
		return
	}
	win := w.Host.Window
	if _, inside := w.stageView.HoveredViewportKind(); !inside || win.Cursor.Cancelled() {
		return
	}
	cc, err := w.ed.Cache().Read(d.id)
	if err != nil || d.terrain != cc.IsTerrain() {
		slog.Error("The dragged asset is no longer available", "id", d.id, "error", err)
		return
	}
	m := &win.Mouse
	if win.Touch.Released() {
		// Ray casting takes a mouse in client coordinates. Keep the
		// physical pointer in place while placing a touchscreen drop.
		local := win.Mouse
		p := win.Cursor.ScreenPosition()
		local.TeleportTo(float32(p[0]), float32(p[1]), float32(win.Width()), float32(win.Height()))
		m = &local
	}
	if (d.spriteKey != "" || d.spriteClip != "") && cc.IsTexture() {
		hit, _ := w.contentDropTarget(m)
		w.spawnSprite(&cc, d.spriteKey, d.spriteClip, hit)
	} else if d.key != "" && cc.Config.Type == (content_database.Mesh{}).TypeName() {
		hit, _ := w.contentDropTarget(m)
		w.spawnSubmesh(&cc, d.key, hit)
	} else {
		w.spawnContentAtMouse(&cc, m)
	}
}

func (cui *WorkspaceContentUI) rightClickContent(e *document.Element) {
	defer tracing.NewRegion("WorkspaceContentUI.rightClickContent").End()
	cui.tooltip.Hide()
	id, key := stageContentEntryRef(e)
	w := cui.workspace.Value()
	options := cui.contentContextOptions(w, id, key)
	w.ed.BlurInterface()
	context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface)
}

func (w *StageWorkspace) openTerrain(id string) {
	if err := content_workspace.OpenTerrain(w.ed, id); err != nil {
		slog.Warn("Opening terrain", "error", err)
	}
}

func (cui *WorkspaceContentUI) contentContextOptions(w *StageWorkspace, id, key string) []context_menu.ContextMenuOption {
	options := content_workspace.AssetActions(w.ed, id, key)
	options = append(options, context_menu.ContextMenuOption{
		Label: w.messages().Label("editor.stage.openContent", "Open in content workspace"),
		Call: func() {
			w.ed.SelectWorkspace("content")
			w.ed.Events().OnFocusContent.Execute(id)
		},
	})
	if cc, err := w.ed.Cache().Read(id); err == nil {
		if !cc.Missing && cc.Path != "" {
			options = append(options, context_menu.ContextMenuOption{Label: w.messages().Label("editor.stage.explorer", "Open file in explorer"), Call: func() { content_workspace.RevealSource(w.ed, cc) }})
		}
		if key == "" {
			if cc.IsTerrain() && !cc.Missing {
				options = append([]context_menu.ContextMenuOption{{
					Label: w.messages().Label("editor.stage.terrain", "Open Terrain"), Call: func() { w.openTerrain(id) },
				}}, options...)
			}
			if cc.IsTexture() && cc.ImportError() == nil {
				options = append([]context_menu.ContextMenuOption{{
					Label: w.messages().Label("editor.stage.preview", "Preview"),
					Call: func() {
						if err := w.PreviewTexture(id); err != nil {
							slog.Error("failed to preview texture", "id", id, "error", err)
						}
					},
				}}, options...)
			}
			if supportsModelLayout(cc) {
				if len(cc.Config.Mesh.SceneNames) > 1 {
					for i, name := range cc.Config.Mesh.SceneNames {
						label := fmt.Sprintf("%s %d", w.messages().Label("editor.stage.placeGLTF", "Place glTF scene"), i)
						if name != "" {
							label += " - " + name
						}
						options = append(options, context_menu.ContextMenuOption{Label: label, Call: func() { w.placeHierarchy(cc, false, &i) }})
					}
				}
				options = append(options, context_menu.ContextMenuOption{Label: w.messages().Label("editor.stage.blender", "Place Blender hierarchy"), Call: func() { w.placeModel(cc) }})
				options = append(options, context_menu.ContextMenuOption{Label: w.messages().Label("editor.stage.blenderMeta", "Place Blender hierarchy with metadata"), Call: func() { w.placeMetadataModel(cc) }})
			}
		}
	}
	return options
}

func (cui *WorkspaceContentUI) toggleMeshEntry(e *document.Element) {
	defer tracing.NewRegion("WorkspaceContentUI.toggleMeshEntry").End()
	parent := e.Parent.Value()
	if parent == nil {
		return
	}
	id, key := stageContentEntryRef(parent)
	if id == "" || key != "" {
		return
	}
	expanded := parent.Attribute("data-expanded") == "true"
	if expanded {
		parent.SetAttribute("data-expanded", "false")
		e.InnerLabel().SetText("+")
	} else {
		w := cui.workspace.Value()
		if content_database.IsTextureType(parent.Attribute("data-type")) {
			content_workspace.ExpandSprites(w.ed, cui.doc, cui.entryTemplate, parent, parent.Children[0].UIPanel, cui.setupSpriteChildEntry, cui.setupAnimChildEntry)
		} else {
			content_workspace.ExpandSubmeshes(w.ed, cui.doc, cui.entryTemplate, parent, cui.setupSubmeshEntry)
		}
		parent.SetAttribute("data-expanded", "true")
		e.InnerLabel().SetText("-")
	}
	cui.runFilter()
}

func stageContentEntryRef(e *document.Element) (string, string) {
	id := e.Attribute("data-content-id")
	if id == "" {
		id = e.Attribute("id")
	}
	return id, e.Attribute("data-mesh-key")
}

func meshConfigSubmesh(cfg *content_database.MeshConfig, key string) (content_database.MeshSubmeshConfig, bool) {
	if cfg == nil {
		return content_database.MeshSubmeshConfig{}, false
	}
	for i := range cfg.Submeshes {
		if cfg.Submeshes[i].Key == key {
			return cfg.Submeshes[i], true
		}
	}
	return content_database.MeshSubmeshConfig{}, false
}

func meshSubmeshes(cfg *content_database.MeshConfig) []content_database.MeshSubmeshConfig {
	if cfg == nil || len(cfg.Submeshes) <= 1 {
		return nil
	}
	out := make([]content_database.MeshSubmeshConfig, 0, len(cfg.Submeshes))
	for i := range cfg.Submeshes {
		if !cfg.Submeshes[i].Missing {
			out = append(out, cfg.Submeshes[i])
		}
	}
	if len(out) <= 1 {
		return nil
	}
	return out
}

func stageSubmeshElementId(id, key string) string {
	replacer := strings.NewReplacer("#", "_", "=", "_", "&", "_", "?", "_", "/", "_", "\\", "_", ":", "_", " ", "_")
	return id + "__mesh__" + replacer.Replace(key)
}

func (cui *WorkspaceContentUI) refreshFilterOnContentChange() {
	if cui.query != "" || len(cui.typeFilters)+len(cui.tagFilters)+len(cui.typeFiltersDisable)+len(cui.tagFiltersDisable) > 0 {
		cui.runFilter()
	}
}

func (cui *WorkspaceContentUI) handleNewFilterTag(newTag string) {
	w := cui.workspace.Value()
	w.pageData.Tags[newTag]++

	newFilterBtn := cui.doc.DuplicateElement(cui.element("tagTemplate"))
	cui.doc.SetElementId(newFilterBtn, "")
	w.tooltips.BindRow(newFilterBtn)
	newFilterBtn.UI.Show()

	newFilterBtn.SetAttribute("data-tag", newTag)
	newFilterBtn.SetAttribute("group", "tag")
	newFilterBtn.InnerLabel().SetText(newTag)
	if cui.filterArea.UI.IsActive() {
		cui.searchFilters(cui.element("filterSearch"))
	}
	cui.deactivateDocumentWhenWorkspaceClosed()
}

func (cui *WorkspaceContentUI) handleTagNoLongerInUse(removedTag string) {
	w := cui.workspace.Value()
	slog.Info(w.messages().Label("editor.stage.ui.tag", "Removing tag"), "tag", removedTag)
	delete(w.pageData.Tags, removedTag)
	cui.tagFilters.Remove(removedTag)
	cui.tagFiltersDisable.Remove(removedTag)

	tagElms := cui.doc.GetElementsByClass("filterBtn")
	for _, elm := range tagElms {
		if elm.Attribute("data-tag") == removedTag {
			w.tooltips.Hide()
			cui.doc.RemoveElement(elm)
			if cui.filterArea.UI.IsActive() {
				cui.searchFilters(cui.element("filterSearch"))
			}
			cui.runFilter()
			break
		}
	}
}
