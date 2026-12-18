package visual2d

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/matrix"
)

// SpriteDocument has a primary texture with independently addressable slices.
// For a composite, the first region supplies the logical canvas and anchor.
type SpriteDocument struct {
	Header
	Texture       string                   `json:"texture"`
	PixelsPerUnit matrix.Float             `json:"pixelsPerUnit"`
	Regions       []Region                 `json:"regions"`
	Layers        []SpriteLayer            `json:"layers,omitempty"`
	Variations    []Variation              `json:"variations,omitempty"`
	Artwork       *Artwork                 `json:"artwork,omitempty"`
	Rig           *Rig                     `json:"rig,omitempty"`
	Clips         []FrameClip              `json:"clips,omitempty"`
	Tiles         []Tile                   `json:"tiles,omitempty"`
	TileShapes    map[string]shape2d.Shape `json:"tileShapes,omitempty"`
}

type Region struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Frame
	Borders *Borders `json:"borders,omitempty"`
	Packed  bool     `json:"packed,omitempty"`
}

const MaxSpriteRegions = 65536

func (d SpriteDocument) Region(id string) (Region, bool) {
	for _, r := range d.Regions {
		if r.ID == id {
			return r, true
		}
	}
	return Region{}, false
}

// Validate checks dimensions against the supplied texture without allocating
// GPU resources. Packed atlas entries store only their visible pixels.
func (d SpriteDocument) Validate(size matrix.Vec2i) error {
	if err := d.Header.Validate(d.ContentID, "sprite"); err != nil {
		return err
	}
	if !ValidID(d.Texture) || d.Texture == d.ContentID {
		return errors.New("expected a texture Content ID")
	}
	if len(d.Regions) == 0 || len(d.Regions) > MaxSpriteRegions {
		return fmt.Errorf("expected 1 to %d sprite regions", MaxSpriteRegions)
	}
	seen := make(map[string]bool, len(d.Regions))
	for _, r := range d.Regions {
		if !ValidID(r.ID) || seen[r.ID] {
			return fmt.Errorf("invalid or duplicate region ID %q", r.ID)
		}
		seen[r.ID] = true
		if !utf8.ValidString(r.Name) || strings.TrimSpace(r.Name) == "" || strings.ContainsAny(r.Name, "\r\n\x00") {
			return fmt.Errorf("invalid region name for %q", r.ID)
		}
		if _, err := r.Quad(size, d.PixelsPerUnit, false, false); err != nil {
			return fmt.Errorf("region %q: %w", r.ID, err)
		}
		if r.Borders != nil {
			if err := r.Borders.Validate(r.Size); err != nil {
				return fmt.Errorf("region %q borders: %w", r.ID, err)
			}
		}
		if r.Packed {
			continue
		}
		for i := range 2 {
			start := r.Source[i] - r.Trim[i]
			if start < 0 || r.Size[i] > size[i]-start {
				return fmt.Errorf("region %q extends outside texture", r.ID)
			}
		}
	}
	if err := d.validateLayers(seen); err != nil {
		return err
	}
	if err := validateClips(d.Clips, seen); err != nil {
		return err
	}
	if err := d.validateTiles(seen); err != nil {
		return err
	}
	for id, shape := range d.TileShapes {
		if id == "solid" || !ValidID(id) {
			return fmt.Errorf("invalid or reserved tile shape ID %q", id)
		}
		if err := shape.Validate(); err != nil {
			return fmt.Errorf("tile shape %q: %w", id, err)
		}
		for _, p := range shape.Outline(24) {
			if matrix.Abs(p[0]) > .500001 || matrix.Abs(p[1]) > .500001 {
				return fmt.Errorf("tile shape %q must fit within -0.5 to 0.5 on each axis", id)
			}
		}
	}
	if err := d.Rig.Validate(d); err != nil {
		return fmt.Errorf("sprite rig: %w", err)
	}
	if d.Artwork != nil {
		return d.Artwork.Validate(d)
	}
	return nil
}

// DecodeSprite validates a versioned document before its texture is loaded.
// Call Validate with the actual dimensions when the texture becomes available.
func DecodeSprite(data []byte, contentID string) (SpriteDocument, error) {
	var d SpriteDocument
	if !utf8.Valid(data) || !json.Valid(data) {
		return d, errors.New("expected a UTF-8 sprite JSON document")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return SpriteDocument{}, err
	}
	if contentID != "" && d.ContentID != contentID {
		return SpriteDocument{}, fmt.Errorf("expected sprite %q, found %q", contentID, d.ContentID)
	}
	if err := d.Validate(matrix.Vec2i{1<<31 - 1, 1<<31 - 1}); err != nil {
		return SpriteDocument{}, err
	}
	return d, nil
}

// RuntimeBytes uses the same v1 schema as the source. Strip formatting and
// normalize field order so equivalent source documents produce identical bytes.
func (d SpriteDocument) RuntimeBytes(size matrix.Vec2i) ([]byte, error) {
	if err := d.Validate(size); err != nil {
		return nil, err
	}
	return json.Marshal(d)
}
