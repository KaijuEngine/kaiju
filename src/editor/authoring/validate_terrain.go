package authoring

import (
	"context"
	"fmt"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/localization"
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
		return "", localization.Errorf("open terrain material %q in Material Studio: %w", key, err)
	}
	if state.Doc.Domain == materials.DomainCamera {
		return "", localization.Errorf("a camera effect cannot shade terrain")
	}
	return id, nil
}

// TerrainProfileMaterial checks the actual sampled graph slots. Stage texture
// overrides are positional, so accepting a color texture here would replace
// unrelated artwork with a linear weight map.
func (d *Document) TerrainProfileMaterial(p terrain.BuildProfile) (string, error) {
	for _, id := range p.RVTTargets() {
		if id == "" {
			continue
		}
		if _, err := d.OpenRVT("", id); err != nil {
			return "", localization.Errorf("terrain runtime virtual texture: %w", err)
		}
	}
	if p.TextureChannels == "" {
		return d.TerrainMaterial(p.Material)
	}
	pages := (len(p.ChannelNames()) + 3) / 4
	state, id, _, err := d.OpenStudio(p.Material)
	if err != nil {
		return "", localization.Errorf("terrain weight maps require a Material Studio surface with %d data texture slots: %w", pages, err)
	}
	if state.Doc.Domain == materials.DomainCamera {
		return "", localization.Errorf("a camera effect cannot shade terrain")
	}
	program, err := materials.Compile(state.Doc)
	if err != nil {
		return "", err
	}
	layout, err := program.RendererLayout()
	if err != nil {
		return "", err
	}
	for i := range pages {
		if i >= len(layout.Samplers) || layout.Samplers[i].Texture.Type != materials.Texture2D ||
			layout.Samplers[i].Texture.Name != fmt.Sprintf("atlas%d", i) ||
			(i+1 < len(layout.Samplers) && layout.Samplers[i+1].Texture.Name == layout.Samplers[i].Texture.Name) {
			return "", localization.Errorf("terrain weight page %d needs the sampled data texture atlas%d at slot %d in Material Studio", i+1, i, i)
		}
	}
	return id, nil
}

// Validate editable sources even before their first publish. The Stage
// checks independently validate the compiled sections and plant entities.
func (v *projectCheck) terrains(ctx context.Context) error {
	root := v.doc.Files.Root
	paths, err := terrain.SourcePaths(root)
	if err != nil {
		return err
	}
	seen := make(map[string]string)
	for _, file := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		v.report.Terrains++
		loc := ValidationIssue{Path: file}
		s, err := terrain.Open(root, loc.Path)
		if err != nil {
			v.issue(loc, "terrain.invalid", v.messages.FormatLabel("editor.validation.replay", "Cannot replay terrain: {error}", localization.Args{"error": v.detail(err)}))
			continue
		}
		loc.Asset, loc.Name = s.Doc.ID, s.Doc.Name
		if first, ok := seen[loc.Asset]; ok {
			v.issue(loc, "terrain.duplicate", v.messages.FormatLabel("editor.validation.duplicate", "This terrain shares a Stage root with {other}. Use Save as in Terrain to create an independent source.", localization.Args{"other": first}))
		} else {
			seen[loc.Asset] = loc.Path
		}
		loc.Field = "material"
		if _, err := v.doc.TerrainProfileMaterial(s.Doc.BuildProfile()); err != nil {
			v.issue(loc, "terrain.material", v.detail(err))
		}
		for i, p := range s.Doc.Profiles {
			loc.Field = fmt.Sprintf("profiles[%d].material", i)
			if _, err := v.doc.TerrainProfileMaterial(p); err != nil {
				v.issue(loc, "terrain.material", v.messages.FormatLabel("editor.validation.profile", "Build profile {name}: {error}", localization.Args{"name": fmt.Sprintf("%q", p.Name), "error": v.detail(err)}))
			}
		}
		var checkWater func([]terrain.Layer, string)
		checkWater = func(layers []terrain.Layer, base string) {
			for i, l := range layers {
				id := fmt.Sprintf("%s[%d]", base, i)
				for j, op := range l.Operations {
					if op.Tool == "water" {
						loc.Field = fmt.Sprintf("%s.operations[%d].waterMaterial", id, j)
						if _, err := v.doc.TerrainMaterial(op.WaterMaterial); err != nil {
							v.issue(loc, "terrain.material", v.messages.FormatLabel("editor.validation.water", "Water {name}: {error}", localization.Args{"name": fmt.Sprintf("%q", op.Label), "error": v.detail(err)}))
						}
					}
				}
				checkWater(l.Children, id+".children")
			}
		}
		checkWater(s.Doc.Layers, "layers")
		loc.Field = "outputChannels"
		if _, err := s.Doc.BuildProfile().Prepare(s.Mesh); err != nil {
			v.issue(loc, "terrain.output", v.detail(err))
		}
		for i, f := range s.Doc.Foliage {
			for slot, id := range f.RVTTargets() {
				if id != "" {
					loc.Field = fmt.Sprintf("foliage[%d].runtimeVirtualTexture", i)
					if slot > 0 {
						loc.Field = fmt.Sprintf("foliage[%d].additionalVirtualTextures[%d]", i, slot-1)
					}
					if _, err := v.doc.OpenRVT("", id); err != nil {
						v.issue(loc, "terrain.rvt", v.messages.FormatLabel("editor.validation.foliageRVT", "Foliage {name} references an unavailable runtime virtual texture {id}: {error}", localization.Args{"name": fmt.Sprintf("%q", f.Name), "id": fmt.Sprintf("%q", id), "error": v.detail(err)}))
					}
				}
			}
			loc.Field = fmt.Sprintf("foliage[%d].mesh", i)
			if _, _, err := v.doc.terrainMesh(f.Mesh, v.meshes); err != nil {
				v.issue(loc, "terrain.mesh", v.messages.FormatLabel("editor.validation.foliageMesh", "Foliage {name} references an unavailable mesh {id}: {error}", localization.Args{"name": fmt.Sprintf("%q", f.Name), "id": fmt.Sprintf("%q", f.Mesh), "error": v.detail(err)}))
			}
			loc.Field = fmt.Sprintf("foliage[%d].material", i)
			if _, err := v.doc.TerrainMaterial(f.Material); err != nil {
				v.issue(loc, "terrain.material", v.messages.FormatLabel("editor.validation.foliage", "Foliage {name}: {error}", localization.Args{"name": fmt.Sprintf("%q", f.Name), "error": v.detail(err)}))
			}
		}
	}
	return nil
}
