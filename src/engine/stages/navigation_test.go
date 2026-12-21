package stages

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"kaijuengine.com/box3d"
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/encoding/pod"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
	"kaijuengine.com/engine/systems/worldstream"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	"kaijuengine.com/matrix"
)

func navigationEntity(id string, pos matrix.Vec3, binding any) EntityDescription {
	e := EntityDescription{Id: id, Position: pos, Scale: matrix.Vec3One()}
	if binding != nil {
		if build.Debug {
			var fields map[string]any
			b, _ := json.Marshal(binding)
			_ = json.Unmarshal(b, &fields)
			e.DataBinding = []EntityDataBinding{{RegistraionKey: pod.QualifiedNameForLayout(binding), Fields: fields}}
		} else {
			e.RawDataBinding = []any{binding}
		}
	}
	return e
}

func navigationStage(t *testing.T, size int) (*engine.Host, LoadResult) {
	return loadNavigationStage(t, size, false)
}

func loadNavigationStage(t *testing.T, size int, duringLaunch bool) (*engine.Host, LoadResult) {
	t.Helper()
	cfg := data.DefaultSettings()
	cfg.SectorSize = size
	mesh, err := (nav.TerrainBaker{}).Bake(context.Background(), nav.Source{Faces: []nav.Face{
		{Points: [3]nav.Position{{0, 0, 0}, {32, 0, 5}, {32, 0, 0}}, Area: nav.Walk},
		{Points: [3]nav.Position{{0, 0, 0}, {0, 0, 5}, {32, 0, 5}}, Area: nav.Walk},
	}}, []nav.Profile{data.DefaultProfile().Profile()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := navasset.Encode("test", mesh, size)
	if err != nil {
		t.Fatal(err)
	}
	door := navigationEntity("cut", matrix.Vec3{8, .5, 2}, data.NavigationSilhouette{Owner: "gate"})
	door.Scale = matrix.Vec3{.4, 2, 8}
	route := navigationEntity("route", matrix.Vec3Zero(), data.NavigationRoute{})
	route.Children = []EntityDescription{navigationEntity("one", matrix.Vec3{4, 0, 2}, nil), navigationEntity("two", matrix.Vec3{12, 0, 2}, nil)}
	s := Stage{Id: "test", Entities: []EntityDescription{
		navigationEntity("actor", matrix.Vec3{2, 0, 2}, data.NavigationAgent{}), door, route,
		navigationEntity("gate", matrix.Vec3{8, 0, 2}, nil), navigationEntity("settings", matrix.Vec3Zero(), cfg),
	}}
	var raw []byte
	if build.Debug {
		raw, err = json.Marshal(s.ToMinimized())
	} else {
		var b bytes.Buffer
		err = pod.NewEncoder(&b).Encode(s)
		raw = b.Bytes()
	}
	if err != nil {
		t.Fatal(err)
	}
	s, err = Deserialize(raw)
	if err != nil {
		t.Fatal(err)
	}
	h := engine.NewHost("navigation", nil, assets.NewMockDB(files))
	if size > 0 {
		h.NavigationWindow = func(*nav.RegionGraph) []worldstream.Coord { return []worldstream.Coord{{}} }
	}
	var loaded LoadResult
	if duringLaunch {
		// Bootstrap calls Game.Launch from the first manual updater callback.
		var update engine.UpdateId
		update = h.Updater.AddUpdate(func(float64) {
			h.Updater.RemoveUpdate(&update)
			loaded = s.Load(h)
			if err := loaded.Navigation.FollowRoute("actor", "route"); err != nil {
				t.Errorf("MainLoaded route: %v", err)
			}
		})
		h.AdvanceSimulation(0)
	} else {
		loaded = s.Load(h)
	}
	if err := loaded.Navigation.Error(); err != nil {
		t.Fatal(err)
	}
	return h, loaded
}

func TestNavigationAvailableDuringGameLaunch(t *testing.T) {
	for _, size := range []int{0, 16} {
		h, loaded := loadNavigationStage(t, size, true)
		n := loaded.Navigation
		if !n.Silhouettes()["cut"] || len(n.AgentIDs()) != 1 {
			t.Fatal("incomplete launch bindings")
		}
		for range 160 {
			h.AdvanceSimulation(1. / 60)
		}
		if h.Navigation() != n || len(n.AgentIDs()) != 1 || n.NavStatus("actor") != nav.Blocked {
			t.Fatalf("launch route did not survive first admission: %s", n.NavStatus("actor"))
		}
	}
}

func TestStageNavigationDoorRouteAndGameplay(t *testing.T) {
	h, loaded := navigationStage(t, 0)
	n := h.Navigation()
	if n != loaded.Navigation || len(n.AgentIDs()) != 1 || len(n.RouteIDs()) != 1 || !n.Silhouettes()["cut"] {
		t.Fatal("navigation registration")
	}
	if err := n.MoveTo("actor", matrix.Vec3{12, 0, 2}, ""); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		h.AdvanceSimulation(1. / 60)
	}
	if st := n.NavStatus("actor"); st != nav.Blocked {
		t.Fatalf("expected closed gate, got %s", st)
	}
	actor := h.EntityById("actor")
	ctx := engine.Context{Host: h, Entity: actor}
	var behavior engine.LuaBehaviour
	behavior.Start(ctx, `return {start=function(self)
 local e=self.entity
 assert(e:navStatus()=="blocked")
 e:cancelMove()
 assert(e:navStatus()=="idle")
 assert(e:find("gate"):setSilhouette(false))
 assert(e:moveTo(10,0,2))
 assert(e:followRoute("route"))
 end}`, "navigate.component.lua", nil)
	defer behavior.Destroy(ctx)
	if n.Silhouettes()["cut"] {
		t.Fatal("Lua did not open gate")
	}
	for range 450 {
		h.AdvanceSimulation(1. / 60)
	}
	if pos := actor.Transform.WorldPosition(); n.NavStatus("actor") != nav.Arrived || matrix.Abs(pos[0]-12) > .25 {
		t.Fatalf("navigation stopped at %v (%s), %v", pos, n.NavStatus("actor"), n.Error())
	}
	n.SetSilhouette("gate", true)
	gate := h.EntityById("gate")
	gate.Transform.SetPosition(matrix.Vec3{1e7, 0, 2})
	h.AdvanceSimulation(1. / 60)
	if box, ok := n.World().Silhouette("cut"); !ok || !box.Blocking || box.Box.Center[0] != 8 || n.Error() != nil {
		t.Fatalf("invalid animation lost last valid cut or halted navigation: %+v %v", box, n.Error())
	}
	gate.Transform.SetPosition(matrix.Vec3{18, 0, 2})
	h.AdvanceSimulation(1. / 60)
	if box, ok := n.World().Silhouette("cut"); !ok || !box.Blocking || box.Box.Center[0] != 18 {
		t.Fatalf("gate did not follow owner %+v", box)
	}
	gate.Deactivate()
	h.AdvanceSimulation(1. / 60)
	if box, _ := n.World().Silhouette("cut"); box.Blocking {
		t.Fatal("disabled owner still blocks")
	}
	gate.Activate()
	h.DestroyEntity(gate)
	h.AdvanceSimulation(1. / 60)
	if _, ok := n.World().Silhouette("cut"); ok || n.Error() != nil {
		t.Fatalf("destroyed gate still registered or halted navigation: %v", n.Error())
	}
	if len(n.Silhouettes()) != 0 || n.SetSilhouette("gate", true) || n.SetSilhouette("cut", true) {
		t.Fatal("destroyed gate still listed or accepts commands")
	}
	if _, _, ok := n.World().Owner("gate"); ok {
		t.Fatal("destroyed owner retained in checkpoint")
	}
	h.DestroyEntity(actor)
	h.AdvanceSimulation(1. / 60)
	if len(n.AgentIDs()) != 0 {
		t.Fatal("destroyed agent leaked")
	}
	(&Stage{Id: "empty"}).Load(h)
	if h.Navigation() != nil {
		t.Fatal("empty Stage inherited old runtime")
	}
}

func TestStageNavigationParentedHeading(t *testing.T) {
	h, loaded := navigationStage(t, 0)
	actor := h.EntityById("actor")
	actor.SetParent(h.EntityById("route"))
	// Follow a diagonal towards -Z. The second tick used to reuse the
	// alternate X/Z angles from the first tick's Euler representation.
	if err := loaded.Navigation.MoveTo("actor", matrix.Vec3{1.6, 0, .9}, ""); err != nil {
		t.Fatal(err)
	}
	moving := 0
	for tick := range 60 {
		before := actor.Transform.WorldPosition()
		h.AdvanceSimulation(1. / 60)
		delta := actor.Transform.WorldPosition().Subtract(before)
		delta[1] = 0
		if delta.Length() < .001 {
			continue
		}
		moving++
		facing := actor.Transform.WorldMatrix().Forward().Normal()
		if facing.Dot(delta.Normal()) < .999 {
			t.Fatalf("tick %d: facing %v, moving %v", tick, facing, delta.Normal())
		}
	}
	if moving < 5 {
		t.Fatalf("only %d moving ticks", moving)
	}
}

func TestStageNavigationSilhouetteLayers(t *testing.T) {
	h, _ := navigationStage(t, 0)
	cfg := data.DefaultSettings()
	cfg.LayerMask = 2
	s := Stage{Id: "test", Entities: []EntityDescription{
		navigationEntity("configuration", matrix.Vec3{}, cfg),
		navigationEntity("excluded", matrix.Vec3{6, .5, 2}, data.NavigationSilhouette{}),
		navigationEntity("included", matrix.Vec3{10, .5, 2}, data.NavigationSilhouette{Layer: 2}),
	}}
	n := s.Load(h).Navigation
	if err := n.Error(); err != nil {
		t.Fatal(err)
	}
	if len(n.Silhouettes()) != 1 || !n.Silhouettes()["included"] || n.SetSilhouette("excluded", true) {
		t.Fatalf("wrong active volumes %v", n.Silhouettes())
	}
}

func TestStageNavigationStream(t *testing.T) {
	h, loaded := navigationStage(t, 16)
	n := loaded.Navigation
	if !n.SetSilhouette("cut", false) {
		t.Fatal("cut not found")
	}
	if err := n.MoveTo("actor", matrix.Vec3{26, 0, 2}, ""); err != nil {
		t.Fatal(err)
	}
	for range 12 {
		h.AdvanceSimulation(1. / 60)
	}
	if err := n.SetDetail(nil); err != nil {
		t.Fatal(err)
	}
	for range 900 {
		h.AdvanceSimulation(1. / 60)
	}
	if st := n.NavStatus("actor"); st != nav.Arrived {
		t.Fatalf("stream lost route: %s %v", st, n.Error())
	}
}

func TestStageNavigationCheckpoint(t *testing.T) {
	for _, size := range []int{0, 16} {
		h, loaded := navigationStage(t, size)
		n := loaded.Navigation
		advance := func(ticks int) {
			for range ticks {
				h.AdvanceSimulation(1. / 60)
			}
		}
		snapshot := func() []byte {
			t.Helper()
			b, err := n.Capture()
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		if err := n.FollowRoute("actor", "route"); err != nil {
			t.Fatal(err)
		}
		advance(30)
		actor := h.EntityById("actor")
		pos := actor.Transform.WorldPosition()
		before := snapshot()
		advance(120)
		if n.NavStatus("actor") != nav.Blocked || !n.SetSilhouette("gate", false) {
			t.Fatal("expected to wait at second stop")
		}
		pending := snapshot()
		advance(300)
		if n.NavStatus("actor") != nav.Arrived {
			t.Fatal("did not reach second stop")
		}
		end := snapshot()
		for _, corrupt := range [][]byte{before[:2], before[:15], before[:len(before)-1]} {
			if apply, err := n.DecodeCheckpoint(corrupt); err == nil || apply != nil {
				t.Fatal("accepted damaged checkpoint")
			}
		}
		apply, err := n.DecodeCheckpoint(before)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(snapshot(), end) {
			t.Fatal("decoding modified the current world")
		}
		apply()
		if !actor.Transform.WorldPosition().Equals(pos) || !n.Silhouettes()["cut"] {
			t.Fatal("agent pose or silhouette not restored")
		}
		advance(120)
		n.SetSilhouette("gate", false)
		if !bytes.Equal(snapshot(), pending) {
			t.Fatalf("route replay diverged for sector size %d", size)
		}
		apply, err = n.DecodeCheckpoint(pending)
		if err != nil {
			t.Fatal(err)
		}
		apply()
		advance(300)
		if !bytes.Equal(snapshot(), end) {
			t.Fatalf("gate replay diverged for sector size %d", size)
		}
		if size > 0 {
			if err = n.SetDetail(nil); err != nil {
				t.Fatal(err)
			}
			if _, err := n.DecodeCheckpoint(before); err == nil {
				t.Fatal("restored checkpoint against a different streaming window")
			}
		}
	}
}

func TestStageNavigationMissingProduct(t *testing.T) {
	h := engine.NewHost("missing", nil, assets.NewMockDB(nil))
	s := Stage{Id: "missing", Entities: []EntityDescription{navigationEntity("cfg", matrix.Vec3{}, data.DefaultSettings())}}
	if n := s.Load(h).Navigation; n == nil || n.Error() == nil || n.Runtime() != nil {
		t.Fatal("missing bake not diagnosed")
	}
	h.AdvanceSimulation(1. / 60)
}
func TestNavigationWaterField(t *testing.T) {
	f := engine.NavigationWaterField{{Center: matrix.Vec3{0, 2, 0}, Scale: matrix.Vec3{1, 1, 10}, Yaw: 90, Depth: 4, Current: matrix.Vec2{1, 2}}}
	w, ok := f.Sample(3, 0)
	if !ok || w.Bed != -2 || w.Current != (nav.Vec2{1, 2}) {
		t.Fatalf("rotated water %+v", w)
	}
	if _, ok := f.Sample(0, 3); ok {
		t.Fatal("outside water")
	}
}

func TestStageNavigationBox3D(t *testing.T) {
	h, loaded := navigationStage(t, 0)
	n := loaded.Navigation
	p := h.Physics()
	p.Start()
	defer p.Destroy()
	block := func(x, y, hx float32) box3d.BodyId {
		d := box3d.DefaultBodyDef()
		d.Position = box3d.Pos{X: x, Y: y, Z: 2}
		id := box3d.CreateBody(p.World(), &d)
		hull := box3d.MakeBoxHull(hx, .5, 3)
		shape := box3d.DefaultShapeDef()
		box3d.CreateHullShape(id, &shape, &hull.Base)
		return id
	}
	block(4, -.5, 5)
	wall := block(4, .5, .03)
	box3d.WorldStep(p.World(), 1./60, 1)
	e := h.NewEntity()
	h.SetEntityId(e, "physical")
	e.Transform.SetPosition(matrix.Vec3{2, .5, 2})
	n.AddAgent(e, "", matrix.Vec3{0, -.5, 0}, true, "")
	if err := n.MoveTo("physical", matrix.Vec3{6, 0, 2}, ""); err != nil {
		t.Fatal(err)
	}
	for range 120 {
		h.AdvanceSimulation(1. / 60)
	}
	if x := e.Transform.Position()[0]; x < 3.6 || x > 3.85 || n.NavStatus("physical") != nav.Blocked {
		t.Fatalf("agent position at wall = %v (%s)", x, n.NavStatus("physical"))
	}
	box3d.DestroyBody(wall)
	for range 120 {
		h.AdvanceSimulation(1. / 60)
	}
	if pos := e.Transform.Position(); n.NavStatus("physical") != nav.Arrived || matrix.Abs(pos[1]-.5) > .03 {
		t.Fatalf("agent did not resume from wall %v (%s)", pos, n.NavStatus("physical"))
	}
}
