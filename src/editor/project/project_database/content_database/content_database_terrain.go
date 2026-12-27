package content_database

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// Terrain is an editable source. Its manifest ID identifies the Content
// asset, while the document ID identifies published sections in a Stage.
// Only the products of publishing a terrain are runtime assets.
type Terrain struct{}

func init()                              { addCategory(Terrain{}) }
func (Terrain) TypeName() string         { return "Terrain" }
func (Terrain) ExtNames() []string       { return []string{".terrain"} }
func (cc CachedContent) IsTerrain() bool { return cc.Config.Type == (Terrain{}).TypeName() }

func (Terrain) Import(src string, _ *pfs.FileSystem) (ProcessedImport, error) {
	result, err := pathToBinaryData(src)
	if err == nil {
		err = terrain.ValidateSource(result.Variants[0].Data)
	}
	return result, err
}

// A missing source can still have a manifest ID reserved for recovery.
func terrainDestination(root *pfs.FileSystem, c *Cache, file string) (CachedContent, Manifest, error) {
	var cc CachedContent
	var m Manifest
	if c == nil || !inContent(file) || !terrain.IsSourcePath(file) {
		return cc, m, fmt.Errorf("expected a terrain under Content: %q", file)
	}
	if err := ValidateSourcePath(root, file); err != nil {
		return cc, m, err
	}
	dir, base := path.Dir(file), path.Base(file)
	if err := regularProjectFile(root, ManifestPath(dir)); err != nil {
		return cc, m, err
	}
	m, err := ReadManifest(root, dir)
	if err != nil {
		return cc, m, err
	}
	cfg := m.Files[base]
	for other := range m.Files {
		if strings.EqualFold(other, base) && (other != base || !root.FileExists(file)) {
			return cc, m, fmt.Errorf("content path already reserved: %s", other)
		}
	}
	if old, err := c.Resolve(file); err == nil && old.Id() != cfg.ID {
		return cc, m, fmt.Errorf("content identity changed for %s", file)
	}
	if old, err := c.Read(cfg.ID); err == nil && old.Path != file {
		return cc, m, DuplicateIdError{Id: cfg.ID}
	}
	defaults, err := folderDefaults(root, dir)
	return sourceEntry(file, cfg, defaults, Terrain{}), m, err
}

// SaveTerrain checks the Content reservation and writes the source under the
// same folder lock. A legacy document edited in place has no Content identity.
func SaveTerrain(root *pfs.FileSystem, c *Cache, s *terrain.Session, dest string) (CachedContent, error) {
	if dest == "" {
		dest = s.Path
		if dest == "" {
			dest = terrain.DefaultPath(s.Doc.Name)
		}
	}
	file, err := terrain.ResolvePath(root.Root, dest)
	if err != nil {
		return CachedContent{}, err
	}
	if !inContent(file) {
		return CachedContent{}, s.Save(root.Root, file)
	}
	key := ManifestPath(path.Dir(file))
	root.Lock(key)
	defer root.Unlock(key)
	cc, m, err := terrainDestination(root, c, file)
	if err != nil {
		return CachedContent{}, err
	}
	if err := s.Save(root.Root, file); err != nil {
		return CachedContent{}, err
	}
	cc, err = indexSavedTerrain(root, c, cc, m)
	if err != nil {
		return CachedContent{}, fmt.Errorf("terrain saved at %s but Content indexing failed: %w", s.Path, err)
	}
	return cc, nil
}

func indexSavedTerrain(root *pfs.FileSystem, c *Cache, cc CachedContent, m Manifest) (CachedContent, error) {
	fp, err := fingerprintFile(root, cc.Path, fingerprint{})
	if err != nil {
		return cc, err
	}
	if cc.Id() == "" {
		cc.Config.ID = newID()
		m.Files[path.Base(cc.Path)] = cc.Config
		if err := WriteManifest(root, path.Dir(cc.Path), m); err != nil {
			cc.Config.ID = ""
			return cc, err
		}
	}
	fp.Folder = m.ID
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.history != nil {
		c.history[cc.Id()] = fp
	}
	c.indexLocked(cc)
	return cc, nil
}

