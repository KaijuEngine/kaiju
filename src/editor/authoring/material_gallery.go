// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"uuid"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// Store review history separately from source assets and the rebuildable editor cache.
const galleryDir = "database/material-galleries"

func galleryPath(asset string) string {
	return fmt.Sprintf("%s/%x.json", galleryDir, sha256.Sum256([]byte(asset)))
}
func LoadGallery(files *pfs.FileSystem, asset string) (ms.Gallery, string, error) {
	var g ms.Gallery
	if files == nil || asset == "" {
		return g, "", errors.New("save the material before sharing branches")
	}
	raw, err := files.ReadFile(galleryPath(asset))
	if errors.Is(err, fs.ErrNotExist) {
		return ms.Gallery{Asset: asset, Version: 1, Branches: []ms.Branch{}}, "", nil
	}
	if err != nil {
		return g, "", err
	}
	if err = json.Unmarshal(raw, &g); err != nil {
		return g, "", err
	}
	if g.Asset != asset || g.Version != 1 {
		return g, "", errors.New("invalid gallery asset or version")
	}
	seen := map[string]bool{}
	for _, b := range g.Branches {
		if b.Name == "" || seen[b.Name] || b.Parent != "" && !seen[b.Parent] {
			return g, "", fmt.Errorf("invalid branch %q", b.Name)
		}
		for _, hash := range []string{b.Base, b.Revision} {
			if _, ok := g.Sources[hash]; !ok {
				return g, "", fmt.Errorf("missing snapshot for %q", b.Name)
			}
		}
		seen[b.Name] = true
	}
	for id, s := range g.Sources {
		if id == "" || ms.Revision(s) != id {
			return g, "", errors.New("gallery snapshot changed")
		}
		if err := ms.ValidateSource(s); err != nil {
			return g, "", err
		}
	}
	return g, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

// ForkGallery uses an optimistic revision so a delayed editor operation cannot
// replace newer branches. Publication is the final action of the transaction.
func (d *Document) ForkGallery(ctx context.Context, id, expected string, b ms.Branch, base, current ms.State) (ms.Branch, error) {
	if d.Files == nil || id == "" {
		return b, errors.New("save the material before adding branches")
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return b, err
		}
		defer release()
	}
	path := galleryPath(id)
	d.Files.Lock(path)
	defer d.Files.Unlock(path)
	if _, actual, _, err := d.OpenStudio(id); err != nil {
		return b, err
	} else if actual != id {
		return b, errors.New("material identity changed")
	}
	g, rev, err := LoadGallery(d.Files, id)
	if err != nil {
		return b, err
	}
	if expected != rev {
		return b, errors.New("gallery changed, refresh before editing")
	}
	if err := g.Fork(b, base, current); err != nil {
		return b, err
	}
	raw, err := json.Marshal(g)
	if err != nil {
		return b, err
	}
	if err := ctx.Err(); err != nil {
		return b, err
	}
	if err := d.Files.MkdirAll(galleryDir, 0755); err != nil {
		return b, err
	}
	tmp := galleryDir + "/." + uuid.NewV7().String()
	defer d.Files.Remove(tmp)
	if err := d.Files.WriteFile(tmp, raw, 0644); err != nil {
		return b, err
	}
	if err := ctx.Err(); err != nil {
		return b, err
	}
	if err := d.Files.Rename(tmp, path); err != nil {
		return b, err
	}
	return g.Branches[len(g.Branches)-1], nil
}
