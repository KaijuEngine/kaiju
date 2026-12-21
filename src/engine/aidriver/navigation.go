package aidriver

import (
	"encoding/json"
	"fmt"
	"slices"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/worldstream"
)

var navigationOperations = []session.Operation{
	{Name: "game.nav_overlay", Effect: session.Command, Bind: true, Usage: "kaiju.game.nav_overlay{visible=true,xRay=true,clearance=true,avoidance=true,start={1,0,2},goal={5,0,2}} draws live navigation in the instrumented game, including while paused. Patch display fields individually. Supply both endpoints for a private probe, clearProbe=true to clear it, visible=false to remove the overlay. Use minY and maxY to isolate floors, both zero to clear. Capture target game."},
	{Name: "game.nav_overlay_status", Effect: session.Read, Bind: true, Usage: "kaiju.game.nav_overlay_status() reports the current display options, optional probe, and live planner metrics. Use game.nav_status for an individual agent's path and steering."},
	{Name: "game.navigation", Effect: session.Read, Bind: true, Usage: "kaiju.game.navigation() lists live Stage navigation profiles, agents, routes, silhouettes and pending changes. Inspect enabled and error before sending commands."},
	{Name: "game.nav_status", Effect: session.Read, Bind: true, Usage: "kaiju.game.nav_status{id='Walker'} reads an agent's live status, transform, goal, velocity and path. Accepts a Stage ID or unique entity name."},
	{Name: "game.nav_probe", Effect: session.Read, Bind: true, Usage: "kaiju.game.nav_probe{start={1,0,2},goal={5,0,2},profile='walker'} probes a copy of the live mesh including pending cuts. Optional search budget defaults to 4096."},
	{Name: "game.nav_polygons", Effect: session.Read, Bind: true, Usage: "kaiju.game.nav_polygons{profile='walker',limit=128} inspects currently resident polygons. Optional min and max world bounds, zero-based offset, limit up to 1024."},
	{Name: "game.move_to", Effect: session.Command, Bind: true, Usage: "kaiju.game.move_to{id='Walker',goal={5,0,2}} sends a world-space destination to a NavigationAgent. Optional profile. Use game.step and game.nav_status to observe movement."},
	{Name: "game.cancel_move", Effect: session.Command, Bind: true, Usage: "kaiju.game.cancel_move{id='Walker'} stops navigation for a live agent."},
	{Name: "game.set_silhouette", Effect: session.Command, Bind: true, Usage: "kaiju.game.set_silhouette{id='Gate',enabled=false} toggles a live silhouette or its owner's group. Step the game to rebuild affected layers."},
	{Name: "game.follow_route", Effect: session.Command, Bind: true, Usage: "kaiju.game.follow_route{id='Walker',route='Patrol'} starts following an authored NavigationRoute. Both arguments accept IDs or unique names."},
	{Name: "game.nav_stream", Effect: session.Command, Bind: true, Usage: "kaiju.game.nav_stream{sectors={{x=0,z=0},{x=1,z=0}}} installs the supplied set of resident sectors in a streamed Stage."},
}

type navigationRequest struct {
	ID, Profile, Route    string
	Start, Goal, Min, Max nav.Position
	Enabled               bool
	Sectors               []worldstream.Coord
	Budget, Offset, Limit int
	nodes                 bool
}

