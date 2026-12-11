package nescase

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
)

func Hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func (m Manifest) AssetPins() map[string]string {
	pins := map[string]string{m.Font.Source: m.Font.SHA256, m.Font.License: m.Font.LicenseSHA256}
	if m.Stylesheet != "" {
		pins[m.Stylesheet] = m.StylesheetSHA256
	}
	return pins
}
func Decode(b []byte) (Manifest, error) {
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return m, fmt.Errorf("trailing manifest JSON")
	}
	return m, m.Validate()
}
func (m Manifest) Case(id string) (Case, error) {
	for _, c := range m.Cases {
		if c.ID == id {
			return c, nil
		}
	}
	return Case{}, fmt.Errorf("unknown case %q", id)
}

// ValidateAssets always verifies actual local bytes. requirePins forbids bootstrap font metadata.
func (m Manifest) ValidateAssets(root fs.FS, requirePins bool) error {
	if err := m.Validate(); err != nil {
		return err
	}
	for path, hash := range m.AssetPins() {
		b, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return fmt.Errorf("empty asset %s", path)
		}
		if requirePins && hash == "" {
			return fmt.Errorf("unapproved/unpinned asset %s", path)
		}
		if hash != "" && Hash(b) != hash {
			return fmt.Errorf("asset hash mismatch: %s", path)
		}
	}
	for _, c := range m.Cases {
		b, err := fs.ReadFile(root, c.HTML)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return fmt.Errorf("empty HTML %s", c.HTML)
		}
	}
	return nil
}
