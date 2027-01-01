package content_database

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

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
		cc := sourceEntry(file, cfg, dir.inherited, cat)
		if _, ok := cat.(SVG); ok {
			cc.inspectSVG(root)
		}
		cache.IndexCachedContent(cc)
		return nil
	})
	if err != nil {
		return nil, err
	}
	cache.readMeshProducts(root, dirs, false)
	return &cache, nil
}

// UsePreviewMeshes resolves imported GLBs only in the renderer worker. The
// authoring session keeps reading original sources for inspection and edits.
func (c *Cache) UsePreviewMeshes(root *pfs.FileSystem) error {
	dirs := map[string]directory{}
	for _, cc := range c.List() {
		if cc.Config.Type != "Mesh" {
			continue
		}
		dir := path.Dir(cc.Path)
		if _, ok := dirs[dir]; !ok {
			m, err := ReadManifest(root, dir)
			if err != nil {
				return err
			}
			dirs[dir] = directory{Manifest: m}
		}
	}
	c.readMeshProducts(root, dirs, true)
	return nil
}

// Ignore missing, stale or malformed cache records.
func (c *Cache) readMeshProducts(root *pfs.FileSystem, dirs map[string]directory, preview bool) {
	data, err := optionalBytes(root, historyPath)
	var history map[string]fingerprint
	if err != nil || len(data) == 0 || json.Unmarshal(data, &history) != nil || regularProjectFile(root, pfs.ProjectConfigFile) != nil {
		return
	}
	byPath := make(map[string]string, len(c.cache))
	for _, cc := range c.cache {
		if !cc.Virtual {
			byPath[cc.Path] = cc.Id()
		}
	}
	for _, cc := range c.cache {
		fp := history[cc.Id()]
		r := fp.Conversion
		if cc.Config.Type != "Mesh" || r == nil || r.Input == "" || (len(r.Children) == 0 && !preview) ||
			fp.Path != cc.Path || fp.Folder != dirs[path.Dir(cc.Path)].ID ||
			r.Product != pfs.EditorCache+"/meshes/"+cc.Id()+".glb" || ValidateSourcePath(root, cc.Path) != nil {
			continue
		}
		actual, err := fingerprintFile(root, cc.Path, fingerprint{})
		if err != nil || fp.Hash != actual.Hash || r.Input != productInput(root, cc, actual.Hash, r.Dependencies, byPath) {
			continue
		}
		if preview && regularProjectFile(root, r.Product) == nil {
			cc.Product = r.Product
			c.IndexCachedContent(cc)
		}
		for _, child := range r.Children {
			key := child.Variant
			cfg := ContentConfig{ID: child.ID, LinkedId: cc.Id(), Type: child.Type, Name: cc.Config.Name + " / " + key, Variant: key, Tags: cc.Config.variantTags(key)}
			texture := CachedContent{Path: cc.Path, Product: child.Product, Config: cfg, Virtual: true, Defaults: cc.Defaults}
			if _, ok := c.lookup[child.ID]; !ok && ValidateTextureProduct(root, texture) == nil {
				c.IndexCachedContent(texture)
			}
		}
	}
}

// ValidateTextureProduct accepts only content-addressed images belonging to a
// virtual child of the named mesh. Never treat an index path as a source.
func ValidateTextureProduct(root *pfs.FileSystem, cc CachedContent) error {
	key, parent := cc.Config.Variant, cc.Config.LinkedId
	if !cc.Virtual || cc.Config.Type != "Texture" || !strings.HasPrefix(key, "embedded_") || parent == "" || cc.Id() != childID(parent, key) {
		return fmt.Errorf("invalid embedded texture identity %q", cc.Id())
	}
	product := cc.Product
	hash, found := strings.CutPrefix(product, pfs.EditorCache+"/products/")
	if !found || len(hash) != sha256.Size*2 {
		return fmt.Errorf("invalid embedded texture path %q", product)
	}
	if _, err := hex.DecodeString(hash); err != nil || regularProjectFile(root, product) != nil {
		return fmt.Errorf("invalid embedded texture path %q", product)
	}
	info, err := root.Stat(product)
	if err != nil || info.Size() > importBudget {
		return fmt.Errorf("missing or oversized embedded texture %q", product)
	}
	data, err := root.ReadFile(product)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
		return fmt.Errorf("embedded texture digest mismatch %q", product)
	}
	return validateImport("image"+meshEmbeddedTextureExtension(data), data)
}
