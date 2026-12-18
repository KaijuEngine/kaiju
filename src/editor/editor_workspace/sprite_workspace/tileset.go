package sprite_workspace

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
	"uuid"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

const tilesPerPage = 8

type tileEditor struct {
	terrain      terrainEditor
	collision    bool
	shapeKind    string
	index, meta  int
	turns        int
	flipX, flipY bool
	palette      *image.RGBA
}

func (s *tileEditor) selected(doc *v.SpriteDocument) *v.Tile {
	s.index = max(0, min(s.index, len(doc.Tiles)-1))
	if len(doc.Tiles) == 0 {
		return nil
	}
	return &doc.Tiles[s.index]
}

func (w *Workspace) tileRegion() v.Region {
	if t := w.tiles.selected(&w.doc); t != nil {
		if r, ok := w.doc.Region(t.Region); ok {
			return r
		}
	}
	return w.doc.Regions[w.index]
}

func (w *Workspace) selectTile(index int) {
	s := &w.tiles
	s.index, s.meta = index, 0
	s.turns, s.flipX, s.flipY = 0, false, false
	if t := s.selected(&w.doc); t != nil {
		w.selectIndex(slices.IndexFunc(w.doc.Regions, func(r v.Region) bool { return r.ID == t.Region }))
	} else {
		w.refresh()
	}
	w.view.fit(w.canvasSize())
}

func (w *Workspace) refreshTile() {
	s := &w.tiles
	t := s.selected(&w.doc)
	n := len(w.doc.Tiles)
	start := s.index / tilesPerPage * tilesPerPage
	w.el("tilePagePrev").UI.SetDisabled(start == 0)
	w.el("tilePageNext").UI.SetDisabled(start+tilesPerPage >= n)
	w.el("tileSelection").UI.SetVisibility(t != nil)
	w.refreshTerrain(t)
	for _, id := range []string{"tileTurn", "tileMirrorX", "tileMirrorY"} {
		w.el(id).UI.SetVisibility(t != nil)
	}
	if t == nil {
		w.text("tileRange", "Add a tile to start a palette")
		return
	}
	w.text("tileRange", fmt.Sprintf("Tiles %d – %d of %d", start+1, min(n, start+tilesPerPage), n))
	w.text("tileHeading", fmt.Sprintf("Tile %d of %d", s.index+1, n))
	w.field("tileName", t.Name)
	w.field("tileDX", t.Offset[0])
	w.field("tileDY", t.Offset[1])
	w.field("tilePX", t.Pivot[0])
	w.field("tilePY", t.Pivot[1])
	w.field("tileCollision", t.Collision)
	w.text("tileSource", w.tileRegion().Name)
	w.el("tileBind").UI.SetDisabled(t.Region == w.doc.Regions[w.index].ID)
	w.active("tileRotate", t.AllowRotate)
	w.active("tileFlipX", t.AllowFlipX)
	w.active("tileFlipY", t.AllowFlipY)
	if !t.AllowRotate {
		s.turns = 0
	}
	s.flipX = s.flipX && t.AllowFlipX
	s.flipY = s.flipY && t.AllowFlipY
	w.el("tileTurn").UI.SetDisabled(!t.AllowRotate)
	w.el("tileMirrorX").UI.SetDisabled(!t.AllowFlipX)
	w.el("tileMirrorY").UI.SetDisabled(!t.AllowFlipY)
	w.text("tileTurn", fmt.Sprintf("%d°", s.turns*90))
	w.active("tileMirrorX", s.flipX)
	w.active("tileMirrorY", s.flipY)
	keys := slices.Sorted(maps.Keys(t.Metadata))
	if s.meta >= len(keys) {
		s.meta = len(keys) - 1
	}
	w.el("tileMetaNext").UI.SetDisabled(len(keys) == 0)
	w.el("tileMetaPrev").UI.SetDisabled(len(keys) == 0)
	w.el("tileMetaDelete").UI.SetDisabled(s.meta < 0)
	key := ""
	label := "Metadata"
	if s.meta >= 0 {
		key = keys[s.meta]
		label = fmt.Sprintf("Metadata (%d of %d)", s.meta+1, len(keys))
	}
	w.text("tileMetaHeading", label)
	w.field("tileKey", key)
	w.field("tileValue", t.Metadata[key])
}

