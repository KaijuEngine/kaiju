/******************************************************************************/
/* morph.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package kaiju_mesh

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// MorphMeshKey identifies the private mesh of a Stage entity.
const MorphMeshKey = "kaiju.mesh.morph"

// CachedMesh preserves the rig and morph sources for later instancing.
func (k *KaijuMesh) CachedMesh(cache *rendering.MeshCache, key string) *rendering.Mesh {
	if len(k.Joints) > 0 || len(k.MorphTargets) > 0 {
		return cache.CharacterMesh(key, k.Verts, k.Indexes, k.Joints, k.AdditionalWeights, k.MorphTargets)
	}
	return cache.MeshWithGeometry(key, k.Verts, k.Indexes, k.VirtualizedGeometry)
}

// MorphedVertices returns an independent copy of the base vertices with glTF
// deltas applied before skinning. Pass nil for the authored defaults or one
// absolute weight per MorphTargets entry. Weights are not clamped or normalized.
// For customization, rebuild from the original mesh when a slider changes.
func (k *KaijuMesh) MorphedVertices(weights []matrix.Float) ([]rendering.Vertex, error) {
	return rendering.BlendMorphs(k.Verts, k.MorphTargets, weights)
}
