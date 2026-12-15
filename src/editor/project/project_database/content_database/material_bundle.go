// Copyright (c) 2015-present Brent Farris. MIT License.
package content_database

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

type MaterialFile struct {
	Path, ID string
	Data     []byte
}

// CommitMaterialBundle publishes a material and generated textures under a single
// folder manifest lock. Every file is create-only. Nothing enters the cache
// before the manifest rename succeeds.
func CommitMaterialBundle(ctx context.Context, root *pfs.FileSystem, c *Cache, files []MaterialFile) error {
	if len(files) == 0 {
		return errors.New("empty material bundle")
	}
	dir := path.Dir(files[0].Path)
	key := ManifestPath(dir)
	root.Lock(key)
	defer root.Unlock(key)
	if err := regularProjectFile(root, key); err != nil {
		return err
	}
	m, err := ReadManifest(root, dir)
	if err != nil {
		return err
	}
	defaults, err := folderDefaults(root, dir)
	if err != nil {
		return err
	}
	entries := make([]CachedContent, len(files))
	staged := make([][]byte, len(files))
	ids := map[string]bool{}
	for i, file := range files {
		if err := ValidateSourcePath(root, file.Path); err != nil {
			return err
		}
		cat, ok := selectCategoryForFile(file.Path)
		ext := path.Ext(file.Path)
		if !ok || !inContent(file.Path) || path.Dir(file.Path) != dir || (ext != ".material" && ext != ".png" && ext != ".ktx") || !validName(file.ID) || strings.Contains(file.ID, "#") || ids[file.ID] {
			return fmt.Errorf("invalid bundle entry %s", file.Path)
		}
		if ext == ".ktx" {
			if _, err := textureData(ext, file.Data); err != nil {
				return fmt.Errorf("%s: %w", file.Path, err)
			}
		}
		if _, err := c.Read(file.ID); err == nil {
			return fmt.Errorf("content id already used: %s", file.ID)
		}
		ids[file.ID] = true
		base := path.Base(file.Path)
		for existing := range m.Files {
			if strings.EqualFold(existing, base) {
				return fmt.Errorf("%s already exists", file.Path)
			}
		}
		entries[i] = sourceEntry(file.Path, ContentConfig{ID: file.ID}, defaults, cat)
		m.Files[base] = entries[i].Config
		staged[i], err = documentBytes(cat.TypeName(), file.ID, file.Data)
		if err != nil {
			return err
		}
	}
	created := []string{}
	rollback := func(err error) error {
		for _, file := range created {
			err = errors.Join(err, root.Remove(file))
		}
		return err
	}
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return rollback(err)
		}
		if err := writeNew(root, f.Path, staged[i]); err != nil {
			return rollback(err)
		}
		created = append(created, f.Path)
	}
	if err = ctx.Err(); err != nil {
		return rollback(err)
	}
	if err = WriteManifest(root, dir, m); err != nil {
		return rollback(err)
	}
	for _, cc := range entries {
		c.IndexCachedContent(cc)
	}
	return nil
}
