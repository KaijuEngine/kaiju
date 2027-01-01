/******************************************************************************/
/* load_result.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package load_result

import (
	"log/slog"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type AnimationPathType = int
type AnimationInterpolation = int

const (
	AnimPathInvalid AnimationPathType = iota - 1
	AnimPathTranslation
	AnimPathRotation
	AnimPathScale
	AnimPathWeights
)

const (
	AnimInterpolateInvalid AnimationInterpolation = iota - 1
	AnimInterpolateLinear
	AnimInterpolateStep
	AnimInterpolateCubicSpline
)

type MorphTarget = rendering.MorphTarget

type Skin struct {
	Name   string
	Joints []Joint
}

type InfluenceSet = rendering.InfluenceSet

type Mesh struct {
	Topology          string // Empty for triangles, "Lines" or "Points" for other lists.
	HasUV1            bool
	Skin              *Skin
	AdditionalWeights [][]InfluenceSet
	Node              *Node
	Name              string
	MeshName          string
	// SourceMeshName preserves a format's original name (even if empty)
	// separately from the path-qualified runtime mesh identifier.
	SourceMeshName      *string
	Verts               []rendering.Vertex
	MorphTargets        []MorphTarget
	Indexes             []uint32
	Textures            map[string]string
	MaterialAlphaMode   string
	MaterialAlphaCutoff matrix.Float
	MaterialDoubleSided bool
}

// AnimTangents are component derivatives per second, in the same order as
// AnimBone.Data. Quaternion derivatives are WXYZ and must not be normalized.
type AnimTangents struct {
	In, Out matrix.Vec4
}

// MorphKey contains all targets for one node at one time. Cubic derivatives
// are in weight units per second and use the same target order.
type MorphKey struct {
	Values, In, Out []matrix.Float
}

type AnimBone struct {
	Weights       *MorphKey
	NodeIndex     int
	PathType      AnimationPathType
	Interpolation AnimationInterpolation
	// Could be Vec3 or Quaternion, doing this because Go doesn't have a union
	Data     [4]matrix.Float
	Tangents *AnimTangents
}

type AnimKeyFrame struct {
	Bones []AnimBone
	Time  float32
}

type Animation struct {
	Name   string
	Frames []AnimKeyFrame
}

// MeshInstance is relative to the source node, just like a child transform.
// It applies only to that node's mesh primitives, not its children or light.
type MeshInstance struct {
	Position matrix.Vec3
	Rotation matrix.Quaternion
	Scale    matrix.Vec3
}

// InstanceAttribute stores application-specific attributes such as _ID.
// Data contains consecutive glTF elements without inter-element stride.
type InstanceAttribute struct {
	Type          string
	ComponentType int
	Normalized    bool
	Data          []byte
}

type MeshInstances struct {
	Transforms []MeshInstance
	Attributes map[string]InstanceAttribute
}

type Node struct {
	Instances  *MeshInstances
	Camera     *Camera
	Light      *PunctualLight
	InScene    bool // glTF nodes retain document indices for skins and animation
	Id         int32
	Name       string
	Parent     int
	Position   matrix.Vec3
	Rotation   matrix.Quaternion
	Scale      matrix.Vec3
	Attributes map[string]any
	IsAnimated bool
}

type Joint struct {
	Helper bool // transform-only ancestor, outside the skin palette
	Id     int32
	Skin   matrix.Mat4
}

type Result struct {
	SceneNames   []string
	SceneRoots   []int32
	Skins        []Skin
	Nodes        []Node
	Meshes       []Mesh
	Animations   []Animation
	Joints       []Joint
	TextureBytes map[string][]byte
}

func (r *Result) IsTreeAnimated(nodeIdx int) bool {
	isAnimated := r.Nodes[nodeIdx].IsAnimated
	p := r.Nodes[nodeIdx].Parent
	for !isAnimated && p >= 0 {
		isAnimated = r.Nodes[p].IsAnimated
		p = r.Nodes[p].Parent
	}
	return isAnimated
}

func (r *Result) IsValid() bool {
	if len(r.Meshes) > 0 {
		return true
	}
	for _, n := range r.Nodes {
		if n.InScene && (n.Camera != nil || n.Light != nil) {
			return true
		}
	}
	return false
}

func (r *Result) Add(name, meshName string, verts []rendering.Vertex, indexes []uint32, textures map[string]string, node *Node) {
	if node != nil {
		// TODO:  This breaks Sudoku, but seems like something that should be done...
		//mat := node.Transform.CalcWorldMatrix()
		//if !mat.IsIdentity() {
		//	for i := range verts {
		//		verts[i].Position = mat.TransformPoint(verts[i].Position)
		//	}
		//}
	}
	r.Meshes = append(r.Meshes, Mesh{
		Name:     name,
		MeshName: meshName,
		Verts:    verts,
		Indexes:  indexes,
		Textures: textures,
		Node:     node,
	})
}

func (r *Result) NodeByName(name string) *Node {
	for i := range r.Nodes {
		if r.Nodes[i].Name == name {
			return &r.Nodes[i]
		}
	}
	return nil
}

func (r *Result) Extract(names ...string) Result {
	if len(r.Animations) > 0 || len(r.Joints) > 0 {
		slog.Error("extracting animation entries from a mesh load result isn't yet supported")
	}
	res := Result{}
	for i := range names {
		for j := range r.Nodes {
			if r.Nodes[j].Name == names[i] {
				res.Nodes = append(res.Nodes, r.Nodes[j])
				for k := range r.Meshes {
					m := &r.Meshes[k]
					if m.Node == &r.Nodes[j] {
						res.Add(names[i], m.Name, m.Verts, m.Indexes, m.Textures, &res.Nodes[len(res.Nodes)-1])
						added := &res.Meshes[len(res.Meshes)-1]
						added.Topology = m.Topology
						added.MorphTargets = m.MorphTargets
						added.HasUV1 = m.HasUV1
						added.Skin, added.AdditionalWeights = m.Skin, m.AdditionalWeights
						added.MaterialAlphaMode = m.MaterialAlphaMode
						added.MaterialAlphaCutoff = m.MaterialAlphaCutoff
						added.MaterialDoubleSided = m.MaterialDoubleSided
					}
				}
			}
		}
	}
	return res
}

func (mesh *Mesh) ScaledRadius(scale matrix.Vec3) matrix.Float {
	rad := matrix.Float(0)
	// TODO:  Take scale into consideration
	for i := range mesh.Verts {
		pt := mesh.Verts[i].Position.Multiply(scale)
		rad = max(rad, pt.Length())
	}
	return rad
}
