/******************************************************************************/
/* skin_animation.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package framework

import (
	"math"
	"sort"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type SkinAnimation struct {
	Animation     kaiju_mesh.KaijuMeshAnimation
	frame         int
	nextFrame     int
	time          float64
	totalTime     float64
	absFrameTimes []float64
	tracks        []kaiju_mesh.AnimationTrack
}

type SkinAnimationFrame struct {
	Key     *kaiju_mesh.AnimKeyFrame
	Bone    *kaiju_mesh.AnimBone
	AbsTime float64
}

// BindSkin initializes a fresh skeleton from the mesh's parent-relative bind
// pose. A parent outside the joint set is represented by the owning entity.
func BindSkin(skin *rendering.SkinnedShaderDataHeader, joints []kaiju_mesh.KaijuMeshJoint, root *matrix.Transform, group *concurrent.WorkGroup) {
	rendering.BindSkin(skin, joints, root, group)
}

func NewSkinAnimation(anim kaiju_mesh.KaijuMeshAnimation) SkinAnimation {
	s := SkinAnimation{
		Animation: anim,
		tracks:    anim.Tracks(),
		frame:     -1,
	}
	s.absFrameTimes = make([]float64, len(s.Animation.Frames))
	for i := range s.Animation.Frames {
		s.absFrameTimes[i] = s.totalTime
		s.totalTime += float64(s.Animation.Frames[i].Time)
	}
	return s
}

func (a *SkinAnimation) IsValid() bool { return len(a.Animation.Frames) > 0 }

func (a *SkinAnimation) FindNextFrameForBone(boneId int32, pathType kaiju_mesh.AnimationPathType) (SkinAnimationFrame, bool) {
	for i := a.frame + 1; i < len(a.Animation.Frames); i++ {
		for j := range a.Animation.Frames[i].Bones {
			bone := &a.Animation.Frames[i].Bones[j]
			if bone.NodeIndex == int(boneId) && bone.PathType == pathType {
				return SkinAnimationFrame{
					Key:     &a.Animation.Frames[i],
					Bone:    bone,
					AbsTime: a.absFrameTimes[i],
				}, true
			}
		}
	}
	for i := 0; i < a.frame; i++ {
		for j := range a.Animation.Frames[i].Bones {
			bone := &a.Animation.Frames[i].Bones[j]
			if bone.NodeIndex == int(boneId) && bone.PathType == pathType {
				return SkinAnimationFrame{
					Key:     &a.Animation.Frames[i],
					Bone:    bone,
					AbsTime: a.absFrameTimes[i],
				}, true
			}
		}
	}
	return SkinAnimationFrame{}, false
}

func (a *SkinAnimation) CurrentFrame() SkinAnimationFrame {
	if !a.IsValid() {
		return SkinAnimationFrame{}
	}
	i := max(0, a.frame)
	return SkinAnimationFrame{
		Key:     &a.Animation.Frames[i],
		AbsTime: a.absFrameTimes[i],
	}
}

func (a *SkinAnimation) NextFrame() SkinAnimationFrame {
	if !a.IsValid() {
		return SkinAnimationFrame{}
	}
	return SkinAnimationFrame{
		Key:     &a.Animation.Frames[a.nextFrame],
		AbsTime: a.absFrameTimes[a.nextFrame],
	}
}

func (a *SkinAnimation) Update(deltaTime float64) {
	if !a.IsValid() {
		return
	}
	// Show the initial pose for one update even when loading took a long time.
	if a.frame < 0 {
		a.frame = 0
	} else if a.totalTime > 0 && !math.IsNaN(deltaTime) && !math.IsInf(deltaTime, 0) {
		a.time += deltaTime
		if a.time >= a.totalTime || a.time < 0 {
			a.time = math.Mod(a.time, a.totalTime)
			if a.time < 0 {
				a.time += a.totalTime
			}
		}
		a.frame = sort.Search(len(a.absFrameTimes), func(i int) bool {
			return a.absFrameTimes[i] > a.time
		}) - 1
	}
	a.nextFrame = min(a.frame+1, len(a.Animation.Frames)-1)
}

func (a *SkinAnimation) Interpolate(from, to SkinAnimationFrame) [4]matrix.Float {
	return kaiju_mesh.InterpolateBone(from.Bone, to.Bone, a.time-from.AbsTime, to.AbsTime-from.AbsTime)
}

// SampleWeights shares the joint clock. A nil slice means the clip has
// no weight channel for this mesh.
func (a *SkinAnimation) SampleWeights(dst []matrix.Float) []matrix.Float {
	for _, track := range a.tracks {
		if track.PathType == kaiju_mesh.AnimPathWeights {
			return track.SampleWeights(dst, a.time)
		}
	}
	return nil
}

// RestorePose releases only the channels driven by this clip. Restore local
// transforms in place so attachments keep their bone and palette references.
func (a *SkinAnimation) RestorePose(skin *rendering.SkinnedShaderDataHeader, joints []kaiju_mesh.KaijuMeshJoint) {
	if skin == nil || a.frame < 0 || len(a.tracks) == 0 {
		return
	}
	bind := make(map[int32]*kaiju_mesh.KaijuMeshJoint, len(joints))
	for i := range joints {
		bind[joints[i].Id] = &joints[i]
	}
	for _, track := range a.tracks {
		id := int32(track.NodeIndex)
		j, bone := bind[id], skin.FindBone(id)
		if j == nil || bone == nil {
			continue
		}
		switch track.PathType {
		case kaiju_mesh.AnimPathTranslation:
			bone.Transform.SetLocalPosition(j.Position)
		case kaiju_mesh.AnimPathRotation:
			bone.Transform.SetRotation(j.Rotation)
		case kaiju_mesh.AnimPathScale:
			bone.Transform.SetScale(j.Scale)
		}
	}
}

// Apply samples each channel independently. A key on a different joint, or
// another property of the same joint, must never interrupt a longer segment.
func (a *SkinAnimation) Apply(skin *rendering.SkinnedShaderDataHeader) {
	for i := range a.tracks {
		track := &a.tracks[i]
		if track.PathType == kaiju_mesh.AnimPathWeights {
			continue
		}
		bone := skin.FindBone(int32(track.NodeIndex))
		if bone == nil {
			continue
		}
		data := track.Sample(a.time)
		switch track.PathType {
		case kaiju_mesh.AnimPathTranslation:
			bone.Transform.SetLocalPosition(matrix.Vec3FromSlice(data[:]))
		case kaiju_mesh.AnimPathRotation:
			bone.Transform.SetRotation(matrix.Quaternion(data).ToEuler())
		case kaiju_mesh.AnimPathScale:
			bone.Transform.SetScale(matrix.Vec3FromSlice(data[:]))
		}
	}
}
