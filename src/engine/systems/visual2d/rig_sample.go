package visual2d

import (
	"errors"
	"fmt"
	"sort"

	"kaijuengine.com/matrix"
)

// Sample validates an editable snapshot before sampling it. For playback,
// call Prepare once and keep the returned evaluator until the source changes.
func (r *Rig) Sample(o RigOptions) (RigSample, error) {
	e, err := r.Prepare()
	if err != nil {
		return RigSample{}, err
	}
	return e.Sample(o)
}

// Rotation here is the cumulative angle relative to the bind canvas.
// Precompute each bone's basis once for all of its vertex influences.
type rigTransform struct {
	BoneSample
	bind, axis matrix.Vec2
}

func (t rigTransform) place(p matrix.Vec2) matrix.Vec2 {
	if t.Rotation == 0 {
		return p.Add(t.Pivot.Subtract(t.bind))
	}
	d := p.Subtract(t.bind)
	return t.Pivot.Add(matrix.Vec2{t.axis[0]*d[0] - t.axis[1]*d[1], t.axis[1]*d[0] + t.axis[0]*d[1]})
}

type rigFrame struct {
	*RigEvaluator
	local  []BoneKey
	world  []rigTransform
	output RigSample
}

func (e *RigEvaluator) Sample(o RigOptions) (RigSample, error) {
	var empty RigSample
	if e == nil || e.rig == nil {
		return empty, errors.New("missing sprite rig")
	}
	if !validTime(o.Time) || !(o.Blend >= 0 && o.Blend <= 1 && o.Additive >= 0 && o.Additive <= 1) {
		return empty, errors.New("expected nonnegative rig time and blend weights in [0,1]")
	}
	for _, id := range []string{o.Clip, o.BlendClip, o.AdditiveClip} {
		if id != "" && e.clips[id] == nil {
			return empty, fmt.Errorf("missing rig clip %q", id)
		}
	}
	if o.Pose != "" && e.poses[o.Pose] == nil {
		return empty, fmt.Errorf("missing rig pose %q", o.Pose)
	}
	for id, v := range o.Parameters {
		if !e.parameters[id] || !finite(v) {
			return empty, fmt.Errorf("invalid rig parameter %q", id)
		}
	}
	r := e.rig
	f := rigFrame{RigEvaluator: e, local: make([]BoneKey, len(r.Bones)), world: make([]rigTransform, len(r.Bones))}
	f.output = RigSample{Meshes: make(map[string][]matrix.Vec2, len(r.Meshes)), Bones: make(map[string]BoneSample, len(r.Bones)), Attachments: make(map[string]matrix.Vec2, len(r.Attachments))}
	// Accumulate morph offsets directly into the result before skinning.
	for _, m := range r.Meshes {
		f.output.Meshes[m.ID] = make([]matrix.Vec2, len(m.Vertices))
	}
	mix := o.Blend
	if o.BlendClip == "" {
		mix = 0
	}
	f.addClip(e.clips[o.Clip], o.Time, 1-mix)
	f.addClip(e.clips[o.BlendClip], o.Time, mix)
	f.addClip(e.clips[o.AdditiveClip], o.Time, o.Additive)
	f.addPose(e.poses[o.Pose], 1)
	for _, p := range r.Parameters {
		value, ok := o.Parameters[p.ID]
		if !ok {
			value = p.Default
		}
		f.addPose(e.poses[p.Pose], value)
	}
	f.placeBones()
	for _, ik := range r.IK {
		f.solve(ik)
	}
	for i, t := range f.world {
		if !finitePoint(t.Pivot) || !finitePoint(t.End) || !finite(t.Rotation) {
			return empty, fmt.Errorf("nonfinite bone %q", r.Bones[i].ID)
		}
		f.output.Bones[r.Bones[i].ID] = t.BoneSample
	}
	for _, a := range r.Attachments {
		p := f.world[e.bones[a.Bone]].place(a.Position)
		if !finitePoint(p) {
			return empty, fmt.Errorf("nonfinite attachment %q", a.ID)
		}
		f.output.Attachments[a.ID] = p
	}
	for _, m := range r.Meshes {
		out := f.output.Meshes[m.ID]
		for i, v := range m.Vertices {
			q := v.Add(out[i])
			if len(m.Weights) > 0 && len(m.Weights[i]) > 0 {
				p := q.Add(m.Origin)
				// Sum displacements, preserving an exact bind position when
				// all influences are at rest.
				for _, w := range m.Weights[i] {
					moved := f.world[e.bones[w.Bone]].place(p)
					q.AddAssign(moved.Subtract(p).Scale(w.Weight))
				}
			}
			if !finitePoint(q) {
				return empty, fmt.Errorf("nonfinite mesh %q vertex %d", m.ID, i)
			}
			out[i] = q
		}
	}
	return f.output, nil
}

