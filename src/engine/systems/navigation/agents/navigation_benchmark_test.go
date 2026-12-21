package agents

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/box3d"
	nav "kaijuengine.com/engine/systems/navigation"
)

type countAvoidance struct {
	nav.Avoidance
	calls int
}

func (c *countAvoidance) Velocity(pos, velocity, desired nav.Position, radius, speed float32, neighbors []nav.Neighbor) nav.Position {
	c.calls++
	return c.Avoidance.Velocity(pos, velocity, desired, radius, speed, neighbors)
}

// BenchmarkNavigationKilometer256 measures fixed simulation ticks, including
// projection, shared searches, crowd avoidance, motor collision, door edits and rollback capture.
// Use -benchtime=360x to include six seconds of game time and all door changes.
func BenchmarkNavigationKilometer256(b *testing.B) {
	p := testProfile()
	floor := func(x, z, x1, z1 float32) []nav.Face {
		a, c := nav.Position{x, 0, z}, nav.Position{x1, 0, z1}
		return []nav.Face{{Points: [3]nav.Position{a, c, {x1, 0, z}}, Area: nav.Walk}, {Points: [3]nav.Position{a, {x, 0, z1}, c}, Area: nav.Walk}}
	}
	geo := nav.Source{Faces: floor(0, 0, 1000, 1000)}
	for x := 80; x < 1000; x += 80 {
		for z := 0; z < 960; z += 100 {
			geo.Cuts = append(geo.Cuts, nav.Box{Center: nav.Position{float32(x), .5, float32(z) + 45}, Half: nav.Position{.4, 1, 45}})
		}
	}
	asset, err := (nav.TerrainBaker{}).Bake(context.Background(), geo, []nav.Profile{p}, nil)
	if err != nil {
		b.Fatal(err)
	}
	for _, preset := range []string{"full", "distance"} {
		b.Run(preset, func(b *testing.B) { benchmarkNavigationCrowd(b, asset, p, preset) })
	}
}

func benchmarkNavigationCrowd(b *testing.B, asset *nav.Mesh, p nav.Profile, preset string) {
	mesh, err := nav.Open(asset, nil)
	if err != nil {
		b.Fatal(err)
	}
	def := box3d.DefaultWorldDef()
	scene := box3d.CreateWorld(&def)
	defer box3d.DestroyWorld(scene)
	addBox(scene, box3d.Pos{X: 500, Y: -.5, Z: 500}, 500, .5, 500)
	counter := &countAvoidance{Avoidance: &nav.CrowdAvoidance{}}
	ids := [256]string{}
	bodies := make(map[string]*Box3D, len(ids))
	starts, goals := [256]nav.Position{}, [256]nav.Position{}
	for i := range ids {
		id := fmt.Sprintf("npc/%03d", i)
		ids[i] = id
		starts[i] = nav.Position{20 + float32(i%8), 0, 88 + float32(i/8)*2}
		goals[i] = nav.Position{970, 0, 75 + float32(i%8)*110}
		d := box3d.DefaultBodyDef()
		d.Type = box3d.KinematicBody
		d.Position = vector(starts[i])
		body := box3d.CreateBody(scene, &d)
		s := box3d.DefaultShapeDef()
		box3d.CreateCapsuleShape(body, &s, &box3d.Capsule{Center1: box3d.Vec3{Y: .15}, Center2: box3d.Vec3{Y: .85}, Radius: .15})
		bodies[id] = &Box3D{World: scene, Filter: box3d.DefaultQueryFilter(), Self: body}
	}
	w, err := New(mesh, Options{
		Avoidance: counter,
		FullRate:  func(string) bool { return preset == "full" },
		Collision: func(id string, _ nav.Position, _ float32) Collision { return bodies[id] },
		Moved:     func(a Agent) { box3d.BodySetTransform(bodies[a.ID].Self, vector(a.Position), box3d.QuatIdentity) },
	})
	if err != nil {
		b.Fatal(err)
	}
	w.SetObservers([]nav.Position{{20, 0, 88}})
	if err := w.BindSilhouette("gate", "", nav.Box{Center: nav.Position{80, .5, 95}, Half: nav.Position{.5, 1, 4.5}}, false); err != nil {
		b.Fatal(err)
	}
	ticks := make([]time.Duration, 0, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for tick := 0; tick < b.N; tick++ {
		start := time.Now()

		if tick%180 == 0 {
			for i := range ids {
				pos := starts[i]
				if a, ok := w.Agent(ids[i]); ok {
					pos = a.Position
				}
				goal := goals[i]
				goal[2] += float32((tick/180)%2) * 16
				if err := w.MoveTo(ids[i], pos, goal, p.Name); err != nil {
					b.Fatal(err)
				}
			}
		}
		if tick%60 == 30 {
			w.SetSilhouette("gate", (tick/60)%2 == 0)
		}
		if err := w.Step(1./60, 128); err != nil {
			b.Fatal(err)
		}
		if _, err := w.Capture(); err != nil {
			b.Fatal(err)
		}

		ticks = append(ticks, time.Since(start))
	}
	b.StopTimer()
	var moved int
	var distance float32
	for i := range ids {
		a, _ := w.Agent(ids[i])
		d := a.Position.Subtract(starts[i]).Length()
		if d > p.Radius {
			moved++
		}
		distance += d
	}
	b.ReportMetric(float64(counter.calls)/float64(b.N), "steers/tick")
	b.ReportMetric(float64(moved), "agents-moved")
	b.ReportMetric(float64(distance)/256, "m/agent")
	if b.N >= 360 && moved != len(ids) {
		b.Fatalf("%d of %d NPCs made progress", moved, len(ids))
	}
	slices.Sort(ticks)
	if len(ticks) > 0 {
		b.ReportMetric(float64(ticks[(len(ticks)-1)*95/100].Microseconds())/1000, "p95-ms")
		b.ReportMetric(float64(ticks[(len(ticks)-1)*99/100].Microseconds())/1000, "p99-ms")
	}
}
