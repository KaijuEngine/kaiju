package authoring

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"

	"kaijuengine.com/rendering/lighting"
)

// SaveLighting uses the same editor lock and commit-time revision check as
// other authoring commands. Never replace the project's unrelated settings.
func (d *Document) SaveLighting(base, next lighting.Config) error {
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return err
		}
		defer release()
	}
	current, err := lighting.ReadProject(d.Files)
	if err != nil {
		return err
	}
	// Compare persisted state only. Drafts may also hold decoded GI fields.
	before, err := json.Marshal(base)
	if err != nil {
		return err
	}
	now, err := json.Marshal(current)
	if err != nil {
		return err
	}
	if !bytes.Equal(now, before) {
		return errors.New("lighting changed, reload before saving")
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if _, err = lighting.Decode(data); err != nil {
		return err
	}
	if err = d.saveGI(base, next); err != nil {
		return err
	}
	tmp := lighting.ProjectPath + "." + rand.Text()
	if err = d.Files.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return err
	}
	if err = d.Files.Rename(tmp, lighting.ProjectPath); err != nil {
		d.Files.Remove(tmp)
		return err
	}
	return nil
}
