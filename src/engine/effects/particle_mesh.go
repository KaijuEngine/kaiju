package effects

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/vfx"
)

// BakeSurface copies an indexed static mesh into Emission.Triangles in the
// source's local coordinates, preserving winding, pivot and scale. Like a
// mesh particle, id can select a named submesh, a primitive, or the built-in
// gem (""). Only a project mesh needs a host. Bake again after editing the
// mesh to update the self-contained snapshot. This is an authoring operation.
func BakeSurface(host *engine.Host, id string) ([]matrix.Vec3, error) {
	verts, indices, err := sourceMesh(host, id)
	if err != nil {
		return nil, err
	}
	return BakeSurfaceData(verts, indices)
}

// BakeSurfaceData accepts CPU-side mesh data, including geometry resolved by
// the headless authoring session. It never mutates or retains either slice.
func BakeSurfaceData(verts []rendering.Vertex, indices []uint32) ([]matrix.Vec3, error) {
	if len(indices) == 0 || len(indices)%3 != 0 || len(indices) > 3*vfx.MaxSurfaceTriangles {
		return nil, fmt.Errorf("vfx surface: expected 1..%d indexed triangles", vfx.MaxSurfaceTriangles)
	}
	points := make([]matrix.Vec3, len(indices))
	hasFace := false
	for i, index := range indices {
		if uint64(index) >= uint64(len(verts)) {
			return nil, fmt.Errorf("vfx surface: vertex index %d out of bounds", index)
		}
		points[i] = verts[index].Position
		if points[i].IsNaN() || points[i].IsInf(0) {
			return nil, fmt.Errorf("vfx surface: vertex %d is not finite", index)
		}
		if i%3 == 2 {
			a := points[i-2]
			n := points[i-1].Subtract(a).Cross(points[i].Subtract(a))
			if n.IsNaN() || n.IsInf(0) {
				return nil, fmt.Errorf("vfx surface: triangle %d area overflow", i/3)
			}
			hasFace = hasFace || n != (matrix.Vec3{})
		}
	}
	if !hasFace {
		return nil, fmt.Errorf("vfx surface: mesh has no nondegenerate triangles")
	}
	return points, nil
}

func sourceMesh(host *engine.Host, id string) ([]rendering.Vertex, []uint32, error) {
	if id == "" {
		verts, indices := shardMeshData()
		return verts, indices, nil
	}
	if verts, indices, ok := rendering.BuiltInMeshData(id); ok {
		return verts, indices, nil
	}
	if host == nil {
		return nil, nil, fmt.Errorf("vfx mesh %q requires a project host", id)
	}
	source, err := kaiju_mesh.ReadMesh(id, host)
	if err != nil {
		return nil, nil, err
	}
	return source.Verts, source.Indexes, nil
}

// Particle meshes share an immutable, centered copy across every layer and
// playback. Never rescale the scene mesh or reuse its virtual geometry cut.
func particleMesh(host *engine.Host, id string) (*rendering.Mesh, error) {
	cache := host.MeshCache()
	if id == "" {
		return shardMesh(cache), nil
	}
	key := particleMeshPrefix + kaiju_mesh.ParseMeshRef(id).String()
	if mesh, ok := cache.FindMesh(key); ok {
		return mesh, nil
	}
	verts, indices, err := sourceMesh(host, id)
	if err != nil {
		return nil, err
	}
	if err := prepareParticleMesh(verts, indices); err != nil {
		return nil, fmt.Errorf("vfx mesh %q: %w", id, err)
	}
	return cache.Mesh(key, verts, indices), nil
}

const particleMeshPrefix = "vfx-mesh:"

// RefreshParticleMeshes updates existing mesh particle drawings on reimport.
// Only decode a product if its default mesh or a named part is in use. The
// mesh cache replaces buffers on the render thread, retaining live pointers.
func RefreshParticleMeshes(host *engine.Host, id string, submeshes []string) error {
	cache := host.MeshCache()
	_, base := cache.FindMesh(particleMeshPrefix + id)
	loaded := base
	for _, key := range submeshes {
		if loaded {
			break
		}
		_, loaded = cache.FindMesh(particleMeshPrefix + kaiju_mesh.MeshRefString(id, key))
	}
	if !loaded {
		return nil
	}
	db := host.AssetDatabase()
	db.CacheRemove(id)
	data, err := db.Read(id)
	if err != nil {
		return err
	}
	set, err := kaiju_mesh.DeserializeSet(data)
	if err != nil {
		return err
	}
	for i, source := range set.Meshes {
		key := particleMeshPrefix + kaiju_mesh.MeshRefString(id, source.Key)
		_, named := cache.FindMesh(key)
		if !named && (i != 0 || !base) {
			continue
		}
		if err := prepareParticleMesh(source.Verts, source.Indexes); err != nil {
			return fmt.Errorf("vfx mesh %q: %w", key, err)
		}
		if i == 0 && base {
			cache.SetVirtualizedGeometry(particleMeshPrefix+id, source.Verts, source.Indexes, nil)
		}
		if named && source.Key != "" {
			cache.SetVirtualizedGeometry(key, source.Verts, source.Indexes, nil)
		}
	}
	return nil
}

// Fit the source to a unit-diameter sphere. Even after the vertex shader
// scales by (width,height,width) and tumbles the result, it remains within
// the existing sprite culler's half-diagonal bound.
func prepareParticleMesh(verts []rendering.Vertex, indices []uint32) error {
	if len(verts) < 3 || len(indices) == 0 || len(indices)%3 != 0 {
		return fmt.Errorf("expected indexed triangles")
	}
	lo, hi := verts[0].Position, verts[0].Position
	for i := range verts {
		v := &verts[i]
		if v.Position.IsNaN() || v.Position.IsInf(0) || v.Normal.IsNaN() || v.Normal.IsInf(0) || v.UV0.IsNaN() || v.UV0.IsInf(0) {
			return fmt.Errorf("vertex %d is not finite", i)
		}
		lo, hi = matrix.Vec3Min(lo, v.Position), matrix.Vec3Max(hi, v.Position)
	}
	center := lo.Scale(.5).Add(hi.Scale(.5))
	var radius2 matrix.Float
	for i := range verts {
		v := &verts[i]
		v.Position.SubtractAssign(center)
		radius2 = max(radius2, v.Position.LengthSquared())
	}
	if !(radius2 > 0) || matrix.IsInf(radius2, 0) {
		return fmt.Errorf("invalid bounding radius")
	}
	scale := .5 / matrix.Sqrt(radius2)
	for i := range verts {
		verts[i].Position.ScaleAssign(scale)
	}
	// Unlit exports can omit normals. Use the first nondegenerate adjacent
	// face for each missing normal without replacing authored smooth normals.
	hasFace := false
	for i := 0; i < len(indices); i += 3 {
		face := indices[i : i+3]
		for _, index := range face {
			if uint64(index) >= uint64(len(verts)) {
				return fmt.Errorf("vertex index %d out of bounds", index)
			}
		}
		a, b, c := &verts[face[0]], &verts[face[1]], &verts[face[2]]
		n := b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position))
		if n.LengthSquared() == 0 {
			continue
		}
		hasFace = true
		for _, index := range face {
			if verts[index].Normal.IsZero() {
				verts[index].Normal = n.Normal()
			}
		}
	}
	if !hasFace {
		return fmt.Errorf("mesh has no nondegenerate triangles")
	}
	return nil
}
