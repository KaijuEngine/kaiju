/******************************************************************************/
/* kaiju_mesh_animation.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package kaiju_mesh

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/load_result"
)

type KaijuMeshJoint = rendering.SkinJoint

type KaijuMeshAnimation struct {
	Name   string
	Frames []AnimKeyFrame
}

// ClipNames gives unnamed and duplicate clips distinct inspector labels
// without changing the names written back to the asset.
func ClipNames(clips []KaijuMeshAnimation) []string {
	names := make([]string, len(clips))
	used := make(map[string]bool, len(clips))
	for i, a := range clips {
		label := a.Name
		if label == "" {
			label = fmt.Sprintf("Clip %d", i+1)
		}
		name := label
		for n := 2; used[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s (%d)", label, n)
		}
		used[strings.ToLower(name)] = true
		names[i] = name
	}
	return names
}

type AnimKeyFrame struct {
	Bones []AnimBone
	Time  float32
}

type AnimTangents = load_result.AnimTangents

type MorphKey = load_result.MorphKey

type AnimBone struct {
	Weights       *MorphKey
	NodeIndex     int
	PathType      AnimationPathType
	Interpolation AnimationInterpolation
	// Could be Vec3 or Quaternion, doing this because Go doesn't have a union
	Data     [4]matrix.Float
	Tangents *AnimTangents
}

// AnimationTrack is a view of one channel in a clip. Different channels can
// have entirely different key times. Keys point into the source mesh.
type AnimationTrack struct {
	NodeIndex int
	PathType  AnimationPathType
	Keys      []AnimationKey
}

type AnimationKey struct {
	Time float64
	Bone *AnimBone
}

func (a *KaijuMeshAnimation) Tracks() []AnimationTrack {
	var tracks []AnimationTrack
	indices := make(map[[2]int]int)
	var seconds float64
	for i := range a.Frames {
		frame := &a.Frames[i]
		for j := range frame.Bones {
			bone := &frame.Bones[j]
			id := [2]int{bone.NodeIndex, bone.PathType}
			index, ok := indices[id]
			if !ok {
				index = len(tracks)
				indices[id] = index
				tracks = append(tracks, AnimationTrack{NodeIndex: bone.NodeIndex, PathType: bone.PathType})
			}
			track := &tracks[index]
			track.Keys = append(track.Keys, AnimationKey{Time: seconds, Bone: bone})
		}
		seconds += float64(frame.Time)
	}
	return tracks
}

// Sample clamps to the channel endpoints. Looping is applied to the whole
// clip by the caller, so a short channel holds its final key.
func (track AnimationTrack) Sample(seconds float64) matrix.Vec4 {
	keys := track.Keys
	if len(keys) == 0 {
		return matrix.Vec4{}
	}
	i := sort.Search(len(keys), func(i int) bool { return keys[i].Time > seconds })
	if i == 0 {
		return keys[0].Bone.Data
	}
	a := &keys[i-1]
	if i == len(keys) {
		return a.Bone.Data
	}
	b := &keys[i]
	return InterpolateBone(a.Bone, b.Bone, seconds-a.Time, b.Time-a.Time)
}

// SampleWeights samples a node's entire morph vector, including clips
// with more than four targets. Reuse dst between calls.
func (track AnimationTrack) SampleWeights(dst []matrix.Float, seconds float64) []matrix.Float {
	keys := track.Keys
	if track.PathType != AnimPathWeights || len(keys) == 0 {
		return nil
	}
	i := sort.Search(len(keys), func(i int) bool { return keys[i].Time > seconds })
	a := keys[max(i-1, 0)]
	if a.Bone.Weights == nil {
		return nil
	}
	dst = append(dst[:0], a.Bone.Weights.Values...)
	if i == 0 || i == len(keys) || a.Bone.Interpolation == AnimInterpolateStep {
		return dst
	}
	b := keys[i]
	x, y := a.Bone.Weights, b.Bone.Weights
	if y == nil || len(y.Values) != len(dst) {
		return nil
	}
	dt := matrix.Float(b.Time - a.Time)
	t := matrix.Float(seconds-a.Time) / dt
	if a.Bone.Interpolation == AnimInterpolateCubicSpline {
		if len(x.Out) != len(dst) || len(y.In) != len(dst) {
			return nil
		}
		t2, t3 := t*t, t*t*t
		for j := range dst {
			dst[j] = (2*t3-3*t2+1)*x.Values[j] + (t3-2*t2+t)*dt*x.Out[j] + (-2*t3+3*t2)*y.Values[j] + (t3-t2)*dt*y.In[j]
		}
	} else {
		for j := range dst {
			dst[j] += t * (y.Values[j] - dst[j])
		}
	}
	return dst
}

// InterpolateBone samples a single channel segment. Durations and elapsed
// time are in seconds, including when other channels have intervening keys.
func InterpolateBone(a, b *AnimBone, elapsed, duration float64) matrix.Vec4 {
	if elapsed <= 0 || duration <= 0 {
		return a.Data
	}
	if elapsed >= duration {
		return b.Data
	}
	t := matrix.Float(elapsed / duration)
	switch a.Interpolation {
	case AnimInterpolateStep:
		return a.Data
	case AnimInterpolateCubicSpline:
		if a.Tangents == nil || b.Tangents == nil {
			// v1 meshes omitted the derivatives. Preserve their linear playback.
			break
		}
		// Hermite basis. The tangents are derivatives in seconds, so scale
		// them by the full key interval before blending.
		t2, t3 := t*t, t*t*t
		h0, h1 := 2*t3-3*t2+1, -2*t3+3*t2
		m0, m1 := (t3-2*t2+t)*matrix.Float(duration), (t3-t2)*matrix.Float(duration)
		var out matrix.Vec4
		for i := range out {
			out[i] = h0*a.Data[i] + m0*a.Tangents.Out[i] + h1*b.Data[i] + m1*b.Tangents.In[i]
		}
		if a.PathType == AnimPathRotation {
			// The signs of quaternion keys and tangents are authored together.
			// Only normalize the result, without a shortest-arc sign flip.
			if n := matrix.Vec4Dot(out, out); !(n > 0) || matrix.IsInf(n, 0) {
				return a.Data
			}
			out.Normalize()
		}
		return out
	}
	if a.PathType == AnimPathRotation {
		return matrix.Vec4(matrix.QuaternionSlerp(a.Data, b.Data, t))
	}
	return matrix.Vec4Lerp(matrix.Vec4(a.Data), matrix.Vec4(b.Data), t)
}

func jointFromLoadResult(j *KaijuMeshJoint, res *load_result.Result, r *load_result.Joint) {
	j.Id = r.Id
	j.Skin = r.Skin
	n := &res.Nodes[j.Id]
	j.Name = n.Name
	j.Helper = r.Helper
	j.Parent = int32(n.Parent)
	j.Position = n.Position
	j.Rotation = n.Rotation.ToEuler()
	j.Scale = n.Scale
}

func (a *KaijuMeshAnimation) fromLoadResult(r *load_result.Animation) {
	a.Name = r.Name
	a.Frames = make([]AnimKeyFrame, len(r.Frames))
	for i := range r.Frames {
		a.Frames[i].fromLoadResult(&r.Frames[i])
	}
}

func (f *AnimKeyFrame) fromLoadResult(r *load_result.AnimKeyFrame) {
	f.Time = r.Time
	f.Bones = make([]AnimBone, len(r.Bones))
	for i := range r.Bones {
		f.Bones[i].fromLoadResult(&r.Bones[i])
	}
}

func (b *AnimBone) fromLoadResult(r *load_result.AnimBone) {
	if w := r.Weights; w != nil {
		b.Weights = &MorphKey{Values: slices.Clone(w.Values), In: slices.Clone(w.In), Out: slices.Clone(w.Out)}
	}
	b.Data = r.Data
	b.Tangents = r.Tangents
	b.Interpolation = r.Interpolation
	b.NodeIndex = r.NodeIndex
	b.PathType = r.PathType
}
