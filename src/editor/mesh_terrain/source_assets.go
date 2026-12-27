package mesh_terrain

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"uuid"
)

// ValidateSource checks the import envelope without decoding millions of
// vertices. Opening or validating the project performs the full replay.
func ValidateSource(data []byte) error {
	if len(data) > MaxSourceBytes {
		return errors.New("terrain source exceeds 512 MiB")
	}
	var meta struct {
		ID, Name             string
		Version, ActiveLayer int
		Layers               []struct{}
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return err
	}
	if meta.ID == "" || strings.TrimSpace(meta.Name) == "" || meta.Version != 1 || len(meta.Layers) == 0 || meta.ActiveLayer < 0 {
		return errors.New("invalid mesh terrain document or version")
	}
	return nil
}

// SourceID reads the document identity used by published Stage entities. It
// normally precedes the mesh payload. Do not replay geometry to follow a move.
func SourceID(root *os.Root, p string) (string, error) {
	base := strings.TrimSuffix(p, migrated)
	if p != base && !isLegacy(base) {
		return "", errors.New("expected a legacy terrain backup")
	}
	if err := checkPath(root, base); err != nil {
		return "", err
	}
	if base != p {
		if err := checkRegular(root, p); err != nil {
			return "", err
		}
	}
	f, err := root.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, MaxSourceBytes))
	if first, err := dec.Token(); err != nil || first != json.Delim('{') {
		return "", errors.New("expected a terrain object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return "", err
		}
		if k, ok := key.(string); ok && strings.EqualFold(k, "id") {
			var id string
			if err := dec.Decode(&id); err != nil {
				return "", err
			}
			if id != "" {
				return id, nil
			}
			break
		}
		if err := dec.Decode(new(json.RawMessage)); err != nil {
			return "", err
		}
	}
	return "", errors.New("missing terrain source ID")
}

// CopySource creates independent Stage ownership for an imported copy. Only
// the top-level metadata changes. Preserve shared mesh/raster references.
func CopySource(data []byte, name string) ([]byte, error) {
	if err := ValidateSource(data); err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("expected a terrain name")
	}
	var file sourceFile
	if err := decodeSource(bytes.NewReader(data), &file); err != nil {
		return nil, err
	}
	file.ID = uuid.NewV4().String()
	file.Name = name
	file.CustomName = false
	file.References = nil
	var out bytes.Buffer
	if err := file.encode(&out); err != nil {
		return nil, err
	}
	if out.Len() > MaxSourceBytes {
		return nil, errors.New("terrain source exceeds 512 MiB")
	}
	return out.Bytes(), nil
}

// ReadDocument decodes the source without rebuilding geometry or scattering
// foliage. Thumbnail builders can evaluate only the surface they display.
func ReadDocument(root *os.Root, p string) (*Document, error) {
	p, err := ResolvePath(root, p)
	if err != nil {
		return nil, err
	}
	var file sourceFile
	if _, err := readSource(root, p, &file); err != nil {
		return nil, err
	}
	return &file.Document, nil
}

// Relocate follows an asset move without dropping unsaved changes or giving
// the document a new Stage identity. Reject replacements with different bytes.
func (s *Session) Relocate(root *os.Root, newPath string) error {
	if s.Path == "" || s.Stroking() {
		return errors.New("save the terrain and finish active strokes before relocating")
	}
	if err := (SavedSource{newPath, s.saved}).Check(root); err != nil {
		return err
	}
	old, next := SourceName(s.Path), SourceName(newPath)
	rename := func(d *Document) {
		if d.Name == old {
			d.Name = next
		}
	}
	rename(&s.Doc)
	for i := range s.history.undo {
		rename(&s.history.undo[i].doc)
	}
	for i := range s.history.redo {
		rename(&s.history.redo[i].doc)
	}
	s.Path = newPath
	return nil
}
