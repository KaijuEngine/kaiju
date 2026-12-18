package stage_workspace

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/platform/hid"
)

// The shelf's Content document stays alive. Its list, query, filters, expanded
// branches and search field never become the palette's storage.
type tilePaintUI struct {
	active                 *tilePainter
	virtual                *common_workspace.Collection
	selectedIDs            map[string]bool
	overlay                transform_tools.Overlay
	controls, hint, launch *document.Element
	inspected              *editor_stage_manager.StageEntity
	clipboard              []tilemap.Cell
	clipboardSource        string
	collapsed, maximized   bool
	scrollX, scrollY       float32
	previews               map[string][]*document.Element
}

var tileButtons = []string{"Brush", "Erase", "Pick", "Fill", "Rectangle", "Select", "Move", "Duplicate", "Copy", "Paste", "Rotate", "FlipX", "FlipY", "Edit", "More", "Settings", "Back", "CloseSettings", "Line", "Ellipse", "Connected", "Replace", "Pattern", "Scatter", "Terrain", "TerrainErase", "Clear", "Entity", "Convert", "Chunks", "Solo", "Save", "Load", "Forget"}

func (s *tilePaintUI) init(w *StageWorkspace) {
	s.controls, _ = w.detailsDoc.GetElementById("tileLayerTools")
	s.launch, _ = w.detailsDoc.GetElementById("paintTiles")
	s.hint, _ = w.detailsDoc.GetElementById("tileHint")
	s.controls.UI.Hide()
	s.launch.UI.AddEvent(ui.EventTypeClick, func() {
		if s.active != nil {
			w.stageView.StopInteractiveTool()
			return
		}
		if e := s.selected(w); e != nil {
			painter, err := newTilePainter(w, e)
			if err != nil {
				s.hint.InnerLabel().SetText(err.Error())
				return
			}
			if !w.stageView.BeginInteractiveTool(painter) {
				s.hint.InnerLabel().SetText("Finish the current tool first.")
			}
		}
	})
	c := &w.contentUI
	c.element("tilePalette").UI.Hide()
	c.element("tileTemplate").UI.Hide()
	for _, name := range tileButtons {
		button := c.element("tile" + name)
		button.UI.AddEvent(ui.EventTypeClick, func() {
			if s.active != nil && !w.stageView.ToolStrokeActive() {
				s.active.action(strings.ToLower(name))
			}
		})
	}
}

func (s *tilePaintUI) selected(w *StageWorkspace) *editor_stage_manager.StageEntity {
	m := w.stageView.Manager()
	sel := m.Selection()
	if len(sel) != 1 || (w.detailsUI.pinned != nil && w.detailsUI.pinned != sel[0]) {
		return nil
	}
	e := sel[0]
	for _, b := range e.DataBindings() {
		if b.Gen.RegisterKey == grid.LayerBindingKey() {
			return e
		}
	}
	return nil
}

func (s *tilePaintUI) updateDetails(w *StageWorkspace) {
	if s.controls == nil {
		return
	}
	e := s.selected(w)
	if s.inspected != e {
		s.inspected = e
		s.controls.UI.SetVisibility(e != nil)
		s.hint.InnerLabel().SetText("Paint on this layer using its parent grid.")
	}
}

func newTilePainter(w *StageWorkspace, e *editor_stage_manager.StageEntity) (*tilePainter, error) {
	settings, ok := data_binding_renderer.TileGrid(e)
	if !ok || settings.Validate() != nil {
		return nil, fmt.Errorf("Attach this layer to a valid Grid parent.")
	}
	layer, ok := data_binding_renderer.TileLayer(e)
	if !ok || !tileEditable(e, layer) {
		return nil, fmt.Errorf("Unlock and show the grid and layer to paint.")
	}
	if layer.Tileset == "" {
		return nil, fmt.Errorf("Assign a sprite with tiles in Tileset.")
	}
	doc, cells, err := layer.Resolve(func(id string) ([]byte, error) {
		cc, err := w.ed.Cache().Read(id)
		if err != nil {
			return nil, err
		}
		return w.ed.ProjectFileSystem().ReadFile(cc.Path)
	})
	if err != nil {
		return nil, err
	}
	if len(doc.Tiles) == 0 {
		return nil, fmt.Errorf("Add tiles in Sprite Studio first.")
	}
	b := e.DataBindingsByKey(grid.LayerBindingKey())
	if len(b) != 1 {
		return nil, fmt.Errorf("Use one tile layer per entity.")
	}
	t := &tilePainter{w: w, e: e, binding: b[0], grid: settings, layer: layer, doc: doc, cells: cells}
	t.state = tileState{brush: authoring.TileEdit{Tool: "brush", Stamp: []tilemap.Cell{{Tile: doc.Tiles[0].ID}}}}
	return t, nil
}

