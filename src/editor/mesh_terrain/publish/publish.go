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
	HLODAssets      []string   `json:"hlodAssets,omitempty"`
	HLODAssetLevels []int      `json:"hlodAssetLevels,omitempty"` // One-based tier for each entry in HLODAssets.
	HLODWeightMaps  [][]string `json:"hlodWeightMaps,omitempty"`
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
	return place(d, doc, false, nil)
}

// PlaceAt inserts a new linked hierarchy using already compiled assets. The
// authored terrain pivot lands at point in world space.
func PlaceAt(d *authoring.Document, doc *mt.Document, point matrix.Vec3) (Result, error) {
	return place(d, doc, false, &point)
}

// Publish combines both phases for the editor, evaluating the layers once.
func Publish(d *authoring.Document, doc *mt.Document) (Result, error) {
	return place(d, doc, true, nil)
}

// PublishAt compiles and inserts one new placement without refreshing or
// moving previous placements. A subsequent Publish refreshes all of them.
func PublishAt(d *authoring.Document, doc *mt.Document, point matrix.Vec3) (Result, error) {
	return place(d, doc, true, &point)
}

func place(d *authoring.Document, doc *mt.Document, compile bool, point *matrix.Vec3) (Result, error) {
	if point != nil && (point.IsNaN() || point.IsInf(0)) {
		return Result{}, errors.New("terrain placement requires a finite world point")
	}
	s, err := prepare(d, doc, compile)
	if err != nil {
		return Result{}, err
	}
	return s.place(d, point)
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
	regions, err := profile.BuildHLOD(parts)
	if err != nil {
		return s, fmt.Errorf("terrain HLOD: %w", err)
	}
	meshCount := len(parts)
	if len(physicsChannels) > 0 {
		meshCount += len(parts)
	}
	hlodStart := meshCount
	meshes := make([]km.KaijuMesh, meshCount+len(regions))
	names := profile.ChannelNames()
	var maps [][]byte
	s.sectionIDs = make([]int, len(parts))
	for i := range len(parts) + len(regions) {
		if i < len(parts) && len(physicsChannels) > 0 {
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
		var part *mt.Mesh
		meshIndex := i
		if i < len(parts) {
			part = &parts[i]
		} else {
			part = &regions[i-len(parts)].Mesh
			meshIndex = hlodStart + i - len(parts)
		}
		if len(names) != 0 {
			baked, err := mt.BakeChannels(part, names, profile.ChannelTexelWidth)
			if err != nil {
				return s, fmt.Errorf("section %d weight maps: %w", i+1, err)
			}
			part = &baked.Mesh
			for _, page := range baked.Pages {
				img := page[0]
				data, err := textures.EncodeLinearRGBA8(img.Rect.Dx(), img.Rect.Dy(), img.Pix)
				if err != nil {
					return s, err
				}
				maps = append(maps, data)
			}
		}
		meshes[meshIndex] = SectionMesh(part)
		if i >= len(parts) {
			continue
		}
		if profile.StreamDistance > 0 || len(regions) > 0 {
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
			pages := ids[pos : pos+count : pos+count]
			if len(s.WeightMaps) < len(parts) {
				s.WeightMaps = append(s.WeightMaps, pages)
			} else {
				s.HLODWeightMaps = append(s.HLODWeightMaps, pages)
			}
		}
	}
	if len(physicsChannels) > 0 {
		s.CollisionAssets = ids[len(parts):hlodStart:hlodStart]
	}
	if len(regions) > 0 {
		s.HLODAssets = ids[hlodStart:waterStart:waterStart]
		for g, region := range regions {
			s.HLODAssetLevels = append(s.HLODAssetLevels, region.Level)
			var pages []string
			if g < len(s.HLODWeightMaps) {
				pages = s.HLODWeightMaps[g]
			}
			for _, i := range region.Members {
				s.spatial[i].SetHLODLevel(region.Level, s.HLODAssets[g], region.Distance, len(region.Members), pages)
			}
		}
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
