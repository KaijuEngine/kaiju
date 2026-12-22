package meshgi

import (
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Mesh is immutable after placement. Empty indices denote triangle soup.
// Colors, if present, include the material base color. Albedo is their
// mean or the uniform diffuse color for a mesh without vertex colors.
type Mesh struct {
	Name                       string
	Positions, Normals, Colors []matrix.Vec3
	Indices                    []uint32
	Albedo                     matrix.Vec3
}

type Instance struct {
	Mesh      *Mesh
	Transform matrix.Mat4
}

// Scene shares one BLAS per distinct mesh pointer. Triangles includes
// every placement. Bytes counts retained geometry and acceleration arrays
// once per unique mesh, plus the instance array and TLAS.
type Scene struct {
	Instances                []Instance
	Min, Max                 matrix.Vec3
	Triangles, Bytes         int
	tree                     *tinybvh.BVH
	revision                 uint64
	changed                  int
	changedMin, changedMax   matrix.Vec3
	previousMin, previousMax matrix.Vec3
}

// Hit identifies one side of a triangle. Normal faces the ray origin.
// Side is +1 on the front and -1 on the back of the world-space winding.
type Hit struct {
	Position, Normal, Albedo matrix.Vec3
	Instance, Triangle, Side int
	T, U, V                  matrix.Float
}

// NewScene snapshots the placements and borrows the immutable mesh data.
func NewScene(instances []Instance) (*Scene, error) {
	if len(instances) == 0 {
		return nil, fmt.Errorf("meshgi: empty scene")
	}
	s := &Scene{Instances: make([]Instance, len(instances)), changed: -1}
	copy(s.Instances, instances)
	s.Bytes = len(instances) * int(unsafe.Sizeof(Instance{}))
	trees := make(map[*Mesh]*tinybvh.BVH)
	placements := make([]tinybvh.Instance, len(instances))
	opts := tinybvh.Options{Layout: tinybvh.Wide8}
	for i, v := range instances {
		m := v.Mesh
		if m == nil || len(m.Positions) == 0 {
			return nil, fmt.Errorf("meshgi: empty mesh on instance %d", i)
		}
		tree := trees[m]
		if tree == nil {
			if (len(m.Normals) > 0 && len(m.Normals) != len(m.Positions)) || (len(m.Colors) > 0 && len(m.Colors) != len(m.Positions)) {
				return nil, fmt.Errorf("meshgi: attribute count mismatch on instance %d", i)
			}
			var err error
			tree, err = tinybvh.New(m.Positions, m.Indices, opts)
			if err != nil {
				return nil, fmt.Errorf("meshgi: instance %d: %w", i, err)
			}
			trees[m] = tree
			s.Bytes += tree.StorageBytes() + (cap(m.Positions)+cap(m.Normals)+cap(m.Colors))*int(unsafe.Sizeof(matrix.Vec3{})) + cap(m.Indices)*4
		}
		placements[i] = tinybvh.Instance{BLAS: tree, Transform: v.Transform}
		s.Triangles += tree.PrimitiveCount()
	}
	tree, err := tinybvh.NewTLAS(placements, opts)
	if err != nil {
		return nil, fmt.Errorf("meshgi: placements: %w", err)
	}
	s.tree = tree
	s.Bytes += tree.StorageBytes()
	box, _ := tree.Bounds()
	s.Min, s.Max = box.Min, box.Max
	return s, nil
}

// SetTransform moves one placement and refits its TLAS ancestors, retaining
// each BLAS. The first move builds a reverse index on multi-node trees.
// Call only between updates, with no concurrent scene readers.
// Consumers can inspect the latest change if they observed revision-1.
func (s *Scene) SetTransform(index int, m matrix.Mat4) error {
	if index < 0 || index >= len(s.Instances) {
		return fmt.Errorf("meshgi: invalid instance %d", index)
	}
	if s.Instances[index].Transform == m {
		return nil
	}
	v := s.tree.InstanceAt(uint32(index))
	// Keep both endpoint bounds for the differential cache. A teleport
	// need not invalidate the empty space between the two placements.
	local, _ := v.BLAS.Bounds()
	var lo, hi vec
	for i := range 8 {
		p := local.Min
		for k := range 3 {
			if i&(1<<k) != 0 {
				p[k] = local.Max[k]
			}
		}
		q := v.Transform.TransformPoint(p)
		if i == 0 {
			lo, hi = q, q
		} else {
			lo, hi = matrix.Vec3Min(lo, q), matrix.Vec3Max(hi, q)
		}
	}
	v.Transform = m
	before := s.tree.StorageBytes()
	moved, err := s.tree.UpdateInstance(uint32(index), v)
	if err != nil {
		return fmt.Errorf("meshgi: moving instance %d: %w", index, err)
	}
	s.Bytes += s.tree.StorageBytes() - before
	s.Instances[index].Transform = m
	box, _ := s.tree.Bounds()
	s.Min, s.Max = box.Min, box.Max
	s.previousMin, s.previousMax = lo, hi
	s.changedMin, s.changedMax = moved.Min, moved.Max
	s.changed = index
	s.revision++
	return nil
}

func (m *Mesh) vertices(triangle int) (int, int, int) {
	i := triangle * 3
	if len(m.Indices) > 0 {
		return int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
	}
	return i, i + 1, i + 2
}

// Triangle returns the original vertices in world space, without flipping
// their order to match the incident ray.
func (s *Scene) Triangle(instance, triangle int) (a, b, c matrix.Vec3) {
	v := &s.Instances[instance]
	i, j, k := v.Mesh.vertices(triangle)
	p := v.Mesh.Positions
	return v.Transform.TransformPoint(p[i]), v.Transform.TransformPoint(p[j]), v.Transform.TransformPoint(p[k])
}

// Trace and Occluded use a half-open parameter interval [0,limit).
// For a segment, use end-start as direction and 1 as limit.
func (s *Scene) Trace(origin, direction matrix.Vec3, limit matrix.Float) (Hit, bool) {
	h, ok := s.tree.Intersect(tinybvh.Ray{Origin: origin, Direction: direction, Limit: limit})
	if !ok {
		return Hit{}, false
	}
	i, j := int(h.Instance), int(h.Prim)
	v := &s.Instances[i]
	m := v.Mesh
	a, b, c := m.vertices(j)
	p := m.Positions
	// Transform edge vectors, keeping small edges intact even at far
	// translations. Their cross includes nonuniform and mirrored scale.
	e1 := matrix.Mat4MultiplyVec4(v.Transform, p[b].Subtract(p[a]).AsVec4WithW(0)).AsVec3()
	e2 := matrix.Mat4MultiplyVec4(v.Transform, p[c].Subtract(p[a]).AsVec4WithW(0)).AsVec3()
	n := e1.Cross(e2).Normal()
	side := 1
	if n.Dot(direction) > 0 {
		n = n.Scale(-1)
		side = -1
	}
	albedo := m.Albedo
	if len(m.Colors) > 0 {
		x := m.Colors[a]
		albedo = x.Add(m.Colors[b].Subtract(x).Scale(h.U)).Add(m.Colors[c].Subtract(x).Scale(h.V))
	}
	return Hit{Position: origin.Add(direction.Scale(h.T)), Normal: n, Albedo: albedo,
		Instance: i, Triangle: j, Side: side, T: h.T, U: h.U, V: h.V}, true
}

func (s *Scene) Occluded(origin, direction matrix.Vec3, limit matrix.Float) bool {
	return s.tree.IsOccluded(tinybvh.Ray{Origin: origin, Direction: direction, Limit: limit})
}