// Move changes the folder of a terrain without changing either identity or
// the source digest. Other asset types may have relative companion files.
func (c *Cache) Move(id, dir string, root *pfs.FileSystem) (CachedContent, error) {
	cc, err := c.Read(id)
	if err != nil {
		return cc, err
	}
	if !cc.IsTerrain() || cc.Virtual || cc.Missing {
		return cc, fmt.Errorf("expected a saved terrain: %s", cc.Path)
	}
	if !fs.ValidPath(dir) || !inContent(dir) || !root.FolderExists(dir) {
		return cc, fmt.Errorf("expected an existing Content directory: %q", dir)
	}
	dest := path.Join(dir, path.Base(cc.Path))
	if dest == cc.Path {
		return cc, nil
	}
	return c.relocateTerrain(root, cc, dest)
}

// Reserve the name before renaming. A plain Rename can overwrite a file
// created by an external editor after we checked the folder's manifest.
func renameTerrain(root *pfs.FileSystem, from, to string) error {
	reserved, err := root.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	if err = reserved.Close(); err == nil {
		err = root.Rename(from, to)
	}
	if err != nil {
		return errors.Join(err, root.Remove(to))
	}
	return nil
}

func (c *Cache) relocateTerrain(root *pfs.FileSystem, cc CachedContent, dest string) (CachedContent, error) {
	if !inContent(cc.Path) || !terrain.IsSourcePath(dest) {
		return cc, fmt.Errorf("invalid terrain destination: %s", dest)
	}
	srcDir, dstDir := path.Dir(cc.Path), path.Dir(dest)
	// Acquire both manifest locks in the same order as project imports.
	srcKey, dstKey := ManifestPath(srcDir), ManifestPath(dstDir)
	root.Lock(min(srcKey, dstKey))
	defer root.Unlock(min(srcKey, dstKey))
	if srcKey != dstKey {
		root.Lock(max(srcKey, dstKey))
		defer root.Unlock(max(srcKey, dstKey))
	}
	for _, file := range []string{cc.Path, dest} {
		if err := ValidateSourcePath(root, file); err != nil {
			return cc, err
		}
		if err := regularProjectFile(root, ManifestPath(path.Dir(file))); err != nil {
			return cc, err
		}
	}
	from, err := ReadManifest(root, srcDir)
	if err != nil {
		return cc, err
	}
	cfg := from.Files[path.Base(cc.Path)]
	if cfg.ID != cc.Id() {
		return cc, fmt.Errorf("content changed on disk: %s", cc.Path)
	}
	to := from
	if srcDir != dstDir {
		to, err = ReadManifest(root, dstDir)
		if err != nil {
			return cc, err
		}
	}
	for reserved := range to.Files {
		if strings.EqualFold(reserved, path.Base(dest)) {
			return cc, fmt.Errorf("%s: %w", dest, fs.ErrExist)
		}
	}
	defaults, err := folderDefaults(root, dstDir)
	if err != nil {
		return cc, err
	}
	if err := renameTerrain(root, cc.Path, dest); err != nil {
		return cc, err
	}
	delete(from.Files, path.Base(cc.Path))
	to.Files[path.Base(dest)] = cfg
	if err := WriteManifest(root, dstDir, to); err != nil {
		return cc, errors.Join(err, renameTerrain(root, dest, cc.Path))
	}
	if srcDir != dstDir {
		if err := WriteManifest(root, srcDir, from); err != nil {
			delete(to.Files, path.Base(dest))
			return cc, errors.Join(err, WriteManifest(root, dstDir, to), renameTerrain(root, dest, cc.Path))
		}
	}
	cc.Path, cc.Config, cc.Defaults = dest, cfg, defaults
	cc.Config.Name, cc.Config.Type = fileNameNoExt(dest), (Terrain{}).TypeName()
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if fp, ok := c.history[cc.Id()]; ok {
		fp.Path, fp.Folder = dest, to.ID
		c.history[cc.Id()] = fp
	}
	c.indexLocked(cc)
	return cc, nil
}
