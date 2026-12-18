// Package tilemap stores authored cells independently from disposable chunk meshes.
package tilemap

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"kaijuengine.com/engine/systems/visual2d"
)

const (
	ChunkSize     = 32
	MaxCoordinate = (1 << 20) - 1
)

type Coord struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func (p Coord) Valid() bool {
	return p.X >= -MaxCoordinate && p.X <= MaxCoordinate && p.Y >= -MaxCoordinate && p.Y <= MaxCoordinate
}

// Chunk uses floor division, so -1 and -32 share a chunk.
func (p Coord) Chunk() Coord {
	floor := func(n int) int {
		q := n / ChunkSize
		if n%ChunkSize < 0 {
			q--
		}
		return q
	}
	return Coord{floor(p.X), floor(p.Y)}
}

type Cell struct {
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Tile     string `json:"tile"`
	Rotation int    `json:"rotation,omitempty"`
	FlipX    bool   `json:"flipX,omitempty"`
	FlipY    bool   `json:"flipY,omitempty"`
}

func (c Cell) Coord() Coord { return Coord{c.X, c.Y} }

type Cells map[Coord]Cell

func (c Cell) check() error {
	if !c.Coord().Valid() || strings.TrimSpace(c.Tile) == "" || c.Rotation < 0 || c.Rotation >= 360 || c.Rotation%90 != 0 {
		return fmt.Errorf("invalid cell (%d,%d), tile %q, rotation %d", c.X, c.Y, c.Tile, c.Rotation)
	}
	return nil
}

func Decode(raw string) (Cells, error) {
	cells := make(Cells)
	if raw == "" {
		return cells, nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, errors.New("expected a tile cell array")
	}
	for dec.More() {
		var c Cell
		if err := dec.Decode(&c); err != nil {
			return nil, err
		}
		if err := c.check(); err != nil {
			return nil, err
		}
		if _, ok := cells[c.Coord()]; ok {
			return nil, fmt.Errorf("duplicate tile at (%d,%d)", c.X, c.Y)
		}
		cells[c.Coord()] = c
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim(']') {
		return nil, errors.New("unterminated tile cell array")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("extra data after tile cells")
	}
	return cells, nil
}

func Sorted[M ~map[Coord]V, V any](m M) []Coord {
	out := make([]Coord, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Coord) int {
		if a.Y != b.Y {
			return cmp.Compare(a.Y, b.Y)
		}
		return cmp.Compare(a.X, b.X)
	})
	return out
}

func (cells Cells) Encode() (string, error) {
	list := make([]Cell, 0, len(cells))
	for _, p := range Sorted(cells) {
		c := cells[p]
		if p != c.Coord() {
			return "", fmt.Errorf("tile coordinate mismatch at (%d,%d)", p.X, p.Y)
		}
		if err := c.check(); err != nil {
			return "", err
		}
		list = append(list, c)
	}
	data, err := json.Marshal(list)
	return string(data), err
}

func (cells Cells) Validate(doc visual2d.SpriteDocument) error {
	if len(doc.Tiles) == 0 {
		return errors.New("tileset has no tiles")
	}
	tiles := make(map[string]visual2d.Tile, len(doc.Tiles))
	for _, tile := range doc.Tiles {
		tiles[tile.ID] = tile
	}
	for p, c := range cells {
		if p != c.Coord() {
			return fmt.Errorf("tile coordinate mismatch at (%d,%d)", p.X, p.Y)
		}
		if err := c.check(); err != nil {
			return err
		}
		t, ok := tiles[c.Tile]
		if !ok {
			return fmt.Errorf("unknown tile %q at (%d,%d)", c.Tile, c.X, c.Y)
		}
		if !t.Allows(c.Rotation/90, c.FlipX, c.FlipY) {
			return fmt.Errorf("unsupported transform of tile %q at (%d,%d)", c.Tile, c.X, c.Y)
		}
	}
	return nil
}

func (cells Cells) Chunks() map[Coord]Cells {
	out := make(map[Coord]Cells)
	for p, c := range cells {
		key := p.Chunk()
		if out[key] == nil {
			out[key] = make(Cells)
		}
		out[key][p] = c
	}
	return out
}
