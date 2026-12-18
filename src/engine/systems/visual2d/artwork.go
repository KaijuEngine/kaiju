package visual2d

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// Artwork records the last imported source values separately from the editable
// ones. A reimport can then distinguish a manual edit from a source change.
type Artwork struct {
	Kind   string         `json:"kind"`
	Source string         `json:"source,omitempty"`
	Canvas matrix.Vec2i   `json:"canvas"`
	Digest string         `json:"digest"`
	Layers []ArtworkLayer `json:"layers,omitempty"`
	Frames []ArtworkFrame `json:"frames,omitempty"`
	Tags   []ArtworkTag   `json:"tags,omitempty"`
	// An older import may have timing metadata but no generated clips.
	// Once generated, a missing clip is an intentional manual removal.
	ClipsImported bool `json:"clipsImported,omitempty"`
}

type ArtworkLayer struct {
	Key    string      `json:"key"`
	Layer  SpriteLayer `json:"layer"`
	Digest string      `json:"digest"`
}

type ArtworkFrame struct {
	Key      string `json:"key"`
	Region   Region `json:"region"`
	Duration int    `json:"duration"` // milliseconds
}

type ArtworkTag struct {
	Name      string `json:"name"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	Direction string `json:"direction"`
	Repeat    string `json:"repeat,omitempty"`
}

func (a *Artwork) Clone() *Artwork {
	if a == nil {
		return nil
	}
	out := *a
	out.Layers = slices.Clone(a.Layers)
	out.Frames = slices.Clone(a.Frames)
	for i := range out.Frames {
		if b := out.Frames[i].Region.Borders; b != nil {
			clone := *b
			out.Frames[i].Region.Borders = &clone
		}
	}
	out.Tags = slices.Clone(a.Tags)
	return &out
}

func (a *Artwork) Validate(d SpriteDocument) error {
	if a == nil {
		return nil
	}
	if a.Canvas[0] <= 0 || a.Canvas[1] <= 0 || len(a.Digest) != 64 {
		return fmt.Errorf("invalid artwork canvas or digest")
	}
	switch a.Kind {
	case "images", "psd":
		if len(a.Layers) == 0 || len(a.Layers) > MaxSpriteRegions || len(a.Tags) > 0 {
			return fmt.Errorf("invalid artwork layers")
		}
	case "aseprite":
		if len(a.Frames) == 0 || len(a.Layers) > 0 {
			return fmt.Errorf("invalid Aseprite frames")
		}
	default:
		return fmt.Errorf("unknown artwork format %q", a.Kind)
	}
	if a.Kind != "images" && a.Source == "" {
		return fmt.Errorf("missing artwork source")
	}
	if len(a.Frames) > MaxSpriteRegions {
		return fmt.Errorf("too many artwork frames")
	}
	keys, ids := map[string]bool{}, map[string]bool{}
	check := func(key, id string) bool {
		if strings.TrimSpace(key) == "" || !ValidID(id) || keys[key] || ids[id] {
			return false
		}
		keys[key], ids[id] = true, true
		return true
	}
	for _, l := range a.Layers {
		if !check(l.Key, l.Layer.ID) || !ValidID(l.Layer.Texture) || len(l.Digest) != 64 {
			return fmt.Errorf("invalid or duplicate artwork layer %q", l.Key)
		}
	}
	for _, f := range a.Frames {
		if !check(f.Key, f.Region.ID) || f.Duration < 0 || a.Kind == "aseprite" && f.Duration == 0 {
			return fmt.Errorf("invalid or duplicate artwork frame %q", f.Key)
		}
	}
	for _, tag := range a.Tags {
		if strings.TrimSpace(tag.Name) == "" || tag.From < 0 || tag.To < tag.From || tag.To >= len(a.Frames) {
			return fmt.Errorf("invalid frame tag %q", tag.Name)
		}
		switch tag.Direction {
		case "forward", "reverse", "pingpong", "pingpong_reverse":
		default:
			return fmt.Errorf("invalid direction for tag %q", tag.Name)
		}
	}
	return nil
}
