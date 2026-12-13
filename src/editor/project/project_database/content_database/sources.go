package content_database

import (
	"fmt"
	"io/fs"
	"path"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// ReadSources builds an in-memory index without running importers, allocating
// persistent identities or reconciling manifests. Sources without a stable
// identity must first be imported by the editor.
func ReadSources(root *pfs.FileSystem) (*Cache, error) {
	cache := New()
	dirs := make(map[string]directory)
	err := walkContent(root, func(file string, entry fs.DirEntry) error {
		if entry.IsDir() {
			m, err := ReadManifest(root, file)
			if err != nil {
				return err
			}
			defaults := dirs[path.Dir(file)].inherited.inherit(m.Defaults)
			dirs[file] = directory{Manifest: m, inherited: defaults}
			return nil
		}
		cat, ok := selectCategoryForFile(file)
		if !ok || !entry.Type().IsRegular() {
			return nil
		}
		dir := dirs[path.Dir(file)]
		cfg := dir.Files[entry.Name()]
		if cfg.ID == "" {
			cfg.ID = embeddedID(root, file, cat.TypeName())
			if cfg.ID == "" {
				return nil
			}
		}
		if other, err := cache.Read(cfg.ID); err == nil {
			return fmt.Errorf("duplicate content ID %q in %s and %s", cfg.ID, file, other.Path)
		}
		cache.IndexCachedContent(sourceEntry(file, cfg, dir.inherited, cat))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &cache, nil
}
