package content_database

import (
	"io/fs"
	"path"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// SourceGaps checks both directions. ReadSources intentionally skips files with
// no identity, and a missing file cannot appear in its directory walk.
func (c *Cache) SourceGaps(root *pfs.FileSystem, missing func(file, id string), unindexed func(file string)) error {
	indexed := map[string]bool{}
	for _, cc := range c.List() {
		if !cc.Virtual {
			indexed[cc.Path] = true
		}
	}
	return walkContent(root, func(file string, e fs.DirEntry) error {
		if e.IsDir() {
			m, err := ReadManifest(root, file)
			if err != nil {
				return err
			}
			for name, cfg := range m.Files {
				source := path.Join(file, name)
				if !root.FileExists(source) {
					missing(source, cfg.ID)
				}
			}
		} else if !indexed[file] {
			switch strings.ToLower(path.Ext(file)) {
			case ".stage", ".material", ".template", ".kanim", ".kmotion", ".rvt", ".terrain":
				unindexed(file)
			}
		}
		return nil
	})
}
