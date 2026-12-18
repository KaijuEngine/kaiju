package sprite_workspace

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/tilemap"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
)

type terrainEditor struct {
	rules     bool
	direction string
	layout    map[string]string
	seed      int
	preview   v.Tile
	sequence  *v.FrameSequence
	elapsed   float64
}

func (w *Workspace) refreshTerrain(tile *v.Tile) {
	s := &w.tiles.terrain
	s.sequence = nil
	if tile == nil {
		return
	}
	info := !s.rules && !w.tiles.collision
	w.active("tileInfo", info)
	w.active("tileShapes", w.tiles.collision)
	w.el("tileShapeFields").UI.SetVisibility(w.tiles.collision)
	if w.tiles.collision {
		w.refreshTileShape(tile)
	}
	w.active("tileRules", s.rules)
	w.el("tileRuleFields").UI.SetVisibility(s.rules)
	w.el("tileInfoFields").UI.SetVisibility(info)
	w.el("tileClipPrev").UI.SetDisabled(len(w.doc.Clips) == 0)
	w.el("tileClipNext").UI.SetDisabled(len(w.doc.Clips) == 0)
	clip := "Static"
	if c, ok := w.doc.Clip(tile.Clip); ok {
		clip = c.Name
	}
	w.text("tileClip", clip)
	s.preview = *tile
	if s.rules {
		w.previewTerrain(tile)
	}
	if s.preview.Clip != "" {
		s.sequence, _ = w.doc.Sequence(s.preview.Clip)
		s.elapsed = 0
		w.updateTileClip(0)
	}
}

func (w *Workspace) updateTileClip(dt float64) {
	s := &w.tiles.terrain
	if s.sequence == nil {
		return
	}
	s.elapsed += dt
	i, _ := s.sequence.Sample(s.elapsed)
	if id := s.sequence.Frame(i).Region; id != s.preview.Region {
		s.preview.Region = id
		w.view.dirty = true
	}
}

func (w *Workspace) previewTerrain(tile *v.Tile) {
	s := &w.tiles.terrain
	if s.direction == "" {
		s.direction = "N"
	}
	w.field("ruleTerrain", tile.Terrain)
	w.field("ruleWeight", max(1, tile.Weight))
	w.field("ruleCondition", tile.Neighbors[s.direction])
	w.field("sampleValue", s.layout[s.direction])
	w.field("sampleSeed", s.seed)
	w.text("ruleLabel", "Require "+s.direction)
	w.text("sampleLabel", "Preview "+s.direction)
	for _, dir := range []string{"NW", "N", "NE", "W", "E", "SW", "S", "SE"} {
		label := dir
		if test := tile.Neighbors[dir]; test != "" {
			label += " " + test
		}
		w.active("ruleDir"+dir, s.direction == dir)
		w.text("ruleDir"+dir, label)
	}
	w.text("ruleMatch", "No terrain")
	if tile.Terrain == "" {
		w.status("Enter a terrain name to group variants. Clear the name to remove this tile's rule.")
		return
	}
	result, err := authoring.PreviewTerrain(w.doc, tile.Terrain, s.layout, tilemap.Coord{}, s.seed)
	if err != nil {
		w.report(err)
		return
	}
	if !result.Matched {
		w.text("ruleMatch", "Missing rule")
		w.status(result.Message + " Showing the selected tile.")
		return
	}
	s.preview, _ = w.doc.Tile(result.Tile)
	w.text("ruleMatch", s.preview.Name)
	w.status(fmt.Sprintf("Preview for %s at (0, 0). Matching variants: %d. Select a direction to edit its condition or preview neighbor.", tile.Terrain, len(result.Candidates)))
}

func (s *terrainEditor) useRule(t *v.Tile) {
	s.layout = map[string]string{}
	for direction, test := range t.Neighbors {
		switch test {
		case "other":
			// An unnamed placeholder for a different terrain in a sample.
			test = "neighbor"
			if test == t.Terrain {
				test = "neighbor2"
			}
		case "different", "empty":
			continue
		}
		s.layout[direction] = test
	}
}

func (w *Workspace) terrainAction(e *document.Element) {
	if w.model == nil || w.mode != "tileset" {
		return
	}
	s := &w.tiles.terrain
	d := w.model.Document()
	t := w.tiles.selected(&d)
	if t == nil {
		return
	}
	id := e.Attribute("id")
	if dir, ok := strings.CutPrefix(id, "ruleDir"); ok && v.TerrainDirection(dir) {
		s.direction = dir
		w.refresh()
		return
	}
	edit := false
	var err error
	switch id {
	case "tileInfo", "tileRules":
		w.tiles.collision = false
		s.rules = id == "tileRules"
		if !s.rules {
			w.status("Choose a frame clip or leave the tile static. Create clips in Animate.")
		}
	case "tileClipPrev", "tileClipNext":
		n := len(d.Clips) + 1
		idx := 0
		for i, c := range d.Clips {
			if c.ID == t.Clip {
				idx = i + 1
				break
			}
		}
		if id == "tileClipPrev" {
			idx = (idx + n - 1) % n
		} else {
			idx = (idx + 1) % n
		}
		t.Clip = ""
		if idx > 0 {
			t.Clip = d.Clips[idx-1].ID
		}
		edit = true
	case "sampleClear":
		s.layout = nil
	case "sampleRule":
		s.useRule(t)
	case "sampleValue":
		value := w.input(id)
		if value == "other" || value == "different" || value != "" && !v.ValidID(value) {
			err = errors.New("enter a specific terrain name, same, occupied or empty")
			break
		}
		if s.layout == nil {
			s.layout = map[string]string{}
		}
		s.layout[s.direction] = value
	case "sampleSeed":
		next, parseErr := strconv.Atoi(w.input(id))
		if parseErr != nil {
			err = errors.New("enter an integer preview seed")
		} else {
			s.seed = next
		}
	case "ruleTerrain":
		t.Terrain = w.input(id)
		if t.Terrain == "" {
			t.Neighbors = nil
			t.Weight = 0
		}
		edit = true
	case "ruleWeight":
		t.Weight, err = strconv.Atoi(w.input(id))
		if err != nil || t.Weight < 1 {
			err = errors.New("enter a positive integer weight")
		}
		edit = true
	case "ruleCondition", "ruleSame", "ruleEmpty", "ruleOther", "ruleAny":
		test := w.input("ruleCondition")
		if id != "ruleCondition" {
			test = strings.ToLower(strings.TrimPrefix(id, "rule"))
		}
		if id == "ruleAny" || test == "" {
			delete(t.Neighbors, s.direction)
			if len(t.Neighbors) == 0 {
				t.Neighbors = nil
			}
		} else {
			if t.Neighbors == nil {
				t.Neighbors = map[string]string{}
			}
			t.Neighbors[s.direction] = test
		}
		edit = true
	}
	if edit && err == nil {
		err = w.model.Edit(d)
	}
	w.refresh()
	w.report(err)
}
