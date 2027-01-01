package content_database

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets/svg"
	"kaijuengine.com/engine/systems/crashreport"
)

// New documents and external drops use the selected directory. Files already
// under Content are always edited in place.
func (c *Cache) Destination() string {
	if c.folder != "" {
		return c.folder
	}
	return pfs.ContentFolder
}
func (c *Cache) SetFolder(dir string) error {
	dir = filepath.ToSlash(filepath.Clean(dir))
	if !inContent(dir) {
		return fmt.Errorf("outside Content: %s", dir)
	}
	c.folder = dir
	return nil
}
func inContent(path string) bool {
	return path == pfs.ContentFolder || strings.HasPrefix(path, pfs.ContentFolder+"/")
}

func createSource(root *pfs.FileSystem, dir, name, ext string, data []byte) (string, error) {
	if !inContent(dir) || !validName(name) || !validName(name+ext) {
		return "", fmt.Errorf("invalid Content destination %s/%s", dir, name)
	}
	if err := root.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	m, err := ReadManifest(root, dir)
	if err != nil {
		return "", err
	}
	return createSourceInFolder(root, dir, name, ext, data, m)
}

func createSourceInFolder(root *pfs.FileSystem, dir, name, ext string, data []byte, m Manifest) (string, error) {
	if !inContent(dir) || !validName(name) || !validName(name+ext) {
		return "", fmt.Errorf("invalid Content destination %s/%s", dir, name)
	}
	for i := 1; ; i++ {
		filename := name + ext
		if i > 1 {
			filename = fmt.Sprintf("%s %d%s", name, i, ext)
		}
		if m.Files[filename].ID != "" {
			continue
		}
		path := filepath.ToSlash(filepath.Join(dir, filename))
		f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			root.Remove(path)
			return "", err
		}
		return path, nil
	}
}

func SaveDocument(name, id string, data []byte, cat ContentCategory, root *pfs.FileSystem, c *Cache) (CachedContent, error) {
	if id == "" {
		id = newID()
	}
	// Reject invalid navigation before overwriting the authored Stage.
	var products map[string][]byte
	if cat.TypeName() == "Stage" {
		var err error
		products, err = c.NavigationProducts(root, id, data)
		if err != nil {
			return CachedContent{}, fmt.Errorf("bake navigation for %q: %w", name, err)
		}
	}
	cc, err := saveDocument(name, id, data, cat, root, c)
	if err == nil && cat.TypeName() == "Stage" {
		err = publishNavigation(root, id, products, map[string]string{})
	}
	return cc, err
}

func saveDocument(name, id string, data []byte, cat ContentCategory, root *pfs.FileSystem, c *Cache) (CachedContent, error) {
	if cc, err := c.Read(id); err == nil {
		if cc.Virtual || cc.Missing || cc.Product != "" || cc.Config.Type != cat.TypeName() {
			return cc, fmt.Errorf("cannot overwrite %s", cc.Path)
		}
		if err := c.WriteDocument(root, id, data); err != nil {
			return cc, err
		}
		return c.Read(id)
	}
	cc := sourceEntry(name, ContentConfig{ID: id}, FolderDefaults{}, cat)
	data, err := cc.documentSource(data)
	if err != nil {
		return CachedContent{}, err
	}
	path, err := createSource(root, c.Destination(), name, cat.ExtNames()[0], data)
	if err != nil {
		return CachedContent{}, err
	}
	defaults, err := folderDefaults(root, filepath.Dir(path))
	cc.Path, cc.Config.Name, cc.Defaults = path, fileNameNoExt(path), defaults
	if err == nil {
		err = WriteConfig(path, cc.Config, root)
	}
	if err != nil {
		root.Remove(path)
		return cc, err
	}
	c.IndexCachedContent(cc)
	return cc, nil
}

func ImportRaw(name string, data []byte, cat ContentCategory, root *pfs.FileSystem, c *Cache) []string {
	cc, err := SaveDocument(name, "", data, cat, root, c)
	if err != nil {
		slog.Error("creating Content", "name", name, "error", err)
		return nil
	}
	return []string{cc.Id()}
}

