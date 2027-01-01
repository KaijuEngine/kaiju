/******************************************************************************/
/* stage_workspace_hierarchy_ui.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"weak"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type WorkspaceHierarchyUI struct {
	workspace                 weak.Pointer[StageWorkspace]
	doc                       *document.Document
	hierarchyArea             *document.Element
	entityTemplate            *document.Element
	entityList                *document.Element
	hierarchyDragPreview      *document.Element
	dragHover                 *document.Element
	extensionMenu             *context_menu.ContextMenu
	searchQuery               string
	filter                    hierarchyFilter
	entities                  map[string]*editor_stage_manager.StageEntity
	counts                    *document.Element
	selectedCount, totalCount int
	searchDirty               bool
	searchRevision            uint64
	stylesQueued              bool
	rowFrame                  engine.FrameId
	createdThisFrame          int
	waiting                   map[*editor_stage_manager.StageEntity]bool
	pending                   []*editor_stage_manager.StageEntity
}

const (
	hierarchyToggleCollapsed = "\ue5df"
	hierarchyToggleExpanded  = "\ue5c5"
	hierarchyEyeOpen         = "\ue8f4"
	hierarchyEyeClosed       = "\ue8f5"
	hierarchyLockLocked      = "\ue897"
	hierarchyLockUnlocked    = "\ue898"
	hierarchyEntryChildStart = 1
	hierarchyIndentStep      = 14
	// Match the left offsets of .hierarchyToggle and .entryName in
	// stage_workspace_hierarchy.css, rows at depth 0 use those as-is
	hierarchyToggleLeft = 2
	hierarchyNameLeft   = 44
)

func (hui *WorkspaceHierarchyUI) setupFuncs() map[string]func(*document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.setupFuncs").End()
	return map[string]func(*document.Element){
		"addEntity": func(*document.Element) {
			w := hui.workspace.Value()
			if e, ok := w.CreateNewEntity(); ok {
				w.stageView.Manager().ClearSelection()
				w.stageView.Manager().SelectEntity(e)
			}
		},
		"foldHierarchy":   hui.foldAll,
		"hierarchySearch": hui.hierarchySearch,
		"clearHierarchySearch": func(*document.Element) {
			input, _ := hui.doc.GetElementById("hierarchySearch")
			input.UI.ToInput().SetTextWithoutEvent("")
			hui.hierarchySearch(input)
		},
		"selectEntity":           hui.selectEntity,
		"entityContextMenu":      hui.entityContextMenu,
		"entityToggleChildren":   hui.entityToggleChildren,
		"entityToggleVisibility": hui.entityToggleVisibility,
		"entityToggleLock":       hui.entityToggleLock,
		"entityDragStart":        hui.entityDragStart,
		"entityDrop":             hui.entityDrop,
		"entityDragEnter":        hui.entityDragEnter,
		"entityDragExit":         hui.entityDragExit,
		"hierarchyDrop":          hui.hierarchyDrop,
	}
}

func (hui *WorkspaceHierarchyUI) setup(w *StageWorkspace) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.setup").End()
	hui.doc = w.hierarchyDoc
	hui.entities = make(map[string]*editor_stage_manager.StageEntity)
	hui.counts, _ = hui.doc.GetElementById("hierarchyCounts")
	hui.hierarchyArea, _ = hui.doc.GetElementById("hierarchyArea")
	hui.entityList, _ = hui.doc.GetElementById("entityList")
	hui.entityTemplate, _ = hui.doc.GetElementById("entityTemplate")
	hui.hierarchyDragPreview, _ = hui.doc.GetElementById("hierarchyDragPreview")
	hui.workspace = weak.Make(w)
	man := w.stageView.Manager()
	man.OnEntitySpawn.Add(hui.entityCreated)
	man.OnEntityDestroy.Add(hui.entityDestroyed)
	man.OnEntitySelected.Add(hui.entitySelected)
	man.OnEntityDeselected.Add(hui.entityDeselected)
	man.OnEntityChangedParent.Add(hui.entityChangedParent)
	man.OnEntityLockChanged.Add(hui.entityLockChanged)
}

func (hui *WorkspaceHierarchyUI) open() {
	defer tracing.NewRegion("WorkspaceHierarchyUI.open").End()
	hui.entityTemplate.UI.Hide()
	hui.hierarchyArea.UI.Show()
	hui.hierarchyDragPreview.UI.Hide()
}

func (hui *WorkspaceHierarchyUI) foldAll(*document.Element) {
	if hui.isSearching() {
		return
	}
	rows := hui.hierarchyRows()
	collapse := slices.ContainsFunc(rows, func(row *document.Element) bool {
		return hui.hasHierarchyChildren(row) && row.Attribute("data-collapsed") != "true"
	})
	for _, row := range rows {
		if hui.hasHierarchyChildren(row) {
			row.SetAttribute("data-collapsed", strconv.FormatBool(collapse))
		}
	}
	hui.refreshRowVisibility()
}

func (hui *WorkspaceHierarchyUI) hierarchySearch(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.hierarchySearch").End()
	hui.searchQuery = normalizeHierarchySearch(e.UI.ToInput().Text())
	hui.refreshRowVisibility()
}

func (hui *WorkspaceHierarchyUI) isSearching() bool { return hui.searchQuery != "" }

// Coalesce changes during bulk loads and undo transactions.
func (hui *WorkspaceHierarchyUI) update() {
	w := hui.workspace.Value()
	total, selected := len(hui.entities), len(w.stageView.Manager().Selection())
	if hui.counts != nil && (total != hui.totalCount || selected != hui.selectedCount) {
		hui.counts.InnerLabel().SetText(strconv.Itoa(selected) + "/" + strconv.Itoa(total))
		hui.totalCount, hui.selectedCount = total, selected
	}
	if hui.isSearching() && (hui.searchDirty || hui.searchRevision != w.ed.History().Revision()) {
		hui.refreshRowVisibility()
	}
}

type hierarchyFilter struct {
	name, component, locked, hidden string
}

func parseHierarchyFilter(query string) hierarchyFilter {
	var f hierarchyFilter
	var names []string
	for _, token := range strings.Fields(query) {
		key, value, _ := strings.Cut(token, ":")
		switch {
		case key == "component" && value != "":
			f.component = value
		case key == "locked" && (value == "true" || value == "false"):
			f.locked = value
		case key == "hidden" && (value == "true" || value == "false"):
			f.hidden = value
		default:
			names = append(names, token)
		}
	}
	f.name = strings.Join(names, " ")
	return f
}

func (f hierarchyFilter) matches(name, id string, e *editor_stage_manager.StageEntity) bool {
	if !hierarchyNameMatches(name, f.name) && !strings.EqualFold(id, f.name) {
		return false
	}
	if e == nil {
		return f.hidden == "" && f.locked == "" && f.component == ""
	}
	if f.locked != "" && e.IsLocked() != (f.locked == "true") || f.hidden != "" && e.IsActive() == (f.hidden == "true") {
		return false
	}
	if f.component == "" {
		return true
	}
	for _, g := range e.DataBindings() {
		if hierarchyNameMatches(g.Name, f.component) || g.BoundData != nil && hierarchyNameMatches(g.Gen.RegisterKey, f.component) {
			return true
		}
	}
	return false
}

// refreshRowVisibility recomputes which hierarchy rows are shown. While a
// search is active a row is shown when it, or any of its descendants, matches
// the search, regardless of its collapsed state. Without a search, rows follow
// the collapsed state of their parents.
func (hui *WorkspaceHierarchyUI) refreshRowVisibility() {
	defer tracing.NewRegion("WorkspaceHierarchyUI.refreshRowVisibility").End()
	hui.filter = parseHierarchyFilter(hui.searchQuery)
	hui.searchDirty = false
	if w := hui.workspace.Value(); w != nil && hui.isSearching() {
		hui.searchRevision = w.ed.History().Revision()
	}
	hui.forEachChildRow(hui.entityList, func(row *document.Element) {
		if hui.isSearching() {
			hui.applySearchVisibility(row)
		} else {
			row.UI.Show()
			hui.applyChildrenVisibility(row)
			hui.refreshHierarchyToggleTree(row)
		}
	})
	hui.entityList.UI.SetDirty(ui.DirtyTypeLayout)
}

// applySearchVisibility shows the row when it or one of its descendants
// matches the active search and reports whether the row is shown. The expand
// arrow reflects the search result instead of the stored collapsed state so
// clearing the search can restore it untouched.
func (hui *WorkspaceHierarchyUI) applySearchVisibility(row *document.Element) bool {
	id := row.Attribute("id")
	visible := hui.filter.matches(entryNameLabel(row).Text(), id, hui.entities[id])
	anyChildVisible := false
	hui.forEachChildRow(row, func(child *document.Element) {
		if hui.applySearchVisibility(child) {
			anyChildVisible = true
		}
	})
	visible = visible || anyChildVisible
	row.UI.SetVisibility(visible)
	if toggle := entryToggle(row); toggle != nil && hui.hasHierarchyChildren(row) {
		if anyChildVisible {
			toggle.InnerLabel().SetText(hierarchyToggleExpanded)
		} else {
			toggle.InnerLabel().SetText(hierarchyToggleCollapsed)
		}
	}
	return visible
}

func (hui *WorkspaceHierarchyUI) refreshHierarchyToggleTree(row *document.Element) {
	hui.refreshHierarchyToggle(row)
	hui.forEachChildRow(row, hui.refreshHierarchyToggleTree)
}

// forEachChildRow calls fn for every direct child hierarchy row of parent,
// which is either the entity list or another hierarchy row.
func (hui *WorkspaceHierarchyUI) forEachChildRow(parent *document.Element, fn func(*document.Element)) {
	for _, child := range parent.Children {
		if child != hui.entityTemplate && child.HasClass("hierarchyEntry") {
			fn(child)
		}
	}
}

func normalizeHierarchySearch(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

// hierarchyNameMatches reports if name matches a query that has already been
// normalized with normalizeHierarchySearch.
func hierarchyNameMatches(name, query string) bool {
	return query == "" || strings.Contains(strings.ToLower(name), query)
}

func (hui *WorkspaceHierarchyUI) selectEntity(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.selectEntity").End()
	row := hierarchyRow(e)
	if row == nil {
		return
	}
	id := row.Attribute("id")
	w := hui.workspace.Value()
	kb := &w.Host.Window.Keyboard
	man := w.stageView.Manager()
	if kb.HasCtrlOrMeta() {
		man.SelectToggleEntityById(id)
	} else if kb.HasShift() {
		hui.selectEntityRange(id)
	} else {
		man.SelectEntityById(id)
	}
}

func (hui *WorkspaceHierarchyUI) entityContextMenu(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityContextMenu").End()
	row := hierarchyRow(e)
	if row == nil {
		return
	}
	id := row.Attribute("id")
	w := hui.workspace.Value()
	man := w.stageView.Manager()
	entity, ok := man.EntityById(id)
	if !ok || entity.IsDeleted() {
		return
	}
	if !entity.IsLocked() && !man.IsSelected(entity) {
		man.SelectEntityById(id)
	}
	options, extensions := hui.contextOptions(entity)
	w.ed.BlurInterface()
	menu, err := context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), func() {
		hui.extensionMenu = nil
		w.ed.FocusInterface()
	})
	if err == nil && extensions {
		hui.extensionMenu = menu
	}
}

func (hui *WorkspaceHierarchyUI) contextOptions(entity *editor_stage_manager.StageEntity) ([]context_menu.ContextMenuOption, bool) {
	w := hui.workspace.Value()
	id := entity.StageData.Description.Id
	copyID := context_menu.ContextMenuOption{Label: w.messages().Label("editor.stage.copyId", "Copy entity ID"), Call: func() { w.Host.Window.CopyToClipboard(id) }}
	copyPath := context_menu.ContextMenuOption{Label: w.messages().Label("editor.stage.copyPath", "Copy hierarchy path"), Call: func() {
		var parts []string
		for e := &entity.Entity; e != nil; e = e.Parent {
			parts = append(parts, e.Name())
		}
		slices.Reverse(parts)
		w.Host.Window.CopyToClipboard(strings.Join(parts, "/"))
	}}
	if entity.IsLocked() {
		return []context_menu.ContextMenuOption{copyID, copyPath}, false
	}
	bindings := w.ed.Actions().ActiveBindings(w.ed.Settings().ActionBindings)
	shortcut := func(id editor_action.ActionID) string { return editor_action.ShortcutLabel(bindings, id, ID) }
	action := func(label string, actionID editor_action.ActionID) context_menu.ContextMenuOption {
		return context_menu.ContextMenuOption{Label: label, Shortcut: shortcut(actionID), Call: func() {
			w.ed.Actions().Run(editor_action.Request{ID: actionID, Source: editor_action.SourceMenu})
		}}
	}
	options := []context_menu.ContextMenuOption{
		action(w.messages().Label("editor.stage.rename", "Rename"), "stage.renameActor"),
		action(w.messages().Label("editor.duplicate", "Duplicate"), "stage.duplicateSelection"),
		action(w.messages().Label("editor.stage.focus", "Focus selection"), "stage.focusSelection"),
		copyID, copyPath,
		{Label: w.messages().Label("editor.stage.child", "Create child"), Call: func() { hui.createChild(entity) }},
		{Label: w.messages().Label("editor.stage.align", "Align with view"), Shortcut: shortcut("stage.alignWithView"), Call: func() { hui.alignEntityWithView(entity) }},
	}
	if entity.Parent != nil {
		options = append(options, context_menu.ContextMenuOption{Label: w.messages().Label("editor.stage.unparent", "Remove from parent"), Shortcut: shortcut("stage.removeFromParent"), Call: func() { hui.removeEntityFromParent(entity) }})
	}
	builtins := len(options)
	if w.stageView.Manager().IsSelected(entity) {
		options = w.rvtFitOptions(options)
		options = w.appendExtensionOptions(options)
	}
	extensions := len(options) > builtins
	options = append(options, context_menu.ContextMenuOption{Label: w.messages().Label("editor.stage.delete", "Delete"), Shortcut: shortcut("stage.deleteSelection"), Destructive: true, Call: func() { hui.deleteContextEntity(entity) }})
	return options, extensions
}

func (hui *WorkspaceHierarchyUI) createChild(parent *editor_stage_manager.StageEntity) {
	if parent.IsDeleted() || parent.IsLocked() {
		return
	}
	w := hui.workspace.Value()
	man := w.stageView.Manager()
	history := w.ed.History()
	history.BeginTransaction()
	defer history.CommitTransaction()
	child := man.AddEntity("Entity", parent.Transform.WorldPosition())
	man.SetEntityParent(child, parent)
	child.Transform.SetPosition(matrix.Vec3Zero())
	child.Transform.SetRotation(matrix.Vec3Zero())
	child.Transform.SetScale(matrix.Vec3One())
	man.SelectEntityById(child.StageData.Description.Id)
}

func (hui *WorkspaceHierarchyUI) deleteContextEntity(entity *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.deleteContextEntity").End()
	if entity == nil || entity.IsDeleted() || entity.IsLocked() {
		return
	}
	w := hui.workspace.Value()
	man := w.stageView.Manager()
	if !man.IsSelected(entity) {
		man.SelectEntityById(entity.StageData.Description.Id)
	}
	if err := man.DestroySelected(); err != nil {
		slog.Error("failed to delete selected entities", "error", err)
	}
}

func (hui *WorkspaceHierarchyUI) removeEntityFromParent(entity *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.removeEntityFromParent").End()
	hui.workspace.Value().RemoveEntityFromParent(entity)
}

func (hui *WorkspaceHierarchyUI) alignEntityWithView(entity *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.alignEntityWithView").End()
	hui.workspace.Value().AlignEntityWithView(entity)
}

func (hui *WorkspaceHierarchyUI) selectEntityRange(id string) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.selectEntityRange").End()
	w := hui.workspace.Value()
	man := w.stageView.Manager()
	if !man.HasSelection() {
		man.SelectEntityById(id)
		return
	}
	anchor := man.LastSelected()
	if anchor == nil {
		man.SelectEntityById(id)
		return
	}
	anchorId := anchor.StageData.Description.Id
	rows := hui.hierarchyRows()
	anchorIdx, targetIdx := -1, -1
	for i, row := range rows {
		switch row.Attribute("id") {
		case anchorId:
			anchorIdx = i
		case id:
			targetIdx = i
		}
	}
	if anchorIdx == -1 || targetIdx == -1 {
		man.SelectEntityById(id)
		return
	}
	step := 1
	if targetIdx < anchorIdx {
		step = -1
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	man.ClearSelection()
	for i := anchorIdx; ; i += step {
		man.SelectAppendEntityById(rows[i].Attribute("id"))
		if i == targetIdx {
			break
		}
	}
}

// HierarchyRowCount counts materialized rows, including folded descendants.
// During a bulk edit this can lag behind the Stage entity count.
func (w *StageWorkspace) HierarchyRowCount() int {
	return len(w.hierarchyUI.hierarchyRows())
}

func (hui *WorkspaceHierarchyUI) hierarchyRows() []*document.Element {
	defer tracing.NewRegion("WorkspaceHierarchyUI.hierarchyRows").End()
	rows := make([]*document.Element, 0, len(hui.entityList.Children))
	var collect func(*document.Element)
	collect = func(row *document.Element) {
		if row == nil || !row.HasClass("hierarchyEntry") || row == hui.entityTemplate {
			return
		}
		rows = append(rows, row)
		for i := hierarchyEntryChildStart; i < len(row.Children); i++ {
			collect(row.Children[i])
		}
	}
	for i := hierarchyEntryChildStart; i < len(hui.entityList.Children); i++ {
		collect(hui.entityList.Children[i])
	}
	return rows
}

func (hui *WorkspaceHierarchyUI) updateKeyboardSelection() bool {
	defer tracing.NewRegion("WorkspaceHierarchyUI.updateKeyboardSelection").End()
	w := hui.workspace.Value()
	if w == nil || !elementIsActive(hui.hierarchyArea) {
		return false
	}
	kb := &w.Host.Window.Keyboard
	man := w.stageView.Manager()
	if !man.HasSelection() {
		return false
	}
	direction := 0
	for _, p := range kb.KeyPresses() {
		if p.Ctrl || p.Meta || p.Alt || p.Shift {
			continue
		}
		switch p.Key {
		case hid.KeyboardKeyLeft:
			return hui.navigateHierarchyLeft(man)
		case hid.KeyboardKeyRight:
			return hui.navigateHierarchyRight(man)
		case hid.KeyboardKeyUp:
			direction = -1
		case hid.KeyboardKeyDown:
			direction = 1
		default:
			continue
		}
		break
	}
	if direction == 0 {
		return false
	}
	rows := hui.selectableHierarchyRows()
	if len(rows) == 0 {
		return false
	}
	selected := man.LastSelected()
	selectedId := selected.StageData.Description.Id
	idx := -1
	for i, row := range rows {
		if row.Attribute("id") == selectedId {
			idx = i
			break
		}
	}
	if idx == -1 {
		if direction > 0 {
			idx = -1
		} else {
			idx = len(rows)
		}
	}
	next := idx + direction
	if next < 0 || next >= len(rows) {
		return false
	}
	man.SelectEntityById(rows[next].Attribute("id"))
	return true
}

// navigateHierarchyLeft collapses an expanded parent and keeps the
// selection on it, or moves the selection to the parent when the selected
// row is already collapsed or has no children to fold. A row with no parent
// that is already collapsed (or a leaf) does nothing.
func (hui *WorkspaceHierarchyUI) navigateHierarchyLeft(man *editor_stage_manager.StageManager) bool {
	defer tracing.NewRegion("WorkspaceHierarchyUI.navigateHierarchyLeft").End()
	row := hui.selectedHierarchyRow(man)
	if row == nil {
		return false
	}
	if !hui.isSearching() && hui.hasHierarchyChildren(row) && row.Attribute("data-collapsed") != "true" {
		hui.setHierarchyCollapsed(row, true)
		return true
	}
	parent := hui.hierarchyParentRow(row)
	if parent == nil || !hui.hierarchyRowSelectable(man, parent) {
		return false
	}
	man.SelectEntityById(parent.Attribute("id"))
	return true
}

// navigateHierarchyRight expands a collapsed parent and keeps the selection
// on it, or moves the selection to its first selectable child when the
// selected row is already expanded. A row with no children does nothing.
func (hui *WorkspaceHierarchyUI) navigateHierarchyRight(man *editor_stage_manager.StageManager) bool {
	defer tracing.NewRegion("WorkspaceHierarchyUI.navigateHierarchyRight").End()
	row := hui.selectedHierarchyRow(man)
	if row == nil {
		return false
	}
	if !hui.isSearching() && hui.hasHierarchyChildren(row) && row.Attribute("data-collapsed") == "true" {
		hui.setHierarchyCollapsed(row, false)
		return true
	}
	for _, child := range hui.hierarchyChildRows(row) {
		if hui.hierarchyRowSelectable(man, child) {
			man.SelectEntityById(child.Attribute("id"))
			return true
		}
	}
	return false
}

func (hui *WorkspaceHierarchyUI) selectedHierarchyRow(man *editor_stage_manager.StageManager) *document.Element {
	selected := man.LastSelected()
	if selected == nil {
		return nil
	}
	id := selected.StageData.Description.Id
	for _, row := range hui.hierarchyRows() {
		if row.Attribute("id") == id {
			return row
		}
	}
	return nil
}

func (hui *WorkspaceHierarchyUI) hierarchyParentRow(row *document.Element) *document.Element {
	if row == nil {
		return nil
	}
	parent := row.Parent.Value()
	if parent == nil || parent == hui.entityList || !parent.HasClass("hierarchyEntry") {
		return nil
	}
	return parent
}

func (hui *WorkspaceHierarchyUI) hierarchyChildRows(row *document.Element) []*document.Element {
	if row == nil || len(row.Children) <= hierarchyEntryChildStart {
		return nil
	}
	children := make([]*document.Element, 0, len(row.Children)-hierarchyEntryChildStart)
	for i := hierarchyEntryChildStart; i < len(row.Children); i++ {
		if child := row.Children[i]; child.HasClass("hierarchyEntry") {
			children = append(children, child)
		}
	}
	return children
}

// hierarchyRowSelectable reports whether the row can take the selection.
// It mirrors selectableHierarchyRows so horizontal navigation never calls
// SelectEntityById on a locked, deleted or hidden row, which would clear
// the current selection and then fail to add the target.
func (hui *WorkspaceHierarchyUI) hierarchyRowSelectable(man *editor_stage_manager.StageManager, row *document.Element) bool {
	if row == nil || row.Attribute("id") == "" {
		return false
	}
	entity, ok := man.EntityById(row.Attribute("id"))
	if !ok || entity.IsDeleted() || entity.IsLocked() || !hui.hierarchyRowVisible(row) {
		return false
	}
	return true
}

func (hui *WorkspaceHierarchyUI) selectableHierarchyRows() []*document.Element {
	defer tracing.NewRegion("WorkspaceHierarchyUI.selectableHierarchyRows").End()
	w := hui.workspace.Value()
	if w == nil {
		return nil
	}
	man := w.stageView.Manager()
	rows := hui.hierarchyRows()
	selectable := make([]*document.Element, 0, len(rows))
	for _, row := range rows {
		if hui.hierarchyRowSelectable(man, row) {
			selectable = append(selectable, row)
		}
	}
	return selectable
}

func (hui *WorkspaceHierarchyUI) hierarchyRowVisible(row *document.Element) bool {
	for row != nil && row != hui.entityList {
		if row.UI == nil || !row.UI.IsActive() {
			return false
		}
		row = row.Parent.Value()
	}
	return true
}

func (hui *WorkspaceHierarchyUI) entityToggleChildren(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityToggleChildren").End()
	row := hierarchyRow(e)
	if row == nil || row.Attribute("id") == "" || !hui.hasHierarchyChildren(row) {
		return
	}
	// Search results always show every match, the stored collapsed state
	// is kept as-is and comes back when the search is cleared
	if hui.isSearching() {
		return
	}
	collapsed := row.Attribute("data-collapsed") == "true"
	hui.setHierarchyCollapsed(row, !collapsed)
}

func (hui *WorkspaceHierarchyUI) setHierarchyCollapsed(row *document.Element, collapsed bool) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.setHierarchyCollapsed").End()
	row.SetAttribute("data-collapsed", strconv.FormatBool(collapsed))
	// While searching the results decide what is shown, the collapsed state
	// is only stored so it applies once the search is cleared
	if hui.isSearching() {
		return
	}
	hui.refreshHierarchyToggle(row)
	hui.applyChildrenVisibility(row)
	hui.entityList.UI.SetDirty(ui.DirtyTypeLayout)
}

// revealRow expands every collapsed ancestor of the row so it can be seen
func (hui *WorkspaceHierarchyUI) revealRow(row *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.revealRow").End()
	for p := row.Parent.Value(); p != nil && p != hui.entityList; p = p.Parent.Value() {
		if p.Attribute("data-collapsed") == "true" {
			hui.setHierarchyCollapsed(p, false)
		}
	}
}

func (hui *WorkspaceHierarchyUI) textureFromString(key string) *rendering.Texture {
	w := hui.workspace.Value()
	filter := textures.TextureFilterLinear
	tex, err := w.Host.TextureCache().Texture(key, filter)
	if err == nil {
		return tex
	}
	tex, _ = w.Host.TextureCache().Texture(assets.TextureSquare, filter)
	return tex
}

func (hui *WorkspaceHierarchyUI) entityToggleVisibility(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityToggleVisibility").End()
	row := hierarchyRow(e)
	if row == nil {
		return
	}
	id := row.Attribute("id")
	w := hui.workspace.Value()
	man := w.stageView.Manager()
	entity, ok := man.EntityById(id)
	if !ok {
		return
	}
	visible := !entity.IsActive()
	targets := []*editor_stage_manager.StageEntity{entity}
	if man.IsSelected(entity) {
		targets = slices.Clone(man.Selection())
	}
	previous := make([]bool, len(targets))
	for i := range targets {
		previous[i] = targets[i].IsActive()
	}
	w.ed.History().Add(&hierarchyEntityChangeVisibilty{
		entities: targets,
		previous: previous,
		visible:  visible,
	})
	for i := range targets {
		targets[i].SetActive(visible)
	}
}

func (hui *WorkspaceHierarchyUI) entityToggleLock(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityToggleLock").End()
	row := hierarchyRow(e)
	if row == nil {
		return
	}
	id := row.Attribute("id")
	w := hui.workspace.Value()
	man := w.stageView.Manager()
	entity, ok := man.EntityById(id)
	if !ok {
		return
	}
	locked := !entity.IsLocked()
	targets := []*editor_stage_manager.StageEntity{entity}
	if man.IsSelected(entity) {
		targets = slices.Clone(man.Selection())
	}
	previous := make([]bool, len(targets))
	for i := range targets {
		previous[i] = targets[i].IsLocked()
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	if locked && man.IsSelected(entity) {
		man.ClearSelection()
	}
	w.ed.History().Add(&hierarchyEntityChangeLock{
		manager:  man,
		entities: targets,
		previous: previous,
		locked:   locked,
	})
	for i := range targets {
		man.SetEntityLocked(targets[i], locked)
	}
}

type HierarchyEntityDragData struct {
	hui *WorkspaceHierarchyUI
	ids []string
}

func (d HierarchyEntityDragData) DragUpdate() {
	defer tracing.NewRegion("HierarchyEntityDragData.DragUpdate").End()
	mp := d.hui.workspace.Value().Host.Window.NavigationPosition()
	d.hui.hierarchyDragPreview.UI.Layout().SetOffset(float32(mp.X()+12), float32(mp.Y()+12))
}

func (hui *WorkspaceHierarchyUI) entityDragStart(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityDragStart").End()
	row := hierarchyRow(e)
	if row == nil {
		return
	}
	id := row.Attribute("id")
	man := hui.workspace.Value().stageView.Manager()
	source, ok := man.EntityById(id)
	if !ok || source.IsDeleted() || source.IsLocked() {
		return
	}
	dragData := HierarchyEntityDragData{hui: hui, ids: []string{id}}
	// Dragging outside the selection moves only the pressed row. Keep a
	// multi-selection in tree order regardless of the order it was clicked.
	if man.IsSelected(source) && len(man.Selection()) > 1 {
		dragData.ids = dragData.ids[:0]
		for _, selected := range hui.hierarchyRows() {
			if id := selected.Attribute("id"); man.IsSelectedById(id) {
				dragData.ids = append(dragData.ids, id)
			}
		}
	}
	windowing.SetDragData(dragData)
	windowing.OnDragStop.Add(hui.dragStopped)
	hui.hierarchyDragPreview.UI.Show()
	dragData.DragUpdate()
}

const (
	dropBefore = "hierarchyEntryDragBefore"
	dropInside = "hierarchyEntryDragHover"
	dropAfter  = "hierarchyEntryDragAfter"
)

// Use the header's height, since the outer row includes its entire subtree.
func (hui *WorkspaceHierarchyUI) dropZone(header *document.Element) string {
	y := hui.workspace.Value().Host.Window.NavigationCenteredPosition().Y()
	dy := y - header.UI.Entity().Transform.WorldPosition().Y()
	middle := header.UI.Layout().PixelSize().Y() * 0.3
	if dy > middle {
		return dropBefore
	}
	if dy < -middle {
		return dropAfter
	}
	return dropInside
}

func (hui *WorkspaceHierarchyUI) entityDrop(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityDrop").End()
	dd, ok := windowing.DragData().(HierarchyEntityDragData)
	if !ok {
		return
	}
	windowing.SetDragData(nil)
	row := hierarchyRow(e)
	if row == nil || slices.Contains(dd.ids, row.Attribute("id")) {
		return
	}
	man := hui.workspace.Value().stageView.Manager()
	target, ok := man.EntityById(row.Attribute("id"))
	if !ok || target.IsDeleted() {
		return
	}
	zone := hui.dropZone(e)
	if zone == dropInside {
		hui.reparentDragged(dd.ids, target, nil, false)
		return
	}
	before := target
	if zone == dropAfter {
		before = man.NextSibling(target)
		for before != nil && slices.Contains(dd.ids, before.StageData.Description.Id) {
			before = man.NextSibling(before)
		}
	}
	hui.reparentDragged(dd.ids, editor_stage_manager.EntityToStageEntity(target.Parent), before, true)
}

// reparentDragged moves the dragged entities under parent, a nil parent
// moves them to the root of the stage. The whole drop is one undo step.
func (hui *WorkspaceHierarchyUI) reparentDragged(draggedIds []string, parent, before *editor_stage_manager.StageEntity, reorder bool) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.reparentDragged").End()
	w := hui.workspace.Value()
	man := w.stageView.Manager()
	dragged := make([]*editor_stage_manager.StageEntity, 0, len(draggedIds))
	for _, id := range draggedIds {
		if e, ok := man.EntityById(id); ok {
			dragged = append(dragged, e)
		}
	}
	targets := hierarchyReparentTargets(dragged, parent, reorder)
	if len(targets) == 0 {
		return
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	for _, child := range targets {
		man.PlaceEntityBefore(child, parent, before)
	}
}

// hierarchyReparentTargets returns which of the dragged entities to move
// under parent. Entities that can't be placed under parent are skipped, so
// are entities with a dragged ancestor, they stay inside of that ancestor's
// subtree. Unless reordering, direct children are skipped last, so that
// their dragged children don't get pulled out of them.
func hierarchyReparentTargets(dragged []*editor_stage_manager.StageEntity, parent *editor_stage_manager.StageEntity, reorder bool) []*editor_stage_manager.StageEntity {
	valid := make([]*editor_stage_manager.StageEntity, 0, len(dragged))
	for _, child := range dragged {
		if hierarchyCanParent(child, parent) {
			valid = append(valid, child)
		}
	}
	var parentEntity *engine.Entity
	if parent != nil {
		parentEntity = &parent.Entity
	}
	targets := make([]*editor_stage_manager.StageEntity, 0, len(valid))
	for _, child := range valid {
		if (reorder || child.Parent != parentEntity) && !hierarchyHasAncestorIn(child, valid) {
			targets = append(targets, child)
		}
	}
	return targets
}

func hierarchyHasAncestorIn(e *editor_stage_manager.StageEntity, others []*editor_stage_manager.StageEntity) bool {
	for _, other := range others {
		if other != e && e.HasParent(&other.Entity) {
			return true
		}
	}
	return false
}

// hierarchyCanParent reports if child may be placed under parent. An entity
// can't be placed under itself or under one of its own descendants, a nil
// parent (the root of the stage) is always allowed.
func hierarchyCanParent(child, parent *editor_stage_manager.StageEntity) bool {
	if child == nil || child.IsDeleted() || child.IsLocked() {
		return false
	}
	if parent == nil {
		return true
	}
	return child != parent && !parent.HasParent(&child.Entity)
}

func (hui *WorkspaceHierarchyUI) dropAccepted(draggedIds []string, targetId, zone string) bool {
	man := hui.workspace.Value().stageView.Manager()
	parent, ok := man.EntityById(targetId)
	if !ok || parent.IsDeleted() || slices.Contains(draggedIds, targetId) {
		return false
	}
	if zone != dropInside {
		parent = editor_stage_manager.EntityToStageEntity(parent.Parent)
	}
	for _, id := range draggedIds {
		if child, ok := man.EntityById(id); ok && hierarchyCanParent(child, parent) {
			return true
		}
	}
	return false
}

func (hui *WorkspaceHierarchyUI) entityDragEnter(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityDragEnter").End()
	dd, ok := windowing.DragData().(HierarchyEntityDragData)
	if !ok {
		return
	}
	row := hierarchyRow(e)
	zone := hui.dropZone(e)
	if row == nil || row.HasClass(zone) {
		return
	}
	if hui.dragHover != nil && hui.dragHover != row {
		hui.clearElementDragEnterColor(hui.dragHover)
	}
	if hui.dropAccepted(dd.ids, row.Attribute("id"), zone) {
		hui.dragHover = row
		hui.doc.SetElementClasses(row, hui.buildEntityClasses(row, zone)...)
	} else if hui.dragHover == row {
		hui.clearElementDragEnterColor(row)
	}
}

func (hui *WorkspaceHierarchyUI) entityDragExit(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityDragExit").End()
	if hui.dragHover != nil && hui.dragHover == hierarchyRow(e) {
		hui.clearElementDragEnterColor(hui.dragHover)
	}
}

func (hui *WorkspaceHierarchyUI) hierarchyDrop(*document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.hierarchyDrop").End()
	dd, ok := windowing.DragData().(HierarchyEntityDragData)
	if !ok {
		return
	}
	windowing.SetDragData(nil)
	hui.reparentDragged(dd.ids, nil, nil, false)
}

func (hui *WorkspaceHierarchyUI) clearElementDragEnterColor(e *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.clearElementDragEnterColor").End()
	hui.dragHover = nil
	hui.doc.SetElementClasses(e, hui.buildEntityClasses(e)...)
}

func (hui *WorkspaceHierarchyUI) entityCreated(e *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityCreated").End()
	hui.entities[e.StageData.Description.Id] = e
	w := hui.workspace.Value()
	frame := w.Host.Frame()
	if frame != hui.rowFrame {
		hui.rowFrame = frame
		hui.createdThisFrame = 0
	}
	// Keep individual edits synchronous. Large imports also have to pay for
	// label creation and layout, so distribute those rows across UI updates.
	if hui.waiting == nil && hui.createdThisFrame < hierarchyRowsPerFrame {
		hui.createdThisFrame++
		hui.addRow(e, hui.entityList)
		return
	}
	if hui.waiting == nil {
		hui.waiting = make(map[*editor_stage_manager.StageEntity]bool)
		w.Host.RunNextFrame(hui.flushRows)
	}
	hui.waiting[e] = true
	hui.pending = nil
}

const hierarchyRowsPerFrame = 24

func (hui *WorkspaceHierarchyUI) flushRows() {
	w := hui.workspace.Value()
	if w == nil || w.hierarchyDoc != hui.doc {
		hui.pending = nil
		hui.waiting = nil
		return
	}
	// Build the queue in current Stage order, including any reorders or
	// undo/redo since the previous frame. Cancelled entities have no row.
	if hui.pending == nil && len(hui.waiting) > 0 {
		hui.pending = make([]*editor_stage_manager.StageEntity, 0, len(hui.waiting))
		for _, e := range w.stageView.Manager().List() {
			if hui.waiting[e] {
				hui.pending = append(hui.pending, e)
			}
		}
	}
	for n := 0; n < hierarchyRowsPerFrame && len(hui.pending) > 0; {
		e := hui.pending[0]
		hui.pending[0] = nil
		hui.pending = hui.pending[1:]
		if hui.waiting[e] {
			hui.realizeRow(e)
			n++
		}
	}
	if hui.isSearching() {
		hui.refreshRowVisibility()
	}
	if len(hui.pending) > 0 {
		w.Host.RunNextFrame(hui.flushRows)
	} else {
		hui.pending = nil
		hui.waiting = nil
	}
}

// Use the current parent, name, and flags. A queued row may have been
// reparented or deleted by an undo before it was ever drawn.
func (hui *WorkspaceHierarchyUI) realizeRow(e *editor_stage_manager.StageEntity) {
	if !hui.waiting[e] {
		return
	}
	delete(hui.waiting, e)
	parent := hui.entityList
	if p := editor_stage_manager.EntityToStageEntity(e.Parent); p != nil {
		hui.realizeRow(p)
		if row, ok := hui.entityRow(p); ok {
			parent = row
		}
	}
	hui.addRow(e, parent)
	if hui.workspace.Value().stageView.Manager().IsSelected(e) {
		hui.entitySelected(e)
	}
}

func (hui *WorkspaceHierarchyUI) addRow(e *editor_stage_manager.StageEntity, parent *document.Element) {
	cpy := hui.doc.DuplicateElementToParentWithoutApplyStyles(hui.entityTemplate, parent)
	hui.doc.SetElementIdWithoutApplyStyles(cpy, e.StageData.Description.Id)
	cpy.SetAttribute("data-collapsed", "false")
	hui.workspace.Value().tooltips.BindRow(entryHeader(cpy))
	eye := entryHeader(cpy).Children[0]
	refreshEye := func(visible bool) {
		// Undo removes the row immediately, but its UI destruction callback
		// runs later. A redo in the same frame can activate the entity again.
		if row, ok := hui.entityRow(e); !ok || row != cpy {
			return
		}
		hui.setActionState(eye, "eye", !visible, hierarchyEyeOpen, hierarchyEyeClosed)
	}
	refreshEye(e.IsActive())
	hui.refreshEntityLock(cpy, e.IsLocked())
	entryNameLabel(cpy).SetText(e.Name())
	hui.refreshHierarchyToggle(cpy)
	if parent != hui.entityList {
		// Fold wide groups once during bulk insertion. Re-laying out every
		// expanded sibling on each subsequent frame dominates large imports.
		if hui.waiting != nil && len(parent.Children) == hierarchyEntryChildStart+hierarchyRowsPerFrame {
			hui.setHierarchyCollapsed(parent, true)
		} else {
			hui.refreshHierarchyToggle(parent)
		}
		SetHierarchyRowDepth(hui.doc, cpy, hui.rowDepth(cpy))
		cpy.UI.SetVisibility(parent.Attribute("data-collapsed") != "true")
	}
	activateEvtId := e.OnActivate.Add(func() {
		refreshEye(true)
		hui.searchDirty = true
	})
	deactivateEvtId := e.OnDeactivate.Add(func() {
		refreshEye(false)
		hui.searchDirty = true
	})
	eye.UI.Entity().OnDestroy.Add(func() {
		e.OnActivate.Remove(activateEvtId)
		e.OnDeactivate.Remove(deactivateEvtId)
	})
	hui.doc.ApplySubtreeStyles(cpy)
	if hui.isSearching() {
		hui.applySearchVisibility(cpy)
		hui.searchDirty = true
	}
}

func (hui *WorkspaceHierarchyUI) entityLockChanged(e *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityLockChanged").End()
	hui.searchDirty = true
	if elm, ok := hui.doc.GetElementById(e.StageData.Description.Id); ok {
		hui.refreshEntityLock(elm, e.IsLocked())
		hui.refreshRowClasses(elm)
	}
}

func (hui *WorkspaceHierarchyUI) entityDestroyed(e *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityDestroyed").End()
	delete(hui.entities, e.StageData.Description.Id)
	hui.searchDirty = true
	delete(hui.waiting, e)
	if elm, ok := hui.doc.GetElementById(e.StageData.Description.Id); ok {
		parent := elm.Parent.Value()
		hui.workspace.Value().tooltips.Hide()
		hui.doc.RemoveElementWithoutApplyStyles(elm)
		if parent != nil && parent != hui.entityList {
			hui.refreshHierarchyToggle(parent)
		}
		hui.queueApplyStyles()
	}
}

func (hui *WorkspaceHierarchyUI) entitySelected(e *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entitySelected").End()
	elm, ok := hui.entityRow(e)
	if !ok {
		return
	}
	// Entities selected in the viewport can sit under collapsed parents,
	// expand them so the row can be seen and scrolled to
	hui.revealRow(elm)
	hui.refreshRowClasses(elm)
	hui.workspace.Value().Host.RunAfterNextUIClean(func() {
		// Undo/redo can replace the row before the next clean. The old UI
		// may still be active while detached from the hierarchy.
		w := hui.workspace.Value()
		if w == nil || w.hierarchyDoc != hui.doc {
			return
		}
		if current, ok := hui.entityRow(e); ok && current == elm && elm.HasClass("hierarchyEntrySelected") && elm.UI.IsActive() {
			// The row contains its entire subtree. Reveal only the selected
			// header so a tall group cannot scroll its own name out of view.
			hui.entityList.UI.ToPanel().ScrollToChild(entryHeader(elm).UI)
		}
	})
}

// entityRow finds the hierarchy row for the entity through the document's
// id lookup rather than scanning every row
func (hui *WorkspaceHierarchyUI) entityRow(e *editor_stage_manager.StageEntity) (*document.Element, bool) {
	elm, ok := hui.doc.GetElementById(e.StageData.Description.Id)
	if !ok || !elm.HasClass("hierarchyEntry") {
		return nil, false
	}
	return elm, true
}

func (hui *WorkspaceHierarchyUI) entityDeselected(e *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityDeselected").End()
	if elm, ok := hui.entityRow(e); ok {
		hui.refreshRowClasses(elm)
	}
}

// refreshRowClasses updates the selection classes of a row. Selecting many
// entities at once fires an event for each of them, and applying the
// document styles for every one made large selections slow, so the styles
// are applied once on the next frame instead.
func (hui *WorkspaceHierarchyUI) refreshRowClasses(row *document.Element) {
	hui.doc.SetElementClassesWithoutApply(row, hui.buildEntityClasses(row)...)
	hui.queueApplyStyles()
}

func (hui *WorkspaceHierarchyUI) queueApplyStyles() {
	w := hui.workspace.Value()
	if w == nil {
		hui.doc.ApplyStyles()
		return
	}
	if hui.stylesQueued {
		return
	}
	hui.stylesQueued = true
	doc := hui.doc
	ww := hui.workspace
	w.Host.RunNextFrame(func() {
		w := ww.Value()
		if w == nil {
			return
		}
		// The workspace may have closed its documents since this was queued
		if w.hierarchyDoc == doc {
			w.hierarchyUI.stylesQueued = false
			if w.hierarchyUI.isSearching() {
				w.hierarchyUI.refreshRowVisibility()
			}
			doc.ApplyStyles()
		}
	})
}

func (hui *WorkspaceHierarchyUI) entityChangedParent(e *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.entityChangedParent").End()
	if hui.waiting[e] {
		hui.pending = nil
		return
	}
	child, ok := hui.doc.GetElementById(e.StageData.Description.Id)
	if !ok {
		return
	}
	oldParent := child.Parent.Value()
	p := editor_stage_manager.EntityToStageEntity(e.Parent)
	var parent *document.Element
	if p != nil {
		hui.realizeRow(p)
		if parent, ok = hui.doc.GetElementById(p.StageData.Description.Id); !ok {
			return
		}
	} else {
		parent = hui.entityList
	}
	next := hui.workspace.Value().stageView.Manager().NextSibling(e)
	entryNameLabel(child).SetText(e.Name())
	if oldParent == parent {
		// Description edits also publish this event. Avoid detaching a
		// whole subtree and restyling the document for a transform change.
		i := parent.IndexOfChild(child) + 1
		if (next == nil && i == len(parent.Children)) ||
			(next != nil && i < len(parent.Children) && parent.Children[i].Attribute("id") == next.StageData.Description.Id) {
			if hui.isSearching() {
				hui.queueApplyStyles()
			}
			return
		}
	}
	hui.doc.ChangeElementParentWithoutApply(child, parent)
	if next != nil {
		if sibling, ok := hui.entityRow(next); ok && sibling.Parent.Value() == parent {
			hui.doc.InsertElementBefore(child, sibling)
		}
	}
	hui.setIndentDepth(child, hui.rowDepth(child))
	hui.queueApplyStyles()
	if oldParent != nil && oldParent != hui.entityList {
		hui.refreshHierarchyToggle(oldParent)
	}
	if parent != hui.entityList {
		hui.refreshHierarchyToggle(parent)
	}
	// Existing siblings keep their visibility. Visiting them for every new
	// child would make a wide hierarchy quadratic even with styles batched.
	if !hui.isSearching() {
		child.UI.SetVisibility(parent == hui.entityList || parent.Attribute("data-collapsed") != "true")
		hui.applyChildrenVisibility(child)
	}
	hui.refreshHierarchyToggle(child)
	hui.entityList.UI.SetDirty(ui.DirtyTypeLayout)
}

func (hui *WorkspaceHierarchyUI) setIndentDepth(row *document.Element, depth int) {
	SetHierarchyRowDepth(hui.doc, row, depth)
	hui.forEachChildRow(row, func(child *document.Element) {
		hui.setIndentDepth(child, depth+1)
	})
}

// SetHierarchyRowDepth moves a hierarchy row's expand arrow and name in for
// its depth in the tree, the visibility and lock icons keep their columns.
// Styles are not applied, call [document.Document.ApplyStyles] once all of
// the rows are updated.
func SetHierarchyRowDepth(doc *document.Document, row *document.Element, depth int) {
	indent := depth * hierarchyIndentStep
	nameLeft := hierarchyNameLeft + indent
	doc.SetElementStylePropertyWithoutApply(entryToggle(row),
		"left", strconv.Itoa(hierarchyToggleLeft+indent)+"px")
	doc.SetElementStylePropertyWithoutApply(entryHeader(row).Children[4], "left", strconv.Itoa(21+indent)+"px")
	name := entryName(row)
	doc.SetElementStylePropertyWithoutApply(name, "left", strconv.Itoa(nameLeft)+"px")
	doc.SetElementStylePropertyWithoutApply(name, "width",
		"calc(100% - "+strconv.Itoa(nameLeft+46)+"px)")
}

// rowDepth returns how many hierarchy rows are above the given row, a row
// directly inside the entity list has a depth of 0
func (hui *WorkspaceHierarchyUI) rowDepth(row *document.Element) int {
	depth := 0
	for p := row.Parent.Value(); p != nil && p != hui.entityList; p = p.Parent.Value() {
		depth++
	}
	return depth
}

func (hui *WorkspaceHierarchyUI) refreshHierarchyToggle(row *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.refreshHierarchyToggle").End()
	toggle := entryToggle(row)
	if toggle == nil {
		return
	}
	kind := entryHeader(row).Children[4].InnerLabel()
	if !hui.hasHierarchyChildren(row) {
		kind.SetText("\ue9fe")
		row.SetAttribute("data-collapsed", "false")
		toggle.InnerLabel().SetText("")
		return
	}
	kind.SetText("\ue2c8")
	if row.Attribute("data-collapsed") == "true" {
		toggle.InnerLabel().SetText(hierarchyToggleCollapsed)
	} else {
		toggle.InnerLabel().SetText(hierarchyToggleExpanded)
	}
}

func (hui *WorkspaceHierarchyUI) refreshEntityLock(row *document.Element, locked bool) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.refreshEntityLock").End()
	lock := entryLock(row)
	if lock == nil {
		return
	}
	hui.setActionState(lock, "lock", locked, hierarchyLockUnlocked, hierarchyLockLocked)
}

func (hui *WorkspaceHierarchyUI) setActionState(el *document.Element, class string, set bool, off, on string) {
	if set {
		el.InnerLabel().SetText(on)
	} else {
		el.InnerLabel().SetText(off)
	}
	if el.HasClass("set") != set {
		classes := []string{"icon", "entryActionIcon", class}
		if set {
			classes = append(classes, "set")
		}
		hui.doc.SetElementClassesWithoutApply(el, classes...)
		// The icon's set class only affects the icon and its label.
		hui.doc.ApplySubtreeStyles(el)
	}
}

func (hui *WorkspaceHierarchyUI) applyChildrenVisibility(row *document.Element) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.applyChildrenVisibility").End()
	collapsed := row.Attribute("data-collapsed") == "true"
	for i := hierarchyEntryChildStart; i < len(row.Children); i++ {
		child := row.Children[i]
		child.UI.SetVisibility(!collapsed)
		if !collapsed {
			hui.applyChildrenVisibility(child)
		}
	}
}

func (hui *WorkspaceHierarchyUI) hasHierarchyChildren(row *document.Element) bool {
	return len(row.Children) > hierarchyEntryChildStart
}

func (hui *WorkspaceHierarchyUI) dragStopped() {
	defer tracing.NewRegion("WorkspaceHierarchyUI.dragStopped").End()
	if hui.dragHover != nil {
		hui.clearElementDragEnterColor(hui.dragHover)
	}
	if !hui.hierarchyDragPreview.UI.Entity().IsActive() {
		return
	}
	hui.hierarchyDragPreview.UI.Hide()
}

func (hui *WorkspaceHierarchyUI) buildEntityClasses(e *document.Element, additionalClasses ...string) []string {
	defer tracing.NewRegion("WorkspaceHierarchyUI.buildEntityClasses").End()
	classes := []string{"hierarchyEntry"}
	if hui.workspace.Value().stageView.Manager().IsSelectedById(e.Attribute("id")) {
		classes = append(classes, "hierarchyEntrySelected")
	}
	classes = append(classes, additionalClasses...)
	return classes
}

func (hui *WorkspaceHierarchyUI) updateEntityName(id, name string) {
	defer tracing.NewRegion("WorkspaceHierarchyUI.updateEntityName").End()
	if e, ok := hui.doc.GetElementById(id); ok {
		entryNameLabel(e).SetText(name)
		if hui.isSearching() {
			hui.refreshRowVisibility()
		}
	}
}

func (hui *WorkspaceHierarchyUI) extendHeight() {
	defer tracing.NewRegion("WorkspaceHierarchyUI.extendHeight").End()
	hui.doc.SetElementClasses(hui.hierarchyArea, "sideBarClosed")
}

func (hui *WorkspaceHierarchyUI) standardHeight() {
	defer tracing.NewRegion("WorkspaceHierarchyUI.standardHeight").End()
	hui.doc.SetElementClasses(hui.hierarchyArea, "sideBarStandard")
}

func entryToggle(row *document.Element) *document.Element {
	return entryHeader(row).Children[2]
}

func entryLock(row *document.Element) *document.Element {
	return entryHeader(row).Children[1]
}

func entryName(row *document.Element) *document.Element {
	return entryHeader(row).Children[3]
}

func entryNameLabel(row *document.Element) *ui.Label {
	return entryName(row).Children[0].InnerLabel()
}

func entryHeader(row *document.Element) *document.Element {
	return row.Children[0]
}

func hierarchyRow(elm *document.Element) *document.Element {
	for elm != nil && !elm.HasClass("hierarchyEntry") {
		elm = elm.Parent.Value()
	}
	return elm
}
