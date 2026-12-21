package navpreview

import (
	"testing"

	"kaijuengine.com/editor/project/navcook"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
	"kaijuengine.com/matrix"
)

func TestStackedPickingAndMovingGate(t *testing.T) {
	profile := nav.Profile{Name: "walker", Radius: .2, Height: 1, Step: .11, Grade: 1.1, Speed: 2}
	in := navcook.Input{Profiles: []nav.Profile{profile}, DefaultProfile: profile.Name}
	for _, y := range []float32{0, 4} {
		a, b, c, d := nav.Position{0, y, 0}, nav.Position{32, y, 0}, nav.Position{32, y, 5}, nav.Position{0, y, 5}
		in.Source.Faces = append(in.Source.Faces, nav.Face{Area: nav.Walk, Points: [3]nav.Position{a, c, b}}, nav.Face{Area: nav.Walk, Points: [3]nav.Position{a, d, c}})
	}
	var c Controller
	options := c.State().Options
	options.Visible = true
	if err := c.Configure(options); err != nil {
		t.Fatal(err)
	}
	c.install(build(t.Context(), &in, nil))
	defer c.Clear()
	pick := func(x matrix.Float) {
		t.Helper()
		if !c.PickRay(matrix.Vec3{x, 9, 2}, matrix.Vec3{0, -1, 0}) {
			t.Fatalf("missed floor: %+v", c.State())
		}
	}
	c.BeginProbe()
	pick(4)
	if c.state.Start[1] < 3.9 {
		t.Fatal("expected top deck", c.state.Start)
	}
	top := c.surface
	options.Walk = false
	if err := c.Configure(options); err != nil {
		t.Fatal(err)
	}
	c.BeginProbe()
	if c.PickRay(matrix.Vec3{4, 9, 2}, matrix.Vec3Down()) {
		t.Fatal("disabled walk surfaces still pickable")
	}
	options.Walk = true
	options.MinY, options.MaxY = -1, 1
	if err := c.Configure(options); err != nil {
		t.Fatal(err)
	}
	c.BeginProbe()
	pick(4)
	lower := c.surface
	pick(23)
	if lower == top || c.surface != lower {
		t.Fatal("expected one cached tree per surface configuration")
	}
	if c.state.Start[1] > 1 {
		t.Fatal("expected lower deck", c.state.Start)
	}
	check := func(status string) {
		t.Helper()
		for range 15 {
			c.Frame()
			if c.state.PendingLayers == 0 && c.state.PathStatus == status {
				return
			}
		}
		t.Fatal(status, c.State())
	}
	check("ready")
	ticket, mesh := c.ticket, c.mesh
	for _, x := range []float32{16, 29} {
		next := in
		next.Silhouettes = map[string]agents.Silhouette{"gate": {Blocking: true, Box: nav.Box{Center: nav.Position{x, 1, 2}, Half: nav.Position{.5, 1.5, 4}}}}
		if !c.updateDynamic(&next) || c.ticket != ticket || c.mesh != mesh {
			t.Fatal("gate edit replaced probe or bake")
		}
		if x == 16 {
			check("blocked")
		} else {
			check("ready")
		}
	}
	c.BeginProbe()
	pick(4)
	if c.surface == lower || c.pickKey.revision != c.runtime.Revision {
		t.Fatal("stale pick tree after gate rebuild")
	}
	c.install(build(t.Context(), &in, nil))
	if c.surface != nil {
		t.Fatal("cached pick tree survived runtime replacement")
	}
}
