package sprite_workspace

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func (s *rigEditor) options(r *v.Rig) (o v.RigOptions) {
	if s.page == "rigMotion" && len(r.Clips) > 0 {
		o.Clip = r.Clips[s.clip].ID
		o.Time = s.time
		if s.blend > 0 {
			o.BlendClip = r.Clips[s.blend-1].ID
			o.Blend = s.blendMix
		}
		if s.add > 0 {
			o.AdditiveClip = r.Clips[s.add-1].ID
			o.Additive = s.addMix
		}
	}
	if s.page == "rigPoses" && len(r.Poses) > 0 {
		o.Pose = r.Poses[s.pose].ID
		// Inspect one reusable pose at unit strength, independently of its default drivers.
		o.Parameters = map[string]matrix.Float{}
		for _, p := range r.Parameters {
			o.Parameters[p.ID] = 0
		}
	}
	return
}
func (w *Workspace) refreshRigMotion(r *v.Rig, m *v.RigMesh) {
	s := &w.rig
	label := "No clips"
	w.el("rigClipDelete").UI.SetDisabled(len(r.Clips) == 0)
	w.el("rigPoseDelete").UI.SetDisabled(len(r.Poses) == 0)
	if len(r.Clips) > 0 {
		c := r.Clips[s.clip]
		label = fmt.Sprintf("Clip %d / %d", s.clip+1, len(r.Clips))
		w.field("rigClipName", c.Name)
		w.field("rigDuration", c.Duration)
		w.field("rigTime", s.time)
		w.field("rigBlend", s.blend)
		w.field("rigBlendMix", s.blendMix)
		w.field("rigAdd", s.add)
		w.field("rigAddMix", s.addMix)
		w.active("rigLoop", c.Loop)
	}
	w.text("rigClipInfo", label)
	label = "No poses"
	if len(r.Poses) > 0 {
		p := r.Poses[s.pose]
		label = fmt.Sprintf("Pose %d / %d", s.pose+1, len(r.Poses))
		w.field("rigPoseName", p.Name)
		param, _ := parameterFor(r, p.ID)
		w.field("rigParameter", param.ID)
		w.field("rigDefault", param.Default)
	}
	w.text("rigPoseInfo", label)
	w.active("rigOverlay", !s.hide)
	w.active("rigBind", s.bind)
	if s.playing {
		w.text("rigPlay", "Pause")
	} else {
		w.text("rigPlay", "Play")
	}
	w.el("rigBoneSet").UI.SetDisabled(len(r.Bones) == 0)
	w.el("rigVertexSet").UI.SetDisabled(m == nil)
	w.refreshRigKeys(r, m)
}

func parameterFor(r *v.Rig, pose string) (v.RigParameter, int) {
	for i, p := range r.Parameters {
		if p.Pose == pose {
			return p, i
		}
	}
	return v.RigParameter{}, -1
}
func (w *Workspace) refreshRigKeys(r *v.Rig, m *v.RigMesh) {
	s := &w.rig
	var shift, offset matrix.Vec2
	var angle matrix.Float
	var bKey, vKey bool
	if s.page == "rigMotion" && len(r.Clips) > 0 {
		c := r.Clips[s.clip]
		w.text("rigChannelsInfo", fmt.Sprintf("Keys at %.3f s", s.time))
		for _, t := range c.Bones {
			if t.Bone == r.Bones[s.bone].ID {
				for _, k := range t.Keys {
					if k.Time == s.time {
						angle, offset, bKey = k.Rotation, k.Offset, true
					}
				}
			}
		}
		for _, t := range c.Vertices {
			if m != nil && t.Mesh == m.ID && t.Vertex == s.vertex {
				for _, k := range t.Keys {
					if k.Time == s.time {
						shift, vKey = k.Offset, true
					}
				}
			}
		}
		w.text("rigBoneSet", "Key bone")
		w.text("rigVertexSet", "Key vertex")
	} else if s.page == "rigPoses" && len(r.Poses) > 0 {
		p := r.Poses[s.pose]
		w.text("rigChannelsInfo", "Pose offsets")
		for _, d := range p.Bones {
			if d.Bone == r.Bones[s.bone].ID {
				angle, offset, bKey = d.Rotation, d.Offset, true
			}
		}
		for _, d := range p.Vertices {
			if m != nil && d.Mesh == m.ID && d.Vertex == s.vertex {
				shift, vKey = d.Offset, true
			}
		}
		w.text("rigBoneSet", "Set bone")
		w.text("rigVertexSet", "Set vertex")
	}
	w.active("rigBoneSet", bKey)
	w.active("rigVertexSet", vKey)
	w.el("rigBoneClear").UI.SetDisabled(!bKey)
	w.el("rigVertexClear").UI.SetDisabled(!vKey)
	w.field("rigAngle", angle)
	w.rigPoint("rigDX", "rigDY", offset)
	w.rigPoint("rigUX", "rigUY", shift)
}

