package content_database

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	pfs "kaijuengine.com/editor/project/project_file_system"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// Atlas recipes are authoring sources. The runtime uses the generated
// Sprite and Texture directly, so it never needs the unpacked source images.
type Atlas struct{}

func init()                      { addCategory(Atlas{}) }
func (Atlas) TypeName() string   { return "Atlas" }
func (Atlas) ExtNames() []string { return []string{".atlas"} }
func (Atlas) Import(src string, _ *pfs.FileSystem) (ProcessedImport, error) {
	result, err := pathToTextData(src)
	if err == nil {
		_, err = DecodeAtlas(result.Variants[0].Data, "")
	}
	return result, err
}

type AtlasDocument struct {
	v.Header
	PageSize  int          `json:"pageSize"`
	Padding   int          `json:"padding"`
	Extrusion int          `json:"extrusion"`
	Sprite    string       `json:"sprite"`
	Texture   string       `json:"texture"`
	Digest    string       `json:"digest"`
	Inputs    []AtlasInput `json:"inputs"`
}

// AtlasInput embeds the source Content ID and region ID. Baseline stores
// the previous imported metadata, including placement, before Studio edits.
type AtlasInput struct {
	v.Ref
	Baseline v.Region `json:"baseline"`
	Digest   string   `json:"digest"`
}

func (d AtlasDocument) ValidateSettings() error {
	if d.PageSize < 1 || d.PageSize > 4096 || d.Padding < 0 || d.Padding > 256 || d.Extrusion < 0 || d.Extrusion > 256 || 2*(d.Padding+d.Extrusion) >= d.PageSize {
		return errors.New("expected pageSize 1–4096, padding and extrusion 0–256 leaving room for pixels")
	}
	return nil
}

func DecodeAtlas(raw []byte, id string) (AtlasDocument, error) {
	var d AtlasDocument
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return d, errors.New("expected UTF-8 atlas JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, err
	}
	if id == "" {
		id = d.ContentID
	}
	if err := d.Header.Validate(id, "atlas"); err != nil {
		return d, err
	}
	if err := d.ValidateSettings(); err != nil {
		return d, err
	}
	digest := func(s string) bool { b, e := hex.DecodeString(s); return len(b) == 32 && e == nil }
	if !v.ValidID(d.Sprite) || !v.ValidID(d.Texture) || d.Sprite == d.Texture || id == d.Texture || id == d.Sprite || !digest(d.Digest) || len(d.Inputs) == 0 || len(d.Inputs) > v.MaxSpriteRegions {
		return d, errors.New("invalid atlas outputs or input count")
	}
	refs := map[v.Ref]bool{}
	ids := map[string]bool{}
	margin := d.Padding + d.Extrusion
	size := matrix.Vec2i{int32(d.PageSize), int32(d.PageSize)}
	// Check the recorded layout independently of the packing algorithm.
	occupied := make([]uint64, (d.PageSize*d.PageSize+63)/64)
	for _, input := range d.Inputs {
		r := input.Baseline
		if refs[input.Ref] || !v.ValidID(input.ID) || !v.ValidID(input.ContentID) || input.ContentID == d.Sprite || input.ContentID == id || !v.ValidID(r.ID) || ids[r.ID] || !r.Packed || !digest(input.Digest) {
			return d, fmt.Errorf("invalid or duplicate atlas input %s#%s", input.ContentID, input.ID)
		}
		refs[input.Ref] = true
		ids[r.ID] = true
		if _, err := r.Quad(size, 1, false, false); err != nil {
			return d, fmt.Errorf("invalid atlas layout for %q: %w", r.ID, err)
		}
		if r.Borders != nil {
			if err := r.Borders.Validate(r.Size); err != nil {
				return d, fmt.Errorf("invalid atlas borders for %q: %w", r.ID, err)
			}
		}
		x, y := int(r.Source[0])-margin, int(r.Source[1])-margin
		w, h := int(r.Source[2])+margin*2, int(r.Source[3])+margin*2
		if x < 0 || y < 0 || x+w > d.PageSize || y+h > d.PageSize {
			return d, fmt.Errorf("atlas margin exceeds page for %q", r.ID)
		}
		for row := y; row < y+h; row++ {
			for bit := row*d.PageSize + x; bit < row*d.PageSize+x+w; bit++ {
				mask := uint64(1) << (bit % 64)
				if occupied[bit/64]&mask != 0 {
					return d, fmt.Errorf("overlapping atlas slot for %q", r.ID)
				}
				occupied[bit/64] |= mask
			}
		}
	}
	return d, nil
}