func (b *batch) navigation(name string, a session.Args, data []byte) (any, error) {
	schema := describeOperation(session.Operation{Name: name})
	for k := range a {
		if a[k] == nil || !slices.ContainsFunc(schema.Parameters, func(f session.Field) bool { return f.Name == k }) {
			return nil, fmt.Errorf("%s: unknown parameter %s", name, k)
		}
	}
	for _, f := range schema.Parameters {
		v := a[f.Name]
		if !f.Optional && v == nil {
			return nil, fmt.Errorf("%s requires %s", name, f.Name)
		}
		if v != nil && f.Type == "number[]" {
			if xyz, ok := v.([]any); !ok || len(xyz) != 3 || slices.Contains(xyz, nil) {
				return nil, fmt.Errorf("%s expects three numbers", f.Name)
			}
		}
	}
	q := navigationRequest{Budget: 4096, Limit: 128, Min: nav.Position{-1e6, -1e6, -1e6}, Max: nav.Position{1e6, 1e6, 1e6}}
	if name == "game.nav_overlay" {
		// The overlay's sectors flag is distinct from the residency list
		// supplied to game.nav_stream.
		var patch struct {
			Start, Goal nav.Position
			Budget      int
		}
		patch.Budget = q.Budget
		if err := json.Unmarshal(data, &patch); err != nil {
			return nil, err
		}
		q.Start, q.Goal, q.Budget = patch.Start, patch.Goal, patch.Budget
	} else if err := json.Unmarshal(data, &q); err != nil {
		return nil, err
	}
	if q.Budget < 1 || q.Budget > 1<<20 || q.Limit < 1 || q.Limit > 1024 || q.Offset < 0 {
		return nil, fmt.Errorf("navigation budget must be 1..1048576, limit 1..1024 and offset nonnegative")
	}
	for i := range q.Min {
		if q.Min[i] > q.Max[i] {
			return nil, fmt.Errorf("invalid navigation bounds")
		}
	}
	type snapshot struct {
		data session.Args
		err  error
	}
	result, err := dispatch(b.ctx, b.d.host, func(ch chan snapshot) {
		if name == "game.nav_overlay" || name == "game.nav_overlay_status" {
			v, e := b.d.controlNavigation(name, a, data, q)
			ch <- snapshot{v, e}
			return
		}
		v, e := q.apply(b.d.host, name)
		ch <- snapshot{v, e}
	})
	if err != nil {
		return nil, err
	}
	return result.data, result.err
}

// apply runs on the simulation thread. Never hand out borrowed path or polygon
// slices to the driver, which serializes its reply after this tick.
func (q navigationRequest) apply(h *engine.Host, name string) (session.Args, error) {
	s := h.Navigation()
	if name == "game.navigation" {
		out := session.Args{"enabled": s != nil && s.Runtime() != nil}
		if s == nil {
			return out, nil
		}
		if err := s.Error(); err != nil {
			out["error"] = err.Error()
			return out, nil
		}
		out["agents"], out["routes"] = s.AgentIDs(), s.RouteIDs()
		out["profiles"], out["silhouettes"] = s.Profiles(), s.Silhouettes()
		out["defaultProfile"], out["sectors"] = s.DefaultProfile(), s.Sectors()
		out["budget"], out["sectorSize"], out["metrics"] = s.Budget(), s.SectorSize(), liveMetrics(s.Runtime())
		bindings := session.Args{}
		for id := range s.Silhouettes() {
			if info, ok := s.World().Silhouette(string(id)); ok {
				bindings[string(id)] = info
			}
		}
		out["bindings"] = bindings
		if stats, ok := s.Runtime().(interface {
			PendingLayers() int
			ContentBytes() int64
		}); ok {
			out["pendingLayers"], out["runtimeBytes"] = stats.PendingLayers(), stats.ContentBytes()
		}
		stream, streaming := s.Runtime().(*nav.StreamRuntime)
		out["streaming"] = streaming
		if streaming {
			resident := s.Sectors()
			out["needed"] = stream.NearbyDetail(func(k worldstream.Coord) bool {
				return slices.Contains(resident, k)
			})
		}
		return out, nil
	}
	if s == nil || s.Runtime() == nil {
		return nil, nav.ErrUnavailable
	}
	if err := s.Error(); err != nil {
		return nil, err
	}
	r := s.Runtime()
	switch name {
	case "game.nav_probe", "game.nav_polygons":
		if q.Profile == "" {
			q.Profile = s.DefaultProfile()
		}
		if _, ok := r.Profile(q.Profile); !ok {
			return nil, fmt.Errorf("unknown profile %q", q.Profile)
		}
		if name == "game.nav_probe" {
			p, err := q.probe(r)
			if err != nil {
				return nil, err
			}
			return p.describe(q), nil
		}
		polys := []session.Args{}
		total := 0
		r.VisitPolygons(q.Profile, q.Min, q.Max, func(points []nav.Position, area uint8) {
			total++
			if total <= q.Offset || len(polys) >= q.Limit {
				return
			}
			kind := "walk"
			if area == nav.Swim {
				kind = "swim"
			}
			polys = append(polys, session.Args{"area": kind, "points": slices.Clone(points)})
		})
		return session.Args{"polygons": polys, "total": total, "offset": q.Offset, "profile": q.Profile}, nil
	case "game.nav_stream":
		if err := s.SetDetail(q.Sectors); err != nil {
			return nil, err
		}
		return session.Args{"sectors": q.Sectors}, nil
	}
	e, err := lookupEntity(h, q.ID)
	if err != nil {
		return nil, err
	}
	id := e.Id()
	if name == "game.set_silhouette" {
		if !s.SetSilhouette(id, q.Enabled) {
			return nil, fmt.Errorf("unknown silhouette or owner %q", q.ID)
		}
		return session.Args{"id": id, "enabled": q.Enabled}, nil
	}
	if !slices.Contains(s.AgentIDs(), id) {
		return nil, fmt.Errorf("%q has no NavigationAgent", q.ID)
	}
	switch name {
	case "game.move_to":
		if err := s.MoveTo(id, nav.ToVec3(q.Goal), q.Profile); err != nil {
			return nil, err
		}
	case "game.cancel_move":
		s.CancelMove(id)
	case "game.follow_route":
		target, err := lookupEntity(h, q.Route)
		if err != nil {
			return nil, err
		}
		if err := s.FollowRoute(id, target.Id()); err != nil {
			return nil, err
		}
	}
	out := session.Args{"id": id, "name": e.Name(), "status": s.NavStatus(id), "position": e.Transform.WorldPosition()}
	if a, ok := s.InspectAgent(id); ok {
		out["feet"], out["goal"], out["velocity"], out["profile"] = a.Position, a.Goal, a.Velocity, a.Profile
		if a.Request == 0 {
			return out, nil
		}
		steering, _ := s.World().Steering(string(id))
		out["steering"] = steering
		path := r.Result(a.Request)
		if a.Status != nav.Arrived && steering.Waypoint > 0 && steering.Waypoint < len(path.Points) {
			out["remaining"] = append([]nav.Position{a.Position}, path.Points[steering.Waypoint:]...)
		}
		out["route"] = session.Args{"status": path.Status, "version": path.Version, "points": slices.Clone(path.Points), "links": slices.Clone(path.Links)}
	}
	return out, nil
}

