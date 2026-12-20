//go:build F64

package rendering

import (
	"slices"

	"kaijuengine.com/matrix"
)

// Match the eight FP32 vertex attributes consumed by vk_config.go. Keep
// integer joint IDs and already packed color channels bit-for-bit intact.
type gpuVertex struct {
	Position     [3]float32
	Normal       [3]float32
	Tangent      [4]float32
	UV0          [2]float32
	Color        matrix.Color
	JointIds     matrix.Vec4i
	JointWeights [4]float32
	MorphTarget  [3]float32
}

func copyGPUVertices(dst []gpuVertex, v []Vertex) {
	for i := range v {
		a, b := &v[i], &dst[i]
		b.Color, b.JointIds = a.Color, a.JointIds
		for j := range 3 {
			b.Position[j] = float32(a.Position[j])
			b.Normal[j] = float32(a.Normal[j])
			b.MorphTarget[j] = float32(a.MorphTarget[j])
		}
		for j := range 4 {
			b.Tangent[j] = float32(a.Tangent[j])
			b.JointWeights[j] = float32(a.JointWeights[j])
		}
		for j := range 2 {
			b.UV0[j] = float32(a.UV0[j])
		}
	}
}

func cpuVertices(v []gpuVertex) []Vertex {
	dst := make([]Vertex, len(v))
	for i := range v {
		a, b := &v[i], &dst[i]
		b.Color, b.JointIds = a.Color, a.JointIds
		b.Position = matrix.Vec3FromArray(a.Position)
		b.Normal = matrix.Vec3FromArray(a.Normal)
		b.MorphTarget = matrix.Vec3FromArray(a.MorphTarget)
		b.Tangent = matrix.Vec4FromArray(a.Tangent)
		b.JointWeights = matrix.Vec4FromArray(a.JointWeights)
		b.UV0 = matrix.Vec2FromArray(a.UV0)
	}
	return dst
}

func (q *deformUploadQueue) packVertices(v []Vertex) []gpuVertex {
	q.packed = slices.Grow(q.packed[:0], len(v))[:len(v)]
	copyGPUVertices(q.packed, v)
	return q.packed
}
