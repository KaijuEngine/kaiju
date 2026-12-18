package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/tilemap"
)

type tilePoint struct {
	X *int `json:"x"`
	Y *int `json:"y"`
}

// Keep a missing coordinate distinct from an explicitly selected zero.
// The same rule applies to drag samples and relative stamp offsets.
type tileStampCell struct {
	tilePoint
	Tile     string `json:"tile"`
	Rotation int    `json:"rotation"`
	FlipX    bool   `json:"flipX"`
	FlipY    bool   `json:"flipY"`
}

func (p tilePoint) coord() (tilemap.Coord, error) {
	if p.X == nil || p.Y == nil {
		return tilemap.Coord{}, errors.New("expected a tile coordinate with integer x and y")
	}
	return tilemap.Coord{X: *p.X, Y: *p.Y}, nil
}

func tileOperation(b *batch, name string, a Args) (any, error) {
	var params struct {
		ID string `json:"id"`
		tilePoint
		Tool     string          `json:"tool"`
		Tile     string          `json:"tile"`
		Path     []tilePoint     `json:"path"`
		From     tilePoint       `json:"from"`
		To       tilePoint       `json:"to"`
		Stamp    []tileStampCell `json:"stamp"`
		Rotation int             `json:"rotation"`
		FlipX    bool            `json:"flipX"`
		FlipY    bool            `json:"flipY"`
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&params); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if params.Tool == "" {
		params.Tool = "brush"
	}
	if err := checkTileArgs(name, params.Tool, a); err != nil {
		return nil, err
	}
	switch name {
	case "stage.tile":
		p, err := params.tilePoint.coord()
		if err != nil {
			return nil, err
		}
		return b.doc.InspectTile(params.ID, p)
	case "stage.tiles":
		return b.doc.TileSummary(params.ID)
	}
	edit := authoring.TileEdit{Tool: params.Tool, Rotation: params.Rotation, FlipX: params.FlipX, FlipY: params.FlipY}
	if name == "stage.copy_tiles" || edit.Tool == "fill" || edit.Tool == "rectangle" || edit.Tool == "duplicate" || edit.Tool == "move" {
		if edit.From, err = params.From.coord(); err != nil {
			return nil, fmt.Errorf("from: %w", err)
		}
		if edit.To, err = params.To.coord(); err != nil {
			return nil, fmt.Errorf("to: %w", err)
		}
	}
	if name == "stage.copy_tiles" {
		return b.doc.CopyTiles(params.ID, edit.From, edit.To)
	}
	if params.Tile != "" {
		if params.Stamp != nil {
			return nil, errors.New("specify either tile or stamp")
		}
		edit.Stamp = []tilemap.Cell{{Tile: params.Tile}}
	} else if len(params.Stamp) > 0 {
		edit.Stamp = make([]tilemap.Cell, len(params.Stamp))
		for i, c := range params.Stamp {
			p, err := c.coord()
			if err != nil {
				return nil, fmt.Errorf("stamp cell %d: %w", i+1, err)
			}
			edit.Stamp[i] = tilemap.Cell{X: p.X, Y: p.Y, Tile: c.Tile, Rotation: c.Rotation, FlipX: c.FlipX, FlipY: c.FlipY}
		}
	}
	if params.X != nil || params.Y != nil {
		if params.Path != nil {
			return nil, errors.New("specify either path or x and y")
		}
		params.Path = []tilePoint{params.tilePoint}
	}
	for _, point := range params.Path {
		p, err := point.coord()
		if err != nil {
			return nil, err
		}
		edit.Path = append(edit.Path, p)
	}
	return b.doc.EditTiles(params.ID, edit, name == "stage.preview_tiles")
}

// Reject fields that would otherwise be silently discarded. In particular,
// an eraser has a one-cell footprint and never consumes a supplied stamp.
func checkTileArgs(name, tool string, a Args) error {
	for key := range a {
		if key == "id" {
			continue
		}
		allowed := false
		switch name {
		case "stage.tile":
			allowed = key == "x" || key == "y"
		case "stage.copy_tiles":
			allowed = key == "from" || key == "to"
		case "stage.paint_tiles", "stage.preview_tiles":
			switch key {
			case "tool":
				allowed = true
			case "path", "x", "y":
				allowed = tool != "rectangle"
			case "from", "to":
				allowed = tool == "fill" || tool == "rectangle" || tool == "move" || tool == "duplicate"
			case "tile", "stamp":
				allowed = tool != "erase" && tool != "move" && tool != "duplicate"
			case "rotation", "flipX", "flipY":
				allowed = tool != "erase"
			}
		}
		if !allowed {
			return fmt.Errorf("%s: unexpected field %q", name, key)
		}
	}
	return nil
}