// Probing cannot spend another actor's search budget or flush gameplay cuts.
func (q navigationRequest) probe(live nav.Runtime) (*probeResult, error) {
	state, err := live.Capture()
	if err != nil {
		return nil, err
	}
	r, err := live.Restored(state)
	if err != nil {
		return nil, err
	}
	if err = r.ApplyChanges(); err != nil {
		return nil, err
	}
	nav.SetDebugSearch(r, q.nodes)
	req, err := r.Request(q.Start, q.Goal, q.Profile)
	if err != nil {
		return nil, err
	}
	p := &probeResult{search: r, request: req, clear: r.SegmentClear(q.Profile, q.Start, q.Goal), traversable: r.ConstrainStep(q.Profile, q.Start, q.Goal)}
	if err := p.advance(q); err != nil {
		return nil, err
	}
	return p, nil
}

// Keep a budgeted overlay search alive across draws, even in paused Play.
// A streamed prefix can be partial with no further work in resident detail.
func (p *probeResult) advance(q navigationRequest) error {
	r := p.search
	r.Step(q.Budget)
	if source, ok := r.(interface{ Error() error }); ok && source.Error() != nil {
		return source.Error()
	}
	route := r.Result(p.request)
	route.Points, route.Links = slices.Clone(route.Points), slices.Clone(route.Links)
	p.route = route
	p.pending = (route.Status == nav.Pending || route.Status == nav.Partial) && liveMetrics(r).Queued > 0
	if !p.pending && !q.nodes {
		p.search = nil
	}
	return nil
}

type probeResult struct {
	search             nav.Runtime
	request            nav.RequestID
	pending            bool
	route              nav.Route
	clear, traversable bool
}

func (p *probeResult) describe(q navigationRequest) session.Args {
	return session.Args{"start": q.Start, "goal": q.Goal, "profile": q.Profile, "status": p.route.Status, "points": p.route.Points, "links": p.route.Links, "clear": p.clear, "traversable": p.traversable}
}