func (f *rigFrame) addPose(p *RigPose, w matrix.Float) {
	if p == nil || w == 0 {
		return
	}
	for _, d := range p.Bones {
		b := &f.local[f.bones[d.Bone]]
		b.Rotation += d.Rotation * w
		b.Offset.AddAssign(d.Offset.Scale(w))
	}
	for _, d := range p.Vertices {
		f.output.Meshes[d.Mesh][d.Vertex].AddAssign(d.Offset.Scale(w))
	}
}

func interval(t float64, n int, at func(int) float64) (int, int, matrix.Float) {
	i := sort.Search(n, func(j int) bool { return at(j) >= t })
	if i == 0 {
		return 0, 0, 0
	}
	if i == n {
		return n - 1, n - 1, 0
	}
	return i - 1, i, matrix.Float((t - at(i-1)) / (at(i) - at(i-1)))
}

// Angles are unwrapped so a 0 to 360 key pair expresses a full turn. A
// missing channel contributes zero (the bind pose) during a crossfade.
func (f *rigFrame) addClip(c *RigClip, t float64, w matrix.Float) {
	if c == nil || w == 0 {
		return
	}
	if c.Loop {
		t = matrix.Mod(t, c.Duration)
	}
	for _, track := range c.Bones {
		k := track.Keys
		i, j, u := interval(t, len(k), func(n int) float64 { return k[n].Time })
		b := &f.local[f.bones[track.Bone]]
		b.Rotation += (k[i].Rotation*(1-u) + k[j].Rotation*u) * w
		b.Offset.AddAssign(matrix.Vec2Lerp(k[i].Offset, k[j].Offset, u).Scale(w))
	}
	for _, track := range c.Vertices {
		k := track.Keys
		i, j, u := interval(t, len(k), func(n int) float64 { return k[n].Time })
		f.output.Meshes[track.Mesh][track.Vertex].AddAssign(matrix.Vec2Lerp(k[i].Offset, k[j].Offset, u).Scale(w))
	}
}

func (f *rigFrame) placeBones() {
	for _, i := range f.order {
		b := f.rig.Bones[i]
		k := &f.local[i]
		if l := b.Limits; l != nil {
			k.Rotation = matrix.Clamp(k.Rotation, l[0], l[1])
		}
		t := &f.world[i]
		t.bind = b.Pivot
		t.Pivot = b.Pivot.Add(k.Offset)
		t.Rotation = k.Rotation
		if b.Parent != "" {
			p := f.world[f.bones[b.Parent]]
			t.Pivot = p.place(t.Pivot)
			t.Rotation += p.Rotation
		}
		angle := matrix.Deg2Rad(t.Rotation)
		t.axis = matrix.Vec2{matrix.Cos(angle), matrix.Sin(angle)}
		t.End = t.place(b.End)
	}
}

func direction(d matrix.Vec2) matrix.Float { return matrix.Rad2Deg(matrix.Atan2(d[1], d[0])) }
func turn(angle matrix.Float) matrix.Float {
	angle = matrix.Mod(angle, 360)
	if angle > 180 {
		return angle - 360
	}
	if angle < -180 {
		return angle + 360
	}
	return angle
}

// Solve in the shared canvas. The first link joins the two animated pivots,
// which permits a child pivot offset from the parent's authored tip. Clamp
// unreachable targets to the nearest attainable radius.
func (f *rigFrame) solve(ik RigIK) {
	if ik.Weight == 0 {
		return
	}
	i := f.bones[ik.Bone]
	target := ik.Target
	if ik.TargetBone != "" {
		target = target.Add(f.world[f.bones[ik.TargetBone]].Pivot)
	}
	if ik.Chain == 2 {
		parent := f.bones[f.rig.Bones[i].Parent]
		root := f.world[parent].Pivot
		joint := f.world[i].Pivot
		first := joint.Subtract(root)
		a, b := first.Length(), joint.Distance(f.world[i].End)
		if a > 0 && b > 0 {
			aim := target.Subtract(root)
			dist := aim.Length()
			angle := direction(aim)
			if dist == 0 {
				angle = direction(first)
			}
			length := matrix.Clamp(dist, matrix.Abs(a-b), a+b)
			bend := matrix.Float(90)
			if length > 0 {
				dot := (a*a + length*length - b*b) / (2 * a * length)
				bend = matrix.Rad2Deg(matrix.Acos(matrix.Clamp(dot, -1, 1)))
			}
			if ik.BendNegative {
				bend = -bend
			}
			f.local[parent].Rotation += turn(angle-bend-direction(first)) * ik.Weight
			f.placeBones()
		}
	}
	t := f.world[i]
	aim := target.Subtract(t.Pivot)
	if aim != (matrix.Vec2{}) {
		f.local[i].Rotation += turn(direction(aim)-direction(t.End.Subtract(t.Pivot))) * ik.Weight
		f.placeBones()
	}
}