func tileEditable(e *editor_stage_manager.StageEntity, layer grid.LayerEntityData) bool {
	parent := editor_stage_manager.EntityToStageEntity(e.Parent)
	return parent != nil && !parent.IsLocked() && !parent.IsDeleted() && parent.IsActive() &&
		!layer.Locked && layer.Visible && !e.IsLocked() && !e.IsDeleted() && e.IsActive() && !e.IsIsolatedOut()
}

func (t *tilePainter) ViewportToolLabel() string { return "Paint Tiles" }
func (t *tilePainter) ViewportToolControls() editor_stage_view.ToolControls {
	t.mount()
	return editor_stage_view.ToolControls{SelectionBound: true, Overlay: t.paint}
}
func (t *tilePainter) ViewportToolResume() func() editor_stage_view.InteractiveViewportTool {
	w, e, state, source := t.w, t.e, t.state, t.layer.Tileset
	state.brush.Stamp = slices.Clone(state.brush.Stamp)
	scroll := w.contentUI.element("tileChoices").UIPanel.ScrollY()
	if t.largePalette() {
		scroll = w.tileUI.virtual.Scroll()
	}
	contentScroll := [2]float32{w.tileUI.scrollX, w.tileUI.scrollY}
	return func() editor_stage_view.InteractiveViewportTool {
		if w.tileUI.selected(w) != e {
			return nil
		}
		p, err := newTilePainter(w, e)
		if err != nil || p.layer.Tileset != source || !validStamp(p.doc, state.brush) {
			return nil
		}
		p.state = state
		p.scroll = scroll
		p.contentScroll = &contentScroll
		return p
	}
}

func (t *tilePainter) mount() {
	w := t.w
	s, c := &w.tileUI, &w.contentUI
	s.active = t
	s.collapsed, s.maximized = c.collapsed, w.maximized
	s.scrollX, s.scrollY = c.contentPreviewArea.UIPanel.ScrollX(), c.contentPreviewArea.UIPanel.ScrollY()
	if t.contentScroll != nil {
		s.scrollX, s.scrollY = t.contentScroll[0], t.contentScroll[1]
	}
	c.collapsed, w.maximized = false, false
	c.tooltip.Hide()
	c.element("contentShelfBar").UI.Hide()
	c.element("tilePalette").UI.Show()
	w.layoutPanels()
	s.launch.UI.ToButton().Label().SetText("Done painting")
	s.hint.InnerLabel().SetText("Escape cancels the stroke and leaves painting.")
	c.element("tileGridViewport").UI.SetVisibility(t.largePalette())
	c.element("tileChoices").UI.SetVisibility(!t.largePalette())
	if t.largePalette() {
		t.mountGrid()
	} else {
		t.mountChoices()
	}
	t.setupBrushOptions()
	t.syncPalette()
	w.Host.RunAfterFrames(2, func() {
		if s.active == t {
			if t.largePalette() {
				s.virtual.SetScroll(t.scroll)
			} else {
				c.element("tileChoices").UIPanel.SetScrollY(t.scroll)
			}
		}
	})
}
func (t *tilePainter) mountChoices() {
	w := t.w
	s, c := &w.tileUI, &w.contentUI
	s.previews = map[string][]*document.Element{}
	choices := c.doc.DuplicateElementRepeatWithoutApplyStyles(c.element("tileTemplate"), len(t.doc.Tiles))
	owner := string(t.layer.Tileset) + "#region="
	for i, node := range choices {
		tile := t.doc.Tiles[i]
		node.SetAttribute("data-tile", tile.ID)
		node.SetAttribute("title", tile.Name+" · Shift-click to extend the stamp")
		node.Children[1].InnerLabel().SetText(tile.Name)
		node.Children[0].UI.Hide()
		node.UI.AddEvent(ui.EventTypeClick, func() {
			if s.active == t && !w.stageView.ToolStrokeActive() {
				t.choose(tile, w.Host.Window.Keyboard.HasShift())
			}
		})
		node.UI.Show()
		key := owner + tile.Region
		s.previews[key] = append(s.previews[key], node.Children[0])
	}
	for id := range s.previews {
		s.preview(w, id)
	}
	// A region request renders every thumbnail on this sheet.
	w.ed.ContentPreviewer().GeneratePreviews([]string{owner})
}

