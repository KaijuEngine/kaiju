package content_database

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	"kaijuengine.com/editor/project/navcook"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
)

// NavigationReader resolves the same imported submeshes in a source-only
// headless document and in the editor's product-backed cache.
func (c *Cache) NavigationReader(root *pfs.FileSystem) func(string) ([]byte, error) {
	return func(id string) ([]byte, error) {
		cc, err := c.Resolve(id)
		if err != nil {
			return nil, err
		}
		if cc.Missing || cc.Config.Type != "Mesh" {
			return nil, fmt.Errorf("missing navigation source %s", cc.Path)
		}
		if cc.Product == "" && needsProduct(Mesh{}, cc.Path) {
			sources, err := ReadSources(root)
			if err != nil {
				return nil, err
			}
			if err := sources.restoreProducts(root); err != nil {
				return nil, err
			}
			c = sources
			cc, err = sources.Read(cc.Id())
			if err != nil {
				return nil, err
			}
		}
		return root.ReadFile(cc.ContentPath())
	}
}

// NavigationProducts snapshots the same converted mesh products used in Play.
// Only a previously verified tile can be reused. A lost or corrupt cache
// is disposable and must never prevent a fresh cook.
func (c *Cache) NavigationProducts(root *pfs.FileSystem, id string, raw []byte) (map[string][]byte, error) {
	// Debug packaging visits every Stage. Avoid allocating entire hierarchies
	// for projects without navigation. Escaped keys require a real decode.
	if !bytes.Contains(raw, []byte("engine_entity_data_navigation.")) && !bytes.Contains(raw, []byte("\\u")) {
		return nil, nil
	}
	if !validName(id) {
		return nil, fmt.Errorf("invalid stage ID %q", id)
	}
	s, err := stages.DecodeJSON(raw)
	if err != nil {
		return nil, err
	}
	s.Id = id
	var old *nav.Mesh
	if a, err := navasset.Load(func(key string) ([]byte, error) { return root.ReadFile(pfs.EditorCache + "/" + key) }, id); err == nil {
		old, _ = a.Detail(nil)
	}
	in, m, err := navcook.Bake(context.Background(), s, c.NavigationReader(root), old)
	if err != nil || m == nil {
		return nil, err
	}
	return navasset.Encode(id, m, in.SectorSize)
}

// Publish the index last. Immutable sector names let a failed write leave
// the previous index and its data intact.
func (c *Cache) debugNavigation(root *pfs.FileSystem, cc CachedContent, paths map[string]string) error {
	raw, err := root.ReadFile(cc.Path)
	if err != nil {
		return err
	}
	id := cc.Id()
	products, err := c.NavigationProducts(root, id, raw)
	if err != nil {
		return fmt.Errorf("bake navigation %s: %w", cc.Path, err)
	}
	return publishNavigation(root, id, products, paths)
}

func publishNavigation(root *pfs.FileSystem, id string, products map[string][]byte, paths map[string]string) error {
	key := navasset.Key(id)
	for k, b := range products {
		paths[k] = pfs.EditorCache + "/" + k
		if k != key {
			if err := atomicWrite(root, paths[k], b); err != nil {
				return err
			}
		}
	}
	if b := products[key]; b != nil {
		if err := atomicWrite(root, paths[key], b); err != nil {
			return err
		}
	}
	pruneNavigation(root, id, products)
	return nil
}

func pruneNavigation(root *pfs.FileSystem, id string, products map[string][]byte) {
	if !validName(id) {
		return
	}
	if len(products) == 0 {
		_ = root.Remove(pfs.EditorCache + "/" + navasset.Key(id))
	}
	dir := "navigation/" + id
	entries, _ := root.ReadDir(pfs.EditorCache + "/" + dir)
	for _, entry := range entries {
		stem, ok := strings.CutSuffix(entry.Name(), ".sector")
		if !ok || entry.IsDir() || len(stem) != 64 {
			continue
		}
		key := path.Join(dir, entry.Name())
		if _, err := hex.DecodeString(stem); err == nil && products[key] == nil {
			_ = root.Remove(pfs.EditorCache + "/" + key)
		}
	}
	if len(products) == 0 {
		_ = root.Remove(pfs.EditorCache + "/" + dir)
	}
}