func (i *rigInput) seconds(id string) float64 {
	t, e := strconv.ParseFloat(i.get(id), 64)
	if e != nil || !(t >= 0 && t <= 1e12) {
		i.err = errors.New("Enter seconds as a nonnegative number.")
		return 0
	}
	return t
}
func (s *rigEditor) seek(c v.RigClip, next bool) {
	at := float64(0)
	if next {
		at = c.Duration
	}
	consider := func(t float64) {
		if next && t > s.time && t < at || !next && t < s.time && t > at {
			at = t
		}
	}
	for _, t := range c.Bones {
		for _, k := range t.Keys {
			consider(k.Time)
		}
	}
	for _, t := range c.Vertices {
		for _, k := range t.Keys {
			consider(k.Time)
		}
	}
	s.time = at
}

func (s *rigEditor) motion(r *v.Rig, m *v.RigMesh, id string, i *rigInput) (preview bool, err error) {
	switch id {
	case "rigClipNew":
		s.clip = len(r.Clips)
		s.time = 0
		r.Clips = append(r.Clips, v.RigClip{ID: rigUUID(), Name: fmt.Sprintf("Clip %d", s.clip+1), Duration: 1})
	case "rigClipDelete":
		r.Clips = slices.Delete(r.Clips, s.clip, s.clip+1)
		s.add, s.blend = 0, 0
	case "rigClipName":
		r.Clips[s.clip].Name = i.get(id)
	case "rigDuration":
		r.Clips[s.clip].Duration = i.seconds(id)
	case "rigLoop":
		r.Clips[s.clip].Loop = !r.Clips[s.clip].Loop
	case "rigTime":
		t := i.seconds(id)
		if t > r.Clips[s.clip].Duration {
			return true, errors.New("Time is outside the clip.")
		}
		s.time = t
		return true, nil
	case "rigPrevKey", "rigNextKey":
		s.seek(r.Clips[s.clip], id == "rigNextKey")
		return true, nil
	case "rigBlend", "rigBlendMix", "rigAdd", "rigAddMix":
		s.add, s.blend = i.integer("rigAdd"), i.integer("rigBlend")
		s.addMix, s.blendMix = i.number("rigAddMix"), i.number("rigBlendMix")
		for _, n := range []int{s.blend, s.add} {
			if n < 0 || n > len(r.Clips) {
				return true, errors.New("Choose a clip by number, or 0 for none.")
			}
		}
		if s.blendMix < 0 || s.blendMix > 1 || s.addMix < 0 || s.addMix > 1 {
			return true, errors.New("Use a mix from 0 to 1.")
		}
		return true, nil
	case "rigPoseNew":
		s.pose = len(r.Poses)
		r.Poses = append(r.Poses, v.RigPose{ID: rigUUID(), Name: fmt.Sprintf("Pose %d", s.pose+1)})
	case "rigPoseDelete":
		r.Poses = slices.Delete(r.Poses, s.pose, s.pose+1)
	case "rigPoseName":
		r.Poses[s.pose].Name = i.get(id)
	case "rigParamSet", "rigParamClear":
		pose := r.Poses[s.pose].ID
		_, n := parameterFor(r, pose)
		p := v.RigParameter{ID: i.get("rigParameter"), Pose: pose}
		if id == "rigParamSet" {
			p.Default = i.number("rigDefault")
		}
		r.Parameters = upsert(r.Parameters, n, p, id == "rigParamClear")
	case "rigBoneSet", "rigBoneClear", "rigVertexSet", "rigVertexClear":
		return false, s.channel(r, m, id, i)
	default:
		return false, errors.New("Choose a mesh and bone first.")
	}
	return false, nil
}

