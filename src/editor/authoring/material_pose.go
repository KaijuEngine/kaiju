// Copyright (c) 2015-present Brent Farris. MIT License.

package authoring

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// StudioRig indexes an immutable mesh for random-access sampling. Animation
// channels refer to node IDs, while vertex influences refer to joint slots.
type StudioRig struct {
	blends      rendering.SkinBlends
	joints      []km.KaijuMeshJoint
	parent      []int
	order       []int
	clips       []StudioClip
	unsupported []string
	tracks      map[string]map[int]jointTracks
}

type StudioClip struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
}

type jointTracks [3]km.AnimationTrack

// StudioRig uses the same submesh resolution as Geometry, including the
// source fallback used by a read-only automation session.
func (d *Document) StudioRig(key string) (*StudioRig, error) {
	mesh, err := d.projectMesh(key)
	if err != nil {
		return nil, err
	}
	return NewStudioRig(&mesh)
}

func NewStudioRig(src *km.KaijuMesh) (*StudioRig, error) {
	if src == nil || len(src.Joints) == 0 {
		return nil, errors.New("mesh has no skeleton")
	}
	r := &StudioRig{
		joints: slices.Clone(src.Joints),
		parent: make([]int, len(src.Joints)),
		tracks: make(map[string]map[int]jointTracks),
	}
	ids := make(map[int]int, len(r.joints))
	for i, j := range r.joints {
		if _, dup := ids[int(j.Id)]; dup || j.Id < 0 {
			return nil, fmt.Errorf("invalid or duplicate joint ID %d", j.Id)
		}
		if !poseFinite(j.Position[:]) || !poseFinite(j.Scale[:]) || !poseFinite(j.Rotation[:]) || !poseFinite(j.Skin[:]) {
			return nil, fmt.Errorf("non-finite joint %d", j.Id)
		}
		ids[int(j.Id)] = i
	}
	// A parent outside the skin is a mesh-relative root, just as in Stage.
	children := make([][]int, len(r.joints))
	for i, j := range r.joints {
		if parent, ok := ids[int(j.Parent)]; ok {
			r.parent[i] = parent
			children[parent] = append(children[parent], i)
		} else {
			r.parent[i] = -1
			r.order = append(r.order, i)
		}
	}
	for i := 0; i < len(r.order); i++ {
		r.order = append(r.order, children[r.order[i]]...)
	}
	if len(r.order) != len(r.joints) {
		return nil, errors.New("cycle in mesh skeleton")
	}
	for _, set := range src.AdditionalWeights {
		if len(set) != len(src.Verts) {
			return nil, errors.New("invalid additional skin weight count")
		}
		for i, v := range set {
			if v.Weights != (matrix.Vec4{}) && !validInfluences(&rendering.Vertex{JointIds: v.IDs, JointWeights: v.Weights}, len(r.joints)) {
				return nil, fmt.Errorf("invalid additional skin weights at vertex %d", i)
			}
		}
	}
	for i := range src.Verts {
		if !validInfluences(&src.Verts[i], len(r.joints)) {
			if src.Verts[i].JointWeights == (matrix.Vec4{}) && slices.ContainsFunc(src.AdditionalWeights, func(s []rendering.InfluenceSet) bool { return s[i].Weights != (matrix.Vec4{}) }) {
				continue
			}
			return nil, fmt.Errorf("vertex %d has invalid skin weights or joint slots (%d joints)", i, len(r.joints))
		}
	}
	_, r.blends = rendering.BuildSkinBlends(src.Verts, src.AdditionalWeights, len(r.joints))
	names := km.ClipNames(src.Animations)
clips:
	for i, anim := range src.Animations {
		clip := StudioClip{Name: names[i]}
		tracks := make(map[int]jointTracks)
		for _, f := range anim.Frames {
			if !(f.Time >= 0) || matrix.IsInf(f.Time, 0) {
				return nil, fmt.Errorf("%q has invalid key duration", clip.Name)
			}
			for _, b := range f.Bones {
				slot, ok := ids[b.NodeIndex]
				if !ok || b.PathType == km.AnimPathWeights {
					continue
				}
				if b.PathType < km.AnimPathTranslation || b.PathType > km.AnimPathScale || !poseFinite(b.Data[:]) {
					return nil, fmt.Errorf("%q has invalid joint key", clip.Name)
				}
				// Older meshes discarded the derivatives. Never quietly play
				// a different curve when the original needs reimporting.
				if b.Interpolation == km.AnimInterpolateCubicSpline {
					if b.Tangents == nil {
						r.unsupported = append(r.unsupported, clip.Name)
						continue clips
					}
					if !poseFinite(b.Tangents.In[:]) || !poseFinite(b.Tangents.Out[:]) {
						return nil, fmt.Errorf("%q has invalid cubic tangents", clip.Name)
					}
					b.Tangents = new(*b.Tangents)
				}
				if b.Interpolation < km.AnimInterpolateInvalid || b.Interpolation > km.AnimInterpolateCubicSpline {
					return nil, fmt.Errorf("%q has unknown interpolation", clip.Name)
				}
				if b.PathType == km.AnimPathRotation {
					if n := matrix.Vec4Dot(b.Data, b.Data); !(n > 0) || matrix.IsInf(n, 0) {
						return nil, fmt.Errorf("%q has invalid joint rotation", clip.Name)
					}
					b.Data = matrix.Quaternion(b.Data).Normal()
				}
				ch := tracks[slot]
				track := &ch[b.PathType]
				track.NodeIndex, track.PathType = b.NodeIndex, b.PathType
				track.Keys = append(track.Keys, km.AnimationKey{Time: clip.Duration, Bone: &b})
				tracks[slot] = ch
			}
			clip.Duration += float64(f.Time)
		}
		if len(tracks) != 0 {
			r.clips = append(r.clips, clip)
			r.tracks[clip.Name] = tracks
		}
	}
	return r, nil
}

