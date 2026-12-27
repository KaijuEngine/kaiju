// Copyright (c) 2015-present Brent Farris. MIT License.

package matrix

import "testing"

func TestDirectionCompatibility(t *testing.T) {
	if Vec3Forward() != Vec3ViewForward() || Vec3Backward() != Vec3ModelForward() ||
		Vec3ViewForward() != (Vec3{0, 0, -1}) || Vec3ModelForward() != (Vec3{0, 0, 1}) {
		t.Fatal("world direction constants changed")
	}
	var tr Transform
	tr.SetupRawTransform()
	tr.SetRotation(Vec3{12, -47, 33})
	tr.SetScale(Vec3{1, 2, 3})
	m := tr.WorldMatrix()
	if m.Forward() != m.PositiveZ() || m.ModelForward() != m.PositiveZ() || m.ViewForward() != m.NegativeZ() ||
		!ApproxTo(m.ModelForward().Length(), 3, .0001) || tr.Forward() != tr.ModelForward() ||
		!Vec3ApproxTo(tr.ViewForward(), m.NegativeZ().Normal(), .0001) || tr.ViewForward() != tr.ModelForward().Negative() {
		t.Fatal("model and camera axes must be opposite and retain legacy scale semantics")
	}
}

func TestExplicitLookAt(t *testing.T) {
	var tr Transform
	tr.SetupRawTransform()
	from := Vec3{1, 2, 3}
	tr.SetPosition(from)
	for _, dir := range []Vec3{Vec3PositiveZ(), Vec3NegativeZ(), Vec3Up(), Vec3{2, -4, -3}.Normal()} {
		to := from.Add(dir)
		tr.LookAt(to)
		legacy := tr.Rotation()
		tr.LookAtModel(to)
		if tr.Rotation() != legacy || !Vec3ApproxTo(tr.ModelForward(), dir, .0001) {
			t.Fatalf("model %v: %v", dir, tr.ModelForward())
		}
		tr.LookAtView(to)
		if !Vec3ApproxTo(tr.ViewForward(), dir, .0001) {
			t.Fatalf("view %v: %v", dir, tr.ViewForward())
		}
		model := QuaternionLookAtModel(from, to)
		if model != QuaternionLookAt(from, to) || !Vec3ApproxTo(model.Rotate(Vec3PositiveZ()), dir, .0001) ||
			!Vec3ApproxTo(QuaternionLookAtView(from, to).Rotate(Vec3NegativeZ()), dir, .0001) {
			t.Fatalf("quaternion direction %v", dir)
		}
	}
}