func Import(path string, root *pfs.FileSystem, c *Cache, group string) ([]ImportResult, error) {
	cat, ok := selectCategoryForFile(path)
	if !ok {
		return nil, CategoryNotFoundError{Path: path}
	}
	crashreport.Breadcrumb("Importing " + cat.TypeName())
	rel := root.NormalizePath(path)
	// Validate before writing a source or a manifest entry. Copy the exact
	// snapshot we checked even if an external editor replaces the original.
	var data []byte
	var meta *svg.Metadata
	var err error
	local := inContent(rel)
	switch cat.(type) {
	case SVG:
		if local {
			if existing := c.SearchSources(cat.TypeName(), rel); len(existing) > 0 {
				result, err := Reimport(existing[0].Id(), root, c)
				if err != nil {
					return nil, err
				}
				return []ImportResult{result}, nil
			}
			data, err = readSVGSource(root.Open, rel)
		} else {
			data, err = readSVGSource(os.Open, path)
		}
		meta, err = inspectSVG(data, err)
	case Animation, Motion, RVT, Terrain:
		if local {
			data, err = root.ReadFile(rel)
		} else {
			data, err = os.ReadFile(path)
		}
		if _, copied := cat.(Terrain); copied && !local && err == nil {
			data, err = terrain.CopySource(data, fileNameNoExt(path))
		} else if err == nil {
			err = validateImport(filepath.ToSlash(path), data)
		}
	default:
		if !local {
			data, err = os.ReadFile(path)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("import %s: %w", path, err)
	}
	if !local {
		// Bring the source into the project once. Retain relative companion paths.
		dir := c.Destination()
		if _, mesh := cat.(Mesh); mesh {
			dir = filepath.ToSlash(filepath.Join(dir, fileNameNoExt(path)))
			if !inContent(dir) || !validName(fileNameNoExt(path)) {
				return nil, fmt.Errorf("invalid mesh name")
			}
			if err := copyCompanions(path, dir, root); err != nil {
				return nil, err
			}
		}
		rel, err = createSource(root, dir, fileNameNoExt(path), filepath.Ext(path), data)
		if err != nil {
			return nil, err
		}
	}
	if existing := c.SearchSources(cat.TypeName(), rel); len(existing) > 0 {
		if existing[0].Missing {
			return nil, fmt.Errorf("missing dependency %s", rel)
		}
		return []ImportResult{{Id: existing[0].Id(), Category: cat, path: existing[0].ContentPath()}}, nil
	}
	m, err := ReadManifest(root, filepath.Dir(rel))
	if err != nil {
		return nil, err
	}
	cfg := m.Files[filepath.Base(rel)]
	if cfg.ID == "" {
		cfg.ID = embeddedID(root, rel, cat.TypeName())
		if _, err := c.Read(cfg.ID); cfg.ID == "" || err == nil {
			cfg.ID = newID()
		}
		cfg.LinkedId = group
	}
	defaults, err := folderDefaults(root, filepath.Dir(rel))
	if err != nil {
		return nil, err
	}
	cc := sourceEntry(rel, cfg, defaults, cat)
	cc.svgMetadata = meta
	if err := WriteConfig(rel, cc.Config, root); err != nil {
		return nil, err
	}
	return process(cc, cat, root, c)
}

func copyCompanions(src, dir string, root *pfs.FileSystem) error {
	proc, err := (Mesh{}).Import(src, root)
	if err != nil {
		return err
	}
	deps := proc.Dependencies
	if strings.EqualFold(filepath.Ext(src), ".gltf") {
		var doc struct{ Buffers []struct{ URI string } }
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(data, &doc); err != nil {
			return err
		}
		for _, b := range doc.Buffers {
			if b.URI != "" && !strings.HasPrefix(b.URI, "data:") {
				deps = append(deps, meshFastExternalURIPath(src, b.URI))
			}
		}
	}
	for _, dep := range deps {
		rel, err := filepath.Rel(filepath.Dir(src), dep)
		if err != nil || !filepath.IsLocal(rel) {
			return fmt.Errorf("place the model and its dependencies under Content to keep relative path %s", dep)
		}
		dst := filepath.Join(dir, rel)
		data, err := os.ReadFile(dep)
		if err != nil {
			return err
		}
		if root.Exists(dst) {
			old, err := root.ReadFile(dst)
			if err != nil || sha256.Sum256(old) != sha256.Sum256(data) {
				return fmt.Errorf("conflicting dependency %s", dst)
			}
			continue
		}
		if err = atomicWrite(root, dst, data); err != nil {
			return err
		}
	}
	return nil
}

func needsProduct(cat ContentCategory, path string) bool {
	switch cat.(type) {
	case Mesh, Font:
		return true
	case Texture:
		ext := filepath.Ext(path)
		return !strings.EqualFold(ext, ".png") && !strings.EqualFold(ext, ".ktx")
	}
	return false
}

func process(cc CachedContent, cat ContentCategory, root *pfs.FileSystem, c *Cache) ([]ImportResult, error) {
	cc.Missing = false
	cc.conversionErr = nil
	res := ImportResult{Id: cc.Id(), Category: cat, path: cc.Path}
	if !needsProduct(cat, cc.Path) {
		c.IndexCachedContent(cc)
		return []ImportResult{res}, nil
	}
	if cc.Config.Type == "Mesh" && strings.EqualFold(filepath.Ext(cc.Path), ".gltf") {
		if err := checkModelPaths(root, cc.Path); err != nil {
			return nil, err
		}
	}
	proc, err := cat.Import(root.FullPath(cc.Path), root)
	if err != nil {
		return nil, err
	}
	if len(proc.Variants) == 0 {
		return nil, fmt.Errorf("no output for %s", cc.Path)
	}
	if cc.Config.LinkedId == "" {
		cc.Config.LinkedId = cc.Id()
	}
	cc.Dependencies = nil
	for _, path := range proc.Dependencies {
		cc.Dependencies = append(cc.Dependencies, root.NormalizePath(path))
		if !inContent(root.NormalizePath(path)) {
			return nil, fmt.Errorf("mesh dependency outside Content: %s", path)
		}
		if dep, ok := selectCategoryForFile(path); !ok || !IsTextureType(dep.TypeName()) {
			return nil, fmt.Errorf("unsupported mesh dependency %s", path)
		}
		deps, err := Import(path, root, c, cc.Config.LinkedId)
		if err != nil {
			return nil, err
		}
		res.Dependencies = append(res.Dependencies, deps...)
	}
	var results []ImportResult
	for i, v := range proc.Variants {
		item := cc
		output := res
		if _, font := cat.(Font); font {
			key := strings.TrimPrefix(v.Name, cc.Config.Name+"-")
			if i > 0 {
				item.Config = ContentConfig{Type: "Font", Name: v.Name, Variant: key, LinkedId: cc.Id(), Tags: cc.Config.variantTags(key)}
				item.Virtual = true
				item.Config.ID = childID(cc.Id(), key)
				output.Id = item.Id()
			}
		}
		item.Product = fmt.Sprintf("%s/products/%x", pfs.EditorCache, sha256.Sum256(v.Data))
		if mesh, ok := cat.(Mesh); ok {
			item.Product = pfs.EditorCache + "/meshes/" + item.Id() + ".glb"
			output.path = item.Product
			if err := root.MkdirAll(filepath.Dir(item.Product), 0755); err != nil {
				return nil, err
			}
			c.IndexCachedContent(item)
			err = mesh.writeProduct(proc, &output, root, c)
			if err != nil {
				return nil, err
			}
		} else {
			output.path = item.Product
			if err := atomicWrite(root, item.Product, v.Data); err != nil {
				return nil, err
			}
			c.IndexCachedContent(item)
		}
		results = append(results, output)
	}
	return results, nil
}

func childID(parent, key string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(parent+"\x00"+key)))[:32]
}