func (r *StudioRig) Clips() []StudioClip { return slices.Clone(r.clips) }

// UnsupportedClips lists cubic tracks whose tangents are absent from the mesh.
func (r *StudioRig) UnsupportedClips() []string { return slices.Clone(r.unsupported) }

// Sample returns a fresh mesh-local shader palette. An empty clip name
// selects the skeleton's rest pose. With root motion off, keep each root
// translation at its first key without suppressing its rotation or scale.
func (r *StudioRig) Sample(clip string, seconds float64, loop, rootMotion bool) ([]matrix.Mat4, error) {
	if !(seconds >= 0) || matrix.IsInf(seconds, 0) {
		return nil, errors.New("pose time must be finite and non-negative")
	}
	tracks := r.tracks[clip]
	if clip != "" && tracks == nil {
		if slices.Contains(r.unsupported, clip) {
			return nil, fmt.Errorf("clip %q lacks cubic tangents, reimport the original mesh", clip)
		}
		return nil, fmt.Errorf("mesh has no skeletal clip %q", clip)
	}
	if loop {
		for _, c := range r.clips {
			if c.Name == clip && c.Duration > 0 {
				seconds = math.Mod(seconds, c.Duration)
				break
			}
		}
	}
	pose := make([]matrix.Mat4, len(r.joints))
	for _, index := range r.order {
		j, parent := r.joints[index], r.parent[index]
		pos, rot, scale := j.Position, matrix.QuaternionFromEuler(j.Rotation), j.Scale
		for path, track := range tracks[index] {
			if len(track.Keys) == 0 {
				continue
			}
			v := track.Sample(seconds)
			switch path {
			case km.AnimPathTranslation:
				if !rootMotion && parent < 0 {
					v = track.Keys[0].Bone.Data
				}
				pos = matrix.Vec3FromSlice(v[:])
			case km.AnimPathRotation:
				rot = matrix.Quaternion(v)
			case km.AnimPathScale:
				scale = matrix.Vec3FromSlice(v[:])
			}
		}
		world := matrix.Mat4Identity()
		world.Scale(scale)
		world.MultiplyAssign(rot.ToMat4())
		world.Translate(pos)
		if parent >= 0 {
			world.MultiplyAssign(pose[parent])
		}
		pose[index] = world
	}
	for i := range pose {
		pose[i] = matrix.Mat4Multiply(r.joints[i].Skin, pose[i])
		if !poseFinite(pose[i][:]) {
			return nil, fmt.Errorf("invalid pose at joint %d", i)
		}
	}
	return r.blends.AppendTo(pose), nil
}