func (s *tilePaintUI) preview(w *StageWorkspace, id string) {
	images := s.previews[id]
	if len(images) == 0 {
		return
	}
	if tex, err := w.ed.ContentPreviewer().LoadPreviewImage(id); err == nil {
		for _, img := range images {
			img.UI.ToImage().SetTexture(tex)
			img.UI.ToPanel().SetUseBlending(true)
			img.UI.Show()
		}
	}
}

func (t *tilePainter) StopViewportTool() {
	t.pending = nil
	w := t.w
	s, c := &w.tileUI, &w.contentUI
	t.clearGhost()
	t.stopStreaming()
	s.overlay.Hide()
	if s.virtual != nil {
		s.virtual.Reload(0)
	}
	s.selectedIDs = nil
	s.active = nil
	s.previews = nil
	s.launch.UI.ToButton().Label().SetText("Paint Tiles")
	s.hint.InnerLabel().SetText("Paint on this layer using its parent grid.")
	choices := c.element("tileChoices")
	for i := len(choices.Children) - 1; i > 0; i-- {
		c.doc.RemoveElementWithoutApplyStyles(choices.Children[i])
	}
	c.element("tilePalette").UI.Hide()
	c.element("contentShelfBar").UI.Show()
	c.collapsed, w.maximized = s.collapsed, s.maximized
	w.layoutPanels()
	w.Host.RunAfterFrames(2, func() {
		if w.isOpen && s.active == nil && c.contentPreviewArea != nil {
			c.contentPreviewArea.UIPanel.SetScrollX(s.scrollX)
			c.contentPreviewArea.UIPanel.SetScrollY(s.scrollY)
		}
	})
}

func (t *tilePainter) syncPalette() {
	c := &t.w.contentUI
	brush := t.state.brush
	for _, name := range tileButtons {
		selected := strings.EqualFold(name, brush.Tool) || name == "FlipX" && brush.FlipX || name == "FlipY" && brush.FlipY
		node := c.element("tile" + name)
		if selected {
			c.doc.SetElementClassesWithoutApply(node, "active")
		} else {
			c.doc.SetElementClassesWithoutApply(node)
		}
	}
	selected := map[string]bool{}
	for _, cell := range brush.Stamp {
		selected[cell.Tile] = true
	}
	if t.largePalette() {
		s := &t.w.tileUI
		s.selectedIDs = selected
		s.virtual.Reload(len(t.doc.Tiles))
	}
	for _, choice := range c.element("tileChoices").Children[1:] {
		classes := []string{"tileChoice"}
		if selected[choice.Attribute("data-tile")] {
			classes = append(classes, "active")
		}
		c.doc.SetElementClassesWithoutApply(choice, classes...)
	}
	t.syncStreamingButtons()
	c.doc.ApplySubtreeStyles(c.element("tilePalette"))
	t.clearGhost()
	t.status("")
}

func (t *tilePainter) status(message string) {
	b := t.state.brush
	name := fmt.Sprintf("%d tiles", len(b.Stamp))
	if len(b.Stamp) == 1 {
		if tile, ok := t.doc.Tile(b.Stamp[0].Tile); ok {
			name = tile.Name
		}
	}
	if message == "" {
		message = "Shift-click tiles to build a stamp"
	}
	label := t.w.contentUI.element("tileStatus").InnerLabel()
	text := fmt.Sprintf("%s  ·  %s  ·  %d°  ·  %s", b.Tool, name, b.Rotation, message)
	if label.Text() != text {
		label.SetText(text)
	}
}