func Reimport(id string, root *pfs.FileSystem, c *Cache) (ImportResult, error) {
	crashreport.Breadcrumb("Reimporting content")
	cc, err := c.Read(id)
	if err != nil {
		return ImportResult{}, err
	}
	if cc.Virtual {
		return Reimport(cc.Config.LinkedId, root, c)
	}
	cat, ok := CategoryFromTypeName(cc.Config.Type)
	if !ok {
		return ImportResult{}, CategoryNotFoundError{Type: cc.Config.Type}
	}
	if !root.FileExists(cc.Path) {
		return ImportResult{}, ReimportSourceMissingError{id}
	}
	switch cat.(type) {
	case Motion, RVT, Terrain:
		data, err := root.ReadFile(cc.Path)
		if err == nil {
			err = validateImport(cc.Path, data)
		}
		if err != nil {
			cc.conversionErr = err
			c.IndexCachedContent(cc)
			return ImportResult{}, err
		}
	}
	if _, ok := cat.(SVG); ok {
		cc.Missing = false
		cc.inspectSVG(root)
		if cc.conversionErr != nil {
			c.IndexCachedContent(cc)
			return ImportResult{}, cc.conversionErr
		}
	}
	items, err := process(cc, cat, root, c)
	if err != nil {
		// A converter may already have indexed a provisional mesh. Restore
		// the previous binding and surface the failure to build callers.
		cc.conversionErr = err
		c.IndexCachedContent(cc)
		return ImportResult{}, err
	}
	return items[0], nil
}

func Delete(id string, root *pfs.FileSystem, c *Cache) error {
	if id == "" {
		return DeleteContentMissingIdError
	}
	cc, err := c.Read(id)
	if err != nil {
		return err
	}
	if cc.Virtual {
		return fmt.Errorf("cannot delete part of %s", cc.Path)
	}
	dir := filepath.Dir(cc.Path)
	key := ManifestPath(dir)
	root.Lock(key)
	defer root.Unlock(key)
	m, err := ReadManifest(root, dir)
	if err != nil {
		return err
	}
	if m.Files[filepath.Base(cc.Path)].ID != id {
		return fmt.Errorf("content changed on disk")
	}

	delete(m.Files, filepath.Base(cc.Path))
	if err := WriteManifest(root, dir, m); err != nil {
		return err
	}
	if !cc.Missing {
		if err := root.Remove(cc.Path); err != nil {
			m.Files[filepath.Base(cc.Path)] = cc.Config
			return errors.Join(err, WriteManifest(root, dir, m))
		}
	}
	c.Remove(id)
	if cc.Config.Type == "Stage" {
		pruneNavigation(root, id, nil)
	}
	return nil
}

func checkModelPaths(root *pfs.FileSystem, path string) error {
	data, err := root.ReadFile(path)
	if err != nil {
		return err
	}
	type uri struct{ URI string }
	var doc struct{ Buffers, Images []uri }
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	for _, entry := range append(doc.Buffers, doc.Images...) {
		if entry.URI == "" || strings.HasPrefix(entry.URI, "data:") {
			continue
		}
		dep := filepath.ToSlash(meshFastExternalURIPath(path, entry.URI))
		if !inContent(dep) || !root.FileExists(dep) {
			return fmt.Errorf("missing companion under Content: %s", dep)
		}
	}
	return nil
}
