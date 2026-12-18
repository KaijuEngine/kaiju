package authoring

import (
	"errors"
	"fmt"
	"maps"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

func entityComponent(e *entity, kind string) (*stages.EntityDataBinding, error) {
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
	b, err := entityComponent(e, "grid")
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
	s.binding, err = entityComponent(e, "tileLayer")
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
	if err != nil {
		return s, err
	}
	return s, s.validateCollider(d, e)
}

func (s tileLayer) validateCollider(d *Document, e *entity) error {
	collider, err := optionalComponent[grid.TileColliderEntityData](d, e, "tileCollider")
	if err != nil || collider == nil {
		return err
	}
	return grid.ValidateCollider(*collider, s.doc, s.cells)
}

// Validate hierarchy before a reparent or component edit. A Grid cannot
// silently disappear from beneath an existing layer.
func (d *Document) checkGrid(e *entity, parent *location) error {
	g, err := entityComponent(e, "grid")
	if err != nil {
		return err
	}
	if g != nil {
		if _, err = d.gridSettings(e); err != nil {
			return err
		}
	} else {
		for i := range e.Children {
			if b, err := entityComponent(&e.Children[i], "tileLayer"); err != nil {
				return err
			} else if b != nil {
				return fmt.Errorf("child %q requires a Grid parent", e.Children[i].Name)
			}
		}
	}
	b, err := entityComponent(e, "tileLayer")
	if err != nil {
		return err
	}
	if b == nil {
		if collider, err := entityComponent(e, "tileCollider"); err != nil {
			return err
		} else if collider != nil {
			return fmt.Errorf("tile collider on %q requires a tile layer", e.Name)
		}
		return nil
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
	inputs, err := s.settings.Overrides(s.doc)
	if err != nil {
		return err
	}
	return d.validateSpriteMaterial(string(s.settings.Material), inputs)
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
	world := l.transform().WorldMatrix()
	cell, ok := s.cells[p]
	info := args{"id": l.id(), "x": p.X, "y": p.Y, "occupied": ok, "chunk": p.Chunk(),
		"origin": s.grid.World(world, p), "center": s.grid.WorldCenter(world, p),
		"corners": s.grid.WorldCorners(world, p), "neighbors": s.grid.Neighbors(p)}
	if ok {
		tile, _ := s.doc.Tile(cell.Tile)
		info["cell"], info["tile"] = cell, tile
		info["navigation"] = tilemap.NavigationFor(tile)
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
	info["projection"], info["orientation"], info["spacing"], info["stream"] = s.grid.ProjectionName(), s.grid.Orientation, s.grid.Spacing, s.settings.Stream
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

func (d *Document) ConnectedTileSelection(id string, p tilemap.Coord) (map[string]any, error) {
	_, s, err := d.tileLayerAt(id)
	if err != nil {
		return nil, err
	}
	mask, lo, hi, err := ConnectedTiles(s.cells, s.grid, p)
	if err != nil {
		return nil, err
	}
	stamp, err := CopyTileSelection(s.cells, lo, hi, mask)
	if err != nil {
		return nil, err
	}
	return args{"from": lo, "to": hi, "stamp": stamp, "count": len(mask)}, nil
}

// EditTiles works on decoded values and commits a single field only after
// validating the entire stroke. A preview never touches the Stage.
func (d *Document) EditTiles(id string, edit TileEdit, preview bool) (map[string]any, error) {
	l, s, err := d.tileLayerAt(id)
	if err != nil {
		return nil, err
	}
	if err = s.editable(l); err != nil {
		return nil, err
	}
	if edit.Tool == "entity" || edit.Tool == "convert" {
		created, changes, err := d.TileEntities(l.id(), edit, preview)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(created))
		if !preview {
			for _, e := range created {
				ids = append(ids, e.Id)
			}
		}
		return args{"id": l.id(), "count": len(s.cells) - len(changes), "changed": len(changes), "placed": len(created), "entities": ids}, nil
	}
	if preview && (edit.Tool == "terrain" || edit.Tool == "terrainErase") {
		pending, issues, err := TerrainStroke(s.cells, s.doc, edit, s.grid)
		if err != nil {
			return nil, err
		}
		changes := applyTileDelta(s.cells, pending)
		if err = s.validateCollider(d, l.get()); err != nil {
			return nil, err
		}
		return args{"id": l.id(), "count": len(s.cells), "changed": len(changes), "issues": issues, "valid": len(issues) == 0}, nil
	}
	changes, err := PaintGrid(s.cells, s.doc, edit, s.grid)
	if err != nil {
		return nil, err
	}
	if err = s.validateCollider(d, l.get()); err != nil {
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
