package aidriver

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"testing"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/navdebug"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

func TestLiveNavigation(t *testing.T) {
	a, b, c, d := nav.Position{0, 0, 0}, nav.Position{24, 0, 0}, nav.Position{24, 0, 4}, nav.Position{0, 0, 4}
	source := nav.Source{Faces: []nav.Face{{Area: nav.Walk, Points: [3]nav.Position{a, c, b}}, {Area: nav.Walk, Points: [3]nav.Position{a, d, c}}}}
	m, err := (nav.TerrainBaker{}).Bake(t.Context(), source, []nav.Profile{{Name: "walker", Radius: .2, Height: 1, Step: .11, Grade: 1.1, Speed: 2}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := navasset.Encode("stage", m, 16)
	if err != nil {
		t.Fatal(err)
	}
	h := engine.NewHost("navigation", nil, assets.NewMockDB(files))
	h.Window = windowing.NewHeadless(640, 360)
	defer h.OnClose.Execute()
	h.SetSimulationPaused(true)
	h.BeginNavigationStage("stage")
	entity := func(id, name string, x float32) *engine.Entity {
		e := h.NewEntity()
		e.SetName(name)
		h.SetEntityId(e, engine.EntityId(id))
		e.Transform.SetPosition(matrix.Vec3{matrix.Float(x), 0, 2})
		return e
	}
	h.StartNavigation(entity("settings", "Navigation", 0), "walker", 1, 128)
	n := h.Navigation()
	if err = n.Error(); err != nil {
		t.Fatal(err)
	}
	owner := entity("owner", "Door", 16)
	gate := entity("gate", "Gate", 16)
	gate.Transform.SetScale(matrix.Vec3{.5, 2, 6})
	n.AddSilhouette(gate, owner.Id(), true)
	route := entity("route", "Patrol", 0)
	route.Transform.SetPosition(matrix.Vec3{})
	entity("west", "West", 12).SetParent(route)
	entity("east", "East", 20).SetParent(route)
	n.AddRoute(route, "walker", false)
	n.AddAgent(entity("agent", "Walker", 12), "walker", matrix.Vec3{}, false, "")

	script, err := os.ReadFile("../../../docs/examples/automation/navigation_game.lua")
	if err != nil {
		t.Fatal(err)
	}
	handler := NewSession(h).Handler()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, bad := range []string{
		`{"query":"game.move_to","params":{"id":"Walker","goal":[1,0,2]}}`,
		`{"query":"game.nav_probe","params":{"start":[1,0],"goal":[5,0,2]}}`,
		`{"query":"game.nav_overlay"}`,
		`{"query":"game.nav_overlay_status","params":{"visible":true}}`,
	} {
		if _, err := handler(ctx, "inspect", json.RawMessage(bad)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	options := navdebug.DefaultOptions()
	options.XRay, options.Clearance, options.Avoidance = true, true, true
	data, _ := json.Marshal(options)
	var params session.Args
	if err := json.Unmarshal(data, &params); err != nil {
		t.Fatal(err)
	}
	delete(params, "heightfield")
	delete(params, "compact")
	params["start"], params["goal"] = nav.Position{12, 0, 2}, nav.Position{20, 0, 2}
	raw, _ := json.Marshal(session.Args{"params": params, "script": `
  local g=kaiju.game
  assert(kaiju.describe("game.move_to").schema.parameters[2].name=="goal")
  assert(g.navigation().streaming)
  assert(not g.nav_overlay_status().visible)
  assert(g.nav_overlay(kaiju.params()).probe.status=="blocked")
  assert(g.nav_overlay{tiles=true,xRay=true}.visible)
  assert(g.nav_overlay{edges=false}.options.tiles)
  assert(g.nav_overlay_status().options.xRay)
  assert(not g.nav_overlay_status().options.edges)
  assert(g.nav_overlay{start={12,0,2},goal={20,0,2},nodes=true}.probe.status=="blocked")
  assert(g.nav_overlay{minY=-1,maxY=3,sectors=true}.options.sectors)
  assert(g.nav_overlay_status().metrics.budget==128)
  assert(not g.nav_overlay{visible=false}.visible)
  assert(g.nav_polygons{limit=1}.total>1)
  g.nav_stream{sectors={{x=0,z=0}}}
  g.move_to{id="Walker",goal={20,0,2}}
  assert(#g.navigation().needed==1)
  g.cancel_move{id="Walker"}
  local tape=g.record(function()
      g.nav_stream{sectors={{x=0,z=0}}}
      g.nav_stream{sectors={{x=0,z=0},{x=1,z=0}}}
      g.set_silhouette{id="Gate",enabled=true}
  end)
  assert(#tape==3 and g.replay(tape)==3)
  assert(#g.navigation().sectors==2)
 ` + string(script)})
	done := make(chan error, 1)
	go func() { _, err := handler(ctx, "execute", raw); done <- err }()
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			return
		default:
			h.Update(1.0 / 60)
			runtime.Gosched()
		}
	}
}

func TestNavigationOverlayAdvancesPrivateProbe(t *testing.T) {
	a, b, c, d := nav.Position{}, nav.Position{128, 0, 0}, nav.Position{128, 0, 4}, nav.Position{0, 0, 4}
	src := nav.Source{Faces: []nav.Face{{Area: nav.Walk, Points: [3]nav.Position{a, c, b}}, {Area: nav.Walk, Points: [3]nav.Position{a, d, c}}}}
	m, err := (nav.TerrainBaker{}).Bake(t.Context(), src, []nav.Profile{{Name: "walker", Radius: .2, Height: 1, Step: .11, Grade: 1.1, Speed: 2}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := navasset.Encode("stage", m, 0)
	if err != nil {
		t.Fatal(err)
	}
	h := engine.NewHost("navigation", nil, assets.NewMockDB(files))
	defer h.OnClose.Execute()
	h.BeginNavigationStage("stage")
	h.StartNavigation(h.NewEntity(), "walker", 1, 128)
	s := h.Navigation()
	if err := s.Error(); err != nil {
		t.Fatal(err)
	}
	q := navigationRequest{Profile: "walker", Start: nav.Position{2, 0, 2}, Goal: nav.Position{126, 0, 2}, Budget: 1}
	p, err := q.probe(s.Runtime())
	if err != nil {
		t.Fatal(err)
	}
	if !p.pending {
		t.Fatalf("expected unfinished probe: %+v", p.route)
	}
	initial := p.route.Points
	dvr := driver{host: h}
	dvr.overlay = navigationOverlay{stage: s, options: navdebug.Options{Visible: true}, query: q, probe: p, probeWorld: s.Runtime()}
	for range 128 {
		dvr.drawNavigation()
		if !p.pending {
			break
		}
	}
	if p.route.Status != nav.Ready || p.search != nil || liveMetrics(s.Runtime()).Charged != 0 || liveMetrics(s.Runtime()).Requests != 0 {
		t.Fatal(p.route, liveMetrics(s.Runtime()))
	}
	if len(initial) > 0 && initial[len(initial)-1] == p.route.Points[len(p.route.Points)-1] {
		t.Fatal("overwrote the previous partial result")
	}
}
