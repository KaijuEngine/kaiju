package content_database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// TerrainAssets resolves immutable GLBs in section order. One asset per
// section allows the physics component to use a regular mesh ID and lets a
// sculpt reuse untouched products. Only compile may write, with the project
// lock held. Placement checks the exact saved source even in a fresh session.
func TerrainAssets(root *pfs.FileSystem, cache *Cache, sections []km.KaijuMesh, compile bool) ([]string, error) {
	return TerrainProducts(root, cache, sections, nil, compile)
}

// TerrainProducts commits meshes and their linear weight maps together. IDs
// follow the input order, all meshes first and then all texture pages.
func TerrainProducts(root *pfs.FileSystem, cache *Cache, sections []km.KaijuMesh, pages [][]byte, compile bool) ([]string, error) {
	const dir = pfs.ContentFolder + "/MeshTerrain"
	ids := make([]string, len(sections)+len(pages))
	plan := ProjectImport{root: root, Kind: "Mesh", inputs: map[string][]byte{}, manifests: map[string][]byte{}}
	pending := map[string]string{}
	for i := range ids {
		var data []byte
		var name string
		texture := i >= len(sections)
		if texture {
			data = pages[i-len(sections)]
			digest := sha256.Sum256(data)
			name = fmt.Sprintf("%s/Weights-%x.ktx", dir, digest[:16])
		} else {
			var err error
			data, err = sections[i].Serialize()
			if err != nil {
				return nil, err
			}
			digest := sha256.Sum256(data)
			name = fmt.Sprintf("%s/Section-%x.glb", dir, digest[:16])
		}
		if id := pending[name]; id != "" {
			ids[i] = id
			continue
		}
		if err := ValidateSourcePath(root, name); err != nil {
			return nil, err
		}
		current, err := optionalBytes(root, name)
		if err != nil {
			return nil, err
		}
		if current != nil {
			cc, err := cache.Resolve(name)
			if err != nil || cc.Missing || cc.Path != name || (texture && !cc.IsTexture()) || (!texture && cc.Config.Mesh == nil) || !bytes.Equal(current, data) {
				return nil, fmt.Errorf("terrain source missing from index or modified: %s", name)
			}
			ids[i] = cc.Id()
			continue
		}
		if !compile {
			if texture {
				return nil, fmt.Errorf("compile the latest terrain before placing weight map %d", i-len(sections)+1)
			}
			return nil, fmt.Errorf("compile the latest terrain before placing section %d", i+1)
		}
		ids[i] = newID()
		pending[name] = ids[i]
		plan.inputs[name] = data
	}
	if len(pending) == 0 {
		return ids, nil
	}

	// Stage every conversion off-project and use the same manifest conflict
	// detection, rollback and product history as a normal project import.
	work, err := os.MkdirTemp("", "kaiju-terrain-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	r, err := os.OpenRoot(work)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	tmp := &pfs.FileSystem{Root: r}
	for folder := dir; inContent(folder); folder = path.Dir(folder) {
		key := ManifestPath(folder)
		raw, err := optionalBytes(root, key)
		if err != nil {
			return nil, err
		}
		plan.manifests[key] = raw
		if raw != nil {
			if err := writeNew(tmp, key, raw); err != nil {
				return nil, err
			}
		}
	}
	manifest, err := ReadManifest(tmp, dir)
	if err != nil {
		return nil, err
	}
	for name, id := range pending {
		if _, exists := manifest.Files[path.Base(name)]; exists {
			return nil, fmt.Errorf("terrain destination already reserved: %s", name)
		}
		if err := writeNew(tmp, name, plan.inputs[name]); err != nil {
			return nil, err
		}
		if path.Ext(name) == ".ktx" {
			manifest.Files[path.Base(name)] = ContentConfig{ID: id}
			continue
		}
		// Seed an existing material binding. Otherwise model import auto-
		// generates a native material without a Material Studio graph.
		manifest.Files[path.Base(name)] = ContentConfig{ID: id, Mesh: &MeshConfig{
			VirtualizedGeometry: "Enabled",
			Submeshes:           []MeshSubmeshConfig{{Key: "Terrain", Name: "Terrain", NodeName: "Terrain", Material: assets.MaterialDefinitionPBROpaque}},
		}}
	}
	if err := WriteManifest(tmp, dir, manifest); err != nil {
		return nil, err
	}
	entries := make([]CachedContent, 0, len(pending))
	for name := range pending {
		converted, err := convertSources(tmp, name)
		if err != nil {
			return nil, err
		}
		if len(converted) != 1 || converted[0].Id() != pending[name] {
			return nil, errors.New("unexpected terrain import dependencies")
		}
		entries = append(entries, converted[0])
	}
	if err := plan.publish(context.Background(), cache, tmp, entries); err != nil {
		return nil, err
	}
	return ids, nil
}