func (w *Workspace) tileAction(e *document.Element) {
	if w.model == nil || w.mode != "tileset" {
		return
	}
	id := e.Attribute("id")
	s := &w.tiles
	n := len(w.doc.Tiles)
	start := s.index / tilesPerPage * tilesPerPage
	switch id {
	case "tilePalette":
		p, inside := e.UI.CursorPositionInBox()
		index := start + int(p[0]*tilesPerPage)
		if inside && index >= start && index < min(n, start+tilesPerPage) {
			w.selectTile(index)
		}
		return
	case "tilePagePrev", "tilePageNext":
		if id == "tilePagePrev" {
			start -= tilesPerPage
		} else {
			start += tilesPerPage
		}
		if start >= 0 && start < n {
			w.selectTile(start)
		}
		return
	case "tileTurn", "tileMirrorX", "tileMirrorY":
		switch id {
		case "tileTurn":
			s.turns = (s.turns + 1) % 4
		case "tileMirrorX":
			s.flipX = !s.flipX
		case "tileMirrorY":
			s.flipY = !s.flipY
		}
		w.refreshTile()
		w.view.dirty = true
		return
	}
	d := w.model.Document()
	t := s.selected(&d)
	if id == "tileNew" || id == "tileAll" {
		if err := addTiles(&d, w.index, id == "tileAll"); err != nil {
			w.report(err)
			return
		}
		if len(d.Tiles) == n {
			w.status("Every region already has a tile.")
			return
		}
		if err := w.model.Edit(d); err != nil {
			w.report(err)
			return
		}
		w.refresh()
		w.selectTile(n)
		w.status(fmt.Sprintf("Added %d tiles. Save to update the Stage palette.", len(d.Tiles)-n))
		return
	}
	if t == nil {
		return
	}
	value := ""
	if e.IsInput() {
		value = w.input(id)
	}
	region := w.doc.Regions[w.index]
	var err error
	switch id {
	case "tileDelete":
		d.Tiles = slices.Delete(d.Tiles, s.index, s.index+1)
	case "tileBind":
		t.Region = region.ID
	case "tileReset":
		t.Pivot = w.tileRegion().Pivot
	case "tileMetaSet", "tileValue", "tileMetaDelete", "tileMetaNew", "tileMetaPrev", "tileMetaNext":
		err = s.editMetadata(t, id, w.input("tileKey"), w.el("tileValue").UI.ToInput().Text())
	default:
		err = editTile(t, id, value)
	}
	if err == nil {
		err = w.model.Edit(d)
	}
	if err != nil {
		w.report(err)
		if id != "tileMetaSet" && id != "tileValue" {
			w.refresh()
		}
		return
	}
	w.refresh()
	switch id {
	case "tileDelete":
		w.selectTile(s.index)
		w.status("Tile removed. Undo to restore it. Check painted layers for references before saving.")
	case "tileBind":
		w.view.fit(w.canvasSize())
		w.status("Source changed. The tile ID, pivot and offset are unchanged.")
	}
}

// Adding the unused regions again after reslicing preserves existing tile
// identities and hand-authored overrides. Explicit additions may share a region.
func addTiles(d *v.SpriteDocument, selected int, unused bool) error {
	used := make(map[string]bool, len(d.Tiles))
	for _, t := range d.Tiles {
		used[t.Region] = true
	}
	for i, r := range d.Regions {
		if unused && used[r.ID] || !unused && i != selected {
			continue
		}
		if len(d.Tiles) >= v.MaxSpriteRegions {
			return errors.New("tile limit reached")
		}
		d.Tiles = append(d.Tiles, v.Tile{ID: uuid.NewV7().String(), Name: r.Name, Region: r.ID, Pivot: r.Pivot, AllowRotate: true, AllowFlipX: true, AllowFlipY: true})
	}
	return nil
}

func editTile(t *v.Tile, id, value string) error {
	switch id {
	case "tileName":
		t.Name = value
	case "tileCollision":
		t.Collision = value
	case "tileRotate":
		t.AllowRotate = !t.AllowRotate
	case "tileFlipX":
		t.AllowFlipX = !t.AllowFlipX
	case "tileFlipY":
		t.AllowFlipY = !t.AllowFlipY
	case "tileDX", "tileDY", "tilePX", "tilePY":
		val, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return errors.New("enter a number in pixels")
		}
		target := &t.Offset
		if strings.HasPrefix(id, "tileP") {
			target = &t.Pivot
		}
		axis := 0
		if strings.HasSuffix(id, "Y") {
			axis = 1
		}
		target[axis] = matrix.Float(val)
	default:
		return fmt.Errorf("unknown tile action %q", id)
	}
	return nil
}

func (s *tileEditor) editMetadata(t *v.Tile, id, key, value string) error {
	keys := slices.Sorted(maps.Keys(t.Metadata))
	n := len(keys)
	switch id {
	case "tileMetaNew":
		s.meta = -1
	case "tileMetaNext", "tileMetaPrev":
		if n == 0 {
			return nil
		}
		if id == "tileMetaNext" {
			s.meta = (s.meta + 1) % n
		} else {
			s.meta = (max(0, s.meta) + n - 1) % n
		}
	case "tileMetaDelete":
		if s.meta >= 0 && s.meta < n {
			delete(t.Metadata, keys[s.meta])
			if len(t.Metadata) == 0 {
				t.Metadata = nil
			}
		}
	default:
		if key == "" {
			return errors.New("enter a metadata key")
		}
		if _, ok := t.Metadata[key]; ok && (s.meta < 0 || s.meta >= n || keys[s.meta] != key) {
			return errors.New("that metadata key already exists")
		}
		if s.meta >= 0 && s.meta < n {
			delete(t.Metadata, keys[s.meta])
		}
		if t.Metadata == nil {
			t.Metadata = map[string]string{}
		}
		t.Metadata[key] = value
		s.meta = slices.Index(slices.Sorted(maps.Keys(t.Metadata)), key)
	}
	return nil
}
