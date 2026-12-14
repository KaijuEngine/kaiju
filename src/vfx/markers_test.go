package vfx

import (
	"fmt"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestMarkerSchedule(t *testing.T) {
	plan, err := Parse([]byte(`{
	    "version": 1, "name":"Pulse", "markers":{"start":0.005,"hit":0.005},
	    "layers":[{
	        "name":"Flash","capacity":12,"lifetime":[1,1],
	        "emission":{"at":"start","delay":0.005,"duration":0.05,"loop":true,
	            "bursts":[{"count":1},{"at":"hit","time":0.005,"count":2}]},
	        "appearance":{"shape":"glow","size":[1],"color":["#ffffff"]}
	    }]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if plan.LayerCapacity(0) != 12 {
		t.Fatal("unexpected layer capacity")
	}
	player, _ := plan.NewPool(1).Acquire()
	// Each 5 ms + 5 ms sum rounds to one tick. The initial delay only
	// occurs once and the burst offset repeats every three ticks.
	for tick, want := range []int{0, 1, 3, 3, 4, 6, 6, 7} {
		player.Step(Tick, matrix.Vec3Zero())
		if got := len(player.Sprites(0)); got != want {
			t.Fatalf("tick %d: got %d live, want %d", tick, got, want)
		}
	}
}

func TestMoveMarker(t *testing.T) {
	e := fixture()
	e.Markers = map[string]matrix.Float{"release": Tick}
	e.Layers[0].Emission.At = "release"
	echo := e.Layers[0]
	echo.Name = "Echo"
	echo.Rate = 0
	echo.Emission = Emission{Bursts: []Burst{{At: "release", Count: 2}, {Time: Tick, Count: 1}}}
	e.Layers = append(e.Layers, echo)
	first := mustCompile(t, e)
	e.Markers["release"] = 2 * Tick
	second := mustCompile(t, e)
	delete(e.Markers, "release")
	if e.Layers[0].Emission.Delay != 0 || e.Layers[1].Emission.Bursts[0].Time != 0 {
		t.Fatal("compiling markers changed source offsets")
	}
	for i, plan := range []*Plan{first, second} {
		player, _ := plan.NewPool(1).Acquire()
		player.Step(2*Tick, matrix.Vec3Zero())
		if len(player.Sprites(0)) != 1-i || len(player.Sprites(1)) != 3-2*i {
			t.Fatalf("plan %d: wrong number of births at original release", i)
		}
		player.Step(Tick, matrix.Vec3Zero())
		if len(player.Sprites(0)) != 2-i || len(player.Sprites(1)) != 3 {
			t.Fatalf("plan %d: wrong number of births at moved release", i)
		}
	}
}

func TestMarkerValidation(t *testing.T) {
	e := fixture()
	e.Markers = make(map[string]matrix.Float)
	for i := range maxMarkers {
		e.Markers[fmt.Sprint(i)] = 3600
	}
	mustCompile(t, e)
	e.Markers["extra"] = 0
	if _, err := Compile(e); err == nil {
		t.Fatal("accepted excess markers")
	}
	for _, invalid := range []matrix.Float{-1, 3601, matrix.NaN(), matrix.Inf(1)} {
		e.Markers = map[string]matrix.Float{"later": invalid, "first": invalid}
		if _, err := Compile(e); err == nil || !strings.Contains(err.Error(), `markers["first"]`) {
			t.Fatalf("invalid marker %v: %v", invalid, err)
		}
	}
	e.Markers = map[string]matrix.Float{" ": 0}
	if _, err := Compile(e); err == nil {
		t.Fatal("accepted blank marker")
	}
	e.Markers = map[string]matrix.Float{"end": 3600, "late": 0.99}
	for _, tc := range []struct {
		emission Emission
		want     string
	}{
		{Emission{At: "missing"}, `emission.at references unknown marker "missing"`},
		{Emission{At: "end", Delay: Tick}, "emission.delay"},
		{Emission{At: "end", Delay: -1}, "emission.delay"},
		{Emission{Bursts: []Burst{{At: "missing", Count: 1}}}, "emission.bursts[0].at"},
		{Emission{Bursts: []Burst{{At: "end", Time: Tick, Count: 1}}}, "emission.bursts[0].time"},
		{Emission{Duration: 1, Bursts: []Burst{{At: "late", Time: .006, Count: 1}}}, "emission.bursts[0] must fall before"},
	} {
		e.Layers[0].Emission = tc.emission
		if _, err := Compile(e); err == nil || !strings.Contains(err.Error(), `layers[0] "Ash": `+tc.want) {
			t.Errorf("want context %q, got %v", tc.want, err)
		}
	}
}

func TestLayerDiagnostics(t *testing.T) {
	e := fixture()
	e.Layers = append(e.Layers, e.Layers[0])
	l := &e.Layers[1]
	l.Name = "Oversized"
	l.Appearance.Aspect = matrix.FloatMax
	if _, err := Compile(e); err == nil || !strings.Contains(err.Error(), `layers[1] "Oversized": appearance.size[1] times appearance.aspect`) {
		t.Fatalf("missing overflow context for baked sprite height: %v", err)
	}
}
