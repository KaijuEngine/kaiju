package publish

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

type Result struct {
	CollisionAssets []string   `json:"collisionAssets,omitempty"` // Per section when physics needs its own packed channels.
	WaterAssets     []string   `json:"waterAssets,omitempty"`
	Asset           string     `json:"asset"` // First section, for a single-mesh consumer.
	Assets          []string   `json:"assets"`
	WeightMaps      [][]string `json:"weightMaps,omitempty"` // Per section, in graph sampler order.
	Root            string     `json:"root,omitempty"`
	Sections        int        `json:"sections"`
	Foliage         int        `json:"foliage"`
}

type surface struct {
	rvt [4]string
	Result
	water          []waterItem
	name, material string
	pivot          matrix.Vec3
	collision      bool
	meshSurfaces   string
	spatial        []response.SpatialMesh
	sectionIDs     []int
	species        []mt.Foliage
	placements     []mt.Placement
}

// Compile imports immutable GLBs. The caller owns the project write lock.
// Compile and Place are separate so a Stage transaction never writes assets.
func Compile(d *authoring.Document, doc *mt.Document) (Result, error) {
	s, err := prepare(d, doc, true)
	return s.Result, err
}

func Place(d *authoring.Document, doc *mt.Document) (Result, error) {
	s, err := prepare(d, doc, false)
	if err != nil {
		return Result{}, err
	}
	return s.place(d)
}

// Publish combines both phases for the editor, evaluating the layers once.
func Publish(d *authoring.Document, doc *mt.Document) (Result, error) {
	s, err := prepare(d, doc, true)
	if err != nil {
		return Result{}, err
	}
	return s.place(d)
}

func prepare(d *authoring.Document, doc *mt.Document, compile bool) (surface, error) {
	var s surface
	if d == nil || d.Cache == nil || d.Files == nil {
		return s, errors.New("mesh terrain requires an open project")
	}
	m, err := mt.Evaluate(doc)
	if err != nil {
		return s, err
	}
	if len(m.Indices) == 0 {
		return s, errors.New("terrain has no visible triangles")
	}
	s.name, s.pivot, s.collision = doc.Name, m.Pivot, doc.Collision
	profile := doc.BuildProfile()
	s.rvt = profile.RVTTargets()
	var physicsChannels []string
	if s.collision {
		s.meshSurfaces, physicsChannels, err = profile.CollisionLayout()
		if err != nil {
			return s, err
		}
	}
	s.material, err = d.TerrainProfileMaterial(profile)
	if err != nil {
		return s, err
	}
	s.placements, err = mt.Scatter(&m, doc.Foliage)
	if err != nil {
		return s, err
	}
	s.species = append([]mt.Foliage(nil), doc.Foliage...)
	for i := range s.species {
		f := &s.species[i]
		for _, id := range f.RVTTargets() {
			if id != "" {
				if _, err := d.OpenRVT("", id); err != nil {
					return s, fmt.Errorf("foliage %q runtime virtual texture: %w", f.Name, err)
				}
			}
		}
		mesh, label, err := d.TerrainMesh(f.Mesh)
		if err != nil {
			return s, fmt.Errorf("foliage %q: %w", f.Name, err)
		}
		f.Mesh = mesh
		if f.Name == "" {
			f.Name = label
		}
		f.Material, err = d.TerrainMaterial(f.Material)
		if err != nil {
			return s, fmt.Errorf("foliage %q: %w", f.Name, err)
		}
	}
	water := m.Water
	m.Water = nil
	// Bound expansion before splitting. A resection may have assigned a
	// unique ID to every face. Weight channels have already driven scatter.
	m, err = profile.Prepare(m)
	if err != nil {
		return s, err
	}
	maxSections := 100_000 - len(s.placements) - len(water) - 1
	unique := make(map[int]struct{})
	for _, id := range m.Sections {
		unique[id] = struct{}{}
		if len(unique) > maxSections {
			break
		}
	}
	if max(1, len(unique)) > maxSections {
		return s, errors.New("terrain exceeds Stage entity limit, reduce sections or foliage density")
	}
	parts, err := mt.BuildSections(&m, doc.SectionTriangleLimit)
	if err != nil {
		return s, err
	}
	if len(parts) > maxSections {
		return s, errors.New("section triangle budget exceeds Stage entity limit, increase the budget or reduce foliage density")
	}
	meshCount := len(parts)
	if len(physicsChannels) > 0 {
		meshCount += len(parts)
	}
	meshes := make([]km.KaijuMesh, meshCount)
	names := profile.ChannelNames()
	var maps [][]byte
	s.sectionIDs = make([]int, len(parts))
	for i := range parts {
		if len(physicsChannels) > 0 {
			// Use the original indexed section before atlas seams split
			// vertices. Tint belongs exclusively to the rendered mesh.
			part := SectionMesh(&parts[i])
			for j := range part.Verts {
				part.Verts[j].Color = matrix.Color{}
			}
			// Missing texture channels read as zero, as in BakeChannels.
			for k, name := range physicsChannels {
				for j, w := range parts[i].Weights[name] {
					part.Verts[j].Color[k] = float32(matrix.Clamp(w, 0, 1))
				}
			}
			meshes[len(parts)+i] = part
		}
		if len(names) != 0 {
			baked, err := mt.BakeChannels(&parts[i], names, profile.ChannelTexelWidth)
			if err != nil {
				return s, fmt.Errorf("section %d weight maps: %w", i+1, err)
			}
			parts[i] = baked.Mesh
			for _, page := range baked.Pages {
				img := page[0]
				data, err := textures.EncodeLinearRGBA8(img.Rect.Dx(), img.Rect.Dy(), img.Pix)
				if err != nil {
					return s, err
				}
				maps = append(maps, data)
			}
		}
		meshes[i] = SectionMesh(&parts[i])
		if profile.StreamDistance > 0 {
			box := matrix.NewVec3MinMax()
			for _, v := range meshes[i].Verts {
				box.Min = matrix.Vec3Min(box.Min, v.Position)
				box.Max = matrix.Vec3Max(box.Max, v.Position)
			}
			center := box.Min.Add(box.Max).Scale(.5)
			s.spatial = append(s.spatial, response.SpatialMesh{Center: center, Radius: center.Distance(box.Max), Distance: profile.StreamDistance})
		}
		if len(parts[i].Sections) > 0 {
			s.sectionIDs[i] = parts[i].Sections[0]
		}
	}
	waterStart := len(meshes)
	meshes, err = s.prepareWater(d, meshes, water)
	if err != nil {
		return s, err
	}
	ids, err := db.TerrainProducts(d.Files, d.Cache, meshes, maps, compile)
	if err != nil {
		return s, err
	}
	s.Result = Result{Asset: ids[0], Assets: ids[:len(parts):len(parts)], Sections: len(parts), Foliage: len(s.placements)}
	if count := (len(names) + 3) / 4; count > 0 {
		for pos := len(meshes); pos < len(ids); pos += count {
			s.WeightMaps = append(s.WeightMaps, ids[pos:pos+count:pos+count])
		}
	}
	if len(physicsChannels) > 0 {
		s.CollisionAssets = ids[len(parts):waterStart:waterStart]
	}
	if len(water) > 0 {
		s.WaterAssets = ids[waterStart:len(meshes):len(meshes)]
	}
	s.Root = RootID(doc.ID)
	return s, nil
}

// RootID is shared by Stage publishing and editor-space bounds queries.
func RootID(documentID string) string {
	digest := sha256.Sum256([]byte(documentID))
	return fmt.Sprintf("terrain-%x", digest[:16])
}