func upsert[T any](items []T, n int, value T, remove bool) []T {
	if n < 0 {
		if remove {
			return items
		}
		return append(items, value)
	}
	if remove {
		return slices.Delete(items, n, n+1)
	}
	items[n] = value
	return items
}

func (s *rigEditor) channel(r *v.Rig, m *v.RigMesh, id string, i *rigInput) error {
	pose := s.page == "rigPoses"
	remove := id == "rigBoneClear" || id == "rigVertexClear"
	if id == "rigBoneSet" || id == "rigBoneClear" {
		if len(r.Bones) == 0 {
			return errors.New("Select a bone first.")
		}
		b := v.BoneDelta{Bone: r.Bones[s.bone].ID}
		if !remove {
			b.Rotation = i.number("rigAngle")
			b.Offset = i.point("rigDX", "rigDY")
		}
		if pose {
			p := &r.Poses[s.pose]
			n := slices.IndexFunc(p.Bones, func(item v.BoneDelta) bool { return item.Bone == b.Bone })
			p.Bones = upsert(p.Bones, n, b, remove)
			return nil
		}
		c := &r.Clips[s.clip]
		n := slices.IndexFunc(c.Bones, func(item v.BoneTrack) bool { return item.Bone == b.Bone })
		t := v.BoneTrack{Bone: b.Bone}
		if n >= 0 {
			t = c.Bones[n]
		}
		idx := slices.IndexFunc(t.Keys, func(k v.BoneKey) bool { return k.Time == s.time })
		t.Keys = upsert(t.Keys, idx, v.BoneKey{Time: s.time, Rotation: b.Rotation, Offset: b.Offset}, remove)
		slices.SortFunc(t.Keys, func(a, b v.BoneKey) int { return cmp.Compare(a.Time, b.Time) })
		c.Bones = upsert(c.Bones, n, t, len(t.Keys) == 0)
	} else {
		if m == nil {
			return errors.New("Select a mesh first.")
		}
		d := v.VertexDelta{Mesh: m.ID, Vertex: s.vertex}
		if !remove {
			d.Offset = i.point("rigUX", "rigUY")
		}
		if pose {
			p := &r.Poses[s.pose]
			n := slices.IndexFunc(p.Vertices, func(item v.VertexDelta) bool { return item.Mesh == d.Mesh && item.Vertex == d.Vertex })
			p.Vertices = upsert(p.Vertices, n, d, remove)
			return nil
		}
		c := &r.Clips[s.clip]
		n := slices.IndexFunc(c.Vertices, func(item v.VertexTrack) bool { return item.Mesh == d.Mesh && item.Vertex == d.Vertex })
		t := v.VertexTrack{Mesh: d.Mesh, Vertex: d.Vertex}
		if n >= 0 {
			t = c.Vertices[n]
		}
		idx := slices.IndexFunc(t.Keys, func(k v.VertexKey) bool { return k.Time == s.time })
		t.Keys = upsert(t.Keys, idx, v.VertexKey{Time: s.time, Offset: d.Offset}, remove)
		slices.SortFunc(t.Keys, func(a, b v.VertexKey) int { return cmp.Compare(a.Time, b.Time) })
		c.Vertices = upsert(c.Vertices, n, t, len(t.Keys) == 0)
	}
	return nil
}
