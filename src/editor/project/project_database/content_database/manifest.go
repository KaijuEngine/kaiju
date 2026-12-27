package content_database

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"uuid"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/klib"
	"kaijuengine.com/rendering/textures"
)

const ManifestName = ".kaiju.json"

type FolderDefaults struct {
	AlwaysPackage       bool             `json:"alwaysPackage,omitempty"`
	Tags                klib.Set[string] `json:"tags,omitempty"`
	Filter              string           `json:"filter,omitempty"`
	VirtualizedGeometry string           `json:"virtualizedGeometry,omitempty"`
}

func (d FolderDefaults) inherit(child FolderDefaults) FolderDefaults {
	out := FolderDefaults{
		AlwaysPackage:       d.AlwaysPackage || child.AlwaysPackage,
		Filter:              cmp.Or(child.Filter, d.Filter),
		VirtualizedGeometry: cmp.Or(child.VirtualizedGeometry, d.VirtualizedGeometry),
		Tags:                make(klib.Set[string]),
	}
	for tag := range d.Tags {
		out.Tags.Add(tag)
	}
	for tag := range child.Tags {
		out.Tags.Add(tag)
	}
	return out
}

type Manifest struct {
	ID       string                   `json:"id"`
	Defaults FolderDefaults           `json:"defaults,omitzero"`
	Files    map[string]ContentConfig `json:"files,omitempty"`
}

func newID() string                  { return uuid.NewV7().String() }
func ManifestPath(dir string) string { return filepath.ToSlash(filepath.Join(dir, ManifestName)) }

func ReadManifest(root *pfs.FileSystem, dir string) (Manifest, error) {
	m := Manifest{Files: make(map[string]ContentConfig)}
	path := ManifestPath(dir)
	data, err := root.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		m.ID = newID()
		return m, nil
	}
	if err != nil {
		return m, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !json.Valid(data) {
		return m, fmt.Errorf("invalid JSON in %s", path)
	}
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if m.ID == "" {
		return m, fmt.Errorf("missing folder ID in %s", path)
	}
	if m.Files == nil {
		m.Files = make(map[string]ContentConfig)
	}
	if !validFilter(m.Defaults.Filter) {
		return m, fmt.Errorf("invalid texture filter in %s", path)
	}
	if !validGeometryMode(m.Defaults.VirtualizedGeometry) {
		return m, fmt.Errorf("invalid Virtualized Geometry setting in %s", path)
	}
	for name, cfg := range m.Files {
		if cfg.VirtualTexture != "" && !validVirtualTextureMode(cfg.VirtualTexture) {
			return m, fmt.Errorf("invalid streaming virtual texture mode for %s in %s", name, path)
		}
		if cfg.Mesh != nil && !validGeometryMode(cfg.Mesh.VirtualizedGeometry) {
			return m, fmt.Errorf("invalid Virtualized Geometry setting for %s in %s", name, path)
		}
		if err := cfg.Texture.Validate(); err != nil {
			return m, fmt.Errorf("invalid texture metadata for %s in %s: %w", name, path, err)
		}
		if !validFilter(cfg.Filter) {
			return m, fmt.Errorf("invalid texture filter for %s", name)
		}
		if !validName(name) || !validName(cfg.ID) || strings.Contains(cfg.ID, "#") {
			return m, fmt.Errorf("invalid content entry %q in %s", name, path)
		}
	}
	return m, nil
}

func validName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && !strings.HasPrefix(name, ".") && filepath.IsLocal(name) && !strings.ContainsAny(name, "/\\:*?\"<>|")
}

func writeJSON(root *pfs.FileSystem, path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(root, path, append(data, '\n'))
}

func atomicWrite(root *pfs.FileSystem, path string, data []byte) error {
	if before, err := root.ReadFile(path); err == nil && bytes.Equal(before, data) {
		return nil
	}
	if err := root.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	temp := filepath.Join(filepath.Dir(path), ".kaiju-"+newID())
	if err := root.WriteFile(temp, data, 0644); err != nil {
		return err
	}
	if err := root.Rename(temp, path); err != nil {
		root.Remove(temp)
		return err
	}
	return nil
}

func WriteManifest(root *pfs.FileSystem, dir string, m Manifest) error {
	return writeJSON(root, ManifestPath(dir), m)
}

func WriteConfig(path string, cfg ContentConfig, root *pfs.FileSystem) error {
	dir := filepath.Dir(path)
	key := ManifestPath(dir)
	root.Lock(key)
	defer root.Unlock(key)
	m, err := ReadManifest(root, dir)
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	if !validName(name) || !validName(cfg.ID) || strings.Contains(cfg.ID, "#") {
		return fmt.Errorf("invalid content path or identity %q", path)
	}
	if old, ok := m.Files[name]; ok && old.ID != cfg.ID {
		return fmt.Errorf("content identity changed for %s", path)
	}
	m.Files[name] = cfg
	return WriteManifest(root, dir, m)
}

