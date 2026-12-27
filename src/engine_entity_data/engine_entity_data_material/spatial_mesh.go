package engine_entity_data_material

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

// SpatialMesh opts a Stage mesh into distance-based drawing residency.
// Stage loading reads the bounds before allocating any rendering resources.
type SpatialMesh struct {
	Center   matrix.Vec3  `tip:"Local-space center of the mesh bounds."`
	Radius   matrix.Float `tip:"Local bounding sphere radius."`
	Distance matrix.Float `tip:"Camera distance from the bounds at which to load the drawing. Zero loads immediately. Collision stays active."`
	Source   string       `tip:"Source identifier for generated bounds. Leave empty for manually managed meshes."`
}

func init()                                           { engine.RegisterEntityData(SpatialMesh{}) }
func SpatialMeshKey() string                          { return pod.QualifiedNameForLayout(SpatialMesh{}) }
func (SpatialMesh) Init(*engine.Entity, *engine.Host) {}
func (s SpatialMesh) SpatialMeshBounds() (matrix.Vec3, matrix.Float, matrix.Float) {
	return s.Center, s.Radius, s.Distance
}
