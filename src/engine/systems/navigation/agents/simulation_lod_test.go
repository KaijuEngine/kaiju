package agents

import (
	"bytes"
	"testing"

	"kaijuengine.com/box3d"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents/simlod"
	"kaijuengine.com/matrix"
)

func TestSimulationDetailMotorCadence(t *testing.T) {
	for _, tc := range []struct {
		name string
		z    float32
		full bool
		want int
	}{
		{"near", 2, false, 12}, {"medium", 30, false, 3}, {"far", 60, false, 1}, {"pinned", 60, true, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			counter := &countAvoidance{Avoidance: &nav.CrowdAvoidance{}}
			w := corridor(t, Options{Avoidance: counter, FullRate: func(string) bool { return tc.full }})
			move(t, w, nav.Position{0, 0, .5}, nav.Position{23, 0, .5})
			w.SetObservers([]nav.Position{{0, 0, tc.z}})
			from := step(t, w, 24)
			counter.calls = 0
			to := step(t, w, 12)
			distance := to.Position.Subtract(from.Position).Length()
			if counter.calls != tc.want || matrix.Abs(distance-testProfile().Speed*.2) > .03 {
				t.Fatalf("%d solves, traveled %g m", counter.calls, distance)
			}
		})
	}
}

func TestSimulationDetailRoundsCorner(t *testing.T) {
	w := testWorld(t, nav.Source{Faces: floor(-2, -2, 26, 4, 0, 0), Cuts: []nav.Box{{Center: nav.Position{8, .5, .5}, Half: nav.Position{1, 1, .75}}}}, Options{})
	move(t, w, nav.Position{0, 0, .5}, nav.Position{18, 0, .5})
	w.SetObservers([]nav.Position{{0, 0, 80}})
	bent := false
	for range 600 {
		a := step(t, w, 1)
		if a.Position[0] > 7 && a.Position[0] < 9 {
			bent = true
			if matrix.Abs(a.Position[2]-.5) < .75 {
				t.Fatalf("cut through corner %v", a.Position)
			}
		}
	}
	if !bent || w.NavStatus("npc") != nav.Arrived {
		a, _ := w.Agent("npc")
		t.Fatalf("failed to round corner %+v, path %+v", a, w.mesh.Result(a.Request))
	}
}

func TestSimulationDetailHearingDoorAndRollback(t *testing.T) {
	def := box3d.DefaultWorldDef()
	scene := box3d.CreateWorld(&def)
	defer box3d.DestroyWorld(scene)
	addBox(scene, box3d.Pos{Y: -.5}, 30, .5, 10)
	c := &Box3D{World: scene, Filter: box3d.DefaultQueryFilter()}
	w := corridor(t, Options{Collision: func(string, nav.Position, float32) Collision { return c }})
	bind(t, w, "gate", "", nav.Box{Center: nav.Position{8, .5, 0}, Half: nav.Position{.05, 1, 3}}, false)
	w.SetObservers([]nav.Position{{0, 0, 64}})
	step(t, w, 7)
	// A game stimulus arriving between scheduled ticks starts motion now.
	goal := nav.Position{22, 0, .5}
	move(t, w, nav.Position{0, 0, .5}, goal)
	if a := step(t, w, 1); a.Position[0] > testProfile().Speed/60+.001 {
		t.Fatal("new command spent pre-stimulus time")
	}
	step(t, w, 27)
	snap := capture(t, w)
	run := func() {
		w.SetSilhouette("gate", true)
		if a := step(t, w, 55); a.Position[0] >= 8 {
			t.Fatal("crossed the closed gate")
		}
	}
	run()
	want := capture(t, w)
	var err error
	w, err = w.Restored(snap)
	if err != nil {
		t.Fatal(err)
	}
	run()
	if !bytes.Equal(capture(t, w), want) {
		t.Fatal("mid-cadence replay diverged")
	}
	w.SetSilhouette("gate", false)
	addBox(scene, box3d.Pos{X: 10.0075, Y: 1, Z: .5}, .0075, 1, 2.5)
	a, _ := w.Agent("npc")
	move(t, w, a.Position, goal)
	if x := step(t, w, 240).Position[0]; x >= 10 || x <= 8 {
		t.Fatalf("ended at %g near thin wall", x)
	}
}

func TestSimulationDetailObserversSleepAndView(t *testing.T) {
	resident := true
	w := corridor(t, Options{Active: func(nav.Position) bool { return resident }})
	move(t, w, nav.Position{0, 0, .5}, nav.Position{20, 0, .5})
	observers := []nav.Position{{80, 0, 0}, {0, 1000, 0}}
	w.SetObservers(observers)
	step(t, w, 1)
	a := w.agents["npc"]
	if a.Clock.Tier != simlod.Near {
		t.Fatal("second observer did not promote agent")
	}
	w.SetObservers(observers[:1])
	step(t, w, 1)
	if a.Clock.Tier != simlod.Far {
		t.Fatal("departed observer affected agent")
	}
	w.SetObservers([]nav.Position{})
	from := a.Position
	step(t, w, 60)
	if a.Clock.Tier != simlod.Sleeping || a.Position != from {
		t.Fatal("empty area did not sleep")
	}
	w.SetObservers(observers[:1])
	step(t, w, 1)
	if a.Position.Subtract(from).Length() > testProfile().Speed/60+.001 {
		t.Fatal("wake accrued dormant time")
	}
	v := segment{from: sample{yaw: 170}, to: sample{position: nav.Position{12, 0, 0}, yaw: -170}, span: 12}
	if p := v.at(6, 0); p.yaw != 180 || p.position[0] != 6 {
		t.Fatal("display took the long way")
	}
	if err := w.SetPosition("npc", nav.Position{10, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := w.DisplayPose("npc", 0); p[0] != 10 {
		t.Fatal("interpolated a teleport")
	}
	resident = false
	w.SetObservers(nil)
	step(t, w, 1)
	if a.Clock.Tier != simlod.Sleeping {
		t.Fatal("pin crossed the active area")
	}
}

func TestSimulationDetailCancelCompletesVisualSegment(t *testing.T) {
	w := corridor(t, Options{})
	move(t, w, nav.Position{0, 0, .5}, nav.Position{20, 0, .5})
	w.SetObservers([]nav.Position{{0, 0, 80}})
	a := step(t, w, 26)
	w.CancelMove("npc")
	if w.NavStatus("npc") != "idle" {
		t.Fatal("cancel retained motion")
	}
	if p, _, ok := w.DisplayPose("npc", 0); !ok || p == a.Position {
		t.Fatal("cancel snapped to end of segment")
	}
	step(t, w, 12)
	if _, _, ok := w.DisplayPose("npc", 0); ok {
		t.Fatal("canceled route retained display segment")
	}
}

func TestSimulationDetailRejectsInvalidClocks(t *testing.T) {
	w := corridor(t, Options{})
	move(t, w, nav.Position{0, 0, .5}, nav.Position{20, 0, .5})
	w.SetObservers([]nav.Position{{0, 0, 80}})
	step(t, w, 5)
	good := capture(t, w)
	for _, bad := range [][]byte{good[:len(good)-1], good[:1], make([]byte, len(good))} {
		if _, err := w.Restored(bad); err == nil || !bytes.Equal(good, capture(t, w)) {
			t.Fatal("invalid checkpoint accepted or changed the world")
		}
	}
	for _, clock := range []simlod.State{{Tier: 90}, {Tier: simlod.Far, Pending: 12}} {
		w.agents["npc"].Clock = clock
		if _, err := w.Restored(capture(t, w)); err == nil {
			t.Fatal("invalid navigation clock was accepted")
		}
	}
}
