package publish

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type Result struct {
	Asset    string   `json:"asset"` // First section, for a single-mesh consumer.
	Assets   []string `json:"assets"`
	Root     string   `json:"root,omitempty"`
	Sections int      `json:"sections"`
	Foliage  int      `json:"foliage"`
}

type surface struct {
	Result
	name, material string
	pivot          matrix.Vec3
	collision      bool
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
	s.material, err = d.TerrainMaterial(doc.Material)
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
		ref := km.ParseMeshRef(f.Mesh)
		cc, err := d.Cache.Resolve(ref.Asset)
		if err != nil || cc.Missing || cc.Config.Type != "Mesh" {
			return s, fmt.Errorf("foliage %q requires a project mesh: %s", f.Name, f.Mesh)
		}
		f.Mesh = km.MeshRefString(cc.Id(), ref.Key)
		if _, _, err := d.Geometry(f.Mesh); err != nil {
			return s, fmt.Errorf("foliage %q: %w", f.Name, err)
		}
		if f.Name == "" {
			f.Name = cc.Config.Name
		}
		f.Material, err = d.TerrainMaterial(f.Material)
		if err != nil {
			return s, fmt.Errorf("foliage %q: %w", f.Name, err)
		}
	}
	// Bound expansion before splitting. A resection may have assigned a
	// unique ID to every face. Weight channels have already driven scatter.
	m.Weights = nil
	maxSections := 100_000 - len(s.placements) - 1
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
	parts := mt.Sections(&m)
	meshes := make([]km.KaijuMesh, len(parts))
	s.sectionIDs = make([]int, len(parts))
	for i := range parts {
		meshes[i] = SectionMesh(&parts[i])
		if len(parts[i].Sections) > 0 {
			s.sectionIDs[i] = parts[i].Sections[0]
		}
	}
	ids, err := db.TerrainAssets(d.Files, d.Cache, meshes, compile)
	if err != nil {
		return s, err
	}
	s.Result = Result{Asset: ids[0], Assets: ids, Sections: len(parts), Foliage: len(s.placements)}
	digest := sha256.Sum256([]byte(doc.ID))
	s.Root = fmt.Sprintf("terrain-%x", digest[:16])
	return s, nil
}