// EditFolderDefaults preserves file metadata published while a dialog was open.
func EditFolderDefaults(root *pfs.FileSystem, dir string, edit func(*FolderDefaults)) error {
	dir = filepath.ToSlash(filepath.Clean(dir))
	if !inContent(dir) || !root.FolderExists(dir) {
		return fmt.Errorf("expected an existing Content folder, got %q", dir)
	}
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
	edit(&m.Defaults)
	return WriteManifest(root, dir, m)
}

// SetAlwaysPackage updates only source flags, once per affected manifest.
// Re-read under the manifest lock so a concurrent tag or importer edit survives.
func (c *Cache) SetAlwaysPackage(root *pfs.FileSystem, ids []string, enabled bool) error {
	groups := map[string][]CachedContent{}
	for _, id := range ids {
		cc, err := c.Read(id)
		if err != nil {
			return err
		}
		if cc.Virtual {
			return fmt.Errorf("package the parent of %s", cc.Path)
		}
		if enabled && cc.IsTerrain() {
			return fmt.Errorf("publish %s to Stage to package its runtime assets", cc.Path)
		}
		dir := filepath.Dir(cc.Path)
		groups[dir] = append(groups[dir], cc)
	}
	for dir, files := range groups {
		if err := c.setFolderAssets(root, dir, files, enabled); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cache) setFolderAssets(root *pfs.FileSystem, dir string, files []CachedContent, enabled bool) error {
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
	for _, cc := range files {
		name := filepath.Base(cc.Path)
		cfg := m.Files[name]
		if cfg.ID != cc.Id() {
			return fmt.Errorf("content identity changed for %s", cc.Path)
		}
		cfg.AlwaysPackage = enabled
		m.Files[name] = cfg
	}
	if err := WriteManifest(root, dir, m); err != nil {
		return err
	}
	for _, cc := range files {
		cc.Config.AlwaysPackage = enabled
		c.IndexCachedContent(cc)
	}
	return nil
}

func (cc CachedContent) CanSetTextureFilter() bool {
	return !cc.Virtual && !cc.Missing && cc.IsTexture()
}

// SetTextureFilter edits only the file's override. An explicit filter matching
// the folder must remain explicit when the folder default changes later.
func (c *Cache) SetTextureFilter(root *pfs.FileSystem, id, mode string) error {
	cc, err := c.Read(id)
	if err != nil {
		return err
	}
	if !cc.CanSetTextureFilter() {
		return fmt.Errorf("expected a texture source file for %s", id)
	}
	if mode == "Inherit" {
		mode = ""
	} else if mode == "" || !validFilter(mode) {
		return fmt.Errorf("invalid texture filter %q", mode)
	}
	dir, name := filepath.Dir(cc.Path), filepath.Base(cc.Path)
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
	cfg := m.Files[name]
	if cfg.ID != id {
		return fmt.Errorf("content identity changed for %s", cc.Path)
	}
	if cfg.Filter != mode {
		cfg.Filter = mode
		m.Files[name] = cfg
		if err := WriteManifest(root, dir, m); err != nil {
			return err
		}
	}
	cc.Config.Filter = mode
	c.IndexCachedContent(cc)
	return nil
}

func (cc CachedContent) TextureMetaJSON() string {
	if cc.Config.Texture.IsEmpty() {
		return ""
	}
	raw, err := cc.Config.Texture.MarshalCompact()
	if err != nil {
		return ""
	}
	return raw
}

func (c *Cache) SetTextureMeta(root *pfs.FileSystem, id string, meta *textures.TextureMeta) error {
	cc, err := c.Read(id)
	if err != nil {
		return err
	}
	if !cc.CanSetTextureFilter() {
		return fmt.Errorf("expected a texture source file for %s", id)
	}
	if meta != nil {
		if err := meta.Validate(); err != nil {
			return err
		}
		if meta.IsEmpty() {
			meta = nil
		} else {
			meta = meta.Clone()
		}
	}
	dir, name := filepath.Dir(cc.Path), filepath.Base(cc.Path)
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
	cfg := m.Files[name]
	if cfg.ID != id {
		return fmt.Errorf("content identity changed for %s", cc.Path)
	}
	cfg.Texture = meta
	m.Files[name] = cfg
	if err := WriteManifest(root, dir, m); err != nil {
		return err
	}
	cc.Config.Texture = meta
	c.IndexCachedContent(cc)
	return nil
}

// SetTag edits the source manifest before publishing a change to the cache.
// A virtual asset has its own ID but no separate file in the manifest.
func (c *Cache) SetTag(root *pfs.FileSystem, id, tag string, present bool) (bool, error) {
	cc, err := c.Read(id)
	if err != nil {
		return false, err
	}
	owner := cc
	if cc.Virtual {
		owner, err = c.Read(cc.Config.LinkedId)
		if err != nil {
			return false, err
		}
	}
	dir, name := filepath.Dir(owner.Path), filepath.Base(owner.Path)
	key := ManifestPath(dir)
	root.Lock(key)
	defer root.Unlock(key)
	m, err := ReadManifest(root, dir)
	if err != nil {
		return false, err
	}
	cfg := m.Files[name]
	if cfg.ID != owner.Id() {
		return false, fmt.Errorf("content identity changed for %s", owner.Path)
	}
	// Read from the manifest, since Cache.Read returns shared tag maps.
	tags := cfg.Tags
	if cc.Virtual {
		tags = cfg.variantTags(cc.Config.Variant)
	}
	tag = strings.TrimSpace(tag)
	if tag == "" || tags.Contains(tag) == present {
		return false, nil
	}
	if present {
		if tags == nil {
			tags = klib.NewSet[string]()
		}
		tags.Add(tag)
	} else {
		tags.Remove(tag)
		if len(tags) == 0 {
			tags = nil
		}
	}
	if cc.Virtual {
		if len(tags) == 0 {
			delete(cfg.VariantTags, cc.Config.Variant)
			if len(cfg.VariantTags) == 0 {
				cfg.VariantTags = nil
			}
		} else {
			if cfg.VariantTags == nil {
				cfg.VariantTags = make(map[string][]string)
			}
			values := tags.ToSlice()
			slices.Sort(values)
			cfg.VariantTags[cc.Config.Variant] = values
		}
	} else {
		cfg.Tags = tags
	}
	m.Files[name] = cfg
	if err := WriteManifest(root, dir, m); err != nil {
		return false, err
	}
	if cc.Virtual {
		owner.Config.VariantTags = cfg.VariantTags
		c.IndexCachedContent(owner)
	}
	cc.Config.Tags = tags
	c.IndexCachedContent(cc)
	return true, nil
}

func folderDefaults(root *pfs.FileSystem, dir string) (FolderDefaults, error) {
	var defaults FolderDefaults
	for dir = filepath.ToSlash(dir); filepath.IsLocal(dir) && dir != "." && dir != ""; dir = filepath.ToSlash(filepath.Dir(dir)) {
		m, err := ReadManifest(root, dir)
		if err != nil {
			return defaults, err
		}
		defaults = m.Defaults.inherit(defaults)
		if dir == pfs.ContentFolder {
			break
		}
	}
	return defaults, nil
}

func sourceEntry(path string, cfg ContentConfig, defaults FolderDefaults, cat ContentCategory) CachedContent {
	path = filepath.ToSlash(path)
	cfg.Name = fileNameNoExt(path)
	cfg.Type = cat.TypeName()
	return CachedContent{Path: path, Config: cfg, Defaults: defaults}
}

func (c *Cache) Rename(id, name string, root *pfs.FileSystem) (CachedContent, error) {
	cc, err := c.Read(id)
	if err != nil {
		return cc, err
	}
	name = strings.TrimSpace(name)
	if name == cc.Config.Name {
		return cc, CacheContentNameEqual
	}
	if !validName(name) || cc.Virtual || cc.Missing {
		return cc, fmt.Errorf("invalid content name %q", name)
	}
	dir := filepath.Dir(cc.Path)
	dest := filepath.ToSlash(filepath.Join(dir, name+filepath.Ext(cc.Path)))
	if cc.IsTerrain() {
		return c.relocateTerrain(root, cc, dest)
	}
	key := ManifestPath(dir)
	root.Lock(key)
	defer root.Unlock(key)
	m, err := ReadManifest(root, dir)
	if err != nil {
		return cc, err
	}
	if root.Exists(dest) || m.Files[filepath.Base(dest)].ID != "" {
		return cc, os.ErrExist
	}
	if m.Files[filepath.Base(cc.Path)].ID != id {
		return cc, fmt.Errorf("content changed on disk")
	}
	if err := root.Rename(cc.Path, dest); err != nil {
		return cc, err
	}
	delete(m.Files, filepath.Base(cc.Path))
	m.Files[filepath.Base(dest)] = cc.Config
	if err := WriteManifest(root, dir, m); err != nil {
		return cc, errors.Join(err, root.Rename(dest, cc.Path))
	}
	cc.Path = dest
	cc.Config.Name = name
	c.IndexCachedContent(cc)
	return cc, nil
}

func validFilter(filter string) bool {
	return filter == "" || filter == "Linear" || filter == "Nearest"
}

func validGeometryMode(mode string) bool {
	return mode == "" || mode == "Enabled" || mode == "Disabled"
}
