package content_database

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// ValidateSourcePath accepts exact, portable project-relative names. Refuse
// symlinks, including aliases to other locations inside the project. os.Root
// remains the boundary for each subsequent open and write.
func ValidateSourcePath(root *pfs.FileSystem, name string) error {
	if !fs.ValidPath(name) || name == "." {
		return fmt.Errorf("expected a project-relative file path: %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if !validName(part) || strings.HasSuffix(part, ".") || strings.IndexFunc(part, func(r rune) bool { return r < 32 }) >= 0 {
			return fmt.Errorf("invalid path segment %q", part)
		}
	}
	return regularProjectFile(root, name)
}

// Internal outputs include dot-prefixed manifests and mesh caches. Verify
// these paths as well before reading old data or replacing it.
func regularProjectFile(root *pfs.FileSystem, name string) error {
	prefix := ""
	for _, part := range strings.Split(name, "/") {
		prefix = path.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 || prefix == name && !info.Mode().IsRegular() || prefix != name && !info.IsDir() {
			return fmt.Errorf("expected a regular path without links: %s", prefix)
		}
	}
	return nil
}

func writeNew(root *pfs.FileSystem, name string, data []byte) error {
	if err := root.MkdirAll(path.Dir(name), 0755); err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	return nil
}

// CreateDocumentAt persists an editor-authored document at an exact path.
// Unlike SaveDocument, a conflicting name must fail instead of being suffixed.
func CreateDocumentAt(root *pfs.FileSystem, c *Cache, name string, data []byte) (CachedContent, error) {
	return CreateDocumentAtWithID(root, c, name, newID(), data)
}

// CreateDocumentAtWithID reserves an exact path for a document already
// compiled against its new content ID (for example, material shader names).
func CreateDocumentAtWithID(root *pfs.FileSystem, c *Cache, name, id string, data []byte) (CachedContent, error) {
	var cc CachedContent
	if !validName(id) || strings.Contains(id, "#") {
		return cc, fmt.Errorf("invalid content ID %q", id)
	}
	if _, err := c.Read(id); err == nil {
		return cc, fmt.Errorf("content ID %q already exists", id)
	}
	if err := ValidateSourcePath(root, name); err != nil {
		return cc, err
	}
	cat, ok := selectCategoryForFile(name)
	if !inContent(name) || !ok || needsProduct(cat, name) {
		return cc, fmt.Errorf("expected a native document under Content: %s", name)
	}
	dir, base := path.Dir(name), path.Base(name)
	key := ManifestPath(dir)
	root.Lock(key)
	defer root.Unlock(key)
	if err := regularProjectFile(root, key); err != nil {
		return cc, err
	}
	m, err := ReadManifest(root, dir)
	if err != nil {
		return cc, err
	}
	for existing := range m.Files {
		if strings.EqualFold(existing, base) {
			return cc, fmt.Errorf("%s: %w", name, fs.ErrExist)
		}
	}
	defaults, err := folderDefaults(root, dir)
	if err != nil {
		return cc, err
	}
	cc = sourceEntry(name, ContentConfig{ID: id}, defaults, cat)
	raw, err := documentBytes(cat.TypeName(), cc.Id(), data)
	if err != nil {
		return cc, err
	}
	if err = writeNew(root, name, raw); err != nil {
		return cc, err
	}
	m.Files[base] = cc.Config
	if err = WriteManifest(root, dir, m); err != nil {
		return cc, errors.Join(err, root.Remove(name))
	}
	c.IndexCachedContent(cc)
	return cc, nil
}