func (t *tilePainter) choose(tile visual2d.Tile, extend bool) {
	if t.pending != nil {
		return
	}
	b := &t.state.brush
	if extend {
		next := 0
		for _, cell := range b.Stamp {
			next = max(next, cell.X+1)
		}
		b.Stamp = append(b.Stamp, tilemap.Cell{X: next, Tile: tile.ID})
	} else {
		b.Stamp = []tilemap.Cell{{Tile: tile.ID}}
	}
	b.Rotation, b.FlipX, b.FlipY = 0, false, false
	switch b.Tool {
	case "pattern", "scatter", "terrain", "line", "ellipse", "entity", "replace":
	default:
		b.Tool = "brush"
	}
	t.syncPalette()
}

func (t *tilePainter) shortcut(p hid.KeyPress) bool {
	if p.Alt || p.Shift {
		return false
	}
	for _, k := range []struct {
		key    hid.KeyboardKey
		ctrl   bool
		action string
	}{
		{hid.KeyboardKeyB, false, "brush"}, {hid.KeyboardKeyE, false, "erase"}, {hid.KeyboardKeyI, false, "pick"},
		{hid.KeyboardKeyR, false, "rotate"}, {hid.KeyboardKeyX, false, "flipx"}, {hid.KeyboardKeyY, false, "flipy"},
		{hid.KeyboardKeyF, false, "fill"}, {hid.KeyboardKeyC, true, "copy"}, {hid.KeyboardKeyV, true, "paste"}, {hid.KeyboardKeyD, true, "duplicate"},
	} {
		if p.Key == k.key && p.Ctrl == k.ctrl {
			t.action(k.action)
			return true
		}
	}
	return false
}

func (t *tilePainter) selectedTile() editor_workspace.AssetTarget {
	return editor_workspace.AssetTarget{Asset: string(t.layer.Tileset), Region: "tile:" + t.state.brush.Stamp[0].Tile}
}

func (t *tilePainter) action(action string) {
	if t.pending != nil {
		return
	}
	s := &t.w.tileUI
	state := &t.state
	b := &state.brush
	if action == "terrainerase" {
		action = "terrainErase"
	}
	if t.optionAction(action) {
		return
	}
	if (action == "fill" || action == "rectangle" || action == "replace" || action == "ellipse" || action == "terrain") && (len(b.Stamp) != 1 || b.Stamp[0].Coord() != (tilemap.Coord{})) {
		t.status("Choose a single tile for " + action)
		return
	}
	switch action {
	case "edit":
		editor_workspace.VisitAsset(t.w.ed, t.selectedTile())
		return
	case "rotate", "flipx", "flipy":
		candidate := *b
		switch action {
		case "rotate":
			candidate.Rotation = (b.Rotation + 90) % 360
		case "flipx":
			candidate.FlipX = !b.FlipX
		case "flipy":
			candidate.FlipY = !b.FlipY
		}
		if !validStamp(t.doc, candidate) {
			t.status("Orientation unavailable for this tile")
			return
		}
		*b = candidate
	case "move", "duplicate", "copy", "fill", "replace":
		if !state.selected {
			t.status("Select a bounded region first")
			return
		}
		if action != "fill" && action != "replace" {
			cells, err := authoring.CopyTileSelection(t.cells, state.from, state.to, state.mask)
			if err != nil {
				t.status(err.Error())
				return
			}
			if len(cells) == 0 {
				t.status("The selection is empty")
				return
			}
			if action == "copy" {
				s.clipboard, s.clipboardSource = cells, string(t.layer.Tileset)
				t.status(fmt.Sprintf("Copied %d cells. Choose Paste to place.", len(cells)))
				return
			}
			// Move and duplicate start in the selection's original orientation.
			*b = authoring.TileEdit{Stamp: cells}
		}
		b.Tool = action
	case "paste":
		next := authoring.TileEdit{Tool: "paste", Stamp: slices.Clone(s.clipboard)}
		if s.clipboardSource != string(t.layer.Tileset) || !validStamp(t.doc, next) {
			t.status("Copy a selection from this tileset first")
			return
		}
		*b = next
	default:
		b.Tool = action
	}
	t.syncPalette()
}

func validStamp(doc visual2d.SpriteDocument, b authoring.TileEdit) bool {
	cells, err := authoring.TileStamp(b, tilemap.Coord{})
	if err != nil {
		return false
	}
	for _, c := range cells {
		tile, ok := doc.Tile(c.Tile)
		if !ok || !tile.Allows(c.Rotation/90, c.FlipX, c.FlipY) {
			return false
		}
	}
	return true
}
