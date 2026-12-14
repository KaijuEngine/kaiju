package effects

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// An octagon tangent to the unit circle removes 17.16% of the shaded
// area without clipping the mask. Reuse the quad's local UV convention.
func roundMesh(cache *rendering.MeshCache) *rendering.Mesh {
	const key = "vfx-octagon"
	if mesh, ok := cache.FindMesh(key); ok {
		return mesh
	}
	verts, indices := roundMeshData()
	return cache.Mesh(key, verts, indices)
}

func roundMeshData() ([]rendering.Vertex, []uint32) {
	const a = 0.20710678118654752 // tan(pi/8) / 2
	rim := [8]matrix.Vec2{{-a, -.5}, {a, -.5}, {.5, -a}, {.5, a}, {a, .5}, {-a, .5}, {-.5, a}, {-.5, -a}}
	verts := make([]rendering.Vertex, len(rim))
	for i, p := range rim {
		verts[i] = rendering.Vertex{Position: matrix.Vec3{p[0], p[1], 0}, UV0: matrix.Vec2{p[0] + .5, .5 - p[1]}, Normal: matrix.Vec3{0, 0, 1}, Color: matrix.ColorWhite()}
	}
	return verts, []uint32{0, 1, 2, 2, 3, 4, 4, 5, 6, 6, 7, 0, 0, 2, 4, 0, 4, 6}
}

// Six asymmetric facets meet at each tip. Duplicate the rim vertices so
// every face has a hard normal and independent edge coordinates.
func shardMesh(cache *rendering.MeshCache) *rendering.Mesh {
	const key = "vfx-shard"
	if mesh, ok := cache.FindMesh(key); ok {
		return mesh
	}
	verts, ids := shardMeshData()
	return cache.Mesh(key, verts, ids)
}

func shardMeshData() ([]rendering.Vertex, []uint32) {
	rim := [6]matrix.Vec3{{.4, .12, 0}, {.16, .06, .32}, {-.19, .17, .31}, {-.4, .03, 0}, {-.22, .13, -.31}, {.22, .04, -.32}}
	var verts []rendering.Vertex
	var ids []uint32
	for i, a := range rim {
		b := rim[(i+1)%len(rim)]
		for side, tip := range [2]matrix.Vec3{{0, .5, 0}, {0, -.5, 0}} {
			v := [3]matrix.Vec3{b, a, tip}
			if side == 1 {
				v[0], v[1] = v[1], v[0]
			}
			n := v[1].Subtract(v[0]).Cross(v[2].Subtract(v[0])).Normal()
			for j, uv := range [3]matrix.Vec2{{0, 0}, {1, 0}, {0, 1}} {
				ids = append(ids, uint32(len(verts)))
				verts = append(verts, rendering.Vertex{Position: v[j], Normal: n, UV0: uv})
			}
		}
	}
	return verts, ids
}
