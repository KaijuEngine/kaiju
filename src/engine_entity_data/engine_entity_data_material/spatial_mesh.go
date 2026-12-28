package engine_entity_data_material

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

// SpatialMesh opts a Stage mesh into distance-based drawing residency.
// Stage loading reads the bounds before allocating any rendering resources.
type SpatialMesh struct {
	Center        matrix.Vec3        `tip:"Local-space center of the mesh bounds."`
	Radius        matrix.Float       `tip:"Local bounding sphere radius."`
	Distance      matrix.Float       `tip:"Camera distance from the bounds at which to load the drawing. Zero loads immediately. Collision stays active."`
	Source        string             `tip:"Source identifier for generated bounds. Leave empty for manually managed meshes."`
	HLODMesh      content_id.Mesh    `tip:"Far mesh shared by sibling sections. Keep empty to use the source drawing exclusively."`
	HLODDistance  matrix.Float       `tip:"Switch the entire region to the proxy beyond this distance from every member."`
	HLODMembers   int                `tip:"Expected sibling count. Incomplete regions render the original sections."`
	HLODSource    string             `tip:"Generated detail mesh and weight page signature. Republish after changing a source."`
	HLODWeight1   content_id.Texture `tip:"Generated far mesh weight page 1."`
	HLODWeight2   content_id.Texture `tip:"Generated far mesh weight page 2."`
	HLODWeight3   content_id.Texture `tip:"Generated far mesh weight page 3."`
	HLODWeight4   content_id.Texture `tip:"Generated far mesh weight page 4."`
	HLODWeight5   content_id.Texture `tip:"Generated far mesh weight page 5."`
	HLODWeight6   content_id.Texture `tip:"Generated far mesh weight page 6."`
	HLOD2Mesh     content_id.Mesh    `tip:"Level 2 proxy shared by sibling sections."`
	HLOD2Distance matrix.Float       `tip:"Camera distance from all member bounds to switch to level 2."`
	HLOD2Members  int                `tip:"Expected number of source sections in the level 2 region."`
	HLOD2Weight1  content_id.Texture `tip:"Level 2 weight page 1."`
	HLOD2Weight2  content_id.Texture `tip:"Level 2 weight page 2."`
	HLOD2Weight3  content_id.Texture `tip:"Level 2 weight page 3."`
	HLOD2Weight4  content_id.Texture `tip:"Level 2 weight page 4."`
	HLOD2Weight5  content_id.Texture `tip:"Level 2 weight page 5."`
	HLOD2Weight6  content_id.Texture `tip:"Level 2 weight page 6."`
	HLOD3Mesh     content_id.Mesh    `tip:"Level 3 proxy shared by sibling sections."`
	HLOD3Distance matrix.Float       `tip:"Camera distance from all member bounds to switch to level 3."`
	HLOD3Members  int                `tip:"Expected number of source sections in the level 3 region."`
	HLOD3Weight1  content_id.Texture `tip:"Level 3 weight page 1."`
	HLOD3Weight2  content_id.Texture `tip:"Level 3 weight page 2."`
	HLOD3Weight3  content_id.Texture `tip:"Level 3 weight page 3."`
	HLOD3Weight4  content_id.Texture `tip:"Level 3 weight page 4."`
	HLOD3Weight5  content_id.Texture `tip:"Level 3 weight page 5."`
	HLOD3Weight6  content_id.Texture `tip:"Level 3 weight page 6."`
	HLOD4Mesh     content_id.Mesh    `tip:"Level 4 proxy shared by sibling sections."`
	HLOD4Distance matrix.Float       `tip:"Camera distance from all member bounds to switch to level 4."`
	HLOD4Members  int                `tip:"Expected number of source sections in the level 4 region."`
	HLOD4Weight1  content_id.Texture `tip:"Level 4 weight page 1."`
	HLOD4Weight2  content_id.Texture `tip:"Level 4 weight page 2."`
	HLOD4Weight3  content_id.Texture `tip:"Level 4 weight page 3."`
	HLOD4Weight4  content_id.Texture `tip:"Level 4 weight page 4."`
	HLOD4Weight5  content_id.Texture `tip:"Level 4 weight page 5."`
	HLOD4Weight6  content_id.Texture `tip:"Level 4 weight page 6."`
}

func init()                                           { engine.RegisterEntityData(SpatialMesh{}) }
func SpatialMeshKey() string                          { return pod.QualifiedNameForLayout(SpatialMesh{}) }
func (SpatialMesh) Init(*engine.Entity, *engine.Host) {}
func (s SpatialMesh) SpatialMeshBounds() (matrix.Vec3, matrix.Float, matrix.Float) {
	return s.Center, s.Radius, s.Distance
}

const MaxHLODLevels = 4

type hlodFields struct {
	mesh     *content_id.Mesh
	distance *matrix.Float
	members  *int
	pages    [6]*content_id.Texture
}

