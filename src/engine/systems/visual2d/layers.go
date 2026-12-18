package visual2d

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/matrix"
)

// SpriteLayer places a pivot in canvas pixels measured from the top left.
// A layer samples either one whole external texture or a region of this document.
type SpriteLayer struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Texture string       `json:"texture,omitempty"`
	Region  string       `json:"region,omitempty"`
	Offset  matrix.Vec2  `json:"offset"`
	Pivot   matrix.Vec2  `json:"pivot"`
	Visible bool         `json:"visible"`
	Tint    matrix.Color `json:"tint"`
	Opacity matrix.Float `json:"opacity"`
	Order   int32        `json:"order"`
}

// Variation is an explicit visibility set. Renaming or reordering a layer
// cannot redirect any saved choice. Empty sets hide all layers.
type Variation struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Layers []string `json:"layers"`
}

func (d SpriteDocument) Clone() SpriteDocument {
	d.Rig = d.Rig.Clone()
	d.TileShapes = maps.Clone(d.TileShapes)
	for id, shape := range d.TileShapes {
		shape.Points = slices.Clone(shape.Points)
		d.TileShapes[id] = shape
	}
	d.Tiles = slices.Clone(d.Tiles)
	for i := range d.Tiles {
		d.Tiles[i] = d.Tiles[i].Clone()
	}
	d.Clips = slices.Clone(d.Clips)
	for i := range d.Clips {
		d.Clips[i] = d.Clips[i].Clone()
	}
	d.Regions = slices.Clone(d.Regions)
	for i, r := range d.Regions {
		if r.Borders != nil {
			b := *r.Borders
			d.Regions[i].Borders = &b
		}
	}
	d.Layers = slices.Clone(d.Layers)
	d.Variations = slices.Clone(d.Variations)
	for i, v := range d.Variations {
		d.Variations[i].Layers = slices.Clone(v.Layers)
	}
	if d.Artwork != nil {
		d.Artwork = d.Artwork.Clone()
	}
	return d
}

// TextureIDs returns dependencies in deterministic first-use order, including
// hidden layers that another variation or a Stage override can make visible.
func (d SpriteDocument) TextureIDs() []string {
	ids := []string{d.Texture}
	seen := map[string]bool{d.Texture: true}
	for _, l := range d.Layers {
		if l.Texture != "" && !seen[l.Texture] {
			ids = append(ids, l.Texture)
			seen[l.Texture] = true
		}
	}
	return ids
}

func (d SpriteDocument) validateLayers(regions map[string]bool) error {
	if len(d.Layers) > MaxSpriteRegions || len(d.Variations) > MaxSpriteRegions {
		return fmt.Errorf("too many layers or variations")
	}
	validName := func(s string) bool {
		return utf8.ValidString(s) && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\x00\r\n")
	}
	ids := map[string]bool{}
	for _, l := range d.Layers {
		if !ValidID(l.ID) || ids[l.ID] || !validName(l.Name) {
			return fmt.Errorf("invalid or duplicate layer %q", l.ID)
		}
		ids[l.ID] = true
		if (l.Texture == "") == (l.Region == "") || l.Texture != "" && (!ValidID(l.Texture) || l.Texture == d.ContentID) || l.Region != "" && !regions[l.Region] {
			return fmt.Errorf("layer %q needs one valid texture or local region", l.Name)
		}
		for _, v := range []matrix.Float{l.Offset[0], l.Offset[1], l.Pivot[0], l.Pivot[1]} {
			if !finite(v) {
				return fmt.Errorf("nonfinite coordinates on layer %q", l.Name)
			}
		}
		for _, v := range []matrix.Float{l.Tint[0], l.Tint[1], l.Tint[2], l.Tint[3], l.Opacity} {
			if !finite(v) || v < 0 || v > 1 {
				return fmt.Errorf("layer %q tint and opacity must be in [0,1]", l.Name)
			}
		}
	}
	variants, names := map[string]bool{}, map[string]bool{}
	for _, v := range d.Variations {
		name := strings.ToLower(strings.TrimSpace(v.Name))
		if len(ids) == 0 || !ValidID(v.ID) || variants[v.ID] || !validName(v.Name) || names[name] {
			return fmt.Errorf("invalid or duplicate variation %q", v.Name)
		}
		variants[v.ID], names[name] = true, true
		seen := map[string]bool{}
		for _, id := range v.Layers {
			if !ids[id] || seen[id] {
				return fmt.Errorf("variation %q: missing or duplicate layer %q", v.Name, id)
			}
			seen[id] = true
		}
	}
	return nil
}

// ResolveLayers returns the stack back to front. A solo selection takes
// precedence over variation visibility while both IDs must remain valid.
func (d SpriteDocument) ResolveLayers(variation, layer string) ([]SpriteLayer, error) {
	var visible map[string]bool
	if variation != "" {
		for _, v := range d.Variations {
			if v.ID == variation {
				visible = map[string]bool{}
				for _, id := range v.Layers {
					visible[id] = true
				}
				break
			}
		}
		if visible == nil {
			return nil, fmt.Errorf("missing variation %q", variation)
		}
	}
	var out []SpriteLayer
	for _, l := range d.Layers {
		show := l.Visible
		if visible != nil {
			show = visible[l.ID]
		}
		if layer != "" {
			show = l.ID == layer
		}
		if show {
			l.Visible = true
			out = append(out, l)
		}
	}
	if layer != "" && len(out) == 0 {
		return nil, fmt.Errorf("missing layer %q", layer)
	}
	slices.SortStableFunc(out, func(a, b SpriteLayer) int { return cmp.Compare(a.Order, b.Order) })
	return out, nil
}

func (d SpriteDocument) LayerFrame(l SpriteLayer, size matrix.Vec2i) (Frame, error) {
	if l.Region != "" {
		r, ok := d.Region(l.Region)
		if !ok {
			return Frame{}, fmt.Errorf("missing layer region %q", l.Region)
		}
		r.Pivot = l.Pivot
		return r.Frame, nil
	}
	if size[0] <= 0 || size[1] <= 0 || l.Texture == "" {
		return Frame{}, fmt.Errorf("invalid texture for layer %q", l.Name)
	}
	return Frame{Source: matrix.Vec4i{0, 0, size[0], size[1]}, Size: size, Pivot: l.Pivot}, nil
}
