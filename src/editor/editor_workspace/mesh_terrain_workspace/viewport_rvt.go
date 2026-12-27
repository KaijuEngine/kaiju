package mesh_terrain_workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine_entity_data/content_id"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/terrainvt"
)

// Keep the terrain's four slot numbers stable, even when intermediate
// outputs are empty. Species-only projections follow in species order.
func rvtOutputs(s *mesh_terrain.Session) []string {
	terrain := s.Doc.BuildProfile().RVTTargets()
	ids := terrain[:]
	for i := range s.Doc.Foliage {
		for _, id := range s.Doc.Foliage[i].RVTTargets() {
			if id != "" && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// Follow the selected asset across slot moves within this document. A new
// document or a profile without that asset defaults to its first output.
func (v *terrainViewport) selectedRVT(s *mesh_terrain.Session) (int, string) {
	ids := rvtOutputs(s)
	if v.rvtDoc == s.Doc.ID && v.rvtTarget != "" {
		if i := slices.Index(ids, v.rvtTarget); i >= 0 {
			return i + 1, ids[i]
		}
	}
	for i, id := range ids {
		if id != "" {
			return i + 1, id
		}
	}
	return 0, ""
}

// Draft changes must never register a second writer in the live Stage's
// volume. One private volume covers all visible, fully cooked sections.
type terrainRVTPreview struct {
	key           string
	terrainWriter bool
	reader        *rendering.Material
	members       []*engine.Entity
}

func (p *terrainRVTPreview) close(h *engine.Host) {
	for i := len(p.members) - 1; i >= 0; i-- {
		h.DestroyEntity(p.members[i])
	}
	p.members = nil
	p.key = ""
}

func (p *terrainRVTPreview) stats(h *engine.Host) (terrainvt.Stats, bool) {
	if p.key == "" || h == nil {
		return terrainvt.Stats{}, false
	}
	return response.RVTStats(h, p.key)
}

func (p *terrainRVTPreview) begin(v *terrainViewport, asset string) error {
	h := v.w.Host
	bounds, ok := v.picker.tree.Bounds()
	if !ok || asset == "" {
		return errors.New("choose a runtime virtual texture and a visible terrain surface")
	}
	if p.reader == nil {
		// Compile the normal Studio sample graph as an unlit diagnostic. No
		// generated project material is needed and no scene lighting is applied.
		d := materials.New("Terrain RVT preview", materials.DomainSurface)
		if _, err := ms.AddRVTSample(&d, "projection", nil); err != nil {
			return err
		}
		d.Outputs = map[string]string{"color": "projectionColor"}
		opt := authoring.StudioOptions(ms.State{Doc: d, Blend: "opaque", TwoSided: true}, "terrain-rvt-preview")
		program, err := authoring.BuildStudio(context.Background(), d, opt)
		if err != nil {
			return err
		}
		var found bool
		p.reader, found = h.MaterialCache().FindMaterial(program.Program.Surface.Shader.Name)
		if !found {
			p.reader, err = h.MaterialCache().InstallProgram(program)
			if err != nil {
				return err
			}
		}
	}
	p.key = fmt.Sprintf("terrain-preview-%d", nextPreviewMesh.Add(1))
	e := engine.NewEntity(h.WorkGroup())
	p.members = append(p.members, e)
	pad := matrix.Vec3{.001, 1, .001}
	cfg := response.RVTVolume{Enabled: true, Asset: content_id.RVT(asset), Minimum: bounds.Min.Subtract(pad), Maximum: bounds.Max.Add(pad)}
	terrain := v.w.previewSession().Doc.BuildProfile().RVTTargets()
	p.terrainWriter = slices.Contains(terrain[:], asset)
	groups, err := v.rvtPlants(asset, &cfg)
	if err != nil {
		return err
	}
	if !p.terrainWriter && len(groups) == 0 {
		return errors.New("no visible foliage placements in this region write to the selected RVT")
	}
	_, err = response.AttachRVTPreviewVolume(h, e, cfg, p.key, groups...)
	return err
}

func (p *terrainRVTPreview) section(h *engine.Host, m km.KaijuMesh, writer *rendering.Material, source rendering.DrawInstance) (*rendering.Material, rendering.DrawInstance, error) {
	e := engine.NewEntity(h.WorkGroup())
	p.members = append(p.members, e)
	e.Transform.SetPosition(m.Node.Position)
	cfg := response.TerrainVT{Enabled: true, Asset: content_id.RVT(p.key), Writer: p.terrainWriter}
	if cfg.Writer {
		if _, err := response.AttachTerrainVTMesh(h, e, cfg, m.Verts, m.Indexes, writer); err != nil {
			return nil, nil, err
		}
	}
	cfg.Writer, cfg.Receiver = false, true
	reader := p.reader.DynamicInstance(p.reader.Textures)
	if _, err := response.AttachTerrainVTMesh(h, e, cfg, nil, nil, reader); err != nil {
		return nil, nil, err
	}
	draw := shader_data_registry.CreateForShader(reader.Shader)
	if draw == nil {
		return nil, nil, errors.New("cannot create RVT preview material")
	}
	source.Destroy()
	return reader, draw, nil
}
