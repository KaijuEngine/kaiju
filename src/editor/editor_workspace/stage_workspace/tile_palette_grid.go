package stage_workspace

import (
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func (t *tilePainter) largePalette() bool { return len(t.doc.Tiles) > 64 || len(t.doc.Regions) > 64 }

func (t *tilePainter) mountGrid() {
	w := t.w
	s := &w.tileUI
	// The renderer already owns the full sheet. Every visible cell samples
	// a different subrectangle without a per-tile PNG, file read or upload.
	cache := w.Host.TextureCache()
	id := t.doc.Texture
	var ok bool
	t.sheet, ok = cache.Find(id, textures.TextureFilterNearest)
	if !ok {
		if raw, _, err := w.ed.Cache().SpriteTexture(w.ed.ProjectFileSystem(), id); err == nil {
			t.sheet, _ = cache.InsertImageTexture(id, raw, textures.TextureFilterNearest)
		}
	}
	if t.sheet != nil {
		size := t.sheet.Size()
		t.regions = make(map[string]matrix.Vec4, len(t.doc.Regions))
		for _, r := range t.doc.Regions {
			x, y, dx, dy := matrix.Float(r.Source[0]), matrix.Float(r.Source[1]), matrix.Float(r.Source[2]), matrix.Float(r.Source[3])
			t.regions[r.ID] = matrix.Vec4{x / size[0], 1 - (y+dy)/size[1], dx / size[0], dy / size[1]}
		}
	}
	if s.virtual == nil {
		s.virtual = common_workspace.NewCollection(&w.UiMan, w.contentUI.element("tileGridViewport").UI, true, func(i int) common_workspace.CollectionItem {
			p := s.active
			tile := p.doc.Tiles[i]
			return common_workspace.CollectionItem{Name: tile.Name, Texture: p.sheet, UV: p.regions[tile.Region], Selected: s.selectedIDs[tile.ID]}
		}, func(i int) {
			if p := s.active; p != nil && !w.stageView.ToolStrokeActive() {
				p.choose(p.doc.Tiles[i], w.Host.Window.Keyboard.HasShift())
			}
		}, nil)
	}
}
