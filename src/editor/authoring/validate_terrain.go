package authoring

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/materials"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// TerrainPrimitive maps the same short names as stage.create to the keys
// emitted by the picker. Preserve existing project assets named e.g. "cone".
func (d *Document) TerrainPrimitive(key string) (string, string, bool) {
	if key == "quad" || key == "cube" {
		return key, key, true
	}
	for label, primitive := range primitives {
		if key == string(primitive) {
			return key, label, true
		}
	}
	if primitive, ok := primitives[key]; ok {
		if d.Cache != nil {
			for _, cc := range d.Cache.List() {
				if cc.MatchesType("Mesh") && (cc.Id() == key || cc.Config.Name == key) {
					return key, "", false
				}
			}
		}
		return string(primitive), key, true
	}
	return key, "", false
}

// TerrainMesh returns the canonical Stage key and an inspector label for a
// foliage choice. The Content picker offers both primitives and submeshes.
func (d *Document) TerrainMesh(key string) (string, string, error) {
	return d.terrainMesh(key, nil)
}

func (d *Document) terrainMesh(key string, cache map[string]km.KaijuMeshSet) (string, string, error) {
	if key, label, ok := d.TerrainPrimitive(key); ok {
		return key, label, nil
	}
	ref := km.ParseMeshRef(key)
	cc, err := d.asset(ref.Asset, "Mesh")
	if err != nil {
		return "", "", err
	}
	key = km.MeshRefString(cc.Id(), ref.Key)
	mesh, err := d.projectMeshCached(key, cache)
	if err != nil {
		return "", "", err
	}
	name := cc.Config.Name
	if ref.Key != "" {
		part := mesh.Name
		if part == "" {
			part = ref.Key
		}
		name += " / " + part
	}
	return key, name, nil
}

// TerrainMaterial resolves surface references identically for validation
// and publishing. Custom materials need an editable Material Studio graph.
func (d *Document) TerrainMaterial(key string) (string, error) {
	if key == "" || key == assets.MaterialDefinitionPBROpaque {
		return assets.MaterialDefinitionPBROpaque, nil
	}
	state, id, _, err := d.OpenStudio(key)
	if err != nil {
		return "", fmt.Errorf("open terrain material %q in Material Studio: %w", key, err)
	}
	if state.Doc.Domain == materials.DomainCamera {
		return "", errors.New("a camera effect cannot shade terrain")
	}
	return id, nil
}

// Validate editable sources even before their first publish. The Stage
// checks independently validate the compiled sections and plant entities.
func (v *projectCheck) terrains(ctx context.Context) error {
	root := v.doc.Files.Root
	dir := path.Dir(terrain.DefaultPath("Terrain"))
	entries, err := fs.ReadDir(root.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	seen := make(map[string]string)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".terrain.json") {
			continue
		}
		v.report.Terrains++
		loc := ValidationIssue{Path: path.Join(dir, entry.Name())}
		s, err := terrain.Open(root, loc.Path)
		if err != nil {
			v.issue(loc, "terrain.invalid", "Cannot replay terrain: %v", err)
			continue
		}
		loc.Asset, loc.Name = s.Doc.ID, s.Doc.Name
		if first, ok := seen[loc.Asset]; ok {
			v.issue(loc, "terrain.duplicate", "This terrain shares a Stage root with %s. Use Save as in Mesh Terrain to create an independent source.", first)
		} else {
			seen[loc.Asset] = loc.Path
		}
		loc.Field = "material"
		if _, err := v.doc.TerrainMaterial(s.Doc.Material); err != nil {
			v.issue(loc, "terrain.material", "%v", err)
		}
		for i, p := range s.Doc.Profiles {
			loc.Field = fmt.Sprintf("profiles[%d].material", i)
			if _, err := v.doc.TerrainMaterial(p.Material); err != nil {
				v.issue(loc, "terrain.material", "Build profile %q: %v", p.Name, err)
			}
		}
		loc.Field = "outputChannels"
		if _, err := s.Doc.BuildProfile().Prepare(s.Mesh); err != nil {
			v.issue(loc, "terrain.output", "%v", err)
		}
		for i, f := range s.Doc.Foliage {
			loc.Field = fmt.Sprintf("foliage[%d].mesh", i)
			if _, _, err := v.doc.terrainMesh(f.Mesh, v.meshes); err != nil {
				v.issue(loc, "terrain.mesh", "Foliage %q references an unavailable mesh %q: %v", f.Name, f.Mesh, err)
			}
			loc.Field = fmt.Sprintf("foliage[%d].material", i)
			if _, err := v.doc.TerrainMaterial(f.Material); err != nil {
				v.issue(loc, "terrain.material", "Foliage %q: %v", f.Name, err)
			}
		}
	}
	return nil
}
