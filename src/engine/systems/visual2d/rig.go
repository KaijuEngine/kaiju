package visual2d

import "kaijuengine.com/matrix"

// Rig is optional. Names are display labels, all links use stable IDs.
// Coordinates are pixels (right, down). Angles are clockwise degrees.
type Rig struct {
	Meshes      []RigMesh       `json:"meshes,omitempty"`
	Bones       []RigBone       `json:"bones,omitempty"`
	Attachments []RigAttachment `json:"attachments,omitempty"`
	IK          []RigIK         `json:"ik,omitempty"`
	Clips       []RigClip       `json:"clips,omitempty"`
	Poses       []RigPose       `json:"poses,omitempty"`
	Parameters  []RigParameter  `json:"parameters,omitempty"`
}

// Bind vertices are relative to the trimmed image's top left. Origin places
// this image in the skeleton's bind canvas. An empty weight row is rigid.
type RigMesh struct {
	ID        string         `json:"id"`
	Layer     string         `json:"layer,omitempty"`
	Region    string         `json:"region,omitempty"`
	Origin    matrix.Vec2    `json:"origin,omitempty"`
	Vertices  []matrix.Vec2  `json:"vertices"`
	Triangles []uint32       `json:"triangles"`
	Weights   [][]BoneWeight `json:"weights,omitempty"`
}

type BoneWeight struct {
	Bone   string       `json:"bone"`
	Weight matrix.Float `json:"weight"`
}

// Pivot and End are absolute bind points. Limits clamp local rotation.
type RigBone struct {
	ID     string           `json:"id"`
	Name   string           `json:"name,omitempty"`
	Parent string           `json:"parent,omitempty"`
	Pivot  matrix.Vec2      `json:"pivot"`
	End    matrix.Vec2      `json:"end"`
	Limits *[2]matrix.Float `json:"limits,omitempty"`
}
type RigAttachment struct {
	ID       string      `json:"id"`
	Name     string      `json:"name,omitempty"`
	Bone     string      `json:"bone"`
	Position matrix.Vec2 `json:"position"`
}

// Aim the end of Bone at Target. When TargetBone is specified its animated
// pivot is added to Target. Chain is 1 (aim) or 2 (reach with parent).
type RigIK struct {
	Bone         string       `json:"bone"`
	TargetBone   string       `json:"targetBone,omitempty"`
	Target       matrix.Vec2  `json:"target"`
	Chain        int          `json:"chain"`
	Weight       matrix.Float `json:"weight"`
	BendNegative bool         `json:"bendNegative,omitempty"`
}

// Bone offsets are in the parent's bind axes. Vertex offsets apply before
// skinning, in mesh-local pixels. Key times and durations are in seconds.
type RigClip struct {
	ID       string        `json:"id"`
	Name     string        `json:"name,omitempty"`
	Duration float64       `json:"duration"`
	Loop     bool          `json:"loop,omitempty"`
	Bones    []BoneTrack   `json:"bones,omitempty"`
	Vertices []VertexTrack `json:"vertices,omitempty"`
}
type BoneTrack struct {
	Bone string    `json:"bone"`
	Keys []BoneKey `json:"keys"`
}
type BoneKey struct {
	Time     float64      `json:"time"`
	Rotation matrix.Float `json:"rotation,omitempty"`
	Offset   matrix.Vec2  `json:"offset,omitempty"`
}
type VertexTrack struct {
	Mesh   string      `json:"mesh"`
	Vertex int         `json:"vertex"`
	Keys   []VertexKey `json:"keys"`
}
type VertexKey struct {
	Time   float64     `json:"time"`
	Offset matrix.Vec2 `json:"offset"`
}

type RigPose struct {
	ID       string        `json:"id"`
	Name     string        `json:"name,omitempty"`
	Bones    []BoneDelta   `json:"bones,omitempty"`
	Vertices []VertexDelta `json:"vertices,omitempty"`
}
type BoneDelta struct {
	Bone     string       `json:"bone"`
	Rotation matrix.Float `json:"rotation,omitempty"`
	Offset   matrix.Vec2  `json:"offset,omitempty"`
}
type VertexDelta struct {
	Mesh   string      `json:"mesh"`
	Vertex int         `json:"vertex"`
	Offset matrix.Vec2 `json:"offset"`
}

// A signed scalar drives the bone and vertex channels of a reusable pose.
type RigParameter struct {
	ID      string       `json:"id"`
	Pose    string       `json:"pose"`
	Default matrix.Float `json:"default,omitempty"`
}

type RigOptions struct {
	Clip         string                  `json:"clip,omitempty"`
	Time         float64                 `json:"time,omitempty"`
	BlendClip    string                  `json:"blendClip,omitempty"`
	Blend        matrix.Float            `json:"blend,omitempty"`
	AdditiveClip string                  `json:"additiveClip,omitempty"`
	Additive     matrix.Float            `json:"additive,omitempty"`
	Pose         string                  `json:"pose,omitempty"`
	Parameters   map[string]matrix.Float `json:"parameters,omitempty"`
}

type RigSample struct {
	Meshes      map[string][]matrix.Vec2 `json:"meshes"`
	Bones       map[string]BoneSample    `json:"bones"`
	Attachments map[string]matrix.Vec2   `json:"attachments"`
}
type BoneSample struct {
	Pivot    matrix.Vec2  `json:"pivot"`
	End      matrix.Vec2  `json:"end"`
	Rotation matrix.Float `json:"rotation"`
}

func (r *Rig) MeshFor(layer, region string) (*RigMesh, bool) {
	if r == nil {
		return nil, false
	}
	var fallback *RigMesh
	for i := range r.Meshes {
		m := &r.Meshes[i]
		if layer != "" && m.Layer == layer {
			return m, true
		}
		if region != "" && m.Region == region {
			fallback = m
		}
	}
	return fallback, fallback != nil
}

func (r *Rig) Clip(id string) (RigClip, bool) {
	if r != nil {
		for _, c := range r.Clips {
			if c.ID == id {
				return c, true
			}
		}
	}
	return RigClip{}, false
}