// Stage snapshots a live skeleton on the editor thread without changing its
// playback. Remove the scene transform so another preview model can be used.
func (r *StudioRig) Stage(skin *rendering.SkinnedShaderDataHeader, model matrix.Mat4) ([]matrix.Mat4, error) {
	if skin == nil || !skin.HasBones() {
		return nil, errors.New("selected mesh has no active Stage skeleton")
	}
	model.Inverse()
	if !poseFinite(model[:]) {
		return nil, errors.New("Stage mesh transform is singular")
	}
	pose := make([]matrix.Mat4, len(r.joints))
	for i := range pose {
		id := r.joints[i].Id
		b := skin.FindBone(id)
		if b == nil {
			return nil, fmt.Errorf("missing Stage bone %d", id)
		}
		pose[i] = matrix.Mat4Multiply(b.Skin, b.Transform.WorldMatrix())
		pose[i].MultiplyAssign(model)
		if !poseFinite(pose[i][:]) {
			return nil, fmt.Errorf("invalid Stage bone %d", id)
		}
	}
	return r.blends.AppendTo(pose), nil
}

// StudioBindPose projects the same immutable snapshot onto each preview
// instance, including offset side-by-side comparisons. The skinned shader
// receives world matrices and does not apply the model a second time.
func StudioBindPose(skin *rendering.SkinnedShaderDataHeader, palette []matrix.Mat4, model matrix.Mat4) error {
	if len(palette) == 0 || skin == nil {
		return errors.New("invalid pose size")
	}
	world := make([]matrix.Mat4, len(palette))
	for i, joint := range palette {
		world[i] = matrix.Mat4Multiply(joint, model)
		if !poseFinite(world[i][:]) {
			return fmt.Errorf("invalid preview joint %d", i)
		}
	}
	if !skin.SetSkinPalette(world) {
		return errors.New("preview needs a skinned instance without a live skeleton")
	}
	return nil
}

func poseFinite(values []matrix.Float) bool {
	for _, v := range values {
		if matrix.IsNaN(v) || matrix.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func validInfluences(v *rendering.Vertex, n int) bool {
	var total matrix.Float
	for i, slot := range v.JointIds {
		if slot < 0 || int(slot) >= n || !(v.JointWeights[i] >= 0 && v.JointWeights[i] <= 1) {
			return false
		}
		total += v.JointWeights[i]
	}
	return total > 0
}

// StudioSkin evaluates the pose for CPU hit testing without changing the
// asset or its UVs. Use the inverse-transpose of the blended linear transform
// for normals, matching the generated skinned vertex shader.
func StudioSkin(dst, src []rendering.Vertex, palette []matrix.Mat4) ([]rendering.Vertex, error) {
	if len(palette) == 0 {
		return nil, errors.New("invalid pose size")
	}
	for i := range palette {
		if !poseFinite(palette[i][:]) {
			return nil, fmt.Errorf("invalid preview joint %d", i)
		}
	}
	if cap(dst) < len(src) {
		dst = make([]rendering.Vertex, len(src))
	} else {
		dst = dst[:len(src)]
	}
	for i, v := range src {
		if !validInfluences(&v, len(palette)) {
			return nil, fmt.Errorf("invalid joint influences at vertex %d", i)
		}
		var skin matrix.Mat4
		for j, w := range v.JointWeights {
			if w == 0 {
				continue
			}
			for k, x := range palette[v.JointIds[j]] {
				skin[k] += w * x
			}
		}
		v.Position = skin.TransformPoint(v.Position)
		if !poseFinite(v.Position[:]) {
			return nil, fmt.Errorf("non-finite posed vertex %d", i)
		}
		m := skin.Mat3()
		// The rows are the transformed basis vectors. Normalizing the
		// cofactor product cancels the inverse determinant's magnitude.
		x, y, z := m.RowVector(0), m.RowVector(1), m.RowVector(2)
		yz := y.Cross(z)
		v.Normal = yz.Scale(v.Normal[0]).Add(z.Cross(x).Scale(v.Normal[1])).Add(x.Cross(y).Scale(v.Normal[2]))
		if x.Dot(yz) < 0 {
			v.Normal.NegativeAssign()
			v.Tangent[3] = -v.Tangent[3]
		}
		if v.Normal.LengthSquared() > 0 {
			v.Normal.Normalize()
		}
		tangent := m.Transpose().MultiplyVec3(matrix.Vec3FromSlice(v.Tangent[:]))
		tangent = tangent.Subtract(v.Normal.Scale(tangent.Dot(v.Normal)))
		if tangent.LengthSquared() > 0 {
			tangent.Normalize()
		}
		copy(v.Tangent[:], tangent[:])
		if !poseFinite(v.Normal[:]) || !poseFinite(v.Tangent[:]) {
			return nil, fmt.Errorf("non-finite tangent frame at vertex %d", i)
		}
		dst[i] = v
	}
	return dst, nil
}
