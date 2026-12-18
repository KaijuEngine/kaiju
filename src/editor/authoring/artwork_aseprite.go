package authoring

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

type aseRect struct{ X, Y, W, H int32 }
type aseFrame struct {
	Filename                            string
	Frame, SpriteSourceSize, SourceSize aseRect
	Rotated, Trimmed                    bool
	Duration                            int
}

// Aseprite's hash export uses object order for the timeline. Decoding it into
// a Go map or sorting keys would change which frames each tag addresses.
func readAseFrames(raw []byte) ([]aseFrame, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') && start != json.Delim('[') {
		return nil, errors.New("expected an Aseprite frame array or hash")
	}
	var frames []aseFrame
	for dec.More() {
		var key string
		if start == json.Delim('{') {
			token, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, _ = token.(string)
		}
		var f aseFrame
		if err := dec.Decode(&f); err != nil {
			return nil, err
		}
		if start == json.Delim('{') {
			f.Filename = key
		}
		if len(frames) >= v.MaxSpriteRegions {
			return nil, errors.New("too many Aseprite frames")
		}
		frames = append(frames, f)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if len(frames) == 0 {
		return nil, errors.New("empty Aseprite export")
	}
	return frames, nil
}

func (p *artworkImport) aseprite(raw []byte, sheet string) error {
	var export struct {
		Frames json.RawMessage
		Meta   struct {
			Image     string
			Size      aseRect
			FrameTags []struct {
				Name, Direction string
				From, To        int
				Repeat          json.Number
			}
		}
	}
	if err := json.Unmarshal(raw, &export); err != nil {
		return fmt.Errorf("Aseprite export: %w", err)
	}
	frames, err := readAseFrames(export.Frames)
	if err != nil {
		return err
	}
	if sheet == "" {
		sheet = p.Document.Texture
		if sheet == "" {
			sheet = export.Meta.Image
			if sheet == "" || strings.ContainsAny(sheet, "\\:") || path.IsAbs(sheet) || strings.Contains(sheet, "..") {
				return errors.New("provide a Content texture or a relative meta.image")
			}
			if !strings.HasPrefix(sheet, "Content/") {
				sibling := path.Join(path.Dir(p.next.Source), sheet)
				if strings.HasPrefix(sibling, "Content/") {
					sheet = sibling
				}
			}
		}
	}
	cc, err := p.cache.Resolve(sheet)
	if err != nil {
		return fmt.Errorf("Aseprite sheet %q: %w", sheet, err)
	}
	data, size, err := p.cache.SpriteTexture(p.files, cc.Id())
	if err != nil {
		return err
	}
	if s := export.Meta.Size; (s.W != 0 || s.H != 0) && size != (matrix.Vec2i{s.W, s.H}) {
		return errors.New("Aseprite meta.size does not match the texture")
	}
	p.Document.Texture, p.size = cc.Id(), size
	p.next.Digest = artDigest([]byte(p.next.Digest + artDigest(data)))
	seen := map[string]bool{}
	for _, f := range frames {
		name := f.Filename
		if seen[name] || strings.TrimSpace(name) == "" {
			return fmt.Errorf("missing or duplicate Aseprite filename %q, export unique frame names", name)
		}
		seen[name] = true
		if f.Rotated {
			return fmt.Errorf("rotated Aseprite frame %q, export with rotation disabled", name)
		}
		if f.Duration <= 0 {
			return fmt.Errorf("expected positive frame duration in milliseconds for %q", name)
		}
		src, offset, size := f.Frame, f.SpriteSourceSize, f.SourceSize
		if (offset.W != 0 || offset.H != 0) && (offset.W != src.W || offset.H != src.H) {
			return fmt.Errorf("inconsistent spriteSourceSize for %q", name)
		}
		if size.W == 0 && size.H == 0 && !f.Trimmed {
			size = src
		}
		logical := matrix.Vec2i{size.W, size.H}
		frame := v.Frame{Source: matrix.Vec4i{src.X, src.Y, src.W, src.H}, Trim: matrix.Vec2i{offset.X, offset.Y}, Size: logical, Pivot: matrix.Vec2FromArray(logical).Scale(.5)}
		p.next.Frames = append(p.next.Frames, v.ArtworkFrame{Key: name, Region: v.Region{Name: name, Frame: frame, Packed: true}, Duration: f.Duration})
	}
	p.next.Canvas = p.next.Frames[0].Region.Size
	for _, tag := range export.Meta.FrameTags {
		if tag.Direction == "" {
			tag.Direction = "forward"
		}
		if tag.Repeat != "" {
			if n, err := tag.Repeat.Int64(); err != nil || n < 0 {
				return fmt.Errorf("invalid repeat count for tag %q", tag.Name)
			}
		}
		p.next.Tags = append(p.next.Tags, v.ArtworkTag{Name: tag.Name, From: tag.From, To: tag.To, Direction: tag.Direction, Repeat: tag.Repeat.String()})
	}
	return nil
}
