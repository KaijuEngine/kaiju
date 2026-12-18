package visual2d

import (
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func BenchmarkRigSample300Vertices(b *testing.B) {
	mesh, err := NewRigGrid("body", "", "idle", matrix.Vec2{190, 140}, 19, 14)
	if err != nil {
		b.Fatal(err)
	}
	r := &Rig{
		Bones: []RigBone{{ID: "upper", Pivot: matrix.Vec2{0, 70}, End: matrix.Vec2{95, 70}}, {ID: "lower", Parent: "upper", Pivot: matrix.Vec2{95, 70}, End: matrix.Vec2{190, 70}}},
		Clips: []RigClip{{ID: "wave", Duration: 1, Loop: true, Bones: []BoneTrack{
			{Bone: "upper", Keys: []BoneKey{{Rotation: -8}, {Time: 1, Rotation: 8}}},
			{Bone: "lower", Keys: []BoneKey{{}, {Time: .5, Rotation: 45}, {Time: 1}}},
		}}},
		Attachments: []RigAttachment{{ID: "tip", Bone: "lower", Position: matrix.Vec2{190, 70}}},
	}
	if err = mesh.AutoWeight(r.Bones); err != nil {
		b.Fatal(err)
	}
	r.Meshes = []RigMesh{mesh}
	eval, err := r.Prepare()
	if err != nil {
		b.Fatal(err)
	}
	o := RigOptions{Clip: "wave"}
	b.ReportAllocs()
	for b.Loop() {
		o.Time += 1.0 / 60
		result, err := eval.Sample(o)
		if err != nil || len(result.Meshes["body"]) != 300 {
			b.Fatal(err)
		}
	}
}

func rigPoint(t *testing.T, got, want matrix.Vec2) {
	t.Helper()
	if !finitePoint(got) || got.Distance(want) > .001 {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestRigHierarchySkinAndAttachments(t *testing.T) {
	d := rigSheet(t)
	r := d.Rig
	m := &r.Meshes[0]
	if err := m.Paint(1, "lower", 1); err != nil {
		t.Fatal(err)
	}
	if err := m.Paint(1, "upper", .25); err != nil {
		t.Fatal(err)
	}
	r.Clips = []RigClip{{ID: "wave", Duration: 2, Loop: true, Bones: []BoneTrack{
		{Bone: "upper", Keys: []BoneKey{{}, {Time: 2, Rotation: 180, Offset: matrix.Vec2{8, 2}}}},
		{Bone: "lower", Keys: []BoneKey{{Rotation: 90}}},
	}}}
	e, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	bind, err := e.Sample(RigOptions{})
	if err != nil || !reflect.DeepEqual(bind.Meshes["face"], m.Vertices) {
		t.Fatal(err, bind)
	}
	bind.Meshes["face"][1][0] = 123
	if m.Vertices[1][0] != 16 {
		t.Fatal("mutated bind geometry")
	}
	for _, time := range []float64{1, 3, 47} {
		s, err := e.Sample(RigOptions{Time: time, Clip: "wave"})
		if err != nil {
			t.Fatal(err)
		}
		rigPoint(t, s.Bones["upper"].Pivot, matrix.Vec2{4, 1})
		rigPoint(t, s.Bones["lower"].Pivot, matrix.Vec2{4, 9})
		rigPoint(t, s.Attachments["tip"], matrix.Vec2{-4, 9})
		rigPoint(t, s.Meshes["face"][1], matrix.Vec2{-2, 11})
		rigPoint(t, s.Meshes["face"][4], m.Vertices[4])
	}
}

func TestRigBlendsPosesAndParameters(t *testing.T) {
	r := rigSheet(t).Rig
	r.Clips = []RigClip{
		{ID: "start", Duration: 2, Bones: []BoneTrack{{Bone: "upper", Keys: []BoneKey{{}, {Time: 2, Rotation: 360}}}},
			Vertices: []VertexTrack{{Mesh: "face", Vertex: 0, Keys: []VertexKey{{Time: .5}, {Time: 1.5, Offset: matrix.Vec2{4, 0}}}}}},
		{ID: "finish", Duration: .5, Bones: []BoneTrack{{Bone: "upper", Keys: []BoneKey{{Time: .2, Rotation: -60}}}}},
		{ID: "accent", Duration: 1, Bones: []BoneTrack{{Bone: "upper", Keys: []BoneKey{{Rotation: 10}}}},
			Vertices: []VertexTrack{{Mesh: "face", Vertex: 0, Keys: []VertexKey{{Offset: matrix.Vec2{2, 4}}}}}},
	}
	r.Poses = []RigPose{
		{ID: "base", Bones: []BoneDelta{{Bone: "upper", Rotation: 10}}, Vertices: []VertexDelta{{Mesh: "face", Vertex: 0, Offset: matrix.Vec2{.5, 1}}}},
		{ID: "smile", Vertices: []VertexDelta{{Mesh: "face", Vertex: 0, Offset: matrix.Vec2{4, -8}}}},
	}
	r.Parameters = []RigParameter{{ID: "mouth", Pose: "smile", Default: .5}}
	o := RigOptions{Clip: "start", Time: 1, BlendClip: "finish", Blend: .25, AdditiveClip: "accent", Additive: .5, Pose: "base"}
	s, err := r.Sample(o)
	if err != nil {
		t.Fatal(err)
	}
	if s.Bones["upper"].Rotation != 135 {
		t.Fatal(s.Bones)
	}
	rigPoint(t, s.Meshes["face"][0], matrix.Vec2{5, -1})
	o.Parameters = map[string]matrix.Float{"mouth": -.25}
	s, err = r.Sample(o)
	if err != nil {
		t.Fatal(err)
	}
	rigPoint(t, s.Meshes["face"][0], matrix.Vec2{2, 5})
	s, err = r.Sample(RigOptions{Time: 10, Clip: "start"})
	if err != nil || s.Bones["upper"].Rotation != 360 {
		t.Fatal(err, s)
	}
	rigPoint(t, s.Meshes["face"][0], matrix.Vec2{6, -4})
	if got, err := r.Sample(RigOptions{Clip: "start", Time: .1}); err != nil || got.Meshes["face"][0] != (matrix.Vec2{2, -4}) {
		t.Fatal(err, got)
	}
}

func TestRigIKAndLimits(t *testing.T) {
	r := rigSheet(t).Rig
	r.IK = []RigIK{{Bone: "lower", Chain: 2, Weight: 1}}
	sample := func(target matrix.Vec2) RigSample {
		t.Helper()
		r.IK[0].Target = target
		s, err := r.Sample(RigOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	goal := matrix.Vec2{8, 8}
	s := sample(goal)
	rigPoint(t, s.Attachments["tip"], goal)
	rigPoint(t, s.Bones["lower"].Pivot, matrix.Vec2{8, 0})
	r.IK[0].BendNegative = true
	s = sample(goal)
	rigPoint(t, s.Attachments["tip"], goal)
	rigPoint(t, s.Bones["lower"].Pivot, matrix.Vec2{0, 8})
	rigPoint(t, sample(matrix.Vec2{0, 100}).Attachments["tip"], matrix.Vec2{0, 16})
	rigPoint(t, sample(matrix.Vec2{}).Attachments["tip"], matrix.Vec2{})
	r.Bones[0].End = matrix.Vec2{12, 0}
	r.Attachments[0].Position = r.Bones[0].End
	rigPoint(t, sample(matrix.Vec2{1, 0}).Attachments["tip"], matrix.Vec2{4, 0})
	r.Bones = append(r.Bones, RigBone{ID: "goal", Pivot: goal, End: goal.Add(matrix.Vec2{1, 0})})
	r.IK[0] = RigIK{Bone: "lower", TargetBone: "goal", Chain: 1, Weight: .5}
	if s = sample(matrix.Vec2{}); s.Bones["lower"].Rotation != 45 {
		t.Fatal(s)
	}
	r.Bones[0].Limits = &[2]matrix.Float{-25, 30}
	if s = sample(matrix.Vec2{}); s.Bones["lower"].Rotation != 30 {
		t.Fatal(s)
	}
}

func TestRigRejectsBrokenLinksAndClones(t *testing.T) {
	doc := rigSheet(t)
	r := doc.Rig
	r.Bones[0].Limits = &[2]matrix.Float{-90, 90}
	r.IK = []RigIK{{Bone: "upper", Chain: 1, Weight: 1, Target: matrix.Vec2{0, 3}}}
	r.Clips = []RigClip{{ID: "a", Duration: 1, Bones: []BoneTrack{{Bone: "upper", Keys: []BoneKey{{}, {Time: 1}}}}, Vertices: []VertexTrack{{Mesh: "face", Keys: []VertexKey{{}}}}}}
	r.Poses = []RigPose{{ID: "p", Bones: []BoneDelta{{Bone: "lower"}}, Vertices: []VertexDelta{{Mesh: "face"}}}}
	r.Parameters = []RigParameter{{ID: "mouth", Pose: "p"}}
	if err := r.Meshes[0].AutoWeight(r.Bones); err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(doc); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Rig){
		"missing parent":      func(c *Rig) { c.Bones[0].Parent = "missing" },
		"cycle":               func(c *Rig) { c.Bones[1].Parent = "lower" },
		"bone limits":         func(c *Rig) { c.Bones[0].Limits[0] = 120 },
		"invalid attachment":  func(c *Rig) { c.Attachments[0].Bone = "missing" },
		"cyclic IK":           func(c *Rig) { c.IK[0].TargetBone = "lower" },
		"IK weight":           func(c *Rig) { c.IK[0].Weight = 1.5 },
		"invalid clip bone":   func(c *Rig) { c.Clips[0].Bones[0].Bone = "none" },
		"duplicate times":     func(c *Rig) { c.Clips[0].Bones[0].Keys[0].Time = 1 },
		"unordered vertex":    func(c *Rig) { c.Clips[0].Vertices[0].Keys[0].Time = -1 },
		"missing mesh":        func(c *Rig) { c.Clips[0].Vertices[0].Mesh = "stale" },
		"invalid pose bone":   func(c *Rig) { c.Poses[0].Bones[0].Bone = "missing" },
		"invalid pose vertex": func(c *Rig) { c.Poses[0].Vertices[0].Vertex = 6 },
		"missing pose":        func(c *Rig) { c.Parameters[0].Pose = "stale" },
		"unknown influence":   func(c *Rig) { c.Meshes[0].Weights[0][0].Bone = "gone" },
		"weight sum":          func(c *Rig) { c.Meshes[0].Weights[0][0].Weight = .1 },
		"missing region":      func(c *Rig) { c.Meshes[0].Region = "missing" },
	} {
		t.Run(name, func(t *testing.T) {
			next := doc.Clone()
			change(next.Rig)
			if err := next.Validate(matrix.Vec2i{128, 64}); err == nil {
				t.Fatal("accepted invalid rig")
			}
			if err := doc.Validate(matrix.Vec2i{128, 64}); err != nil {
				t.Fatal("changed original", err)
			}
		})
	}
	for _, o := range []RigOptions{{Time: -1}, {Time: float64(matrix.NaN())}, {Blend: 2}, {Additive: -1}, {Clip: "x"}, {BlendClip: "x"}, {AdditiveClip: "x"}, {Pose: "x"}, {Parameters: map[string]matrix.Float{"wrong": 1}}, {Parameters: map[string]matrix.Float{"mouth": matrix.Inf(1)}}} {
		if _, err := r.Sample(o); err == nil {
			t.Fatal("accepted", o)
		}
	}
}
