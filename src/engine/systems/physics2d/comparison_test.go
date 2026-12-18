package physics2d_test

import (
	"fmt"
	"slices"
	"testing"

	"kaijuengine.com/box3d"
	p "kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/matrix"
)

// One scene for both implementations. A unit square falls onto a 64x8
// floor. Compare separate cells with the same floor as one merged island.
// Its center is deliberately away from seams. One ray probes a different cell.
type sample struct {
	x, y, z, ray float32
	contact      bool
}
type candidate struct {
	tick  func() sample
	close func()
}

const seconds = float32(1.0 / 60)

func floor(merged bool, add func(x, y, hx, hy float32)) {
	if merged {
		add(0, -4, 32, 4)
		return
	}
	for x := -32; x < 32; x++ {
		for y := -8; y < 0; y++ {
			add(float32(x)+.5, float32(y)+.5, .5, .5)
		}
	}
}

func boxCandidate(merged bool) candidate {
	wd := box3d.DefaultWorldDef()
	wd.Gravity = box3d.Vec3{Y: -9.81}
	w := box3d.CreateWorld(&wd)
	sd := box3d.DefaultShapeDef()
	sd.BaseMaterial.Friction = 0
	add := func(x, y, hx, hy float32, moving bool) box3d.BodyId {
		bd := box3d.DefaultBodyDef()
		if moving {
			bd.Type = box3d.DynamicBody
			bd.FixedRotation = true
			bd.EnableSleep = false
		}
		bd.Position = box3d.Pos{X: x, Y: y}
		body := box3d.CreateBody(w, &bd)
		hull := box3d.MakeBoxHull(hx, hy, .5)
		box3d.CreateHullShape(body, &sd, &hull.Base)
		return body
	}
	floor(merged, func(x, y, hx, hy float32) { add(x, y, hx, hy, false) })
	ground := box3d.DefaultBodyDef()
	body := add(.5, 4, .5, .5, true)
	jd := box3d.DefaultMotionLockJointDef()
	jd.Base.BodyIdA = box3d.CreateBody(w, &ground)
	jd.Base.BodyIdB = body
	jd.Base.LocalFrameA.P = box3d.Vec3{X: .5, Y: 4}
	jd.LockLinearZ = true
	box3d.CreateMotionLockJoint(w, &jd)
	var contacts [8]box3d.ContactData
	return candidate{func() sample {
		box3d.WorldStep(w, seconds, 1)
		v := box3d.BodyGetPosition(body)
		ray := box3d.WorldCastRayClosest(w, box3d.Pos{X: 4.25, Y: 3}, box3d.Vec3{Y: -6}, box3d.DefaultQueryFilter())
		if !ray.Hit {
			panic("Box3D missed floor")
		}
		return sample{v.X, v.Y, v.Z, ray.Point.Y, box3d.BodyGetContactData(body, contacts[:]) > 0}
	}, func() { box3d.DestroyWorld(w) }}
}
func xyCandidate(merged bool) candidate {
	var w p.World
	id := 0
	add := func(x, y, hx, hy float32, moving bool) *p.Body {
		s := p.DefaultSettings()
		s.Friction = 0
		if moving {
			s.Kind = "dynamic"
		}
		id++
		a, b := matrix.Float(hx), matrix.Float(hy)
		body, err := w.Add(fmt.Sprintf("cell-%d", id), s, []p.Contour{{Closed: true, Points: []matrix.Vec2{{-a, -b}, {a, -b}, {a, b}, {-a, b}}}})
		if err != nil {
			panic(err)
		}
		body.Position = matrix.Vec2{matrix.Float(x), matrix.Float(y)}
		return body
	}
	floor(merged, func(x, y, hx, hy float32) { add(x, y, hx, hy, false) })
	mover := add(.5, 4, .5, .5, true)
	return candidate{func() sample {
		w.Step(matrix.Float(seconds))
		ray, ok := w.Raycast(matrix.Vec2{4.25, 3}, matrix.Vec2{4.25, -3}, ^uint32(0))
		if !ok {
			panic("2D ray missed floor")
		}
		return sample{float32(mover.Position[0]), float32(mover.Position[1]), 0, float32(ray.Point[1]), mover.Grounded()}
	}, w.Clear}
}

func candidates(visit func(string, func() candidate)) {
	for _, merged := range []bool{false, true} {
		suffix := "/512-cells"
		if merged {
			suffix = "/merged"
		}
		visit("Box3D"+suffix, func() candidate { return boxCandidate(merged) })
		visit("XY"+suffix, func() candidate { return xyCandidate(merged) })
	}
}
func TestPhysicsComparison(t *testing.T) {
	candidates(func(name string, create func() candidate) {
		t.Run(name, func(t *testing.T) {
			var first []sample
			for repeat := range 3 {
				c := create()
				samples := make([]sample, 120)
				for i := range samples {
					samples[i] = c.tick()
				}
				c.close()
				if repeat != 0 && !slices.Equal(first, samples) {
					t.Fatal("replay changed")
				}
				first = samples
			}
			landed := slices.IndexFunc(first, func(s sample) bool { return s.contact })
			end := first[len(first)-1]
			for _, v := range first {
				if !(v.z == 0 && v.ray > -.01 && v.ray < .01) {
					t.Fatal("off plane or ray mismatch", v)
				}
			}
			t.Logf("contact tick %d, final %+v, three identical replays", landed+1, end)
			if landed < 45 || landed > 55 || !end.contact || !(end.x > .49 && end.x < .51 && end.y > .47 && end.y < .53) {
				t.Fatal("contact mismatch", end)
			}
		})
	})
}

func BenchmarkPhysicsComparison(b *testing.B) {
	candidates(func(name string, create func() candidate) {
		b.Run(name, func(b *testing.B) {
			c := create()
			defer c.close()
			for range 120 {
				c.tick()
			}
			b.ReportAllocs()
			for b.Loop() {
				_ = c.tick()
			}
		})
	})
}
