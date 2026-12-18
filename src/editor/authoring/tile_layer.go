package authoring

import (
	"errors"
	"fmt"
	"maps"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
)

func tileComponent(e *entity, kind string) (*stages.EntityDataBinding, error) {
	var found *stages.EntityDataBinding
	for i, b := range e.DataBinding {
		if componentNames[b.RegistraionKey] == kind {
			if found != nil {
				return nil, fmt.Errorf("multiple %s components on %q", kind, e.Name)
			}
			found = &e.DataBinding[i]
		}
	}
	return found, nil
}

func (d *Document) GridSettings(b stages.EntityDataBinding) (grid.GridEntityData, error) {
	g, err := componentSettings[grid.GridEntityData](d, b, "grid")
	if err != nil {
		return g, err
	}
	return g, g.Validate()
}

func (d *Document) LayerSettings(b stages.EntityDataBinding) (grid.LayerEntityData, error) {
	return componentSettings[grid.LayerEntityData](d, b, "tileLayer")
}

func (d *Document) gridSettings(e *entity) (grid.GridEntityData, error) {
	b, err := tileComponent(e, "grid")
	if err != nil {
		return grid.GridEntityData{}, err
	}
	if b == nil {
		return grid.GridEntityData{}, fmt.Errorf("%q needs a Grid component", e.Name)
	}
	return d.GridSettings(*b)
}

type tileLayer struct {
	binding  *stages.EntityDataBinding
	grid     grid.GridEntityData
	settings grid.LayerEntityData
	doc      visual2d.SpriteDocument
	cells    tilemap.Cells
}

func (d *Document) layerState(e *entity, parent *location) (tileLayer, error) {
	var s tileLayer
	if parent == nil {
		return s, fmt.Errorf("tile layer %q requires a direct Grid parent", e.Name)
	}
	var err error
	if s.grid, err = d.gridSettings(parent.get()); err != nil {
		return s, err
	}
	s.binding, err = tileComponent(e, "tileLayer")
	if err != nil {
		return s, err
	}
	if s.binding == nil {
		return s, fmt.Errorf("%q needs a Tile Layer component", e.Name)
	}
	s.settings, err = d.LayerSettings(*s.binding)
	if err != nil {
		return s, err
	}
	if d.Files == nil || d.Cache == nil {
		return s, errors.New("tile layer requires a project filesystem")
	}
	s.doc, s.cells, err = s.settings.Resolve(d.spriteBytes)
	return s, err
}

// Validate hierarchy before a reparent or component edit. A Grid cannot
// silently disappear from beneath an existing layer.
func (d *Document) checkGrid(e *entity, parent *location) error {
	g, err := tileComponent(e, "grid")
	if err != nil {
		return err
	}
	if g != nil {
		if _, err = d.gridSettings(e); err != nil {
			return err
		}
	} else {
		for i := range e.Children {
			if b, err := tileComponent(&e.Children[i], "tileLayer"); err != nil {
				return err
			} else if b != nil {
				return fmt.Errorf("child %q requires a Grid parent", e.Children[i].Name)
			}
		}
	}
	b, err := tileComponent(e, "tileLayer")
	if err != nil || b == nil {
		return err
	}
	s, err := d.layerState(e, parent)
	if err != nil {
		return err
	}
	// DecodeSprite checks the document without the image. Verify the real
	// sheet on layer assignment and project validation, including reimports
	// that changed dimensions without changing either Content ID.
	_, size, err := d.Cache.SpriteTexture(d.Files, s.doc.Texture)
	if err != nil {
		return fmt.Errorf("tile layer %q texture: %w", e.Name, err)
	}
	if err = s.doc.Validate(size); err != nil {
		return fmt.Errorf("tile layer %q tileset: %w", e.Name, err)
	}
	return nil
}

func (d *Document) tileLayerAt(id string) (*location, tileLayer, error) {
	l, err := d.find(id)
	if err != nil {
		return nil, tileLayer{}, err
	}
	s, err := d.layerState(l.get(), l.parent)
	return l, s, err
}

func (d *Document) InspectTile(id string, p tilemap.Coord) (map[string]any, error) {
	if !p.Valid() {
		return nil, errors.New("tile coordinate outside supported range")
	}
	l, s, err := d.tileLayerAt(id)
	if err != nil {
		return nil, err
	}
	local := s.grid.Local(p)
	center := local.Add(s.grid.CellSize.Scale(.5))
	world := l.transform().WorldMatrix()
	cell, ok := s.cells[p]
	info := args{"id": l.id(), "x": p.X, "y": p.Y, "occupied": ok, "chunk": p.Chunk(), "origin": world.TransformPoint(matrix.Vec3{local[0], local[1], 0}), "center": world.TransformPoint(matrix.Vec3{center[0], center[1], 0})}
	if ok {
		tile, _ := s.doc.Tile(cell.Tile)
		info["cell"], info["tile"] = cell, tile
	}
	return info, nil
}

func (d *Document) TileSummary(id string) (map[string]any, error) {
	l, s, err := d.tileLayerAt(id)
	if err != nil {
		return nil, err
	}
	info := args{"id": l.id(), "grid": l.parent.id(), "count": len(s.cells), "cellSize": s.grid.CellSize, "origin": s.grid.Origin, "tileset": s.settings.Tileset,
		"visible": s.settings.Visible, "locked": s.settings.Locked || l.get().Locked || l.parent.get().Locked, "sortingLayer": s.settings.SortingLayer, "layerName": s.settings.LayerName, "order": s.settings.Order}
	if lo, hi, ok := s.grid.Bounds(s.doc, s.cells); ok {
		info["localMin"], info["localMax"] = lo, hi
	}
	return info, nil
}

func (d *Document) CopyTiles(id string, from, to tilemap.Coord) ([]tilemap.Cell, error) {
	_, s, err := d.tileLayerAt(id)
	if err != nil {
		return nil, err
	}
	return CopyTiles(s.cells, from, to)
}

// EditTiles works on decoded values and commits a single field only after
// validating the entire stroke. A preview never touches the Stage.
func (d *Document) EditTiles(id string, edit TileEdit, preview bool) (map[string]any, error) {
	l, s, err := d.tileLayerAt(id)
	if err != nil {
		return nil, err
	}
	if l.get().Locked || l.parent.get().Locked || s.settings.Locked {
		return nil, errors.New("unlock the grid and layer before painting")
	}
	if !s.settings.Visible {
		return nil, errors.New("show the layer before painting")
	}
	changes, err := PaintTiles(s.cells, s.doc, edit)
	if err != nil {
		return nil, err
	}
	if !preview && len(changes) > 0 {
		encoded, err := s.cells.Encode()
		if err != nil {
			return nil, err
		}
		s.binding.Fields = maps.Clone(s.binding.Fields)
		s.binding.Fields["Cells"] = encoded
		l.get().RawDataBinding = nil
	}
	return args{"id": l.id(), "count": len(s.cells), "changed": len(changes)}, nil
}