// Keep the original flat component schema so saved Stage bindings and
// typed asset references work with the same inspector and package scanner.
func (s *SpatialMesh) level(i int) hlodFields {
	switch i {
	case 1:
		return hlodFields{&s.HLODMesh, &s.HLODDistance, &s.HLODMembers, [6]*content_id.Texture{&s.HLODWeight1, &s.HLODWeight2, &s.HLODWeight3, &s.HLODWeight4, &s.HLODWeight5, &s.HLODWeight6}}
	case 2:
		return hlodFields{&s.HLOD2Mesh, &s.HLOD2Distance, &s.HLOD2Members, [6]*content_id.Texture{&s.HLOD2Weight1, &s.HLOD2Weight2, &s.HLOD2Weight3, &s.HLOD2Weight4, &s.HLOD2Weight5, &s.HLOD2Weight6}}
	case 3:
		return hlodFields{&s.HLOD3Mesh, &s.HLOD3Distance, &s.HLOD3Members, [6]*content_id.Texture{&s.HLOD3Weight1, &s.HLOD3Weight2, &s.HLOD3Weight3, &s.HLOD3Weight4, &s.HLOD3Weight5, &s.HLOD3Weight6}}
	case 4:
		return hlodFields{&s.HLOD4Mesh, &s.HLOD4Distance, &s.HLOD4Members, [6]*content_id.Texture{&s.HLOD4Weight1, &s.HLOD4Weight2, &s.HLOD4Weight3, &s.HLOD4Weight4, &s.HLOD4Weight5, &s.HLOD4Weight6}}
	default:
		panic("HLOD level outside 1..4")
	}
}

func (s SpatialMesh) HasHLOD() bool {
	return s.HLODMesh != "" || s.HLOD2Mesh != "" || s.HLOD3Mesh != "" || s.HLOD4Mesh != ""
}

func (s *SpatialMesh) SetHLOD(mesh string, distance matrix.Float, members int, weights []string) {
	s.SetHLODLevel(1, mesh, distance, members, weights)
}

func (s *SpatialMesh) SetHLODLevel(level int, mesh string, distance matrix.Float, members int, weights []string) {
	fields := s.level(level)
	*fields.mesh, *fields.distance, *fields.members = content_id.Mesh(mesh), distance, members
	for i, slot := range fields.pages {
		*slot = ""
		if i < len(weights) {
			*slot = content_id.Texture(weights[i])
		}
	}
}

func (s SpatialMesh) HLODPages() [6]string {
	return s.level(1).weights()
}

func (f hlodFields) weights() (pages [6]string) {
	for i, p := range f.pages {
		pages[i] = string(*p)
	}
	return
}

// HLODFields also exports empty slots to clear stale levels on republish.
func (s SpatialMesh) HLODFields() map[string]any {
	out := map[string]any{"Center": s.Center, "Radius": s.Radius, "Distance": s.Distance, "Source": s.Source, "HLODSource": s.HLODSource}
	for i, prefix := range [MaxHLODLevels]string{"HLOD", "HLOD2", "HLOD3", "HLOD4"} {
		f := s.level(i + 1)
		out[prefix+"Mesh"] = string(*f.mesh)
		out[prefix+"Distance"] = *f.distance
		out[prefix+"Members"] = *f.members
		for j, page := range f.weights() {
			out[fmt.Sprintf("%sWeight%d", prefix, j+1)] = page
		}
	}
	return out
}

func (s SpatialMesh) Validate() error {
	for _, n := range []matrix.Float{s.Radius, s.Distance} {
		if n < 0 || matrix.IsInf(n, 0) || matrix.IsNaN(n) {
			return errors.New("spatial distances and radius must be finite and nonnegative")
		}
	}
	if !s.HasHLOD() && s.HLODSource != "" {
		return errors.New("set an HLOD mesh or clear its source")
	}
	var last matrix.Float
	members := 0
	pageCount := -1
	for i := 1; i <= MaxHLODLevels; i++ {
		f := s.level(i)
		pages := f.weights()
		if *f.mesh == "" {
			if *f.distance != 0 || *f.members != 0 || pages != [6]string{} {
				return fmt.Errorf("set an HLOD mesh for level %d or clear its settings", i)
			}
			// An irreducible section may first join a higher region.
			continue
		}
		d := *f.distance
		if !(d > last) || matrix.IsInf(d, 0) || s.Distance > 0 && d >= s.Distance {
			return fmt.Errorf("HLOD level %d needs an increasing finite distance below the stream cutoff", i)
		}
		if *f.members < 1 || *f.members < members || *f.members > 100000 {
			return fmt.Errorf("invalid source section count for HLOD level %d", i)
		}
		count := 0
		for j, page := range pages {
			if page == "" {
				continue
			}
			if j != count {
				return fmt.Errorf("supply consecutive HLOD weight pages for level %d", i)
			}
			count++
		}
		if pageCount >= 0 && count != pageCount {
			return errors.New("use matching weight page counts at every HLOD level")
		}
		last, members, pageCount = d, *f.members, count
	}
	return nil
}

func HLODSourceKey(mesh string, weights []string) string {
	return mesh + "|" + strings.Join(weights, "|")
}

func (s SpatialMesh) SpatialMeshLOD(mesh string, textures []string) (string, matrix.Float, int, []string) {
	return s.SpatialMeshLODLevel(1, mesh, textures)
}

// Reject stale proxies when the source mesh or generated pages were replaced.
func (s SpatialMesh) SpatialMeshLODLevel(level int, mesh string, textures []string) (string, matrix.Float, int, []string) {
	if level < 1 || level > MaxHLODLevels {
		return "", 0, 0, nil
	}
	f := s.level(level)
	if *f.mesh == "" || s.Validate() != nil {
		return "", 0, 0, nil
	}
	pages := f.weights()
	n := 0
	for n < len(pages) && pages[n] != "" {
		n++
	}
	if n > len(textures) || s.HLODSource != "" && s.HLODSource != HLODSourceKey(mesh, textures[:n]) {
		return "", 0, 0, nil
	}
	return string(*f.mesh), *f.distance, *f.members, pages[:n]
}
