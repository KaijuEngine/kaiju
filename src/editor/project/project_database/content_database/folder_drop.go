package content_database

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// AddFolder preserves the layout required by glTF and its companion files.
// A directory already inside Content is discovered without copying. For an
// external drop create an independent folder and never overwrite a source.
func (c *Cache) AddFolder(root *pfs.FileSystem, src string) ([]string, error) {
	dir := root.NormalizePath(src)
	local := inContent(dir)
	if !local {
		base := filepath.Base(filepath.Clean(src))
		if !validName(base) {
			return nil, fmt.Errorf("invalid folder %q", base)
		}
		if rel, err := filepath.Rel(src, root.FullPath(c.Destination())); err == nil && filepath.IsLocal(rel) {
			return nil, fmt.Errorf("cannot add a parent of Content")
		}
		dir = filepath.ToSlash(filepath.Join(c.Destination(), base))
		if err := root.Mkdir(dir, 0755); err != nil {
			return nil, err
		}
	}
	var files []string
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && path != src {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		cat, supported := selectCategoryForFile(path)
		if !supported {
			switch strings.ToLower(filepath.Ext(path)) {
			case ".bin", ".mtl", ".glsl", ".vert", ".frag", ".comp":
			default:
				return nil
			}
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || !filepath.IsLocal(rel) {
			return fmt.Errorf("invalid path %s", path)
		}
		dest := filepath.Join(dir, rel)
		if vector, ok := cat.(SVG); !local && ok {
			// Folder drops copy sources before Import sees them. Apply the
			// same check as a single-file drop and keep valid siblings.
			checked, err := vector.Import(path, root)
			if err != nil {
				slog.Error("skipping invalid SVG", "path", path, "error", err)
				return nil
			}
			if err := writeNew(root, filepath.ToSlash(dest), checked.Variants[0].Data); err != nil {
				return err
			}
		} else if _, ok := cat.(Terrain); !local && ok {
			// Import sees the destination as local. Fork the publishing ID
			// here just as we do for an external single-file drop.
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			copy, err := terrain.CopySource(raw, fileNameNoExt(dest))
			if err != nil {
				slog.Error("skipping invalid Terrain", "path", path, "error", err)
				return nil
			}
			if err := writeNew(root, filepath.ToSlash(dest), copy); err != nil {
				return err
			}
		} else if !local {
			if err := root.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return err
			}
			in, err := os.Open(path)
			if err != nil {
				return err
			}
			defer in.Close()
			out, err := root.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, in)
			if err = errors.Join(err, out.Close()); err != nil {
				root.Remove(dest)
				return err
			}
		}
		if supported {
			files = append(files, root.FullPath(dest))
		}
		return nil
	})
	return files, err
}
