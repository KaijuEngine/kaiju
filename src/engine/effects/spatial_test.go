package effects

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/vfx"
)

func TestVFXBoneAndAnchorBinding(t *testing.T) {
	owner := engine.NewEntity(nil)
	owner.Transform.SetPosition(matrix.Vec3{5, 1, 0})
	owner.Transform.SetRotation(matrix.Vec3{0, 0, 90})
	skin := &shader_data_registry.ShaderDataStandardSkinned{}
	skin.CreateBones([]int32{9})
	owner.StoreShaderData(skin)
	hand := &skin.FindBone(9).Transform
	hand.Initialize(nil)
	hand.SetParent(&owner.Transform)
	hand.SetRotation(matrix.Vec3{})
	hand.SetLocalPosition(matrix.Vec3{1, 0, 0})
	var destination matrix.Transform
	destination.Initialize(nil)
	destination.SetPosition(matrix.Vec3{9, 3, 0})
	beam := vfx.Beam("Beam")
	beam.Aim = "point"
	beam.Space = "local"
	beam.Offset = matrix.Vec3{.5, 0, 0}
	impact := vfx.Light("end")
	impact.Attach = "end:Beam"
	impact.Space = "local"
	impact.Offset = matrix.Vec3{}
	plan, err := vfx.Compile(vfx.NewEffect("Hand", beam, impact))
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(plan, 1, 0)
	defer pool.Close()
	check := func() {
		b, ok := pool.Acquire()
		if !ok || b.AttachBone(owner, -1) || !b.AttachBone(owner, 9) || !b.BindAnchor("point", &destination) {
			t.Fatal("binding")
		}
		for i := range 4 {
			hand.SetLocalPosition(matrix.Vec3{1, matrix.Float(i), 0})
			destination.SetPosition(matrix.Vec3{9, 3, matrix.Float(i)})
			pool.update(vfx.Tick)
			q := pool.slots[0].batches[0].Sprites[0]
			a, z := q.Position.Subtract(q.Velocity.Scale(.5)), q.Position.Add(q.Velocity.Scale(.5))
			if a.Subtract(hand.WorldMatrix().TransformPoint(beam.Offset)).Length() > 1e-4 || z.Subtract(destination.WorldPosition()).Length() > 1e-4 {
				t.Fatalf("endpoints %v %v", a, z)
			}
			if pool.slots[0].batches[1].Sprites[0].Position != destination.WorldPosition() {
				t.Fatal("endpoint follower")
			}
		}
		if !b.ClearAnchor("point") || b.BindAnchor("unknown", hand) {
			t.Fatal("unbinding")
		}
		b.Attach(nil)
		b.StepTransform(vfx.Tick, matrix.Mat4Identity())
		b.Close()
		if b.AttachSocket(owner, hand) || b.SetAnchor("point", matrix.Mat4Identity()) {
			t.Fatal("expired lease")
		}
		c, _ := pool.Acquire()
		c.Step(vfx.Tick, matrix.Vec3{})
		if c.player.Sprites(1)[0].Position != beam.Offset.Add(beam.Appearance.Target) || pool.slots[0].socket != nil {
			t.Fatal("binding leaked")
		}
		c.Close()
	}
	if n := testing.AllocsPerRun(100, check); n != 0 {
		t.Fatalf("%g allocations per socket cycle", n)
	}
}
