package mesh_terrain

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	legacyDir    = "database/terrain"
	legacySuffix = ".terrain.json"
	migrated     = ".migrated"
	suffix       = ".terrain"
)

func cleanStem(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("\\/:*\"<>|?", r) {
			return '_'
		}
		return r
	}, strings.Trim(name, " ."))
	if name == "" {
		name = "Terrain"
	}
	return name
}

func DefaultPath(name string) string {
	return SourcePath("Content/Terrains", name)
}

// SourcePath sanitizes the filename without resolving any directory traversal.
// Open and Save validate the complete project-relative path.
func SourcePath(dir, name string) string {
	return dir + "/" + cleanStem(name) + suffix
}

func SourceName(p string) string {
	if isLegacy(p) {
		return strings.TrimSuffix(path.Base(p), legacySuffix)
	}
	return strings.TrimSuffix(path.Base(p), path.Ext(p))
}

func isLegacy(p string) bool {
	return path.Dir(p) == legacyDir && strings.HasSuffix(p, legacySuffix)
}

func IsSourcePath(p string) bool {
	if !fs.ValidPath(p) {
		return false
	}
	if isLegacy(p) {
		return cleanStem(SourceName(p)) == SourceName(p)
	}
	if !strings.HasPrefix(p, "Content/") || !strings.EqualFold(path.Ext(p), suffix) || !filepath.IsLocal(p) {
		return false
	}
	for part := range strings.SplitSeq(p, "/") {
		if cleanStem(part) != part || strings.TrimSpace(part) != part {
			return false
		}
	}
	name := SourceName(p)
	return cleanStem(name) == name
}

func checkPath(root *os.Root, p string) error {
	if root == nil || !IsSourcePath(p) {
		return fmt.Errorf("expected a .terrain source under Content or a legacy source under %s", legacyDir)
	}
	return checkRegular(root, p)
}

func checkRegular(root *os.Root, p string) error {
	prefix := ""
	for _, part := range strings.Split(p, "/") {
		prefix = path.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 || prefix == p && !info.Mode().IsRegular() || prefix != p && !info.IsDir() {
			return fmt.Errorf("expected a regular path without links: %s", prefix)
		}
	}
	return nil
}

// LegacyPaths excludes definitions, backups and partial files.
func LegacyPaths(root *os.Root) ([]string, error) {
	if root == nil {
		return nil, errors.New("terrain sources require an open project")
	}
	files, err := fs.ReadDir(root.FS(), legacyDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		p := legacyDir + "/" + file.Name()
		if file.Type().IsRegular() && IsSourcePath(p) {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// Migrated sources keep their original bytes. If a label differs from the
// current filename, use the archived filename to distinguish a deliberate
// label from a subsequent Content Browser rename, until the next save.
func legacyCustomName(root *os.Root, file *sourceFile) bool {
	files, _ := fs.ReadDir(root.FS(), legacyDir)
	for _, entry := range files {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), legacySuffix+migrated) {
			continue
		}
		p := legacyDir + "/" + entry.Name()
		if id, err := SourceID(root, p); err == nil && id == file.ID {
			return file.Name != SourceName(strings.TrimSuffix(p, migrated))
		}
	}
	return false
}

func assetPaths(root *os.Root) ([]string, error) {
	var paths []string
	err := fs.WalkDir(root.FS(), "Content", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "Content" && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") {
			return fs.SkipDir
		}
		if d.Type().IsRegular() && IsSourcePath(p) {
			paths = append(paths, p)
		}
		return nil
	})
	return paths, err
}

// SourcePaths lists candidates in deterministic path order, including files
// with malformed contents so that project validation can report them.
func SourcePaths(root *os.Root) ([]string, error) {
	legacy, err := LegacyPaths(root)
	if err != nil {
		return nil, err
	}
	files, err := assetPaths(root)
	if err != nil {
		return nil, err
	}
	files = append(files, legacy...)
	slices.Sort(files)
	return files, nil
}

// ResolvePath preserves references in pre-migration scripts after folder moves.
// A migrated source is matched by its document identity, never by filename alone.
func ResolvePath(root *os.Root, p string) (string, error) {
	if err := checkPath(root, p); err != nil {
		return "", err
	}
	if !isLegacy(p) {
		return p, nil
	}
	if _, err := root.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
		return p, err
	}
	id, err := SourceID(root, p+migrated)
	if errors.Is(err, fs.ErrNotExist) {
		dest := DefaultPath(SourceName(p))
		return dest, checkPath(root, dest)
	}
	if err != nil {
		return "", err
	}
	files, err := assetPaths(root)
	if err != nil {
		return "", err
	}
	found := ""
	for _, file := range files {
		if candidate, e := SourceID(root, file); e == nil && candidate == id {
			if found != "" {
				return "", fmt.Errorf("multiple terrain assets match %s: %s and %s", p, found, file)
			}
			found = file
		}
	}
	if found == "" {
		return "", fmt.Errorf("migrated terrain %s: %w", p, fs.ErrNotExist)
	}
	return found, nil
}

// ArchiveLegacy retires a legacy source only after an identical Content copy
// exists. An exclusive reservation prevents replacing an earlier backup.
func ArchiveLegacy(root *os.Root, p, asset string) error {
	if root == nil || !IsSourcePath(p) || !isLegacy(p) || !IsSourcePath(asset) || isLegacy(asset) {
		return errors.New("expected a legacy source and its migrated terrain asset")
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	for _, file := range []string{p, asset} {
		if err := checkPath(root, file); err != nil {
			return err
		}
	}
	digest, err := readSource(root, p, nil)
	if err != nil {
		return err
	}
	if err = (SavedSource{path: asset, digest: digest}).Check(root); err != nil {
		return err
	}
	backup := p + migrated
	reserved, err := root.OpenFile(backup, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	if err = reserved.Close(); err == nil {
		err = root.Rename(p, backup)
	}
	if err != nil {
		root.Remove(backup)
	}
	return err
}
