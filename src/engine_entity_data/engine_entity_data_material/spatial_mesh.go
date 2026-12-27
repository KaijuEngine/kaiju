package engine_entity_data_material

import (
	"errors"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

// SpatialMesh opts a Stage mesh into distance-based drawing residency.
// Stage loading reads the bounds before allocating any rendering resources.
type SpatialMesh struct {
	Center       matrix.Vec3        `tip:"Local-space center of the mesh bounds."`
	Radius       matrix.Float       `tip:"Local bounding sphere radius."`
	Distance     matrix.Float       `tip:"Camera distance from the bounds at which to load the drawing. Zero loads immediately. Collision stays active."`
	Source       string             `tip:"Source identifier for generated bounds. Leave empty for manually managed meshes."`
	HLODMesh     content_id.Mesh    `tip:"Far mesh shared by sibling sections. Keep empty to use the source drawing exclusively."`
	HLODDistance matrix.Float       `tip:"Switch the entire region to the proxy beyond this distance from every member."`
	HLODMembers  int                `tip:"Expected sibling count. Incomplete regions render the original sections."`
	HLODSource   string             `tip:"Generated detail mesh and weight page signature. Republish after changing a source."`
	HLODWeight1  content_id.Texture `tip:"Generated far mesh weight page 1."`
	HLODWeight2  content_id.Texture `tip:"Generated far mesh weight page 2."`
	HLODWeight3  content_id.Texture `tip:"Generated far mesh weight page 3."`
	HLODWeight4  content_id.Texture `tip:"Generated far mesh weight page 4."`
	HLODWeight5  content_id.Texture `tip:"Generated far mesh weight page 5."`
	HLODWeight6  content_id.Texture `tip:"Generated far mesh weight page 6."`
}

func init()                                           { engine.RegisterEntityData(SpatialMesh{}) }
func SpatialMeshKey() string                          { return pod.QualifiedNameForLayout(SpatialMesh{}) }
func (SpatialMesh) Init(*engine.Entity, *engine.Host) {}
func (s SpatialMesh) SpatialMeshBounds() (matrix.Vec3, matrix.Float, matrix.Float) {
	return s.Center, s.Radius, s.Distance
}

// The source signature rejects stale proxies if an artist has replaced
// a section mesh or one of its generated weight pages since publication.
func (s *SpatialMesh) SetHLOD(mesh string, distance matrix.Float, members int, weights []string) {
	s.HLODMesh, s.HLODDistance, s.HLODMembers = content_id.Mesh(mesh), distance, members
	slots := [...]*content_id.Texture{&s.HLODWeight1, &s.HLODWeight2, &s.HLODWeight3, &s.HLODWeight4, &s.HLODWeight5, &s.HLODWeight6}
	for i, slot := range slots {
		*slot = ""
		if i < len(weights) {
			*slot = content_id.Texture(weights[i])
		}
	}
}

func (s SpatialMesh) HLODPages() [6]string {
	return [6]string{string(s.HLODWeight1), string(s.HLODWeight2), string(s.HLODWeight3), string(s.HLODWeight4), string(s.HLODWeight5), string(s.HLODWeight6)}
}

func (s SpatialMesh) Validate() error {
	for _, n := range []matrix.Float{s.Radius, s.Distance, s.HLODDistance} {
		if n < 0 || matrix.IsInf(n, 0) || matrix.IsNaN(n) {
			return errors.New("spatial distances and radius must be finite and nonnegative")
		}
	}
	if s.HLODMesh == "" {
		if s.HLODDistance != 0 || s.HLODMembers != 0 || s.HLODSource != "" || s.HLODPages() != [6]string{} {
			return errors.New("set an HLOD mesh or clear its settings")
		}
		return nil
	}
	if s.HLODDistance == 0 || s.Distance > 0 && s.HLODDistance >= s.Distance || s.HLODMembers < 1 || s.HLODMembers > 100000 {
		return errors.New("choose a positive HLOD distance below the stream distance and a valid section count")
	}
	for i, page := range s.HLODPages() {
		if i > 0 && page != "" && s.HLODPages()[i-1] == "" {
			return errors.New("supply consecutive HLOD weight pages")
		}
	}
	return nil
}

func HLODSourceKey(mesh string, weights []string) string {
	return mesh + "|" + strings.Join(weights, "|")
}

func (s SpatialMesh) SpatialMeshLOD(mesh string, textures []string) (string, matrix.Float, int, []string) {
	if s.HLODMesh == "" || s.Validate() != nil {
		return "", 0, 0, nil
	}
	pages := s.HLODPages()
	n := 0
	for n < len(pages) && pages[n] != "" {
		n++
	}
	if n > len(textures) || s.HLODSource != "" && s.HLODSource != HLODSourceKey(mesh, textures[:n]) {
		return "", 0, 0, nil
	}
	return string(s.HLODMesh), s.HLODDistance, s.HLODMembers, pages[:n]
}
