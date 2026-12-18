package authoring

import (
	"errors"
	"fmt"
	"maps"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/matrix"
)

// TileEntities creates ordinary Stage children under the layer. Keeping the
// parent lets the local transform inherit rotation and nonuniform scale without
// decomposing a sheared world matrix. Build on a clone for all-or-nothing edits.
func (d *Document) TileEntities(id string, edit TileEdit, preview bool) ([]stages.EntityDescription, []TileChange, error) {
	next := d.Clone()
	l, s, err := next.tileLayerAt(id)
	if err != nil {
		return nil, nil, err
	}
	if err = s.editable(l); err != nil {
		return nil, nil, err
	}
	var changes []TileChange
	targets := tilemap.Cells{}
	switch edit.Tool {
	case "convert":
		// A previously selected template belongs only to the Entity brush.
		edit.Template = ""
		if len(edit.Path) != 1 {
			return nil, nil, errors.New("convert one occupied cell at a time")
		}
		p := edit.Path[0]
		cell, ok := s.cells[p]
		if !ok {
			return nil, nil, errors.New("choose an occupied cell")
		}
		targets[p] = cell
		delete(s.cells, p)
		changes = []TileChange{{Before: cell, After: tilemap.Cell{X: p.X, Y: p.Y}}}
		encoded, err := s.cells.Encode()
		if err != nil {
			return nil, nil, err
		}
		s.binding.Fields = maps.Clone(s.binding.Fields)
		s.binding.Fields["Cells"] = encoded
		l.get().RawDataBinding = nil
	case "entity":
		edit.Tool = "brush"
		if edit.Template != "" {
			if len(s.doc.Tiles) == 0 {
				return nil, nil, errors.New("missing palette")
			}
			edit.Stamp = []tilemap.Cell{{Tile: s.doc.Tiles[0].ID}}
			edit.Rotation, edit.FlipX, edit.FlipY = 0, false, false
		}
		if _, err = PaintGrid(targets, s.doc, edit, s.grid); err != nil {
			return nil, nil, err
		}
	default:
		return nil, nil, errors.New("expected entity or convert")
	}
	if len(targets) > 1024 {
		return nil, nil, errors.New("place at most 1024 entities per stroke")
	}
	first := len(l.get().Children)
	// Stage stores an offset from the parent in world axes. Convert each
	// tile-local pivot through the layer, including mirrored or scaled grids.
	parent := l.transform()
	world, origin := parent.WorldMatrix(), parent.WorldPosition()
	for _, p := range tilemap.Sorted(targets) {
		pos := s.grid.Center(p)
		a := args{"parent": l.id()}
		if edit.Template != "" {
			a["kind"], a["template"] = "template", edit.Template
		} else {
			c := targets[p]
			tile, ok := s.doc.Tile(c.Tile)
			if !ok {
				return nil, nil, fmt.Errorf("missing tile %q", c.Tile)
			}
			pos = pos.Add(matrix.Vec2{tile.Offset[0], -tile.Offset[1]}.Scale(1 / s.doc.PixelsPerUnit))
			fields := args{"Sprite": string(s.settings.Tileset), "OverridePivot": true, "Pivot": tile.Pivot, "FlipX": c.FlipX, "FlipY": c.FlipY, "SortingLayer": s.settings.SortingLayer, "LayerName": s.settings.LayerName, "Order": s.settings.Order}
			if tile.Clip != "" {
				fields["Clip"] = tile.Clip
			} else {
				fields["Region"] = tile.Region
			}
			a["name"], a["kind"], a["fields"] = tile.Name, "sprite", fields
			a["rotation"] = matrix.Vec3{0, 0, -matrix.Float(c.Rotation)}
		}
		a["position"] = world.TransformPoint(matrix.Vec3{pos[0], pos[1], 0}).Subtract(origin)
		if _, err = next.Call("stage.create", a); err != nil {
			return nil, nil, err
		}
	}
	created := l.get().Children[first:]
	if !preview {
		d.Stage = next.Stage
		d.index = nil
	}
	return created, changes, nil
}

func (s tileLayer) editable(l *location) error {
	if l.get().Locked || l.parent.get().Locked || s.settings.Locked {
		return errors.New("unlock the grid and layer before painting")
	}
	if !s.settings.Visible {
		return errors.New("show the layer before painting")
	}
	return nil
}
