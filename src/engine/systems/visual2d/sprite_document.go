package visual2d

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/matrix"
)

// SpriteDocument is a single texture with independently addressable slices.
// Region order is for presentation only. Use the ID when persisting a choice.
type SpriteDocument struct {
	Header
	Texture       string       `json:"texture"`
	PixelsPerUnit matrix.Float `json:"pixelsPerUnit"`
	Regions       []Region     `json:"regions"`
}

type Region struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Frame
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
// GPU resources. The entire logical frame must fit, including trimmed margins.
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
		for i := range 2 {
			start := r.Source[i] - r.Trim[i]
			if start < 0 || r.Size[i] > size[i]-start {
				return fmt.Errorf("region %q extends outside texture", r.ID)
			}
		}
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
